package api

import (
	"net/http"
	"strconv"
	"time"

	"hexlm/database/models"
	"hexlm/internal/middleware"
	"hexlm/internal/services"

	"github.com/gin-gonic/gin"
)

// portalOrganization returns the caller's own organization; every enterprise admin route works on
// it alone, so no path names an organization.
func portalOrganization(c *gin.Context) (*models.Organization, bool) {
	value, exists := c.Get(middleware.OrgAdminOrganizationKey)
	org, ok := value.(*models.Organization)
	if !exists || !ok || org == nil {
		c.JSON(http.StatusForbidden, gin.H{"error": enterpriseForbiddenError})
		return nil, false
	}
	return org, true
}

// GetPortalEnterprise returns the caller's organization with its seat counts and its line's name.
func GetPortalEnterprise(c *gin.Context) {
	org, ok := portalOrganization(c)
	if !ok {
		return
	}
	service := serviceProvider().Organization().WithContext(c.Request.Context())
	view, err := service.View(org.AppID, org.OrganizationID, time.Now())
	if err != nil {
		writeEnterpriseError(c, err)
		return
	}
	lineName, err := service.LineName(org.AppID)
	if err != nil {
		writeEnterpriseError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"organization": view, "line_name": lineName})
}

// GetPortalEnterpriseCredentials lists the organization's shared credentials.
func GetPortalEnterpriseCredentials(c *gin.Context) {
	org, ok := portalOrganization(c)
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

// ResetPortalEnterprisePassword gives a shared account a new generated password, shown this once.
func ResetPortalEnterprisePassword(c *gin.Context) {
	org, ok := portalOrganization(c)
	if !ok {
		return
	}
	resetSharedPassword(c, org)
}

// GetPortalEnterpriseDevices lists the organization's machines without where they are.
func GetPortalEnterpriseDevices(c *gin.Context) {
	org, ok := portalOrganization(c)
	if !ok {
		return
	}
	devices, err := serviceProvider().Organization().WithContext(c.Request.Context()).Devices(org.AppID, org.OrganizationID, false, time.Now())
	if err != nil {
		writeEnterpriseError(c, err)
		return
	}
	c.JSON(http.StatusOK, devices)
}

// GrantPortalEnterpriseDevice puts a registered machine on the list.
func GrantPortalEnterpriseDevice(c *gin.Context) {
	org, ok := portalOrganization(c)
	if !ok {
		return
	}
	grantDevice(c, org)
}

// UngrantPortalEnterpriseDevice takes a machine off the list and ends its session on the spot.
func UngrantPortalEnterpriseDevice(c *gin.Context) {
	org, ok := portalOrganization(c)
	if !ok {
		return
	}
	ungrantDevice(c, org)
}

// DropPortalEnterpriseDevice revokes a machine's chain with its place on the list.
func DropPortalEnterpriseDevice(c *gin.Context) {
	org, ok := portalOrganization(c)
	if !ok {
		return
	}
	dropDevice(c, org)
}

// GetPortalEnterpriseSeatLogs pages through the organization's seat trail.
func GetPortalEnterpriseSeatLogs(c *gin.Context) {
	org, ok := portalOrganization(c)
	if !ok {
		return
	}
	writeSeatLogs(c, org)
}

func writeSeatLogs(c *gin.Context, org *models.Organization) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("page_size", "20"))
	items, total, err := serviceProvider().Organization().WithContext(c.Request.Context()).SeatLogs(services.SeatLogFilter{
		AppID: org.AppID, OrganizationID: org.OrganizationID, Outcome: c.Query("outcome"), Page: page, PageSize: pageSize,
	})
	if err != nil {
		writeEnterpriseError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"total": total, "items": items})
}

// GetPortalEnterpriseLogs pages through the operations on the caller's organization, the owner's
// included, without anyone's address.
func GetPortalEnterpriseLogs(c *gin.Context) {
	org, ok := portalOrganization(c)
	if !ok {
		return
	}
	page, pageSize := dashboardPage(c)
	items, total, err := serviceProvider().Organization().WithContext(c.Request.Context()).AdminTrailPage(services.AdminTrailFilter{
		AppID: org.AppID, OrganizationID: org.OrganizationID, Keyword: c.Query("keyword"),
		StartDate: c.Query("start_date"), EndDate: c.Query("end_date"), Page: page, PageSize: pageSize,
	})
	if err != nil {
		writeEnterpriseError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"total": total, "items": items})
}
