package services

import (
	"errors"
	"time"

	"hexmlm/database/models"

	"gorm.io/gorm"
)

var (
	ErrTransferTargetNotExist  = errors.New("transfer target not exist")
	ErrTransferTargetBanned    = errors.New("transfer target banned")
	ErrTransferInsufficient    = errors.New("transfer insufficient balance")
	ErrTransferCardNotExist    = errors.New("transfer card not exist")
	ErrTransferCardAlreadyUsed = errors.New("transfer card already used")
	ErrTransferCardExpired     = errors.New("transfer card expired")
)

// TransferService 客户端转赠服务。
type TransferService struct {
	db *gorm.DB
}

// NewTransferService 创建转赠服务实例。允许注入 DB，便于测试和后续迁移；无参时使用默认 DB。
func NewTransferService(db ...*gorm.DB) *TransferService {
	selectedDB := selectServiceDB(db...)
	return &TransferService{db: selectedDB}
}

// TransferRequestContext 转赠请求上下文，用于日志记录。
type TransferRequestContext struct {
	DeviceID      string
	IP            string
	UserAgent     string
	DeviceInfo    string
	ClientVersion string
}

// AccountTransferResult 账号转赠结果。
type AccountTransferResult struct {
	FromUsername      string
	ToUsername        string
	TransferredTime   int
	TransferredPoints int
	FromBalanceTime   int
	FromBalancePoints int
	ToBalanceTime     int
	ToBalancePoints   int
}

// CardTransferResult 卡密转赠结果。
type CardTransferResult struct {
	FromCardCode      string
	ToCardCode        string
	TransferredTime   int
	TransferredPoints int
	FromBalanceTime   int
	FromBalancePoints int
	ToBalanceTime     int
	ToBalancePoints   int
}

// TransferAccount 执行账号余额转赠。
func (s *TransferService) TransferAccount(app *models.App, user *models.LicenseUser, toUsername string, ctx TransferRequestContext) (*AccountTransferResult, error) {
	tx := s.db.Begin()
	if tx.Error != nil {
		return nil, tx.Error
	}
	defer func() {
		if r := recover(); r != nil {
			tx.Rollback()
			panic(r)
		}
	}()

	var targetUser models.LicenseUser
	if err := tx.Where("app_id = ? AND username = ?", app.AppID, toUsername).First(&targetUser).Error; err != nil {
		tx.Rollback()
		s.CreateTransferLog(app.AppID, "account", user.Username, toUsername, "", ctx, "failed", "转赠对象不存在", user.UserID, user.Username, "", "", 0, 0, 0, 0, 0, 0, 0, 0)
		return nil, ErrTransferTargetNotExist
	}

	if targetUser.Status == models.UserStatusBanned {
		tx.Rollback()
		s.CreateTransferLog(app.AppID, "account", user.Username, toUsername, "", ctx, "failed", "对象已被封禁，禁止转赠", user.UserID, user.Username, "", "", 0, 0, 0, 0, 0, 0, 0, 0)
		return nil, ErrTransferTargetBanned
	}

	hasBalance := false
	switch app.BillingMode {
	case "points":
		hasBalance = user.BalancePoints > 0
	default:
		hasBalance = user.BalanceTime > 0
	}
	if !hasBalance {
		tx.Rollback()
		s.CreateTransferLog(app.AppID, "account", user.Username, toUsername, "", ctx, "failed", "余额不足，无法转赠", user.UserID, user.Username, "", "", 0, 0, 0, 0, 0, 0, 0, 0)
		return nil, ErrTransferInsufficient
	}

	fromBeforeTime := user.BalanceTime
	fromBeforePoints := user.BalancePoints
	toBeforeTime := targetUser.BalanceTime
	toBeforePoints := targetUser.BalancePoints
	toAfterTime := targetUser.BalanceTime + user.BalanceTime
	toAfterPoints := targetUser.BalancePoints + user.BalancePoints

	if err := tx.Model(user).Updates(map[string]interface{}{
		"balance_time":   0,
		"balance_points": 0,
	}).Error; err != nil {
		tx.Rollback()
		s.CreateTransferLog(app.AppID, "account", user.Username, toUsername, "", ctx, "failed", "扣除转赠用户余额失败", user.UserID, user.Username, "", "", 0, 0, 0, 0, 0, 0, 0, 0)
		return nil, err
	}

	if err := tx.Model(targetUser).Updates(map[string]interface{}{
		"balance_time":   toAfterTime,
		"balance_points": toAfterPoints,
	}).Error; err != nil {
		tx.Rollback()
		s.CreateTransferLog(app.AppID, "account", user.Username, toUsername, "", ctx, "failed", "增加目标用户余额失败", user.UserID, user.Username, "", "", 0, 0, 0, 0, 0, 0, 0, 0)
		return nil, err
	}

	if err := tx.Commit().Error; err != nil {
		s.CreateTransferLog(app.AppID, "account", user.Username, toUsername, "", ctx, "failed", "事务提交失败", user.UserID, user.Username, "", "", 0, 0, 0, 0, 0, 0, 0, 0)
		return nil, err
	}

	user.BalanceTime = 0
	user.BalancePoints = 0

	s.CreateTransferLog(app.AppID, "account", user.Username, toUsername, "", ctx, "success", "", user.UserID, user.Username, targetUser.UserID, targetUser.Username, fromBeforeTime, fromBeforePoints, toBeforeTime, toBeforePoints, 0, 0, targetUser.BalanceTime, targetUser.BalancePoints)

	return &AccountTransferResult{
		FromUsername:      user.Username,
		ToUsername:        targetUser.Username,
		TransferredTime:   fromBeforeTime,
		TransferredPoints: fromBeforePoints,
		FromBalanceTime:   0,
		FromBalancePoints: 0,
		ToBalanceTime:     targetUser.BalanceTime,
		ToBalancePoints:   targetUser.BalancePoints,
	}, nil
}

