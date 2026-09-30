package oauthlogin

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"hexlm/database/models"
	"hexlm/internal/services"

	"github.com/stretchr/testify/require"
)

// providerStub answers the three token endpoints the way the platforms document them.
func providerStub(t *testing.T) *HTTPExchanger {
	mux := http.NewServeMux()
	mux.HandleFunc("/wechat", func(w http.ResponseWriter, r *http.Request) {
		query := r.URL.Query()
		if query.Get("appid") != "wx-app" || query.Get("secret") != "wx-secret" || query.Get("grant_type") != "authorization_code" {
			_, _ = io.WriteString(w, `{"errcode":40125,"errmsg":"invalid appsecret"}`)
			return
		}
		if query.Get("code") != "good" {
			_, _ = io.WriteString(w, `{"errcode":40029,"errmsg":"invalid code"}`)
			return
		}
		_, _ = io.WriteString(w, `{"access_token":"t","expires_in":7200,"openid":"wx-openid","scope":"snsapi_login"}`)
	})
	mux.HandleFunc("/qq/token", func(w http.ResponseWriter, r *http.Request) {
		query := r.URL.Query()
		if query.Get("code") != "good" || query.Get("client_secret") != "qq-secret" || query.Get("redirect_uri") != "https://hexlm.example/api/oauth/callback/qq" {
			_, _ = io.WriteString(w, `{"error":100019,"error_description":"code to access token error"}`)
			return
		}
		_, _ = io.WriteString(w, `{"access_token":"qq-token-`+query.Get("client_id")+`","expires_in":"7776000"}`)
	})
	mux.HandleFunc("/qq/me", func(w http.ResponseWriter, r *http.Request) {
		clientID := r.URL.Query().Get("access_token")[len("qq-token-"):]
		if r.URL.Query().Get("fmt") != "json" {
			t.Errorf("qq me asked without fmt=json")
		}
		// The token is always minted for the real app, so a client_id check catches a foreign one.
		_, _ = io.WriteString(w, `{"client_id":"qq-app","openid":"qq-openid-for-`+clientID+`"}`)
	})
	mux.HandleFunc("/douyin", func(w http.ResponseWriter, r *http.Request) {
		var body map[string]string
		require.NoError(t, json.NewDecoder(r.Body).Decode(&body))
		require.Equal(t, "application/json", r.Header.Get("Content-Type"))
		if body["code"] != "good" || body["client_key"] != "dy-app" {
			_, _ = io.WriteString(w, `{"data":{"error_code":10008,"description":"invalid code"},"message":"error"}`)
			return
		}
		_, _ = io.WriteString(w, `{"data":{"access_token":"t","open_id":"dy-openid","error_code":0,"description":""},"message":"success"}`)
	})
	mux.HandleFunc("/down", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusBadGateway) })
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	return &HTTPExchanger{Client: server.Client(), Endpoints: Endpoints{
		WechatToken: server.URL + "/wechat", QQToken: server.URL + "/qq/token", QQMe: server.URL + "/qq/me", DouyinToken: server.URL + "/douyin",
	}}
}

func TestExchangeTradesACodeForTheOpenIDOfEachPlatform(t *testing.T) {
	exchanger := providerStub(t)
	ctx := context.Background()

	subject, err := exchanger.Exchange(ctx, services.OAuthAppSecret{Issuer: models.OAuthIssuerWechat, AppID: "wx-app", Secret: "wx-secret"}, "good", "")
	require.NoError(t, err)
	require.Equal(t, "wx-openid", subject)
	_, err = exchanger.Exchange(ctx, services.OAuthAppSecret{Issuer: models.OAuthIssuerWechat, AppID: "wx-app", Secret: "wx-secret"}, "bad", "")
	require.ErrorIs(t, err, ErrExchangeRefused)

	qq := services.OAuthAppSecret{Issuer: models.OAuthIssuerQQ, AppID: "qq-app", Secret: "qq-secret"}
	subject, err = exchanger.Exchange(ctx, qq, "good", "https://hexlm.example/api/oauth/callback/qq")
	require.NoError(t, err)
	require.Equal(t, "qq-openid-for-qq-app", subject)
	_, err = exchanger.Exchange(ctx, qq, "good", "https://elsewhere.example/cb")
	require.ErrorIs(t, err, ErrExchangeRefused, "QQ checks the redirect the code was issued for")
	_, err = exchanger.Exchange(ctx, services.OAuthAppSecret{Issuer: models.OAuthIssuerQQ, AppID: "other-app", Secret: "qq-secret"}, "good", "https://hexlm.example/api/oauth/callback/qq")
	require.ErrorIs(t, err, ErrExchangeRefused, "a token that belongs to another app signs nobody in")

	subject, err = exchanger.Exchange(ctx, services.OAuthAppSecret{Issuer: models.OAuthIssuerDouyin, AppID: "dy-app", Secret: "dy-secret"}, "good", "")
	require.NoError(t, err)
	require.Equal(t, "dy-openid", subject)
	_, err = exchanger.Exchange(ctx, services.OAuthAppSecret{Issuer: models.OAuthIssuerDouyin, AppID: "dy-app", Secret: "dy-secret"}, "bad", "")
	require.ErrorIs(t, err, ErrExchangeRefused)

	exchanger.Endpoints.WechatToken = exchanger.Endpoints.WechatToken[:len(exchanger.Endpoints.WechatToken)-len("/wechat")] + "/down"
	_, err = exchanger.Exchange(ctx, services.OAuthAppSecret{Issuer: models.OAuthIssuerWechat, AppID: "wx-app", Secret: "wx-secret"}, "good", "")
	require.ErrorIs(t, err, ErrExchangeRefused, "an HTTP failure is a refusal")
	_, err = exchanger.Exchange(ctx, services.OAuthAppSecret{Issuer: "github"}, "good", "")
	require.True(t, errors.Is(err, ErrExchangeRefused))
}

func TestTheDefaultExchangerOnlyCallsTheFixedHTTPSEndpoints(t *testing.T) {
	exchanger := NewHTTPExchanger()
	for _, endpoint := range []string{exchanger.Endpoints.WechatToken, exchanger.Endpoints.QQToken, exchanger.Endpoints.QQMe, exchanger.Endpoints.DouyinToken} {
		require.Regexp(t, `^https://(api\.weixin\.qq\.com|graph\.qq\.com|open\.douyin\.com)/`, endpoint)
	}
	// The guarded client refuses anything that is not a public HTTPS host.
	_, err := exchanger.Client.Get("http://127.0.0.1:1/")
	require.Error(t, err)
}
