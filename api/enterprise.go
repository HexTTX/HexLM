package api

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"hexlm/database/models"
	"hexlm/internal/biztime"
	"hexlm/internal/kit"
	"hexlm/internal/services"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

const (
	enterpriseAuditModule    = services.EnterpriseAuditModule
	enterpriseNotFoundError  = "企业不存在"
	enterpriseForbiddenError = "无权访问这家企业"
	enterpriseLoadError      = "企业暂时不可用，请稍后再试"
	enterpriseOperationError = "操作失败，请稍后再试"
	enterpriseInputError     = "请求参数错误"
)

// ownedOrganization resolves the organization in the path and checks that the caller owns its line.
func ownedOrganization(c *gin.Context) (*models.Organization, bool) {
	return ownedOrganizationByID(c, c.Param("id"))
}

// ownedOrganizationByID resolves an organization and checks that the caller owns its line; it
// answers the request itself when either fails.
func ownedOrganizationByID(c *gin.Context, orgID string) (*models.Organization, bool) {
	org, err := serviceProvider().Organization().WithContext(c.Request.Context()).Lookup(orgID)
	if errors.Is(err, services.ErrOrganizationNotFound) {
		c.JSON(http.StatusNotFound, gin.H{"error": enterpriseNotFoundError})
		return nil, false
	}
	if err != nil {
		kit.Logger.Error("load organization failed", zap.String("organization_id", orgID), zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": enterpriseLoadError})
		return nil, false
	}
	if !verifyAppOwnershipByAppID(c, org.AppID) {
		c.JSON(http.StatusForbidden, gin.H{"error": enterpriseForbiddenError})
		return nil, false
	}
	return org, true
}

// writeEnterpriseError answers a failed organization call in the owner's words.
func writeEnterpriseError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, services.ErrOrganizationNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": enterpriseNotFoundError})
	case errors.Is(err, services.ErrOrganizationInvalid):
		c.JSON(http.StatusBadRequest, gin.H{"error": "企业名称 1 到 64 字，席位数 1 到 100000"})
	case errors.Is(err, services.ErrOrganizationFilterInvalid):
		c.JSON(http.StatusBadRequest, gin.H{"error": "筛选条件无效"})
	case errors.Is(err, services.ErrOrganizationNameTaken):
		c.JSON(http.StatusConflict, gin.H{"error": "这条线上已经有同名的企业"})
	case errors.Is(err, services.ErrEnterpriseClosed):
		c.JSON(http.StatusConflict, gin.H{"error": "这条线还没开企业授权"})
	case errors.Is(err, services.ErrOrganizationActive):
		c.JSON(http.StatusConflict, gin.H{"error": "先停用这家企业再删除"})
	case errors.Is(err, services.ErrEraseBlocked):
		c.JSON(http.StatusConflict, gin.H{"error": "还有未到期的处置，先解除或等到期后再注销"})
	case errors.Is(err, services.ErrSharedCredentialNotFound), errors.Is(err, services.ErrEndUserNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": "这套共用凭据不存在"})
	case errors.Is(err, services.ErrChainNotInOrganization):
		c.JSON(http.StatusNotFound, gin.H{"error": "这台机器已经不在这家企业名下"})
	case errors.Is(err, services.ErrPasswordNotApplicable):
		c.JSON(http.StatusConflict, gin.H{"error": "只有账号可以重置口令"})
	case errors.Is(err, services.ErrOrgAdminNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": "这个管理账号不存在"})
	case errors.Is(err, services.ErrOrgAdminNameInvalid):
		c.JSON(http.StatusBadRequest, gin.H{"error": "用户名 2 到 32 个字符，不能有空格"})
	case errors.Is(err, services.ErrOrgAdminNameTaken):
		c.JSON(http.StatusConflict, gin.H{"error": "用户名已被占用"})
	default:
		kit.Logger.Error("organization operation failed", zap.String("path", c.FullPath()), zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": enterpriseOperationError})
	}
}

func recordEnterpriseOperation(c *gin.Context, org *models.Organization, action, detail string) {
	recordSuccessfulAdminOperation(c, adminOperationAuditInput{
		AppID: org.AppID, Module: enterpriseAuditModule, Action: action, TargetID: org.OrganizationID, Detail: detail,
	})
}

// GetEnterprises lists the organizations of one line, with whether the line takes enterprises.
func GetEnterprises(c *gin.Context) {
	appID := strings.TrimSpace(c.Query("app_id"))
	if appID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": enterpriseInputError})
		return
	}
	if !verifyAppOwnershipByAppID(c, appID) {
		c.JSON(http.StatusForbidden, gin.H{"error": endUserAppAccessError})
		return
	}
	service := serviceProvider().Organization().WithContext(c.Request.Context())
	enabled, err := service.EnterpriseEnabled(appID)
	if err != nil {
		kit.Logger.Error("load line for organizations failed", zap.String("app_id", appID), zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": enterpriseLoadError})
		return
	}
	items, err := service.List(services.OrganizationFilter{
		AppID: appID, Status: c.Query("status"), Keyword: c.Query("keyword"), Now: time.Now(),
	})
	if err != nil {
		writeEnterpriseError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"enterprise_enabled": enabled, "items": items})
}

// GetEnterprise returns one organization with its seat counts.
func GetEnterprise(c *gin.Context) {
	org, ok := ownedOrganization(c)
	if !ok {
		return
	}
	writeEnterpriseView(c, org, http.StatusOK)
}

func writeEnterpriseView(c *gin.Context, org *models.Organization, status int) {
	view, err := serviceProvider().Organization().WithContext(c.Request.Context()).View(org.AppID, org.OrganizationID, time.Now())
	if err != nil {
		writeEnterpriseError(c, err)
		return
	}
	c.JSON(status, view)
}

type enterpriseRequest struct {
	AppID   string `json:"app_id"`
	Name    string `json:"name"`
	SeatCap int    `json:"seat_cap"`
	// ExpiresOn is the last day the organization is valid, in the business time zone; empty never ends.
	ExpiresOn string `json:"expires_on"`
}

// input reads the form; the organization stays valid through the whole of its last day.
func (req enterpriseRequest) input() (services.OrganizationInput, bool) {
	in := services.OrganizationInput{Name: req.Name, SeatCap: req.SeatCap}
	if day := strings.TrimSpace(req.ExpiresOn); day != "" {
		start, err := time.ParseInLocation("2006-01-02", day, biztime.GetBizLocation())
		if err != nil {
			return in, false
		}
		end := start.AddDate(0, 0, 1).Add(-time.Second)
		in.ExpiresAt = &end
	}
	return in, true
}

// CreateEnterprise opens an organization on a line that takes enterprises.
func CreateEnterprise(c *gin.Context) {
	var req enterpriseRequest
	if err := c.ShouldBindJSON(&req); err != nil || strings.TrimSpace(req.AppID) == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": enterpriseInputError})
		return
	}
	in, ok := req.input()
	if !ok {
		c.JSON(http.StatusBadRequest, gin.H{"error": "到期日格式不对"})
		return
	}
	if !verifyAppOwnershipByAppID(c, req.AppID) {
		c.JSON(http.StatusForbidden, gin.H{"error": endUserAppAccessError})
		return
	}
	org, err := serviceProvider().Organization().WithContext(c.Request.Context()).Create(req.AppID, in, time.Now())
	if err != nil {
		writeEnterpriseError(c, err)
		return
	}
	recordEnterpriseOperation(c, org, "create", "新建企业 "+org.Name)
	writeEnterpriseView(c, org, http.StatusCreated)
}

