package api

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"hexlm/database/models"
	"hexlm/internal/kit"
	"hexlm/internal/services"
	"hexlm/internal/termcrypto"
	"hexlm/internal/termsession"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

const (
	endUserAuditModule     = "end_user"
	endUserNotFoundError   = "用户不存在"
	endUserForbiddenError  = "无权访问此用户"
	endUserLoadError       = "用户档案暂时不可用，请稍后再试"
	endUserOperationError  = "操作失败，请稍后再试"
	endUserInputError      = "请求参数错误"
	endUserFilterError     = "筛选条件无效"
	endUserEraseConfirmMsg = "请输入身份 ID 确认注销"
	endUserAppAccessError  = "无权访问此应用"
)

// GetEndUsers lists the identities of one line, or of every line the caller owns.
func GetEndUsers(c *gin.Context) {
	service := serviceProvider().EndUserAdmin().WithContext(c.Request.Context())
	appIDs, ok := endUserListAppIDs(c, service)
	if !ok {
		return
	}
	writeEndUserList(c, service, endUserListFilter(c, appIDs, ""))
}

// endUserListFilter reads the list's filters from the query; agentID narrows it to one agent's
// customers for the agent portal.
func endUserListFilter(c *gin.Context, appIDs []string, agentID string) services.EndUserListFilter {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("page_size", "20"))
	return services.EndUserListFilter{
		AppIDs: appIDs, AgentID: agentID, Status: c.Query("status"), Mode: c.Query("mode"),
		Field: c.Query("field"), Keyword: c.Query("keyword"), Page: page, PageSize: pageSize, Now: time.Now(),
	}
}

