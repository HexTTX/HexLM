/******************************************************************************
 *  File: database/models/app_test.go
 *  Description: Unit tests for application model lifecycle hooks
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-08-24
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

	"github.com/stretchr/testify/require"
)

// The public store address is a store link of its own, so a line only needs its ID.
func TestAppBeforeCreateAssignsTheLineID(t *testing.T) {
	app := App{}
	require.NoError(t, app.BeforeCreate(nil))
	require.NotEmpty(t, app.AppID)
	require.Equal(t, "apps", app.TableName())

	existing := App{AppID: "app-existing"}
	require.NoError(t, existing.BeforeCreate(nil))
	require.Equal(t, "app-existing", existing.AppID)
}

func TestStoreLinkActiveKeyLeavesTheAgentPartEmptyForTheOwner(t *testing.T) {
	agent := "agent-1"
	require.Equal(t, "app-1:", StoreLinkActiveKey("app-1", nil))
	require.Equal(t, "app-1:agent-1", StoreLinkActiveKey("app-1", &agent))
	require.Equal(t, "store_links", StoreLink{}.TableName())
}
