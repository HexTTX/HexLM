package maintenance

import (
	"testing"

	"hexlm/database/models"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupMarketPurgeTestDB(t *testing.T) *gorm.DB {
	t.Helper()

	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&models.PaymentChannel{}))
	return db
}

func TestPurgeSoftDeletedMarketRecordsRemovesOnlySoftDeletedRows(t *testing.T) {
	db := setupMarketPurgeTestDB(t)

	activeChannel := models.PaymentChannel{ID: "channel-active", UserID: "owner-1", Name: "Active Channel", Code: "wechat", Type: "online", Status: models.PaymentChannelStatusActive}
	deletedChannel := models.PaymentChannel{ID: "channel-deleted", UserID: "owner-1", Name: "Deleted Channel", Code: "wechat", Type: "online", Status: models.PaymentChannelStatusActive}
	require.NoError(t, db.Create(&activeChannel).Error)
	require.NoError(t, db.Create(&deletedChannel).Error)
	require.NoError(t, db.Delete(&deletedChannel).Error)

	summary, err := PurgeSoftDeletedMarketRecords(db)
	require.NoError(t, err)
	require.Equal(t, int64(1), summary.PaymentChannels)

	var channelCount int64
	require.NoError(t, db.Unscoped().Model(&models.PaymentChannel{}).Where("id = ?", "channel-deleted").Count(&channelCount).Error)
	require.Equal(t, int64(0), channelCount)
	require.NoError(t, db.Unscoped().Model(&models.PaymentChannel{}).Where("id = ?", "channel-active").Count(&channelCount).Error)
	require.Equal(t, int64(1), channelCount)
}
