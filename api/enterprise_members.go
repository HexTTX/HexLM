package api

import (
	"errors"
	"net/http"
	"time"

	"hexlm/database/models"
	"hexlm/internal/services"

	"github.com/gin-gonic/gin"
)

// writeMemberError answers a failed member or identity-source call; anything else falls through
// to the organization errors.
func writeMemberError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, services.ErrOrganizationNotPerUser):
		c.JSON(http.StatusConflict, gin.H{"error": "这家企业是共用形态，没有成员名单与身份来源"})
	case errors.Is(err, services.ErrOrganizationPerUserAccounts):
		c.JSON(http.StatusConflict, gin.H{"error": "按人企业只开个人账号"})
	case errors.Is(err, services.ErrMemberModeInvalid):
		c.JSON(http.StatusBadRequest, gin.H{"error": "成员形态只能是共用或按人"})
	case errors.Is(err, services.ErrSharedCredentialNotFound), errors.Is(err, services.ErrEndUserNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": "这个成员不存在"})
	case errors.Is(err, services.ErrOrgProviderNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": "这家企业还没配身份来源"})
	case errors.Is(err, services.ErrOrgProviderInvalid):
		c.JSON(http.StatusBadRequest, gin.H{"error": "Issuer 地址要用 https，Client ID 与 Client Secret 不能有空格"})
	case errors.Is(err, services.ErrOrgProviderUnreachable):
		c.JSON(http.StatusBadRequest, gin.H{"error": "读不到这个 Issuer 的 OIDC 配置，请核对地址，并确认它能从公网访问"})
	default:
		writeEnterpriseError(c, err)
	}
}

// refuseSharedListOnPerUser keeps the machine list of a shared organization from being changed on
// a per-user one, whose list holds people.
func refuseSharedListOnPerUser(c *gin.Context, org *models.Organization) bool {
	if services.PerUser(org) {
		c.JSON(http.StatusConflict, gin.H{"error": "按人企业在成员名单里停用或恢复成员"})
		return true
	}
	return false
}

// GetEnterpriseMembers lists the members of a per-user organization.
func GetEnterpriseMembers(c *gin.Context) {
	if org, ok := ownedOrganization(c); ok {
		writeMembers(c, org)
	}
}

// GetPortalEnterpriseMembers lists the members of the caller's own organization.
func GetPortalEnterpriseMembers(c *gin.Context) {
	if org, ok := portalOrganization(c); ok {
		writeMembers(c, org)
	}
}

