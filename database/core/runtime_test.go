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