func writeEndUserList(c *gin.Context, service *services.EndUserAdminService, filter services.EndUserListFilter) {
	items, total, err := service.List(filter)
	if errors.Is(err, services.ErrEndUserFilterInvalid) {
		c.JSON(http.StatusBadRequest, gin.H{"error": endUserFilterError})
		return
	}
	if err != nil {
		kit.Logger.Error("load end users failed", zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": endUserLoadError})
		return
	}
	c.JSON(http.StatusOK, gin.H{"total": total, "items": items})
}

func endUserListAppIDs(c *gin.Context, service *services.EndUserAdminService) ([]string, bool) {
	if appID := strings.TrimSpace(c.Query("app_id")); appID != "" {
		if !verifyAppOwnershipByAppID(c, appID) {
			c.JSON(http.StatusForbidden, gin.H{"error": endUserAppAccessError})
			return nil, false
		}
		return []string{appID}, true
	}
	userID, _ := getUserID(c)
	appIDs, err := service.OwnerAppIDs(userID)
	if err != nil {
		kit.Logger.Error("load owner lines failed", zap.String("user_id", userID), zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": endUserLoadError})
		return nil, false
	}
	return appIDs, true
}

// ownedEndUser resolves the identity in the path and checks that the caller owns its line.
func ownedEndUser(c *gin.Context) (appID, endUserID string, ok bool) {
	endUserID = c.Param("id")
	appID, err := serviceProvider().EndUserAdmin().WithContext(c.Request.Context()).AppIDOf(endUserID)
	if errors.Is(err, services.ErrEndUserNotFound) {
		c.JSON(http.StatusNotFound, gin.H{"error": endUserNotFoundError})
		return "", "", false
	}
	if err != nil {
		kit.Logger.Error("load end user failed", zap.String("end_user_id", endUserID), zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": endUserLoadError})
		return "", "", false
	}
	if !verifyAppOwnershipByAppID(c, appID) {
		c.JSON(http.StatusForbidden, gin.H{"error": endUserForbiddenError})
		return "", "", false
	}
	return appID, endUserID, true
}

type createEndUserRequest struct {
	AppID    string `json:"app_id" binding:"required"`
	UserName string `json:"user_name"`
	Email    string `json:"email"`
	Phone    string `json:"phone"`
	Password string `json:"password" binding:"required"`
}

// CreateEndUser creates an account identity. Dogs are registered with EnrollEndUserDogs; card and
// third-party identities come into being when they first sign in.
func CreateEndUser(c *gin.Context) {
	var req createEndUserRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": endUserInputError})
		return
	}
	if !verifyAppOwnershipByAppID(c, req.AppID) {
		c.JSON(http.StatusForbidden, gin.H{"error": endUserAppAccessError})
		return
	}
	identity, err := serviceProvider().Identity().WithContext(c.Request.Context()).CreateEndUser(services.CreateEndUserInput{
		AppID: req.AppID, Mode: models.EndUserModeAccount, UserName: req.UserName,
		Email: req.Email, Phone: req.Phone, Password: req.Password, Now: time.Now(),
	})
	if err != nil {
		writeEndUserCredentialError(c, err)
		return
	}
	recordSuccessfulAdminOperation(c, adminOperationAuditInput{
		AppID: req.AppID, Module: endUserAuditModule, Action: "create", TargetID: identity.EndUser.EndUserID, Detail: "新建账号",
	})
	profile, err := serviceProvider().EndUserAdmin().Profile(req.AppID, identity.EndUser.EndUserID, time.Now())
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": endUserLoadError})
		return
	}
	c.JSON(http.StatusCreated, profile)
}

// maxEnrollDogs bounds one batch of dogs, so a paste cannot hold the request open for long.
const maxEnrollDogs = 200

type enrollDogRequest struct {
	Serial    string `json:"serial"`
	KeyVer    string `json:"key_ver"`
	PublicKey string `json:"public_key"`
}

type enrollDogsRequest struct {
	AppID string             `json:"app_id" binding:"required"`
	Dogs  []enrollDogRequest `json:"dogs"`
}

type enrolledDog struct {
	Index  int    `json:"index"`
	ID     string `json:"id"`
	Serial string `json:"serial"`
}

type failedDog struct {
	Index  int    `json:"index"`
	Serial string `json:"serial"`
	Reason string `json:"reason"`
}

// EnrollEndUserDogs registers hardware keys, one hardkey identity per dog. Dogs are independent:
// the answer lists the ones registered and, with a reason each, the ones that were not.
func EnrollEndUserDogs(c *gin.Context) {
	var req enrollDogsRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": endUserInputError})
		return
	}
	if len(req.Dogs) == 0 || len(req.Dogs) > maxEnrollDogs {
		c.JSON(http.StatusBadRequest, gin.H{"error": fmt.Sprintf("一次登记 1 到 %d 只硬件狗", maxEnrollDogs)})
		return
	}
	if !verifyAppOwnershipByAppID(c, req.AppID) {
		c.JSON(http.StatusForbidden, gin.H{"error": endUserAppAccessError})
		return
	}
	dogs := make([]services.DogInput, len(req.Dogs))
	for i, dog := range req.Dogs {
		dogs[i] = services.DogInput{Serial: dog.Serial, PublicKey: dog.PublicKey, KeyVer: dog.KeyVer}
	}
	created, failed := []enrolledDog{}, []failedDog{}
	for _, result := range serviceProvider().Identity().WithContext(c.Request.Context()).EnrollDogs(req.AppID, dogs, time.Now()) {
		if result.Err != nil {
			failed = append(failed, failedDog{Index: result.Index, Serial: result.Serial, Reason: dogFailureReason(result.Err)})
			continue
		}
		created = append(created, enrolledDog{Index: result.Index, ID: result.EndUserID, Serial: result.Serial})
		recordSuccessfulAdminOperation(c, adminOperationAuditInput{
			AppID: req.AppID, Module: endUserAuditModule, Action: "enroll_dog", TargetID: result.EndUserID, Detail: "登记硬件狗 " + result.Serial,
		})
	}
	c.JSON(http.StatusOK, gin.H{"created": created, "failed": failed})
}

// dogFailureReason says why a dog could not be registered or swapped in, in the owner's words.
func dogFailureReason(err error) string {
	switch {
	case errors.Is(err, services.ErrDogSerialTaken):
		return "序列号已登记"
	case errors.Is(err, services.ErrDogIDTaken):
		return "这把狗已登记"
	case errors.Is(err, termcrypto.ErrDogKeyInvalid):
		return "公钥与算法对不上"
	case errors.Is(err, services.ErrDogSerialInvalid):
		return "序列号不能有空格，最长 64 个字符"
	case errors.Is(err, services.ErrCredentialIncomplete):
		return "序列号、算法、公钥都要填"
	}
	kit.Logger.Error("save hardware key failed", zap.Error(err))
	return "登记失败，请稍后再试"
}