// UpdateEnterprise changes the name, the seats and the end date. Fewer seats kick nobody.
func UpdateEnterprise(c *gin.Context) {
	org, ok := ownedOrganization(c)
	if !ok {
		return
	}
	var req enterpriseRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": enterpriseInputError})
		return
	}
	in, valid := req.input()
	if !valid {
		c.JSON(http.StatusBadRequest, gin.H{"error": "到期日格式不对"})
		return
	}
	updated, err := serviceProvider().Organization().WithContext(c.Request.Context()).Update(org.AppID, org.OrganizationID, in, time.Now())
	if err != nil {
		writeEnterpriseError(c, err)
		return
	}
	recordEnterpriseOperation(c, updated, "update", "修改企业 "+updated.Name+"，席位 "+strconv.Itoa(updated.SeatCap))
	writeEnterpriseView(c, updated, http.StatusOK)
}

// DisableEnterprise ends every session of the organization and turns its machines away.
func DisableEnterprise(c *gin.Context) {
	setEnterpriseStatus(c, models.OrgStatusDisabled, "disable", "停用企业 ")
}

// EnableEnterprise lets the organization's list in again as it was.
func EnableEnterprise(c *gin.Context) {
	setEnterpriseStatus(c, models.OrgStatusActive, "enable", "启用企业 ")
}

