package api

import (
	"fmt"
	"net/http"
	"strconv"
	"time"

	"hexlm/database/models"

	"github.com/gin-gonic/gin"
)

// The enterprise dashboard is the same four panels for the owner, who names the organization in the
// path, and for its own admin, whose portal knows it. Each pair of handlers shares one body.

// GetEnterpriseSeatUsage answers the seat panel for the owner.
func GetEnterpriseSeatUsage(c *gin.Context) {
	if org, ok := ownedOrganization(c); ok {
		writeSeatUsage(c, org)
	}
}

// GetPortalSeatUsage answers the seat panel for the organization's own admin.
func GetPortalSeatUsage(c *gin.Context) {
	if org, ok := portalOrganization(c); ok {
		writeSeatUsage(c, org)
	}
}

func writeSeatUsage(c *gin.Context, org *models.Organization) {
	usage, err := serviceProvider().Organization().WithContext(c.Request.Context()).SeatUsage(org.AppID, org.OrganizationID, time.Now())
	if err != nil {
		writeEnterpriseError(c, err)
		return
	}
	c.JSON(http.StatusOK, usage)
}

// GetEnterpriseSeatTrail pages through the list changes for the owner.
func GetEnterpriseSeatTrail(c *gin.Context) {
	if org, ok := ownedOrganization(c); ok {
		writeSeatTrail(c, org)
	}
}

// GetPortalSeatTrail pages through the list changes for the organization's own admin.
func GetPortalSeatTrail(c *gin.Context) {
	if org, ok := portalOrganization(c); ok {
		writeSeatTrail(c, org)
	}
}

func writeSeatTrail(c *gin.Context, org *models.Organization) {
	page, pageSize := dashboardPage(c)
	items, total, err := serviceProvider().Organization().WithContext(c.Request.Context()).SeatTrail(org.AppID, org.OrganizationID, page, pageSize)
	if err != nil {
		writeEnterpriseError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"total": total, "items": items})
}

// GetEnterpriseDeviceTrail pages through the device chains for the owner.
func GetEnterpriseDeviceTrail(c *gin.Context) {
	if org, ok := ownedOrganization(c); ok {
		writeDeviceTrail(c, org)
	}
}

// GetPortalDeviceTrail pages through the device chains for the organization's own admin.
func GetPortalDeviceTrail(c *gin.Context) {
	if org, ok := portalOrganization(c); ok {
		writeDeviceTrail(c, org)
	}
}

func writeDeviceTrail(c *gin.Context, org *models.Organization) {
	page, pageSize := dashboardPage(c)
	items, total, err := serviceProvider().Organization().WithContext(c.Request.Context()).DeviceTrail(org.AppID, org.OrganizationID, page, pageSize)
	if err != nil {
		writeEnterpriseError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"total": total, "items": items})
}

// GetEnterpriseAdminTrail returns the latest operations on the organization for the owner.
func GetEnterpriseAdminTrail(c *gin.Context) {
	if org, ok := ownedOrganization(c); ok {
		writeAdminTrail(c, org)
	}
}

// GetPortalAdminTrail returns the latest operations on the organization for its own admin.
func GetPortalAdminTrail(c *gin.Context) {
	if org, ok := portalOrganization(c); ok {
		writeAdminTrail(c, org)
	}
}

func writeAdminTrail(c *gin.Context, org *models.Organization) {
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "10"))
	items, err := serviceProvider().Organization().WithContext(c.Request.Context()).AdminTrail(org.AppID, org.OrganizationID, limit)
	if err != nil {
		writeEnterpriseError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

func dashboardPage(c *gin.Context) (int, int) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("page_size", "20"))
	return page, pageSize
}

// ExportEnterpriseCredential hands the owner one shared credential's data; every export is audited.
func ExportEnterpriseCredential(c *gin.Context) {
	if org, ok := ownedOrganization(c); ok {
		exportSharedCredential(c, org)
	}
}

// ExportPortalCredential hands the organization's own admin one shared credential's data.
func ExportPortalCredential(c *gin.Context) {
	if org, ok := portalOrganization(c); ok {
		exportSharedCredential(c, org)
	}
}

func exportSharedCredential(c *gin.Context, org *models.Organization) {
	credential, ok := sharedCredential(c, org)
	if !ok {
		return
	}
	export, err := serviceProvider().Organization().WithContext(c.Request.Context()).
		ExportShared(org.AppID, org.OrganizationID, credential.EndUserID, time.Now())
	if err != nil {
		writeEnterpriseError(c, err)
		return
	}
	recordEnterpriseOperation(c, org, "data_export", "导出共用凭据 "+credentialLabel(credential))
	c.Header("Content-Disposition", fmt.Sprintf(`attachment; filename="hexlm-shared-%s.json"`, credential.EndUserID))
	c.JSON(http.StatusOK, export)
}
