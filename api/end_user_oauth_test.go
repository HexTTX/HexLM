package api

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"hexlm/database/models"
	"hexlm/internal/services"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

// pureOAuthUser creates an identity that signed up by scanning, with a key of each issuer given.
func pureOAuthUser(t *testing.T, db *gorm.DB, appID string, issuers ...string) string {
	t.Helper()
	identities := services.NewIdentityService(db)
	identity, err := identities.CreateEndUser(services.CreateEndUserInput{AppID: appID, Mode: models.EndUserModeOAuthID, Now: time.Now()})
	require.NoError(t, err)
	app := models.App{AppID: appID, UserID: endUserTestOwner}
	for _, issuer := range issuers {
		require.NoError(t, identities.BindOAuth(services.BindOAuthInput{
			App: &app, EndUserID: identity.EndUser.EndUserID, Issuer: issuer, Subject: issuer + "-" + identity.EndUser.EndUserID, Now: time.Now(),
		}))
	}
	return identity.EndUser.EndUserID
}

func TestOwnersSeeKeysSetAnAccountAndUnbindAllButTheLastWayIn(t *testing.T) {
	db := setupEndUserAPITest(t)
	id := pureOAuthUser(t, db, "end-user-line", models.OAuthIssuerWechat, models.OAuthIssuerQQ)
	unbind := func(issuer, owner string) *httptest.ResponseRecorder {
		return callEndUserAPI(t, UnbindEndUserOAuth, http.MethodPost, "/unbind-oauth", id, owner, map[string]any{"issuer": issuer})
	}
	setAccount := func(name string) *httptest.ResponseRecorder {
		return callEndUserAPI(t, SetEndUserAccount, http.MethodPost, "/set-account", id, endUserTestOwner, map[string]any{"user_name": name, "password": "Correct-Horse-9"})
	}

	profile := decodeJSONBody(t, callEndUserAPI(t, GetEndUser, http.MethodGet, "/license/users/"+id, id, endUserTestOwner, nil))
	keys := profile["oauth_bindings"].([]any)
	require.Len(t, keys, 2)
	require.Equal(t, models.OAuthIssuerWechat, keys[0].(map[string]any)["issuer"])
	require.NotContains(t, profile, "subject_id")
	list := decodeJSONBody(t, callEndUserAPI(t, GetEndUsers, http.MethodGet, "/license/users?app_id=end-user-line", "", endUserTestOwner, nil))
	require.Len(t, list["items"].([]any)[0].(map[string]any)["oauth_bindings"], 2, "the list rows carry the keys for the row menu")

	require.Equal(t, http.StatusBadRequest, unbind("github", endUserTestOwner).Code)
	require.Equal(t, http.StatusForbidden, unbind(models.OAuthIssuerQQ, "someone-else").Code)
	require.Equal(t, http.StatusNotFound, unbind(models.OAuthIssuerDouyin, endUserTestOwner).Code)
	require.Equal(t, http.StatusOK, unbind(models.OAuthIssuerQQ, endUserTestOwner).Code)
	last := unbind(models.OAuthIssuerWechat, endUserTestOwner)
	require.Equal(t, http.StatusConflict, last.Code)
	require.Equal(t, "这是他唯一的登录方式，先设置账密再解绑", decodeJSONBody(t, last)["error"])

	require.NoError(t, db.Model(&models.App{}).Where("app_id = ?", "end-user-line").Update("login_mode", "card").Error)
	closed := setAccount("alice")
	require.Equal(t, http.StatusConflict, closed.Code, "a card-only line takes no account sign-ins")
	require.Equal(t, "这条线没开账密登录", decodeJSONBody(t, closed)["error"])
	require.Equal(t, false, decodeJSONBody(t, callEndUserAPI(t, GetEndUser, http.MethodGet, "/license/users/"+id, id, endUserTestOwner, nil))["account_login_open"])
	require.NoError(t, db.Model(&models.App{}).Where("app_id = ?", "end-user-line").Update("login_mode", "account").Error)
	require.Equal(t, true, decodeJSONBody(t, callEndUserAPI(t, GetEndUser, http.MethodGet, "/license/users/"+id, id, endUserTestOwner, nil))["account_login_open"])
	require.Equal(t, http.StatusBadRequest, setAccount("has space").Code)
	require.Equal(t, http.StatusOK, setAccount("alice").Code)
	require.Equal(t, http.StatusConflict, setAccount("alice-2").Code, "an account identity has its own credential already")
	require.Equal(t, http.StatusOK, unbind(models.OAuthIssuerWechat, endUserTestOwner).Code, "the account is a way in")

	profile = decodeJSONBody(t, callEndUserAPI(t, GetEndUser, http.MethodGet, "/license/users/"+id, id, endUserTestOwner, nil))
	require.Equal(t, models.EndUserModeAccount, profile["mode"])
	require.Equal(t, "alice", profile["user_name"])
	require.Empty(t, profile["oauth_bindings"])

	var actions []string
	require.NoError(t, db.Model(&models.OperationLog{}).Where("module = ? AND target_id = ?", endUserAuditModule, id).Order("created_at").Pluck("action", &actions).Error)
	require.Equal(t, []string{"unbind_oauth", "set_account", "unbind_oauth"}, actions)
}

