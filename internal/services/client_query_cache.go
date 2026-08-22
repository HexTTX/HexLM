package services

import (
	"context"
	"fmt"

	"go.uber.org/zap"

	"hexlm/database/models"
	"hexlm/internal/kit"
)

func invalidateClientQueryAccountCache(appID, username string) {
	if kit.GlobalCache == nil || appID == "" || username == "" {
		return
	}
	if err := kit.GlobalCache.Delete(context.Background(), fmt.Sprintf("account:%s:%s", appID, username)); err != nil && kit.Logger != nil {
		kit.Logger.Warn("cache invalidation failed", zap.String("key", "account:"+appID+":"+username), zap.Error(err))
	}
}

func invalidateClientQueryAccountCaches(users []models.LicenseUser) {
	for i := range users {
		invalidateClientQueryAccountCache(users[i].AppID, users[i].Username)
	}
}

func invalidateClientQueryCardCache(appID, code string) {
	if kit.GlobalCache == nil || appID == "" || code == "" {
		return
	}
	if err := kit.GlobalCache.Delete(context.Background(), fmt.Sprintf("card:%s:%s", appID, code)); err != nil && kit.Logger != nil {
		kit.Logger.Warn("cache invalidation failed", zap.String("key", "card:"+appID+":"+code), zap.Error(err))
	}
}

func invalidateClientQueryCardCaches(cards []models.Card) {
	for i := range cards {
		invalidateClientQueryCardCache(cards[i].AppID, cards[i].Code)
	}
}