func writeMembers(c *gin.Context, org *models.Organization) {
	items, err := serviceProvider().Organization().WithContext(c.Request.Context()).Members(org.AppID, org.OrganizationID, time.Now())
	if err != nil {
		writeMemberError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

// StopEnterpriseMember takes a member off the list and ends their sessions.
func StopEnterpriseMember(c *gin.Context) {
	if org, ok := ownedOrganization(c); ok {
		setMemberStatus(c, org, false)
	}
}

// ResumeEnterpriseMember puts a stopped member back on the list.
func ResumeEnterpriseMember(c *gin.Context) {
	if org, ok := ownedOrganization(c); ok {
		setMemberStatus(c, org, true)
	}
}

// StopPortalEnterpriseMember and ResumePortalEnterpriseMember do the same for the caller's own
// organization.
func StopPortalEnterpriseMember(c *gin.Context) {
	if org, ok := portalOrganization(c); ok {
		setMemberStatus(c, org, false)
	}
}

// ResumePortalEnterpriseMember puts a stopped member of the caller's organization back on the list.
func ResumePortalEnterpriseMember(c *gin.Context) {
	if org, ok := portalOrganization(c); ok {
		setMemberStatus(c, org, true)
	}
}

func setMemberStatus(c *gin.Context, org *models.Organization, resume bool) {
	service := serviceProvider().Organization().WithContext(c.Request.Context())
	member, err := service.SharedCredential(org.AppID, org.OrganizationID, c.Param("end_user_id"))
	if err != nil {
		writeMemberError(c, err)
		return
	}
	userID, _ := getUserID(c)
	if resume {
		err = service.ResumeMember(org.AppID, org.OrganizationID, member.EndUserID, userID, time.Now())
	} else {
		err = service.StopMember(org.AppID, org.OrganizationID, member.EndUserID, time.Now())
	}
	if err != nil {
		writeMemberError(c, err)
		return
	}
	if resume {
		recordEnterpriseOperation(c, org, "member_resume", "恢复成员 "+credentialLabel(member))
		c.JSON(http.StatusOK, gin.H{"message": "已恢复"})
		return
	}
	recordEnterpriseOperation(c, org, "member_stop", "停用成员 "+credentialLabel(member))
	c.JSON(http.StatusOK, gin.H{"message": "已停用"})
}

// GetEnterpriseProvider returns the organization's identity source, or null without one.
func GetEnterpriseProvider(c *gin.Context) {
	if org, ok := ownedOrganization(c); ok {
		writeProvider(c, org)
	}
}

// GetPortalEnterpriseProvider returns the identity source of the caller's own organization.
func GetPortalEnterpriseProvider(c *gin.Context) {
	if org, ok := portalOrganization(c); ok {
		writeProvider(c, org)
	}
}

func writeProvider(c *gin.Context, org *models.Organization) {
	provider, err := serviceProvider().Organization().WithContext(c.Request.Context()).Provider(org.AppID, org.OrganizationID)
	if err != nil {
		writeMemberError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"provider": provider})
}

type providerRequest struct {
	IssuerURL    string `json:"issuer_url"`
	ClientID     string `json:"client_id"`
	ClientSecret string `json:"client_secret"`
}

// SaveEnterpriseProvider sets the identity source of a per-user organization, after its discovery
// answers.
func SaveEnterpriseProvider(c *gin.Context) {
	org, ok := ownedOrganization(c)
	if !ok {
		return
	}
	var req providerRequest
	if err := bindStrictJSON(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": enterpriseInputError})
		return
	}
	userID, _ := getUserID(c)
	provider, err := serviceProvider().Organization().WithContext(c.Request.Context()).SaveProvider(c.Request.Context(), org.AppID, org.OrganizationID,
		services.OrgProviderInput{IssuerURL: req.IssuerURL, ClientID: req.ClientID, ClientSecret: req.ClientSecret}, userID, time.Now())
	if err != nil {
		writeMemberError(c, err)
		return
	}
	recordEnterpriseOperation(c, org, "provider_save", "保存身份来源 "+provider.IssuerURL)
	c.JSON(http.StatusOK, gin.H{"provider": provider})
}

type rotateSecretRequest struct {
	ClientSecret string `json:"client_secret"`
}

// RotateEnterpriseProviderSecret replaces the identity source's client secret.
func RotateEnterpriseProviderSecret(c *gin.Context) {
	if org, ok := ownedOrganization(c); ok {
		rotateProviderSecret(c, org)
	}
}

// RotatePortalEnterpriseProviderSecret replaces the client secret of the caller's own organization,
// the one thing about its identity source an enterprise admin may change.
func RotatePortalEnterpriseProviderSecret(c *gin.Context) {
	if org, ok := portalOrganization(c); ok {
		rotateProviderSecret(c, org)
	}
}

func rotateProviderSecret(c *gin.Context, org *models.Organization) {
	var req rotateSecretRequest
	if err := bindStrictJSON(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": enterpriseInputError})
		return
	}
	userID, _ := getUserID(c)
	provider, err := serviceProvider().Organization().WithContext(c.Request.Context()).
		RotateProviderSecret(org.AppID, org.OrganizationID, req.ClientSecret, userID, time.Now())
	if err != nil {
		writeMemberError(c, err)
		return
	}
	recordEnterpriseOperation(c, org, "provider_rotate", "更换身份来源密钥")
	c.JSON(http.StatusOK, gin.H{"provider": provider})
}
