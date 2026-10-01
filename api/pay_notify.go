package api

import (
	"errors"
	"io"
	"net/http"
	"time"

	"hexlm/database/models"
	"hexlm/internal/kit"
	"hexlm/internal/services"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

// payNotifyMaxBody bounds a callback body; real ones are a few kilobytes.
const payNotifyMaxBody = 1 << 20

// PayNotify serves POST /pay/notify/:merchant_config_id, where a channel reports a payment. The
// path names the config whose keys check the callback. A callback that cannot be dealt with gets
// the channel's failure answer so the channel sends it again; success is never answered to
// swallow it.
func PayNotify(c *gin.Context) {
	flow := serviceProvider().PaymentFlow()
	merchant, err := flow.MerchantForNotify(c.Param("merchant_config_id"))
	if err != nil {
		if !errors.Is(err, services.ErrNotifyUnknownMerchant) {
			kit.Logger.Error("收款回调读取商户配置失败", zap.Error(err))
		}
		c.String(http.StatusNotFound, "fail")
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(c.Writer, c.Request.Body, payNotifyMaxBody))
	if err != nil {
		status := http.StatusBadRequest
		if _, tooLarge := errors.AsType[*http.MaxBytesError](err); tooLarge {
			status = http.StatusRequestEntityTooLarge
		}
		answerPayNotify(c, merchant.PayChannel, status, false)
		return
	}
	headers := make(map[string]string, len(c.Request.Header))
	for key, values := range c.Request.Header {
		if len(values) > 0 {
			headers[key] = values[0]
		}
	}
	err = flow.HandleNotification(merchant, body, headers, time.Now())
	switch {
	case err == nil:
		answerPayNotify(c, merchant.PayChannel, http.StatusOK, true)
	case errors.Is(err, services.ErrNotifyRejected):
		answerPayNotify(c, merchant.PayChannel, http.StatusUnauthorized, false)
	default:
		kit.Logger.Error("收款回调处理失败", zap.String("merchant_config_id", merchant.MerchantConfigID), zap.Error(err))
		answerPayNotify(c, merchant.PayChannel, http.StatusInternalServerError, false)
	}
}

// answerPayNotify writes the answer each channel reads: WeChat Pay looks at the status code and
// wants a JSON reason on failure, Alipay and YunGouOS read a fixed word with status 200.
func answerPayNotify(c *gin.Context, channel string, status int, ok bool) {
	switch channel {
	case models.PayChannelWeChat:
		if ok {
			c.Status(http.StatusNoContent)
			return
		}
		c.JSON(status, gin.H{"code": "FAIL", "message": http.StatusText(status)})
	case models.PayChannelAlipay:
		c.String(http.StatusOK, map[bool]string{true: "success", false: "fail"}[ok])
	default:
		c.String(http.StatusOK, map[bool]string{true: "SUCCESS", false: "FAIL"}[ok])
	}
}
