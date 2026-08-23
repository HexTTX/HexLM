/******************************************************************************
 *  File: api/captcha_test.go
 *  Description: Unit tests for captcha module
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-07-08
 *  
 *  Dependencies: none
 *  
 *  Notes:
 *    - (see code for details)
 *  
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

package api

import (
	"testing"

	"hexlm/database/core"
	"hexlm/database/models"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestBuildLoginCaptchaDriverMatchesLoginCardSize(t *testing.T) {
	oldDB := core.DB
	t.Cleanup(func() {
		core.DB = oldDB
	})

	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&models.SystemConfig{}))
	core.DB = db

	driver, err := buildLoginCaptchaDriver()

	require.NoError(t, err)
	require.Equal(t, 160, driver.Width)
	require.Equal(t, 48, driver.Height)
	require.Equal(t, 4, driver.Length)
	require.Zero(t, driver.NoiseCount)
}
