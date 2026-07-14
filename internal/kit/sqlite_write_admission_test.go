package kit

import (
	"testing"

	"hexlm/config"

	"github.com/stretchr/testify/require"
)

func TestTryAcquireSQLiteWriteAdmissionRejectsConcurrentSQLiteWrite(t *testing.T) {
	oldConfig := config.ConfigData
	oldAdmission := sqliteWriteAdmission
	config.ConfigData = config.DefaultConfig()
	config.ConfigData.Database.Type = "sqlite"
	sqliteWriteAdmission = make(chan struct{}, 1)
	t.Cleanup(func() {
		config.ConfigData = oldConfig
		sqliteWriteAdmission = oldAdmission
	})

	release, acquired := TryAcquireSQLiteWriteAdmission()
	require.True(t, acquired)
	defer release()

	_, acquired = TryAcquireSQLiteWriteAdmission()
	require.False(t, acquired)
}
