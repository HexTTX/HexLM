/******************************************************************************
 *  File: database/core/cloud_config_cache.go
 *  Description: Core database for cloud / configuration, exposing InvalidateCloudConfigs
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-05-27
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