func setEnterpriseStatus(c *gin.Context, status, action, detail string) {
	org, ok := ownedOrganization(c)
	if !ok {
		return
	}
	service := serviceProvider().Organization().WithContext(c.Request.Context())
	changed, ended, err := service.SetStatus(org.AppID, org.OrganizationID, status, time.Now())
	if err != nil {
		writeEnterpriseError(c, err)
		return
	}
	recordEnterpriseOperation(c, changed, action, detail+changed.Name)
	view, err := service.View(changed.AppID, changed.OrganizationID, time.Now())
	if err != nil {
		writeEnterpriseError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"organization": view, "ended": ended})
}

type confirmRequest struct {
	Confirm string `json:"confirm"`
}

// DeleteEnterprise removes a disabled organization after the caller retypes its name.
func DeleteEnterprise(c *gin.Context) {
	org, ok := ownedOrganization(c)
	if !ok {
		return
	}
	var req confirmRequest
	_ = c.ShouldBindJSON(&req)
	if strings.TrimSpace(req.Confirm) != org.Name {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请输入企业名确认删除"})
		return
	}
	if err := serviceProvider().Organization().WithContext(c.Request.Context()).Delete(org.AppID, org.OrganizationID, time.Now()); err != nil {
		writeEnterpriseError(c, err)
		return
	}
	recordEnterpriseOperation(c, org, "delete", "删除企业 "+org.Name)
	c.JSON(http.StatusOK, gin.H{"message": "已删除"})
}

