package services

import (
	"context"
	"fmt"

	"hexlm/database/models"
	"hexlm/internal/kit"
)

func invalidateClientQueryAccountCache(appID, username string) {
	if kit.GlobalCache == nil || appID == "" || username == "" {
		return
	}
	_ = kit.GlobalCache.Delete(context.Background(), fmt.Sprintf("account:%s:%s", appID, username))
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
	_ = kit.GlobalCache.Delete(context.Background(), fmt.Sprintf("card:%s:%s", appID, code))
}

func invalidateClientQueryCardCaches(cards []models.Card) {
	for i := range cards {
		invalidateClientQueryCardCache(cards[i].AppID, cards[i].Code)
	}
}