// TransferCard 执行卡密余额转赠。
func (s *TransferService) TransferCard(app *models.App, fromCode, toCode string, ctx TransferRequestContext, now time.Time) (*CardTransferResult, error) {
	if now.IsZero() {
		now = time.Now()
	}

	tx := s.db.Begin()
	if tx.Error != nil {
		return nil, tx.Error
	}
	defer func() {
		if r := recover(); r != nil {
			tx.Rollback()
			panic(r)
		}
	}()

	var fromCard models.Card
	if err := tx.Where("app_id = ? AND code = ?", app.AppID, fromCode).First(&fromCard).Error; err != nil {
		tx.Rollback()
		s.CreateTransferLog(app.AppID, "card", fromCode, toCode, fromCode, ctx, "failed", "源卡密不存在", "", "", "", "", 0, 0, 0, 0, 0, 0, 0, 0)
		return nil, ErrTransferCardNotExist
	}
	if fromCard.Status != models.CardStatusUnused {
		tx.Rollback()
		s.CreateTransferLog(app.AppID, "card", fromCode, toCode, fromCode, ctx, "failed", "源卡密已使用或已过期", "", "", "", "", 0, 0, 0, 0, 0, 0, 0, 0)
		return nil, ErrTransferCardAlreadyUsed
	}
	if fromCard.ExpiresAt != nil && fromCard.ExpiresAt.Before(now) {
		tx.Model(&fromCard).Update("status", models.CardStatusExpired)
		tx.Rollback()
		s.CreateTransferLog(app.AppID, "card", fromCode, toCode, fromCode, ctx, "failed", "源卡密已过期", "", "", "", "", 0, 0, 0, 0, 0, 0, 0, 0)
		return nil, ErrTransferCardExpired
	}

	var toCard models.Card
	if err := tx.Where("app_id = ? AND code = ?", app.AppID, toCode).First(&toCard).Error; err != nil {
		tx.Rollback()
		s.CreateTransferLog(app.AppID, "card", fromCode, toCode, fromCode, ctx, "failed", "目标卡密不存在", "", "", "", "", 0, 0, 0, 0, 0, 0, 0, 0)
		return nil, ErrTransferCardNotExist
	}
	if toCard.Status != models.CardStatusUnused {
		tx.Rollback()
		s.CreateTransferLog(app.AppID, "card", fromCode, toCode, fromCode, ctx, "failed", "目标卡密已使用或已过期", "", "", "", "", 0, 0, 0, 0, 0, 0, 0, 0)
		return nil, ErrTransferCardAlreadyUsed
	}
	if toCard.ExpiresAt != nil && toCard.ExpiresAt.Before(now) {
		tx.Model(&toCard).Update("status", models.CardStatusExpired)
		tx.Rollback()
		s.CreateTransferLog(app.AppID, "card", fromCode, toCode, fromCode, ctx, "failed", "目标卡密已过期", "", "", "", "", 0, 0, 0, 0, 0, 0, 0, 0)
		return nil, ErrTransferCardExpired
	}

	fromBeforeTime := fromCard.TimeValue
	fromBeforePoints := fromCard.PointsValue
	toAfterTime := toCard.TimeValue + fromCard.TimeValue
	toAfterPoints := toCard.PointsValue + fromCard.PointsValue

	if err := tx.Model(fromCard).Updates(map[string]interface{}{
		"time_value":   0,
		"points_value": 0,
	}).Error; err != nil {
		tx.Rollback()
		s.CreateTransferLog(app.AppID, "card", fromCode, toCode, fromCode, ctx, "failed", "扣除源卡密余额失败", "", "", "", "", 0, 0, 0, 0, 0, 0, 0, 0)
		return nil, err
	}

	if err := tx.Model(toCard).Updates(map[string]interface{}{
		"time_value":   toAfterTime,
		"points_value": toAfterPoints,
	}).Error; err != nil {
		tx.Rollback()
		s.CreateTransferLog(app.AppID, "card", fromCode, toCode, fromCode, ctx, "failed", "增加目标卡密余额失败", "", "", "", "", 0, 0, 0, 0, 0, 0, 0, 0)
		return nil, err
	}

	if err := tx.Commit().Error; err != nil {
		s.CreateTransferLog(app.AppID, "card", fromCode, toCode, fromCode, ctx, "failed", "事务提交失败", "", "", "", "", 0, 0, 0, 0, 0, 0, 0, 0)
		return nil, err
	}

	s.CreateTransferLog(app.AppID, "card", fromCode, toCode, fromCode, ctx, "success", "", "", "", "", "", fromBeforeTime, fromBeforePoints, fromBeforeTime, fromBeforePoints, toCard.TimeValue, toCard.PointsValue, 0, 0)

	return &CardTransferResult{
		FromCardCode:      fromCard.Code,
		ToCardCode:        toCard.Code,
		TransferredTime:   fromBeforeTime,
		TransferredPoints: fromBeforePoints,
		FromBalanceTime:   0,
		FromBalancePoints: 0,
		ToBalanceTime:     toCard.TimeValue,
		ToBalancePoints:   toCard.PointsValue,
	}, nil
}

