/******************************************************************************
 *  File: database/models/agent_authorized_apps_test.go
 *  Description: Unit tests for agent_authorized_apps
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-08-27
 *
 *  Dependencies: none
 *
 *  Notes:
 *    - (see code for details)
 *
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

package models

import (
	"testing"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestAgentAuthorizedAppsPersistAndDecodeAcrossDriverValues(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&Agent{}))

	agent := Agent{
		UserID:         "agent-apps-owner",
		Name:           "Authorized apps agent",
		Username:       "agent-apps-user",
		AuthorizedApps: StringArray{"app-alpha", "app-beta"},
	}
	require.NoError(t, db.Create(&agent).Error)
	require.NotEmpty(t, agent.AgentID)

	var restored Agent
	require.NoError(t, db.Where("agent_id = ?", agent.AgentID).First(&restored).Error)
	require.Equal(t, StringArray{"app-alpha", "app-beta"}, restored.AuthorizedApps)

	var apps StringArray
	require.NoError(t, apps.Scan(nil))
	require.Empty(t, apps)
	require.NoError(t, apps.Scan(` ["app-string"] `))
	require.Equal(t, StringArray{"app-string"}, apps)
	require.NoError(t, apps.Scan([]byte(`["app-bytes"]`)))
	require.Equal(t, StringArray{"app-bytes"}, apps)
	require.NoError(t, apps.Scan(42))
	require.Empty(t, apps)
	require.Error(t, apps.Scan([]byte(`not-json`)))

	nilValue, err := StringArray(nil).Value()
	require.NoError(t, err)
	require.Equal(t, "[]", nilValue)
}
