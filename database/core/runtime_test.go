/******************************************************************************
 *  File: database/core/runtime_test.go
 *  Description: Unit tests for runtime helpers
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-08-30
 *
 *  Dependencies: none
 *
 *  Notes:
 *    - (see code for details)
 *
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

package core

import (
	"testing"

	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestActiveDBAccessorPublishesRuntimeHandle(t *testing.T) {
	previous := DB
	t.Cleanup(func() { DB = previous })

	db := &gorm.DB{}
	SetActiveDB(db)

	require.Same(t, db, ActiveDB())
	SetActiveDB(nil)
	require.Nil(t, ActiveDB())
}
