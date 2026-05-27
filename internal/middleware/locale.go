package middleware

import (
	"hexmlm/internal/i18n"
	"hexmlm/internal/kit"

	"github.com/gin-gonic/gin"
)

// LocaleMiddleware resolves request locale from Accept-Language and stores it on Gin context.
func LocaleMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		kit.SetLocaleToContext(c, i18n.ResolveLocaleFromHeader(c.GetHeader("Accept-Language")))
		c.Next()
	}
}
