package api

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"hexlm/internal/kit"
	"hexlm/internal/services"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

const merchantConfigAuditModule = "merchant_config"

// saveMerchantConfigRequest is the body of create and update. On update the channel, wallet,
// merchant number and AppID are kept from the stored config, and empty secrets keep the stored ones.
type saveMerchantConfigRequest struct {
	Name              *string `json:"name"`
	PayChannel        *string `json:"pay_channel"`
	Wallet            *string `json:"wallet"`
	MerchantID        *string `json:"merchant_id"`
	AppID             *string `json:"app_id"`
	MerchantKey       *string `json:"merchant_key"`
	MerchantKeySerial *string `json:"merchant_key_serial"`
	APIV3Key          *string `json:"api_v3_key"`
	VerifyMode        *string `json:"verify_mode"`
	ChannelKeyID      *string `json:"channel_key_id"`
	ChannelKey        *string `json:"channel_key"`
	// Absent or null means no daily cap; strict binding refuses null only for pointer fields.
	DailyCapMinor json.RawMessage `json:"daily_cap_minor"`
	IsDefault     *bool           `json:"is_default"`
	Enabled       *bool           `json:"enabled"`
}

type setPayRefRequest struct {
	Wallet           *string `json:"wallet"`
	MerchantConfigID *string `json:"merchant_config_id"`
}

// GetMerchantConfigs lists the current owner's merchant configs.
func GetMerchantConfigs(c *gin.Context) {
	userID, _ := getUserID(c)
	items, err := serviceProvider().MerchantConfig().List(userID)
	if !respondMerchantConfigError(c, userID, "读取", err) {
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items, "max_name_chars": services.MerchantNameMaxChars})
}

// CreateMerchantConfig adds a merchant config and tests it once.
func CreateMerchantConfig(c *gin.Context) {
	var req saveMerchantConfigRequest
	if err := bindStrictJSON(c, &req); err != nil || req.Name == nil || req.PayChannel == nil || req.MerchantID == nil || req.Enabled == nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": linePolicyBadRequest})
		return
	}
	userID, _ := getUserID(c)
	input, ok := merchantConfigInput(&req)
	if !ok {
		c.JSON(http.StatusBadRequest, gin.H{"error": linePolicyBadRequest})
		return
	}
	view, err := serviceProvider().MerchantConfig().Create(userID, input, time.Now())
	if !respondMerchantConfigError(c, userID, "保存", err) {
		return
	}
	recordSuccessfulAdminOperation(c, adminOperationAuditInput{Module: merchantConfigAuditModule, Action: "create", TargetID: view.MerchantConfigID, Detail: "新建收款配置: " + view.Name})
	c.JSON(http.StatusOK, view)
}

// UpdateMerchantConfig changes one of the current owner's merchant configs.
func UpdateMerchantConfig(c *gin.Context) {
	var req saveMerchantConfigRequest
	if err := bindStrictJSON(c, &req); err != nil || req.Name == nil || req.Enabled == nil ||
		req.PayChannel != nil || req.Wallet != nil || req.MerchantID != nil || req.AppID != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": linePolicyBadRequest})
		return
	}
	userID, _ := getUserID(c)
	input, ok := merchantConfigInput(&req)
	if !ok {
		c.JSON(http.StatusBadRequest, gin.H{"error": linePolicyBadRequest})
		return
	}
	view, err := serviceProvider().MerchantConfig().Update(userID, c.Param("id"), input, time.Now())
	if !respondMerchantConfigError(c, userID, "保存", err) {
		return
	}
	detail := "修改收款配置: " + view.Name
	if optionalText(req.MerchantKey) != "" || optionalText(req.APIV3Key) != "" {
		detail += "（更换密钥）"
	}
	recordSuccessfulAdminOperation(c, adminOperationAuditInput{Module: merchantConfigAuditModule, Action: "update", TargetID: view.MerchantConfigID, Detail: detail})
	c.JSON(http.StatusOK, view)
}

// DeleteMerchantConfig removes a config that never took money and that no line picks.
func DeleteMerchantConfig(c *gin.Context) {
	userID, _ := getUserID(c)
	deleted, err := serviceProvider().MerchantConfig().Delete(userID, c.Param("id"))
	if !respondMerchantConfigError(c, userID, "删除", err) {
		return
	}
	recordSuccessfulAdminOperation(c, adminOperationAuditInput{Module: merchantConfigAuditModule, Action: "delete", TargetID: deleted.MerchantConfigID, Detail: "删除收款配置: " + deleted.Name})
	c.JSON(http.StatusOK, gin.H{"message": "已删除"})
}

