package oauthlogin

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"

	"hexlm/database/models"
	"hexlm/internal/services"
)

// maxProviderBody bounds how much of a provider answer is read.
const maxProviderBody = 64 << 10

// ErrExchangeRefused reports that the provider did not trade the code for an ID.
var ErrExchangeRefused = errors.New("provider refused the authorization code")

// Exchanger trades an authorization code for the person's ID on the provider's platform.
type Exchanger interface {
	Exchange(ctx context.Context, app services.OAuthAppSecret, code, redirectURI string) (string, error)
}

// Endpoints are the provider addresses the exchange calls. They are fixed; tests point them at a
// local server.
type Endpoints struct {
	WechatToken string
	QQToken     string
	QQMe        string
	DouyinToken string
}

// DefaultEndpoints are the public token endpoints of the three platforms.
var DefaultEndpoints = Endpoints{ // #nosec G101 -- public endpoint addresses, not credentials
	WechatToken: "https://api.weixin.qq.com/sns/oauth2/access_token",
	QQToken:     "https://graph.qq.com/oauth2.0/token",
	QQMe:        "https://graph.qq.com/oauth2.0/me",
	DouyinToken: "https://open.douyin.com/oauth/access_token/",
}

// HTTPExchanger calls the providers over HTTPS.
type HTTPExchanger struct {
	Client    *http.Client
	Endpoints Endpoints
}

// NewHTTPExchanger calls the public endpoints through the client that refuses private addresses.
func NewHTTPExchanger() *HTTPExchanger {
	return &HTTPExchanger{Client: services.NewSafeSystemDeliveryHTTPClient(), Endpoints: DefaultEndpoints}
}

// Exchange implements Exchanger.
func (e *HTTPExchanger) Exchange(ctx context.Context, app services.OAuthAppSecret, code, redirectURI string) (string, error) {
	switch app.Issuer {
	case models.OAuthIssuerWechat:
		return e.wechat(ctx, app, code)
	case models.OAuthIssuerQQ:
		return e.qq(ctx, app, code, redirectURI)
	case models.OAuthIssuerDouyin:
		return e.douyin(ctx, app, code)
	}
	return "", fmt.Errorf("%w: unknown issuer %q", ErrExchangeRefused, app.Issuer)
}

func (e *HTTPExchanger) getJSON(ctx context.Context, endpoint string, query url.Values, dest any) error {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint+"?"+query.Encode(), nil)
	if err != nil {
		return err
	}
	return e.do(request, dest)
}

func (e *HTTPExchanger) do(request *http.Request, dest any) error {
	response, err := e.Client.Do(request)
	if err != nil {
		return err
	}
	defer func() { _ = response.Body.Close() }()
	body, err := io.ReadAll(io.LimitReader(response.Body, maxProviderBody))
	if err != nil {
		return err
	}
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("%w: HTTP %d", ErrExchangeRefused, response.StatusCode)
	}
	if err := json.Unmarshal(body, dest); err != nil {
		return fmt.Errorf("%w: unreadable answer", ErrExchangeRefused)
	}
	return nil
}

// wechat trades the code of a website app's QR login; the answer names the openid directly.
func (e *HTTPExchanger) wechat(ctx context.Context, app services.OAuthAppSecret, code string) (string, error) {
	var answer struct {
		OpenID  string `json:"openid"`
		ErrCode int    `json:"errcode"`
		ErrMsg  string `json:"errmsg"`
	}
	query := url.Values{"appid": {app.AppID}, "secret": {app.Secret}, "code": {code}, "grant_type": {"authorization_code"}}
	if err := e.getJSON(ctx, e.Endpoints.WechatToken, query, &answer); err != nil {
		return "", err
	}
	if answer.ErrCode != 0 || answer.OpenID == "" {
		return "", fmt.Errorf("%w: wechat %d %s", ErrExchangeRefused, answer.ErrCode, answer.ErrMsg)
	}
	return answer.OpenID, nil
}

// qq trades the code for a token, then asks who the token belongs to.
func (e *HTTPExchanger) qq(ctx context.Context, app services.OAuthAppSecret, code, redirectURI string) (string, error) {
	var token struct {
		AccessToken string `json:"access_token"`
		Error       int    `json:"error"`
		Description string `json:"error_description"`
	}
	query := url.Values{
		"grant_type": {"authorization_code"}, "client_id": {app.AppID}, "client_secret": {app.Secret},
		"code": {code}, "redirect_uri": {redirectURI}, "fmt": {"json"},
	}
	if err := e.getJSON(ctx, e.Endpoints.QQToken, query, &token); err != nil {
		return "", err
	}
	if token.Error != 0 || token.AccessToken == "" {
		return "", fmt.Errorf("%w: qq %d %s", ErrExchangeRefused, token.Error, token.Description)
	}
	var me struct {
		ClientID    string `json:"client_id"`
		OpenID      string `json:"openid"`
		Error       int    `json:"error"`
		Description string `json:"error_description"`
	}
	if err := e.getJSON(ctx, e.Endpoints.QQMe, url.Values{"access_token": {token.AccessToken}, "fmt": {"json"}}, &me); err != nil {
		return "", err
	}
	// A token another app obtained must not sign anyone in here.
	if me.Error != 0 || me.OpenID == "" || me.ClientID != app.AppID {
		return "", fmt.Errorf("%w: qq me %d %s", ErrExchangeRefused, me.Error, me.Description)
	}
	return me.OpenID, nil
}

// douyin trades the code in one call whose answer carries the open_id.
func (e *HTTPExchanger) douyin(ctx context.Context, app services.OAuthAppSecret, code string) (string, error) {
	body, err := json.Marshal(map[string]string{
		"grant_type": "authorization_code", "client_key": app.AppID, "client_secret": app.Secret, "code": code,
	})
	if err != nil {
		return "", err
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, e.Endpoints.DouyinToken, bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	request.Header.Set("Content-Type", "application/json")
	var answer struct {
		Data struct {
			OpenID      string `json:"open_id"`
			ErrorCode   int    `json:"error_code"`
			Description string `json:"description"`
		} `json:"data"`
	}
	if err := e.do(request, &answer); err != nil {
		return "", err
	}
	if answer.Data.ErrorCode != 0 || strings.TrimSpace(answer.Data.OpenID) == "" {
		return "", fmt.Errorf("%w: douyin %d %s", ErrExchangeRefused, answer.Data.ErrorCode, answer.Data.Description)
	}
	return answer.Data.OpenID, nil
}
