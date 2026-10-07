package services

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"hexlm/internal/kit"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/require"
)

func TestTicketsAreSharedSealedAcrossInstances(t *testing.T) {
	db, funcs, sts := setupFuncTest(t)
	server := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{Addr: server.Addr()})
	t.Cleanup(func() { _ = client.Close() })
	backend := kit.NewSharedBackend(kit.SharedOptions{Client: client, Shape: "multi"})
	t.Cleanup(backend.Close)
	previousShared, previousCache := kit.Shared(), kit.GlobalCacheManager()
	kit.SetShared(backend)
	kit.SetGlobalCacheManager(kit.NewSharedCacheManager(backend))
	t.Cleanup(func() {
		kit.SetShared(previousShared)
		kit.SetGlobalCacheManager(previousCache)
	})

	now := time.Now()
	saveTestAccount(t, funcs, now)
	_, err := funcs.CreateFunction(funcTestLine, FuncInput{FunctionID: "render-pdf", Region: "cn-hangzhou", FunctionName: "render_pdf"}, now)
	require.NoError(t, err)

	// Two instances asking at once trade only once between them.
	other := NewFuncService(db)
	tickets := make([]*FuncTicket, 2)
	var wg sync.WaitGroup
	for i, service := range []*FuncService{funcs, other} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ticket, err := service.Ticket(context.Background(), funcTestLine, "render-pdf", allHeld, now)
			require.NoError(t, err)
			tickets[i] = ticket
		}()
	}
	wg.Wait()
	require.Equal(t, 1, sts.CallCount())
	require.Equal(t, tickets[0].Credential, tickets[1].Credential)

	// What sits in Redis is sealed.
	keys := server.Keys()
	stored := ""
	for _, key := range keys {
		if strings.HasPrefix(key, kit.SharedKeyPrefix) && strings.Contains(key, "ft:") && !strings.HasSuffix(key, ":lock") {
			stored, _ = server.Get(key)
		}
	}
	require.NotEmpty(t, stored, "the credential is kept in Redis: %v", keys)
	require.NotContains(t, stored, tickets[0].Credential.AccessKeySecret)
	require.NotContains(t, stored, tickets[0].Credential.SecurityToken)

	// A third instance started later reuses it too.
	_, err = NewFuncService(db).Ticket(context.Background(), funcTestLine, "render-pdf", allHeld, now.Add(time.Minute))
	require.NoError(t, err)
	require.Equal(t, 1, sts.CallCount())
}