func TestAgentsUnbindAndSetAccountsOnlyWithTheOwnersGrant(t *testing.T) {
	env := setupAgentPortalUserAPITest(t)
	require.NoError(t, env.db.Model(&models.App{}).Where("app_id = ?", "end-user-line").Update("login_mode", "account").Error)
	pure := pureOAuthUser(t, env.db, "end-user-line", models.OAuthIssuerWechat, models.OAuthIssuerQQ)
	now := time.Now()
	require.NoError(t, env.db.Create(&models.RedeemCode{
		RedeemCodeID: "card-pure", PurchaseID: "agent-trial", AppID: "end-user-line", CodeHash: "hash-card-pure", Kind: models.RedeemCodeKindTrial,
		CreatedAt: now.Add(-time.Hour), ExpiresAt: now.Add(time.Hour), RedeemedByEndUserID: &pure, RedeemedAt: &now,
	}).Error)
	rivalKey := pureOAuthUser(t, env.db, "end-user-line", models.OAuthIssuerWechat, models.OAuthIssuerQQ)
	unbind := func(id string) *httptest.ResponseRecorder {
		return env.call(t, UnbindAgentEndUserOAuth, http.MethodPost, "/unbind-oauth", id, map[string]any{"issuer": models.OAuthIssuerQQ})
	}
	setAccount := func(id string) *httptest.ResponseRecorder {
		return env.call(t, SetAgentEndUserAccount, http.MethodPost, "/set-account", id, map[string]any{"user_name": "pure-user", "password": "Correct-Horse-9"})
	}

	require.Equal(t, http.StatusForbidden, unbind(pure).Code)
	require.Equal(t, http.StatusForbidden, setAccount(pure).Code)
	env.agent.GrantedCfg = models.StringArray{models.AgentGrantOAuthUnbind}
	require.Equal(t, http.StatusForbidden, setAccount(pure).Code, "setting an account goes with the password grant")
	require.Equal(t, http.StatusNotFound, unbind(rivalKey).Code, "someone he did not bring stays out of reach")
	require.Equal(t, http.StatusOK, unbind(pure).Code)
	env.agent.GrantedCfg = models.StringArray{models.AgentGrantUserPwdReset}
	require.Equal(t, http.StatusOK, setAccount(pure).Code)

	var audit models.OperationLog
	require.NoError(t, env.db.Where("action = ? AND target_id = ?", "set_account", pure).Take(&audit).Error)
	require.Equal(t, env.agent.AgentID, audit.UserID, "the agent is the operator")
}

func TestTheCallbackPageAnswersEvenForUnknownIssuersAndStates(t *testing.T) {
	setupEndUserAPITest(t)
	for _, path := range []string{"/api/oauth/callback/github?code=x&state=y", "/api/oauth/callback/wechat?code=x&state=unknown"} {
		recorder := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(recorder)
		c.Request = httptest.NewRequest(http.MethodGet, path, nil)
		parsed, err := url.Parse(path)
		require.NoError(t, err)
		c.Params = gin.Params{{Key: "issuer", Value: strings.TrimPrefix(parsed.Path, "/api/oauth/callback/")}}
		OAuthCallback(c)
		require.Equal(t, http.StatusOK, recorder.Code)
		require.Contains(t, recorder.Body.String(), "这次授权已失效")
		require.Equal(t, "no-referrer", recorder.Header().Get("Referrer-Policy"))
	}
}
