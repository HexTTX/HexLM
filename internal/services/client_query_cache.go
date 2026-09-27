/******************************************************************************
 *  File: internal/services/client_query_cache.go
 *  Description: Business service for client / query, with helper functions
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

package services

import (
	"context"
	"fmt"
	"time"

	"go.uber.org/zap"

	"hexlm/database/models"
	"hexlm/internal/kit"
)

const clientQueryCacheInvalidationTimeout = 2 * time.Second

func clientQueryCacheInvalidationContext() (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), clientQueryCacheInvalidationTimeout)
}

func invalidateClientQueryAccountCache(appID, username string) {
	cache := kit.GlobalCacheManager()
	if cache == nil || appID == "" || username == "" {
		return
	}
	ctx, cancel := clientQueryCacheInvalidationContext()
	defer cancel()
	if err := cache.Delete(ctx, fmt.Sprintf("account:%s:%s", appID, username)); err != nil && kit.Logger != nil {
		kit.Logger.Warn("cache invalidation failed", zap.String("key", "account:"+appID+":"+username), zap.Error(err))
	}
}

func invalidateClientQueryAccountCaches(users []models.LicenseUser) {
	for i := range users {
		invalidateClientQueryAccountCache(users[i].AppID, users[i].Username)
	}
}

func invalidateClientQueryCardCache(appID, code string) {
	cache := kit.GlobalCacheManager()
	if cache == nil || appID == "" || code == "" {
		return
	}
	ctx, cancel := clientQueryCacheInvalidationContext()
	defer cancel()
	if err := cache.Delete(ctx, fmt.Sprintf("card:%s:%s", appID, code)); err != nil && kit.Logger != nil {
		kit.Logger.Warn("cache invalidation failed", zap.String("key", "card:"+appID+":"+code), zap.Error(err))
	}
}

func invalidateClientQueryCardCaches(cards []models.Card) {
	for i := range cards {
		invalidateClientQueryCardCache(cards[i].AppID, cards[i].Code)
	}
}