func writeEndUserCredentialError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, services.ErrUserNameTaken):
		c.JSON(http.StatusConflict, gin.H{"error": "用户名已被占用"})
	case errors.Is(err, services.ErrEmailTaken):
		c.JSON(http.StatusConflict, gin.H{"error": "邮箱已被其他用户使用"})
	case errors.Is(err, services.ErrPhoneTaken):
		c.JSON(http.StatusConflict, gin.H{"error": "手机号已被其他用户使用"})
	case errors.Is(err, services.ErrUserNameInvalid):
		c.JSON(http.StatusBadRequest, gin.H{"error": "用户名最长 64 个字符，不能含空格"})
	case errors.Is(err, services.ErrCredentialIncomplete):
		c.JSON(http.StatusBadRequest, gin.H{"error": "请至少填写用户名、邮箱、手机中的一项"})
	case errors.Is(err, kit.ErrContactInvalid):
		c.JSON(http.StatusBadRequest, gin.H{"error": "邮箱或手机号格式不正确"})
	case isAccountPasswordPolicyError(err):
		c.JSON(http.StatusBadRequest, gin.H{"error": kit.AccountPasswordPolicyDescription})
	default:
		kit.Logger.Error("save end user credential failed", zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": endUserOperationError})
	}
}

func isAccountPasswordPolicyError(err error) bool {
	return err != nil && err.Error() == kit.AccountPasswordPolicyDescription
}

// GetEndUser returns the detail page's first tab.
func GetEndUser(c *gin.Context) {
	appID, endUserID, ok := ownedEndUser(c)
	if !ok {
		return
	}
	writeEndUserProfile(c, appID, endUserID, true)
}

// writeEndUserProfile answers the first tab; the owner's also carries the renewal window and the
// invites.
func writeEndUserProfile(c *gin.Context, appID, endUserID string, withWindow bool) {
	admin, now := serviceProvider().EndUserAdmin().WithContext(c.Request.Context()), time.Now()
	profile, err := admin.Profile(appID, endUserID, now)
	if err != nil {
		writeEndUserLoadError(c, err)
		return
	}
	if withWindow {
		if profile.RenewWindow, err = admin.RenewWindowOf(appID, endUserID, now); err != nil {
			writeEndUserLoadError(c, err)
			return
		}
		if profile.Invites, err = admin.InvitesOf(appID, endUserID, now); err != nil {
			writeEndUserLoadError(c, err)
			return
		}
	}
	c.JSON(http.StatusOK, profile)
}

func writeEndUserLoadError(c *gin.Context, err error) {
	if errors.Is(err, services.ErrEndUserNotFound) {
		c.JSON(http.StatusNotFound, gin.H{"error": endUserNotFoundError})
		return
	}
	kit.Logger.Error("load end user detail failed", zap.Error(err))
	c.JSON(http.StatusInternalServerError, gin.H{"error": endUserLoadError})
}

