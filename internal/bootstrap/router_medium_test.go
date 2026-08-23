/******************************************************************************
 *  File: internal/bootstrap/router_medium_test.go
 *  Description: Unit tests for router_medium module
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-08-22
 *  
 *  Dependencies: none
 *  
 *  Notes:
 *    - (see code for details)
 *  
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

package bootstrap

import (
	"testing"

	"hexlm/config"
	"hexlm/internal/kit"

	"github.com/gin-gonic/gin"
)

func TestContainsWildcardOrigin(t *testing.T) {
	if !containsWildcardOrigin([]string{"https://example.test", "*"}) {
		t.Fatal("wildcard origin was not detected")
	}
	if containsWildcardOrigin([]string{"https://example.test"}) {
		t.Fatal("explicit origin was incorrectly treated as wildcard")
	}
}

func TestSetupMiddlewareAllowsNilLoggerAtDebugLevel(t *testing.T) {
	oldConfig := config.ConfigData
	oldLogger := kit.SugaredLogger
	config.ConfigData = config.DefaultConfig()
	config.ConfigData.Logging.Enabled = false
	config.ConfigData.Logging.Level = "debug"
	config.ConfigData.CORS.Enabled = true
	config.ConfigData.CSRF.Enabled = true
	kit.SugaredLogger = nil
	t.Cleanup(func() {
		config.ConfigData = oldConfig
		kit.SugaredLogger = oldLogger
	})

	gin.SetMode(gin.TestMode)
	r := gin.New()
	SetupMiddleware(r)
}
