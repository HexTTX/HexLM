package core

import (
	"time"
)

const (
	CloudConfigCachePrefix = "cloud:config:"
	CloudConfigCacheTTL    = 10 * time.Minute
)

// InvalidateCloudConfigs 使云配置缓存失效
func InvalidateCloudConfigs(appID string) {
	if Cache != nil {
		cacheDeleteBestEffort(CloudConfigCachePrefix+appID, "cloud_config")
	}
}
