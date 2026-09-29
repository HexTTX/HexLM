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

func TestAppBeforeCreateAssignsStablePublicIdentifiers(t *testing.T) {
	app := App{}
	require.NoError(t, app.BeforeCreate(nil))

	require.NotEmpty(t, app.AppID)
	require.NotNil(t, app.ShopKey)
	require.Regexp(t, `^[23456789abcdefghijkmnpqrstuvwxyz]{8}$`, *app.ShopKey)
	require.Equal(t, "apps", app.TableName())
	require.Regexp(t, `^[23456789abcdefghijkmnpqrstuvwxyz]{8}$`, GenerateShopKey())

	existingShopKey := "existing"
	existing := App{AppID: "app-existing", ShopKey: &existingShopKey}
	require.NoError(t, existing.BeforeCreate(nil))
	require.Equal(t, "app-existing", existing.AppID)
	require.Same(t, &existingShopKey, existing.ShopKey)
}