// GetEndUserRedemptions lists the cards the identity redeemed.
func GetEndUserRedemptions(c *gin.Context) {
	appID, endUserID, ok := ownedEndUser(c)
	if !ok {
		return
	}
	items, err := serviceProvider().EndUserAdmin().WithContext(c.Request.Context()).Redemptions(appID, endUserID)
	if err != nil {
		writeEndUserLoadError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

// GetEndUserEnforcements lists the enforcement records of the identity, with its trust score.
func GetEndUserEnforcements(c *gin.Context) {
	appID, endUserID, ok := ownedEndUser(c)
	if !ok {
		return
	}
	items, err := serviceProvider().EndUserAdmin().WithContext(c.Request.Context()).Enforcements(appID, endUserID)
	if err != nil {
		writeEndUserLoadError(c, err)
		return
	}
	// The trust score above the records: worked out now, never stored.
	score, err := serviceProvider().Risk().WithContext(c.Request.Context()).TrustScoreOf(appID, endUserID, time.Now())
	if err != nil {
		writeEndUserLoadError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items, "score": score})
}

// GetEndUserLevel reads the identity's user level: level, points, the gap to the next level, the
// hold, its level trials and its latest ledger rows (FD 11.3).
func GetEndUserLevel(c *gin.Context) {
	appID, endUserID, ok := ownedEndUser(c)
	if !ok {
		return
	}
	view, err := serviceProvider().Levels().IdentityLevel(appID, endUserID)
	if err != nil {
		writeEndUserLoadError(c, err)
		return
	}
	c.JSON(http.StatusOK, view)
}

// GetEndUserDevices lists the devices the identity has bound, with its slots and free switches.
func GetEndUserDevices(c *gin.Context) {
	appID, endUserID, ok := ownedEndUser(c)
	if !ok {
		return
	}
	devices, err := serviceProvider().EndUserAdmin().WithContext(c.Request.Context()).Devices(appID, endUserID, time.Now())
	if err != nil {
		writeEndUserLoadError(c, err)
		return
	}
	c.JSON(http.StatusOK, devices)
}

// UnbindEndUserDevice switches one device out on the owner's behalf: its chain is revoked, its
// session ends and the slot frees without using a free switch.
func UnbindEndUserDevice(c *gin.Context) {
	appID, endUserID, ok := ownedEndUser(c)
	if !ok {
		return
	}
	chainID := c.Param("chain_id")
	err := serviceProvider().EndUserAdmin().WithContext(c.Request.Context()).UnbindDevice(appID, endUserID, chainID, time.Now())
	if errors.Is(err, services.ErrDeviceNotBound) {
		c.JSON(http.StatusNotFound, gin.H{"error": "这台设备已经不在绑定列表里"})
		return
	}
	if err != nil {
		kit.Logger.Error("unbind end user device failed", zap.String("end_user_id", endUserID), zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": endUserOperationError})
		return
	}
	recordSuccessfulAdminOperation(c, adminOperationAuditInput{
		AppID: appID, Module: endUserAuditModule, Action: "unbind_device", TargetID: endUserID, Detail: "解绑设备",
	})
	c.JSON(http.StatusOK, gin.H{"message": "已解绑这台设备"})
}

type resetEndUserPasswordRequest struct {
	NewPassword string `json:"new_password" binding:"required"`
}

// ResetEndUserPassword sets a new password on an account. Established sessions stay until they
// run out; only new sign-ins need the new password.
func ResetEndUserPassword(c *gin.Context) {
	appID, endUserID, ok := ownedEndUser(c)
	if !ok {
		return
	}
	resetEndUserPassword(c, appID, endUserID)
}

// resetEndUserPassword sets the new password and records the operator, whoever passed the checks
// before: the owner on the admin console or a granted agent on the portal.
func resetEndUserPassword(c *gin.Context, appID, endUserID string) {
	var req resetEndUserPasswordRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": endUserInputError})
		return
	}
	err := serviceProvider().Identity().WithContext(c.Request.Context()).ResetPassword(appID, endUserID, req.NewPassword, time.Now())
	if errors.Is(err, services.ErrPasswordNotApplicable) {
		c.JSON(http.StatusConflict, gin.H{"error": "只有账号登录的用户可以重置口令"})
		return
	}
	if err != nil {
		writeEndUserCredentialError(c, err)
		return
	}
	recordSuccessfulAdminOperation(c, adminOperationAuditInput{
		AppID: appID, Module: endUserAuditModule, Action: "reset_password", TargetID: endUserID, Detail: "重置口令",
	})
	c.JSON(http.StatusOK, gin.H{"message": "口令已重置"})
}

// HoldEndUser puts the identity under a manual hold and ends its sessions on the spot.
func HoldEndUser(c *gin.Context) {
	appID, endUserID, ok := ownedEndUser(c)
	if !ok {
		return
	}
	record, err := serviceProvider().Enforcement().WithContext(c.Request.Context()).Hold(appID, endUserID, time.Now())
	if err != nil {
		writeEndUserLoadError(c, err)
		return
	}
	if _, err := serviceProvider().Session().EndIdentitySessions(endUserID, appID, termsession.EndHeld); err != nil {
		kit.Logger.Error("end held user sessions failed", zap.String("end_user_id", endUserID), zap.Error(err))
	}
	recordSuccessfulAdminOperation(c, adminOperationAuditInput{
		AppID: appID, Module: endUserAuditModule, Action: "hold", TargetID: endUserID, Detail: "人工冻结",
	})
	c.JSON(http.StatusOK, record)
}

// ReleaseEndUser ends the manual hold.
func ReleaseEndUser(c *gin.Context) {
	appID, endUserID, ok := ownedEndUser(c)
	if !ok {
		return
	}
	err := serviceProvider().Enforcement().WithContext(c.Request.Context()).Release(appID, endUserID, time.Now())
	if errors.Is(err, services.ErrNoActiveHold) {
		c.JSON(http.StatusConflict, gin.H{"error": "这个用户没有被冻结"})
		return
	}
	if err != nil {
		writeEndUserLoadError(c, err)
		return
	}
	recordSuccessfulAdminOperation(c, adminOperationAuditInput{
		AppID: appID, Module: endUserAuditModule, Action: "release", TargetID: endUserID, Detail: "解除人工冻结",
	})
	c.JSON(http.StatusOK, gin.H{"message": "已解冻"})
}

// ReleaseEndUserEnforcement ends one running risk enforcement, or the restriction a revoked rebind
// card left, from the identity's enforcement list. Device chains already taken back stay revoked;
// a manual hold is released by ReleaseEndUser instead.
func ReleaseEndUserEnforcement(c *gin.Context) {
	appID, endUserID, ok := ownedEndUser(c)
	if !ok {
		return
	}
	record, err := serviceProvider().Risk().WithContext(c.Request.Context()).
		ReleaseRecord(appID, endUserID, c.Param("record_id"), time.Now())
	switch {
	case errors.Is(err, services.ErrEnforcementNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": "处置记录不存在"})
		return
	case errors.Is(err, services.ErrEnforcementNotReleasable):
		c.JSON(http.StatusConflict, gin.H{"error": "这条处置已经结束，或不能在这里解除"})
		return
	case err != nil:
		writeEndUserLoadError(c, err)
		return
	}
	recordSuccessfulAdminOperation(c, adminOperationAuditInput{
		AppID: appID, Module: endUserAuditModule, Action: "release_enforcement", TargetID: endUserID,
		Detail: "解除处置 " + record.RecordID,
	})
	c.JSON(http.StatusOK, record)
}

// ReportEndUserLostDog clears the dog of a hardkey identity and ends its sessions.
func ReportEndUserLostDog(c *gin.Context) {
	appID, endUserID, ok := ownedEndUser(c)
	if !ok {
		return
	}
	reportEndUserLostDog(c, appID, endUserID)
}

// SwapEndUserDog binds a replacement dog to a hardkey identity, lost or not.
func SwapEndUserDog(c *gin.Context) {
	appID, endUserID, ok := ownedEndUser(c)
	if !ok {
		return
	}
	swapEndUserDog(c, appID, endUserID)
}

// swapEndUserDog overwrites the dog, revokes the chains, ends the sessions and records the operator,
// whoever passed the checks before: the owner on the admin console or a granted agent on the portal.
func swapEndUserDog(c *gin.Context, appID, endUserID string) {
	var req enrollDogRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": endUserInputError})
		return
	}
	identity, err := serviceProvider().Identity().WithContext(c.Request.Context()).SwapDog(appID, endUserID,
		services.DogInput{Serial: req.Serial, PublicKey: req.PublicKey, KeyVer: req.KeyVer}, time.Now())
	switch {
	case errors.Is(err, services.ErrNotHardKey):
		c.JSON(http.StatusConflict, gin.H{"error": "这个用户不是硬件狗用户"})
		return
	case errors.Is(err, services.ErrDogSerialTaken), errors.Is(err, services.ErrDogIDTaken):
		c.JSON(http.StatusConflict, gin.H{"error": dogFailureReason(err)})
		return
	case errors.Is(err, termcrypto.ErrDogKeyInvalid), errors.Is(err, services.ErrDogSerialInvalid), errors.Is(err, services.ErrCredentialIncomplete):
		c.JSON(http.StatusBadRequest, gin.H{"error": dogFailureReason(err)})
		return
	case err != nil:
		writeEndUserLoadError(c, err)
		return
	}
	if _, err := serviceProvider().Session().EndIdentitySessions(endUserID, appID, termsession.EndDisconnected); err != nil {
		kit.Logger.Error("end swapped dog sessions failed", zap.String("end_user_id", endUserID), zap.Error(err))
	}
	serial := *identity.Credential.DogSerial
	recordSuccessfulAdminOperation(c, adminOperationAuditInput{
		AppID: appID, Module: endUserAuditModule, Action: "swap_dog", TargetID: endUserID, Detail: "换绑新狗 " + serial,
	})
	c.JSON(http.StatusOK, gin.H{"message": "已换绑", "serial": serial})
}

// reportEndUserLostDog clears the dog, ends the sessions and records the operator, whoever passed
// the checks before: the owner on the admin console or a granted agent on the portal.
func reportEndUserLostDog(c *gin.Context, appID, endUserID string) {
	err := serviceProvider().Identity().WithContext(c.Request.Context()).ReportLostDog(appID, endUserID, time.Now())
	if errors.Is(err, services.ErrDogNotBound) {
		c.JSON(http.StatusConflict, gin.H{"error": "这个用户没有绑定硬件狗"})
		return
	}
	if err != nil {
		writeEndUserLoadError(c, err)
		return
	}
	if _, err := serviceProvider().Session().EndIdentitySessions(endUserID, appID, termsession.EndDisconnected); err != nil {
		kit.Logger.Error("end lost dog sessions failed", zap.String("end_user_id", endUserID), zap.Error(err))
	}
	recordSuccessfulAdminOperation(c, adminOperationAuditInput{
		AppID: appID, Module: endUserAuditModule, Action: "report_lost_dog", TargetID: endUserID, Detail: "挂失硬件狗",
	})
	c.JSON(http.StatusOK, gin.H{"message": "已挂失"})
}

type eraseEndUserRequest struct {
	Confirm string `json:"confirm"`
}

// EraseEndUser deletes the identity after the caller retypes its ID.
func EraseEndUser(c *gin.Context) {
	appID, endUserID, ok := ownedEndUser(c)
	if !ok {
		return
	}
	var req eraseEndUserRequest
	_ = c.ShouldBindJSON(&req)
	if strings.TrimSpace(req.Confirm) != endUserID {
		c.JSON(http.StatusBadRequest, gin.H{"error": endUserEraseConfirmMsg})
		return
	}
	err := serviceProvider().Identity().WithContext(c.Request.Context()).Erase(appID, endUserID, time.Now())
	if errors.Is(err, services.ErrEraseBlocked) {
		c.JSON(http.StatusConflict, gin.H{"error": "这个用户还有未到期的处置，先解除或等到期后再注销"})
		return
	}
	if err != nil {
		writeEndUserLoadError(c, err)
		return
	}
	recordSuccessfulAdminOperation(c, adminOperationAuditInput{
		AppID: appID, Module: endUserAuditModule, Action: "erase", TargetID: endUserID, Detail: "注销用户",
	})
	c.JSON(http.StatusOK, gin.H{"message": "已注销"})
}

// ExportEndUser hands out everything the line holds about the identity, for that person's
// request. Every export is audited.
func ExportEndUser(c *gin.Context) {
	appID, endUserID, ok := ownedEndUser(c)
	if !ok {
		return
	}
	export, err := serviceProvider().EndUserAdmin().WithContext(c.Request.Context()).Export(appID, endUserID, time.Now())
	if err != nil {
		writeEndUserLoadError(c, err)
		return
	}
	recordSuccessfulAdminOperation(c, adminOperationAuditInput{
		AppID: appID, Module: endUserAuditModule, Action: "data_export", TargetID: endUserID, Detail: "导出用户数据",
	})
	c.Header("Cache-Control", "no-store")
	c.Header("Content-Disposition", fmt.Sprintf("attachment; filename=\"hexlm-user-%s.json\"", endUserID))
	c.JSON(http.StatusOK, export)
}