// TestMerchantConfig asks the channel once with the config's keys; a failed test is still a 200
// with the reason in the answer.
func TestMerchantConfig(c *gin.Context) {
	userID, _ := getUserID(c)
	view, err := serviceProvider().MerchantConfig().Test(userID, c.Param("id"), time.Now())
	if !respondMerchantConfigError(c, userID, "测通", err) {
		return
	}
	recordSuccessfulAdminOperation(c, adminOperationAuditInput{Module: merchantConfigAuditModule, Action: "test", TargetID: view.MerchantConfigID, Detail: "测通收款配置: " + view.Name})
	c.JSON(http.StatusOK, view)
}

// GetPayRefs lists the owner's lines with the config each wallet uses right now.
func GetPayRefs(c *gin.Context) {
	userID, _ := getUserID(c)
	items, err := serviceProvider().MerchantConfig().PayRefs(userID)
	if !respondMerchantConfigError(c, userID, "读取", err) {
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

// SetPayRef picks the config a line uses for one wallet; an empty ID goes back to the defaults.
func SetPayRef(c *gin.Context) {
	var req setPayRefRequest
	if err := bindStrictJSON(c, &req); err != nil || req.Wallet == nil || req.MerchantConfigID == nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": linePolicyBadRequest})
		return
	}
	userID, _ := getUserID(c)
	item, err := serviceProvider().MerchantConfig().SetPayRef(userID, c.Param("sid"), *req.Wallet, *req.MerchantConfigID)
	if !respondMerchantConfigError(c, userID, "保存", err) {
		return
	}
	choice := "按默认"
	if picked := item.Wallets[*req.Wallet]; picked.PickedID != "" {
		choice = picked.PickedName
	}
	recordSuccessfulAdminOperation(c, adminOperationAuditInput{Module: merchantConfigAuditModule, Action: "pay_refs", TargetID: item.AppID,
		Detail: "软件线 " + item.Name + " 的" + map[string]string{"WeChat": "微信", "Alipay": "支付宝"}[*req.Wallet] + "改为" + choice})
	c.JSON(http.StatusOK, item)
}

// merchantConfigInput turns the body into service input; it reports false for a daily cap that
// is neither a whole number of fen nor null.
func merchantConfigInput(req *saveMerchantConfigRequest) (services.MerchantConfigInput, bool) {
	var dailyCap *int64
	if text := bytes.TrimSpace(req.DailyCapMinor); len(text) > 0 && !bytes.Equal(text, []byte("null")) {
		var value int64
		if err := json.Unmarshal(text, &value); err != nil {
			return services.MerchantConfigInput{}, false
		}
		dailyCap = &value
	}
	return services.MerchantConfigInput{
		Name: optionalText(req.Name), PayChannel: optionalText(req.PayChannel), Wallet: optionalText(req.Wallet), MerchantID: optionalText(req.MerchantID),
		AppID: optionalText(req.AppID), MerchantKey: req.MerchantKey, MerchantKeySerial: optionalText(req.MerchantKeySerial), APIV3Key: req.APIV3Key,
		VerifyMode: optionalText(req.VerifyMode), ChannelKeyID: optionalText(req.ChannelKeyID), ChannelKey: optionalText(req.ChannelKey),
		DailyCapMinor: dailyCap, IsDefault: req.IsDefault != nil && *req.IsDefault, Enabled: *req.Enabled,
	}, true
}

// optionalText reads an optional string field; nil reads as empty.
func optionalText(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

func respondMerchantConfigError(c *gin.Context, userID, action string, err error) bool {
	var invalid *services.LinePolicyValidationError
	switch {
	case err == nil:
		return true
	case errors.As(err, &invalid):
		c.JSON(http.StatusBadRequest, gin.H{"error": invalid.Message})
	case errors.Is(err, services.ErrMerchantConfigNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": "收款配置不存在或已被删除"})
	case errors.Is(err, services.ErrPayRefLineNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": "软件线不存在"})
	case errors.Is(err, services.ErrMerchantConfigTaken):
		c.JSON(http.StatusConflict, gin.H{"error": "这个渠道的这个商户号已经配过了"})
	case errors.Is(err, services.ErrMerchantConfigInUse):
		c.JSON(http.StatusConflict, gin.H{"error": "收过款或被线挑着，只能停用"})
	default:
		kit.Logger.Error(action+"收款配置失败", zap.String("user_id", userID), zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": action + "收款配置失败，请稍后再试"})
	}
	return false
}
