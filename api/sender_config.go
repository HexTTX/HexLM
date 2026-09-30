package api

import (
	"errors"
	"fmt"
	"net/http"
	"net/mail"
	"strings"

	"hexlm/database/models"
	"hexlm/internal/delivery"
	"hexlm/internal/kit"
	"hexlm/internal/services"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

const senderTestCode = "123456"

// messageSender sends the api package's mail and text messages through an owner's services.
// Tests replace its function fields to stub the providers.
var messageSender = delivery.NewSender()

// channel, provider, name and enabled are required; access_key and secret may be left out to
// keep the stored ones.
type saveSenderConfigRequest struct {
	Channel     *string `json:"channel"`
	Provider    *string `json:"provider"`
	Name        *string `json:"name"`
	SenderName  *string `json:"sender_name"`
	Endpoint    *string `json:"endpoint"`
	Port        *string `json:"port"`
	Account     *string `json:"account"`
	AccessKey   *string `json:"access_key"`
	Secret      *string `json:"secret"`
	TemplateID  *string `json:"template_id"`
	AppID       *string `json:"app_id"`
	Region      *string `json:"region"`
	TemplateVar *string `json:"template_var"`
	Enabled     *bool   `json:"enabled"`
}

type testSenderConfigRequest struct {
	Target *string `json:"target"`
}

// GetSenderConfigs lists the current owner's email and SMS sending services.
func GetSenderConfigs(c *gin.Context) {
	userID, _ := getUserID(c)
	items, err := serviceProvider().SenderConfig().ListSenderConfigs(userID)
	if err != nil {
		kit.Logger.Error("读取发信通道失败", zap.String("user_id", userID), zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "读取发信通道失败，请稍后再试"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

// GetSenderConfig returns one of the current owner's sending services.
func GetSenderConfig(c *gin.Context) {
	userID, _ := getUserID(c)
	view, err := serviceProvider().SenderConfig().GetSenderConfig(userID, c.Param("id"))
	if !respondSenderConfigError(c, userID, "读取", err) {
		return
	}
	c.JSON(http.StatusOK, view)
}

// CreateSenderConfig adds a sending service for the current owner.
func CreateSenderConfig(c *gin.Context) {
	saveSenderConfig(c, "")
}

// UpdateSenderConfig changes one of the current owner's sending services.
func UpdateSenderConfig(c *gin.Context) {
	saveSenderConfig(c, c.Param("id"))
}

func saveSenderConfig(c *gin.Context, id string) {
	var req saveSenderConfigRequest
	if err := bindStrictJSON(c, &req); err != nil || req.Channel == nil || req.Provider == nil || req.Name == nil || req.Enabled == nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": linePolicyBadRequest})
		return
	}
	userID, _ := getUserID(c)
	text := func(value *string) string {
		if value == nil {
			return ""
		}
		return *value
	}
	saved, err := serviceProvider().SenderConfig().SaveSenderConfig(userID, id, services.SenderConfigInput{
		Channel: *req.Channel, Provider: *req.Provider, Name: *req.Name, SenderName: text(req.SenderName),
		Endpoint: text(req.Endpoint), Port: text(req.Port), Account: text(req.Account),
		AccessKey: req.AccessKey, Secret: req.Secret, TemplateID: text(req.TemplateID), AppID: text(req.AppID),
		Region: text(req.Region), TemplateVar: text(req.TemplateVar), Enabled: *req.Enabled,
	})
	if !respondSenderConfigError(c, userID, "保存", err) {
		return
	}
	action, detail := "update", "修改发信通道: "+saved.Name
	if id == "" {
		action, detail = "create", "新建发信通道: "+saved.Name
	}
	if text(req.Secret) != "" || text(req.AccessKey) != "" {
		detail += "（更换密钥）"
	}
	recordSuccessfulAdminOperation(c, adminOperationAuditInput{Module: "sender_config", Action: action, TargetID: saved.ID, Detail: detail})
	c.JSON(http.StatusOK, saved)
}

// DeleteSenderConfig removes one of the current owner's sending services.
func DeleteSenderConfig(c *gin.Context) {
	userID, _ := getUserID(c)
	deleted, err := serviceProvider().SenderConfig().DeleteSenderConfig(userID, c.Param("id"))
	if !respondSenderConfigError(c, userID, "删除", err) {
		return
	}
	recordSuccessfulAdminOperation(c, adminOperationAuditInput{Module: "sender_config", Action: "delete", TargetID: deleted.ID, Detail: "删除发信通道: " + deleted.Name})
	c.JSON(http.StatusOK, gin.H{"message": "已删除"})
}

// TestSenderConfig sends a test message through one service, enabled or not, so it can be
// checked before it is switched on.
func TestSenderConfig(c *gin.Context) {
	var req testSenderConfigRequest
	if err := bindStrictJSON(c, &req); err != nil || req.Target == nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": linePolicyBadRequest})
		return
	}
	userID, _ := getUserID(c)
	row, values, err := serviceProvider().SenderConfig().DeliveryConfigsByID(userID, c.Param("id"))
	if !respondSenderConfigError(c, userID, "读取", err) {
		return
	}
	target := strings.TrimSpace(*req.Target)
	if row.Channel == models.SenderChannelEmail {
		if _, parseErr := mail.ParseAddress(target); parseErr != nil || !strings.Contains(target, "@") {
			c.JSON(http.StatusBadRequest, gin.H{"error": "请输入有效的邮箱地址"})
			return
		}
		err = messageSender.Email(values, target, "HexLM 邮件配置测试", "这是一封测试邮件，如果您收到此邮件，说明邮件配置正确。")
	} else {
		if target == "" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "请输入有效的手机号"})
			return
		}
		_, err = messageSender.SMS(values, target, senderTestCode)
	}
	if err != nil {
		if errors.Is(err, delivery.ErrEmailConfigIncomplete) || errors.Is(err, delivery.ErrSMSConfigIncomplete) {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusBadGateway, gin.H{"error": fmt.Sprintf(systemConfigSendFailureFormat, err)})
		return
	}
	recordSuccessfulAdminOperation(c, adminOperationAuditInput{Module: "sender_config", Action: "test", TargetID: row.ID, Detail: "测试发信通道: " + row.Name})
	c.JSON(http.StatusOK, gin.H{"message": "测试消息已发送"})
}

func respondSenderConfigError(c *gin.Context, userID, action string, err error) bool {
	var invalid *services.LinePolicyValidationError
	switch {
	case err == nil:
		return true
	case errors.As(err, &invalid):
		c.JSON(http.StatusBadRequest, gin.H{"error": invalid.Message})
	case errors.Is(err, services.ErrSenderConfigNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": "发信通道不存在或已被删除"})
	default:
		kit.Logger.Error(action+"发信通道失败", zap.String("user_id", userID), zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": action + "发信通道失败，请稍后再试"})
	}
	return false
}

// ownerDeliveryConfigs returns an owner's enabled service of one channel in the sender key/value
// form, or an empty map when there is none or it cannot be read.
func ownerDeliveryConfigs(ownerID, channel string) map[string]string {
	values, err := serviceProvider().SenderConfig().DeliveryConfigs(ownerID, channel)
	if err != nil {
		kit.Logger.Error("读取发信通道失败", zap.String("owner_id", ownerID), zap.String("channel", channel), zap.Error(err))
		return map[string]string{}
	}
	return values
}

// ownerChannelEnabled reports whether an owner has an enabled service on a channel.
func ownerChannelEnabled(ownerID, channel string) bool {
	return len(ownerDeliveryConfigs(ownerID, channel)) > 0
}
