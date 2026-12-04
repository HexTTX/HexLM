package services

import (
	"errors"
	"regexp"
	"slices"
	"strings"
	"time"

	"hexlm/config"
	"hexlm/database/models"
	"hexlm/internal/kit"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// OAuthIssuers lists the sign-in apps an owner can set up, in the order the console shows them.
var OAuthIssuers = []string{models.OAuthIssuerWechat, models.OAuthIssuerQQ, models.OAuthIssuerDouyin}

const (
	oauthAppSecretMaxLen   = 256
	oauthCallbackPathStart = "/api/oauth/callback/"
)

// App IDs are short platform identifiers: letters, digits, underscores and hyphens.
var oauthAppIDPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{4,100}$`)

// OAuthAppView is one issuer as the console sees it; the secret itself never leaves the server.
type OAuthAppView struct {
	Issuer     string `json:"issuer"`
	Configured bool   `json:"configured"`
	AppID      string `json:"app_id"`
	SecretSet  bool   `json:"secret_set"`
	Enabled    bool   `json:"enabled"`
	// The address to register on the platform; empty until the app is saved.
	CallbackURL string     `json:"callback_url"`
	UpdatedAt   *time.Time `json:"updated_at"`
	// BoundCount is how many identities across the owner's lines hold a key of this issuer. They
	// have to bind again if the app is replaced, so the console says so before a change.
	BoundCount int64 `json:"bound_count"`
}

// OAuthAppSecret is an enabled app with its secret, for exchanging an authorization code.
type OAuthAppSecret struct {
	Issuer string
	AppID  string
	Secret string
}

// OAuthAppService reads and saves the sign-in apps of one owner.
type OAuthAppService struct {
	db *gorm.DB
}

// NewOAuthAppService creates a sign-in app service. A DB may be injected for tests.
func NewOAuthAppService(db ...*gorm.DB) *OAuthAppService {
	return &OAuthAppService{db: selectServiceDB(db...)}
}

// ListOAuthApps returns every issuer in the fixed order, configured or not.
func (s *OAuthAppService) ListOAuthApps(userID string) ([]OAuthAppView, error) {
	var rows []models.OAuthApp
	if err := s.db.Where("user_id = ?", userID).Find(&rows).Error; err != nil {
		return nil, err
	}
	counts, err := s.OAuthBindingCounts(userID)
	if err != nil {
		return nil, err
	}
	views := make([]OAuthAppView, 0, len(OAuthIssuers))
	for _, issuer := range OAuthIssuers {
		view := OAuthAppView{Issuer: issuer}
		for i := range rows {
			if rows[i].Issuer == issuer {
				view = oauthAppView(&rows[i])
			}
		}
		view.BoundCount = counts[issuer]
		views = append(views, view)
	}
	return views, nil
}

// EnabledOAuthApp returns the owner's app of one issuer with its secret opened, or nil when the
// owner has none or switched it off.
func (s *OAuthAppService) EnabledOAuthApp(userID, issuer string) (*OAuthAppSecret, error) {
	var row models.OAuthApp
	err := s.db.Where("user_id = ? AND issuer = ?", userID, issuer).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if !row.Enabled {
		return nil, nil
	}
	secret, err := kit.DecryptBoundKey(row.AppSecret, "oauth_app", row.UserID+":"+row.Issuer, "app_secret")
	if err != nil {
		return nil, err
	}
	return &OAuthAppSecret{Issuer: row.Issuer, AppID: row.AppID, Secret: secret}, nil
}

// SaveOAuthApp creates or updates the app of one issuer. A nil or empty secret keeps the stored
// one; a new app needs a secret.
func (s *OAuthAppService) SaveOAuthApp(userID, issuer, appID string, secret *string, enabled bool) (OAuthAppView, error) {
	if !slices.Contains(OAuthIssuers, issuer) {
		return OAuthAppView{}, linePolicyInvalid("登录平台只能是微信、QQ 或抖音")
	}
	appID = strings.TrimSpace(appID)
	if !oauthAppIDPattern.MatchString(appID) {
		return OAuthAppView{}, linePolicyInvalid("AppID 须为 4 到 100 位字母、数字、下划线或连字符")
	}
	newSecret := ""
	if secret != nil {
		newSecret = strings.TrimSpace(*secret)
	}
	if len(newSecret) > oauthAppSecretMaxLen || strings.ContainsAny(newSecret, " \t\r\n") {
		return OAuthAppView{}, linePolicyInvalid("AppSecret 最长 256 位，且不能含空白")
	}

	var row models.OAuthApp
	err := s.db.Where("user_id = ? AND issuer = ?", userID, issuer).First(&row).Error
	isNew := errors.Is(err, gorm.ErrRecordNotFound)
	if err != nil && !isNew {
		return OAuthAppView{}, err
	}
	if isNew && newSecret == "" {
		return OAuthAppView{}, linePolicyInvalid("首次配置需要填写 AppSecret")
	}
	if newSecret != "" {
		encrypted, err := kit.EncryptBoundKey(newSecret, "oauth_app", userID+":"+issuer, "app_secret")
		if err != nil {
			return OAuthAppView{}, err
		}
		row.AppSecret = encrypted
	}
	row.AppID, row.Enabled, row.UpdatedBy = appID, enabled, userID
	if isNew {
		row.ID, row.UserID, row.Issuer = uuid.NewString(), userID, issuer
		err = s.db.Create(&row).Error
	} else {
		err = s.db.Save(&row).Error
	}
	if err != nil {
		return OAuthAppView{}, err
	}
	return oauthAppView(&row), nil
}

// DeleteOAuthApp clears the app of one issuer and reports whether there was one to clear;
// clearing an issuer that has none is not an error.
func (s *OAuthAppService) DeleteOAuthApp(userID, issuer string) (bool, error) {
	if !slices.Contains(OAuthIssuers, issuer) {
		return false, linePolicyInvalid("登录平台只能是微信、QQ 或抖音")
	}
	result := s.db.Where("user_id = ? AND issuer = ?", userID, issuer).Delete(&models.OAuthApp{})
	return result.RowsAffected > 0, result.Error
}

func oauthAppView(row *models.OAuthApp) OAuthAppView {
	updatedAt := row.UpdatedAt
	return OAuthAppView{
		Issuer:      row.Issuer,
		Configured:  true,
		AppID:       row.AppID,
		SecretSet:   row.AppSecret != "",
		Enabled:     row.Enabled,
		CallbackURL: OAuthCallbackURL(row.Issuer),
		UpdatedAt:   &updatedAt,
	}
}

// OAuthCallbackURL is the fixed callback of one issuer. It carries no row ID, so deleting and
// setting an app up again keeps the address registered on the platform; the state parameter finds
// the ticket and the app. It is absolute when the public base URL is configured; otherwise it is a
// path, which the console prefixes with its own origin and terminals cannot use.
func OAuthCallbackURL(issuer string) string {
	return strings.TrimRight(config.GetAppPublicBaseURL(), "/") + oauthCallbackPathStart + issuer
}
