/******************************************************************************
 *  File: internal/middleware/locale.go
 *  Description: HTTP middleware for locale, exposing LocaleMiddleware
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-05-27
 *  
 *  Dependencies: none
 *  
 *  Notes:
 *    - (see code for details)
 *  
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

package middleware

import (
	"hexlm/internal/i18n"
	"hexlm/internal/kit"

	"github.com/gin-gonic/gin"
)

// LocaleMiddleware resolves request locale from Accept-Language and stores it on Gin context.
func LocaleMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		kit.SetLocaleToContext(c, i18n.ResolveLocaleFromHeader(c.GetHeader("Accept-Language")))
		c.Next()
	}
}
