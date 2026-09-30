package oauthlogin

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"hexlm/internal/kit"

	"github.com/stretchr/testify/require"
)

type mapCache struct {
	mu     sync.Mutex
	values map[string]string
}

func (c *mapCache) SetNX(_ context.Context, key string, value any, _ time.Duration) (bool, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if _, ok := c.values[key]; ok {
		return false, nil
	}
	c.values[key] = value.(string)
	return true, nil
}

func (c *mapCache) Set(_ context.Context, key string, value any, _ time.Duration) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.values[key] = value.(string)
	return nil
}

func (c *mapCache) Get(_ context.Context, key string, dest any) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	value, ok := c.values[key]
	if !ok {
		return kit.ErrCacheMiss
	}
	*dest.(*string) = value
	return nil
}

func (c *mapCache) Delete(_ context.Context, key string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.values, key)
	return nil
}

func TestTicketsLiveForTheWindowAndSettleOnce(t *testing.T) {
	cache := &mapCache{values: map[string]string{}}
	tickets := &Tickets{cache: func() Cache { return cache }, window: func() time.Duration { return 5 * time.Minute }}
	ctx, now := context.Background(), time.Now()

	ticket, err := tickets.Issue(ctx, Ticket{AppID: "line", Issuer: "wechat", Purpose: PurposeLogin, DeviceID: "pc-1"}, now)
	require.NoError(t, err)
	require.Len(t, ticket.ID, 32)
	require.Len(t, ticket.State, 32)
	require.Equal(t, StatusPending, ticket.Status)

	found, err := tickets.ByState(ctx, ticket.State, now)
	require.NoError(t, err)
	require.Equal(t, ticket.ID, found.ID)
	require.NoError(t, tickets.Settle(ctx, found, "openid", "", now))
	require.NoError(t, tickets.Settle(ctx, found, "", ReasonDenied, now), "a second outcome is ignored")
	loaded, err := tickets.Load(ctx, ticket.ID, now)
	require.NoError(t, err)
	require.Equal(t, StatusAuthorized, loaded.Status)
	require.Equal(t, "openid", loaded.Subject)

	gone, err := tickets.Load(ctx, ticket.ID, now.Add(5*time.Minute))
	require.NoError(t, err)
	require.Nil(t, gone, "past the window the ticket is gone even if the cache kept it")

	done, claimed, err := tickets.Claim(ctx, ticket.ID)
	require.NoError(t, err)
	require.True(t, claimed)
	_, again, err := tickets.Claim(ctx, ticket.ID)
	require.NoError(t, err)
	require.False(t, again, "one poll finishes a ticket at a time")
	done()
	_, again, err = tickets.Claim(ctx, ticket.ID)
	require.NoError(t, err)
	require.True(t, again, "a released claim can be taken again")

	tickets.Consume(ctx, loaded)
	missing, err := tickets.ByState(ctx, ticket.State, now)
	require.NoError(t, err)
	require.Nil(t, missing)

	down := &Tickets{cache: func() Cache { return nil }, window: func() time.Duration { return time.Minute }}
	_, err = down.Issue(ctx, Ticket{}, now)
	require.ErrorIs(t, err, ErrTicketsDown)
}

func TestThePageSaysOnlyThisStepAndLetsNothingRun(t *testing.T) {
	for _, tc := range []struct {
		page          Page
		title, phrase string
	}{
		{Page{Result: ResultDone, AppName: "Line"}, "授权完成", "请回到「Line」继续，这个页面可以关掉了。"},
		{Page{Result: ResultDenied, AppName: "Line"}, "没有完成授权", "你取消了授权，请回到「Line」重新发起。"},
		{Page{Result: ResultExpired}, "没有完成授权", "这次授权已失效，请回到软件重新发起。"},
		{Page{Result: ResultFailed, AppName: "Line"}, "没有完成授权", "换取身份失败，请稍后回到「Line」重新发起。"},
	} {
		recorder := httptest.NewRecorder()
		WritePage(recorder, tc.page)
		body := recorder.Body.String()
		require.Contains(t, body, "<title>"+tc.title+"</title>")
		require.Contains(t, body, tc.phrase)
		require.NotContains(t, body, "<script")
		header := recorder.Header()
		require.Equal(t, "no-store", header.Get("Cache-Control"))
		require.Equal(t, "no-referrer", header.Get("Referrer-Policy"))

		// The policy's hash must be that of the style the page carries, or the page renders bare.
		start, end := strings.Index(body, "<style>")+len("<style>"), strings.Index(body, "</style>")
		sum := sha256.Sum256([]byte(body[start:end]))
		require.Contains(t, header.Get("Content-Security-Policy"), "style-src 'sha256-"+base64.StdEncoding.EncodeToString(sum[:])+"'")
		require.Contains(t, header.Get("Content-Security-Policy"), "default-src 'none'")
	}

	recorder := httptest.NewRecorder()
	WritePage(recorder, Page{Result: ResultDone, AppName: `<b onclick="x">Line</b>`})
	require.NotContains(t, recorder.Body.String(), `<b onclick`, "the software's name is text, not markup")
}
