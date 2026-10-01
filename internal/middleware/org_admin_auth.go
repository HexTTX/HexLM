package middleware

import (
	"errors"
	"net/http"

	"hexlm/database/models"
	"hexlm/internal/kit"
	"hexlm/internal/services"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

// OrgAdminOrganizationKey is the context key that holds the organization the signed-in enterprise
// admin manages; every enterprise admin route works on it alone.
const OrgAdminOrganizationKey = "organization"

// OrgAdminAuthMiddleware admits enterprise admin accounts to their portal: a live console session,
// an enabled account and an organization that still exists. A disabled organization still lets its
// admin in; only its machines stay out.
func OrgAdminAuthMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		tokenString := c.GetHeader("Authorization")
		if len(tokenString) > 7 && tokenString[:7] == "Bearer " {
			tokenString = tokenString[7:]
		}
		claims, err := kit.ParseAccessToken(tokenString)
		if err != nil {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "登录已过期，请重新登录"})
			c.Abort()
			return
		}
		user, org, statusCode, message := ValidateOrgAdminRuntimeAccess(claims)
		if user == nil {
			c.JSON(statusCode, gin.H{"error": message})
			c.Abort()
			return
		}
		c.Set("user_id", user.UserID)
		c.Set("username", user.Username)
		c.Set("role", user.Role)
		c.Set("user", user)
		c.Set(OrgAdminOrganizationKey, org)
		c.Next()
	}
}

// ValidateOrgAdminRuntimeAccess checks an enterprise admin's token and returns the account with the
// organization it manages.
func ValidateOrgAdminRuntimeAccess(claims *kit.Claims) (*models.User, *models.Organization, int, string) {
	user, statusCode, message, err := validateConsoleRuntimeAccess(claims, false, models.UserRoleOrgAdmin)
	if err != nil {
		kit.Logger.Warn("enterprise admin runtime check failed", zap.String("user_id", claims.UserID), zap.Error(err))
	}
	if user == nil {
		return nil, nil, statusCode, message
	}
	org, err := OrgAdminOrganization(user)
	if err != nil {
		if !errors.Is(err, services.ErrOrganizationNotFound) {
			kit.Logger.Error("load enterprise admin organization failed", zap.String("user_id", user.UserID), zap.Error(err))
			return nil, nil, http.StatusInternalServerError, "企业暂时不可用，请稍后再试"
		}
		return nil, nil, http.StatusForbidden, "所属企业已不存在"
	}
	return user, org, http.StatusOK, ""
}

// OrgAdminOrganization loads the organization an enterprise admin account manages.
func OrgAdminOrganization(user *models.User) (*models.Organization, error) {
	if user.OrganizationID == nil || *user.OrganizationID == "" {
		return nil, services.ErrOrganizationNotFound
	}
	return services.NewOrganizationService().Lookup(*user.OrganizationID)
}