// GetEnterpriseCredentials lists the organization's shared credentials.
func GetEnterpriseCredentials(c *gin.Context) {
	org, ok := ownedOrganization(c)
	if !ok {
		return
	}
	items, err := serviceProvider().Organization().WithContext(c.Request.Context()).SharedCredentials(org.AppID, org.OrganizationID, time.Now())
	if err != nil {
		writeEnterpriseError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

type sharedAccountRequest struct {
	UserName string `json:"user_name" binding:"required"`
}

// CreateEnterpriseAccount opens a shared account with a generated password, shown this once.
func CreateEnterpriseAccount(c *gin.Context) {
	org, ok := ownedOrganization(c)
	if !ok {
		return
	}
	var req sharedAccountRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": enterpriseInputError})
		return
	}
	password, err := kit.GenerateAccountPassword()
	if err != nil {
		writeEnterpriseError(c, err)
		return
	}
	identity, err := serviceProvider().Organization().WithContext(c.Request.Context()).
		CreateSharedAccount(org.AppID, org.OrganizationID, strings.TrimSpace(req.UserName), password, time.Now())
	if errors.Is(err, services.ErrOrganizationNotFound) {
		writeEnterpriseError(c, err)
		return
	}
	if err != nil {
		writeEndUserCredentialError(c, err)
		return
	}
	userName := strings.TrimSpace(req.UserName)
	if identity.Credential.UserName != nil {
		userName = *identity.Credential.UserName
	}
	recordEnterpriseOperation(c, org, "create_account", "新建共用账号 "+userName)
	c.JSON(http.StatusCreated, gin.H{"end_user_id": identity.EndUser.EndUserID, "user_name": userName, "password": password})
}

// CreateEnterpriseCard opens a shared card number, shown this once.
func CreateEnterpriseCard(c *gin.Context) {
	org, ok := ownedOrganization(c)
	if !ok {
		return
	}
	identity, code, err := serviceProvider().Organization().WithContext(c.Request.Context()).CreateSharedCard(org.AppID, org.OrganizationID, time.Now())
	if err != nil {
		writeEnterpriseError(c, err)
		return
	}
	recordEnterpriseOperation(c, org, "create_card", "新建共用卡号 "+shortID(identity.EndUser.EndUserID))
	c.JSON(http.StatusCreated, gin.H{"end_user_id": identity.EndUser.EndUserID, "card_code": code})
}

// shortID is how the console names a shared card: the first eight characters of its identity.
func shortID(id string) string {
	if len(id) > 8 {
		return id[:8]
	}
	return id
}

type enterpriseDogsRequest struct {
	Dogs []enrollDogRequest `json:"dogs"`
}

// EnrollEnterpriseDogs registers dogs as shared credentials of the organization, each on its own.
func EnrollEnterpriseDogs(c *gin.Context) {
	org, ok := ownedOrganization(c)
	if !ok {
		return
	}
	var req enterpriseDogsRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": enterpriseInputError})
		return
	}
	if len(req.Dogs) == 0 || len(req.Dogs) > maxEnrollDogs {
		c.JSON(http.StatusBadRequest, gin.H{"error": "一次登记 1 到 " + strconv.Itoa(maxEnrollDogs) + " 只硬件狗"})
		return
	}
	dogs := make([]services.DogInput, len(req.Dogs))
	for i, dog := range req.Dogs {
		dogs[i] = services.DogInput{Serial: dog.Serial, PublicKey: dog.PublicKey, KeyVer: dog.KeyVer}
	}
	results, err := serviceProvider().Organization().WithContext(c.Request.Context()).EnrollSharedDogs(org.AppID, org.OrganizationID, dogs, time.Now())
	if err != nil {
		writeEnterpriseError(c, err)
		return
	}
	created, failed := []enrolledDog{}, []failedDog{}
	for _, result := range results {
		if result.Err != nil {
			failed = append(failed, failedDog{Index: result.Index, Serial: result.Serial, Reason: dogFailureReason(result.Err)})
			continue
		}
		created = append(created, enrolledDog{Index: result.Index, ID: result.EndUserID, Serial: result.Serial})
		recordEnterpriseOperation(c, org, "enroll_dog", "登记共用硬件狗 "+result.Serial)
	}
	c.JSON(http.StatusOK, gin.H{"created": created, "failed": failed})
}

// sharedCredential resolves the shared credential in the path within the organization.
func sharedCredential(c *gin.Context, org *models.Organization) (*services.SharedCredentialView, bool) {
	credential, err := serviceProvider().Organization().WithContext(c.Request.Context()).
		SharedCredential(org.AppID, org.OrganizationID, c.Param("end_user_id"))
	if err != nil {
		writeEnterpriseError(c, err)
		return nil, false
	}
	return credential, true
}

// credentialLabel names a shared credential the way the console shows it.
func credentialLabel(credential *services.SharedCredentialView) string {
	if credential.Name != "" {
		return credential.Name
	}
	return shortID(credential.EndUserID)
}

// ResetEnterprisePassword gives a shared account a new generated password, shown this once.
func ResetEnterprisePassword(c *gin.Context) {
	org, ok := ownedOrganization(c)
	if !ok {
		return
	}
	resetSharedPassword(c, org)
}

// resetSharedPassword resets the shared account in the path for whoever passed the checks before:
// the owner on the console or the organization's own admin on its portal.
func resetSharedPassword(c *gin.Context, org *models.Organization) {
	credential, ok := sharedCredential(c, org)
	if !ok {
		return
	}
	password, err := serviceProvider().Organization().WithContext(c.Request.Context()).
		ResetSharedPassword(org.AppID, org.OrganizationID, credential.EndUserID, time.Now())
	if err != nil {
		writeEnterpriseError(c, err)
		return
	}
	recordEnterpriseOperation(c, org, "reset_password", "重置共用口令 "+credentialLabel(credential))
	c.JSON(http.StatusOK, gin.H{"password": password})
}