// CreateTransferLog 创建转赠日志。
func (s *TransferService) CreateTransferLog(appID, transferType, source, target, cardCode string, ctx TransferRequestContext, status, errorMsg string, fromUserID, fromUsername, toUserID, toUsername string, transferredTime, transferredPoints, fromBeforeTime, fromBeforePoints, toBeforeTime, toBeforePoints, fromAfterTime, fromAfterPoints int) error {
	transferLog := models.TransferLog{
		AppID:             appID,
		TransferType:      transferType,
		Source:            source,
		Target:            target,
		CardCode:          cardCode,
		DeviceID:          ctx.DeviceID,
		DeviceInfo:        ctx.DeviceInfo,
		IP:                ctx.IP,
		UserAgent:         ctx.UserAgent,
		ClientVersion:     ctx.ClientVersion,
		Status:            status,
		ErrorMsg:          errorMsg,
		FromUserID:        fromUserID,
		FromUsername:      fromUsername,
		ToUserID:          toUserID,
		ToUsername:        toUsername,
		TransferredTime:   transferredTime,
		TransferredPoints: transferredPoints,
		FromBeforeTime:    fromBeforeTime,
		FromBeforePoints:  fromBeforePoints,
		FromAfterTime:     fromAfterTime,
		FromAfterPoints:   fromAfterPoints,
		ToBeforeTime:      toBeforeTime,
		ToBeforePoints:    toBeforePoints,
		ToAfterTime:       fromAfterTime,
		ToAfterPoints:     fromAfterPoints,
	}

	return s.db.Create(&transferLog).Error
}