// EraseEnterpriseCredential erases one shared credential after the caller retypes its name.
func EraseEnterpriseCredential(c *gin.Context) {
	org, ok := ownedOrganization(c)
	if !ok {
		return
	}
	credential, ok := sharedCredential(c, org)
	if !ok {
		return
	}
	var req confirmRequest
	_ = c.ShouldBindJSON(&req)
	if strings.TrimSpace(req.Confirm) != credentialLabel(credential) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请输入凭据名确认注销"})
		return
	}
	if err := serviceProvider().Organization().WithContext(c.Request.Context()).
		EraseShared(org.AppID, org.OrganizationID, credential.EndUserID, time.Now()); err != nil {
		writeEnterpriseError(c, err)
		return
	}
	recordEnterpriseOperation(c, org, "erase_credential", "注销共用凭据 "+credentialLabel(credential))
	c.JSON(http.StatusOK, gin.H{"message": "已注销"})
}

// GetEnterpriseDevices lists the machines registered under the organization, with their addresses
// for the owner.
func GetEnterpriseDevices(c *gin.Context) {
	org, ok := ownedOrganization(c)
	if !ok {
		return
	}
	devices, err := serviceProvider().Organization().WithContext(c.Request.Context()).Devices(org.AppID, org.OrganizationID, true, time.Now())
	if err != nil {
		writeEnterpriseError(c, err)
		return
	}
	c.JSON(http.StatusOK, devices)
}

// GrantEnterpriseDevice puts a registered machine on the list.
func GrantEnterpriseDevice(c *gin.Context) {
	org, ok := ownedOrganization(c)
	if !ok {
		return
	}
	grantDevice(c, org)
}

// grantDevice, ungrantDevice and dropDevice work on the machine in the path for whoever passed the
// checks before; the operation log records that caller.
func grantDevice(c *gin.Context, org *models.Organization) {
	userID, _ := getUserID(c)
	if _, err := serviceProvider().Organization().WithContext(c.Request.Context()).
		Grant(org.AppID, org.OrganizationID, c.Param("chain_id"), userID, time.Now()); err != nil {
		writeEnterpriseError(c, err)
		return
	}
	recordEnterpriseOperation(c, org, "grant", "加入名单 "+shortID(c.Param("chain_id")))
	c.JSON(http.StatusOK, gin.H{"message": "已加入名单"})
}

// UngrantEnterpriseDevice takes a machine off the list and ends its session on the spot.
func UngrantEnterpriseDevice(c *gin.Context) {
	org, ok := ownedOrganization(c)
	if !ok {
		return
	}
	ungrantDevice(c, org)
}

func ungrantDevice(c *gin.Context, org *models.Organization) {
	if err := serviceProvider().Organization().WithContext(c.Request.Context()).
		Ungrant(org.AppID, org.OrganizationID, c.Param("chain_id"), time.Now()); err != nil {
		writeEnterpriseError(c, err)
		return
	}
	recordEnterpriseOperation(c, org, "ungrant", "移出名单 "+shortID(c.Param("chain_id")))
	c.JSON(http.StatusOK, gin.H{"message": "已移出名单"})
}

// DropEnterpriseDevice revokes a machine's chain with its place on the list.
func DropEnterpriseDevice(c *gin.Context) {
	org, ok := ownedOrganization(c)
	if !ok {
		return
	}
	dropDevice(c, org)
}

func dropDevice(c *gin.Context, org *models.Organization) {
	if err := serviceProvider().Organization().WithContext(c.Request.Context()).
		DropChain(org.AppID, org.OrganizationID, c.Param("chain_id"), time.Now()); err != nil {
		writeEnterpriseError(c, err)
		return
	}
	recordEnterpriseOperation(c, org, "drop_device", "删除设备 "+shortID(c.Param("chain_id")))
	c.JSON(http.StatusOK, gin.H{"message": "已删除这台设备"})
}

// GetEnterpriseSeatLogs pages through the organization's seat trail.
func GetEnterpriseSeatLogs(c *gin.Context) {
	org, ok := ownedOrganization(c)
	if !ok {
		return
	}
	writeSeatLogs(c, org)
}

// GetEnterpriseAdmins lists the organization's enterprise admin accounts.
func GetEnterpriseAdmins(c *gin.Context) {
	org, ok := ownedOrganization(c)
	if !ok {
		return
	}
	items, err := serviceProvider().Organization().WithContext(c.Request.Context()).Admins(org.AppID, org.OrganizationID)
	if err != nil {
		writeEnterpriseError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

type enterpriseAdminRequest struct {
	Username string `json:"username" binding:"required"`
}

// CreateEnterpriseAdmin opens an enterprise admin account with a generated password, shown this once.
func CreateEnterpriseAdmin(c *gin.Context) {
	org, ok := ownedOrganization(c)
	if !ok {
		return
	}
	var req enterpriseAdminRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": enterpriseInputError})
		return
	}
	admin, password, err := serviceProvider().Organization().WithContext(c.Request.Context()).
		CreateAdmin(org.AppID, org.OrganizationID, req.Username, time.Now())
	if err != nil {
		writeEnterpriseError(c, err)
		return
	}
	recordEnterpriseOperation(c, org, "create_admin", "新建管理账号 "+admin.Username)
	c.JSON(http.StatusCreated, gin.H{"admin": admin, "password": password})
}

// enterpriseAdmin resolves the enterprise admin account in the path within the organization.
func enterpriseAdmin(c *gin.Context, org *models.Organization) (*services.OrgAdminView, bool) {
	admins, err := serviceProvider().Organization().WithContext(c.Request.Context()).Admins(org.AppID, org.OrganizationID)
	if err != nil {
		writeEnterpriseError(c, err)
		return nil, false
	}
	for i := range admins {
		if admins[i].ID == c.Param("admin_id") {
			return &admins[i], true
		}
	}
	writeEnterpriseError(c, services.ErrOrgAdminNotFound)
	return nil, false
}

// ResetEnterpriseAdminPassword gives an enterprise admin account a new generated password, shown
// this once, and signs it out.
func ResetEnterpriseAdminPassword(c *gin.Context) {
	org, ok := ownedOrganization(c)
	if !ok {
		return
	}
	admin, ok := enterpriseAdmin(c, org)
	if !ok {
		return
	}
	password, err := serviceProvider().Organization().WithContext(c.Request.Context()).
		ResetAdminPassword(org.AppID, org.OrganizationID, admin.ID, time.Now())
	if err != nil {
		writeEnterpriseError(c, err)
		return
	}
	recordEnterpriseOperation(c, org, "reset_admin_password", "重置管理账号口令 "+admin.Username)
	c.JSON(http.StatusOK, gin.H{"password": password})
}

// DisableEnterpriseAdmin stops an enterprise admin account and signs it out.
func DisableEnterpriseAdmin(c *gin.Context) {
	setEnterpriseAdminStatus(c, models.AdminAccountStatusDisabled, "disable_admin", "停用管理账号 ")
}

// EnableEnterpriseAdmin lets an enterprise admin account sign in again.
func EnableEnterpriseAdmin(c *gin.Context) {
	setEnterpriseAdminStatus(c, models.AdminAccountStatusEnabled, "enable_admin", "启用管理账号 ")
}

func setEnterpriseAdminStatus(c *gin.Context, status, action, detail string) {
	org, ok := ownedOrganization(c)
	if !ok {
		return
	}
	admin, ok := enterpriseAdmin(c, org)
	if !ok {
		return
	}
	if err := serviceProvider().Organization().WithContext(c.Request.Context()).
		SetAdminStatus(org.AppID, org.OrganizationID, admin.ID, status, time.Now()); err != nil {
		writeEnterpriseError(c, err)
		return
	}
	recordEnterpriseOperation(c, org, action, detail+admin.Username)
	c.JSON(http.StatusOK, gin.H{"message": "已保存"})
}

// DeleteEnterpriseAdmin removes an enterprise admin account; what it did stays in the log.
func DeleteEnterpriseAdmin(c *gin.Context) {
	org, ok := ownedOrganization(c)
	if !ok {
		return
	}
	admin, ok := enterpriseAdmin(c, org)
	if !ok {
		return
	}
	if err := serviceProvider().Organization().WithContext(c.Request.Context()).
		DeleteAdmin(org.AppID, org.OrganizationID, admin.ID); err != nil {
		writeEnterpriseError(c, err)
		return
	}
	recordEnterpriseOperation(c, org, "delete_admin", "删除管理账号 "+admin.Username)
	c.JSON(http.StatusOK, gin.H{"message": "已删除"})
}
