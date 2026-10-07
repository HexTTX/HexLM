package services

import (
	"context"
	"errors"
	"strings"
	"sync"
	"time"
	"unicode"

	"hexlm/database/models"
	"hexlm/internal/kit"
	"hexlm/internal/oidc"

	"gorm.io/gorm"
)

// Errors of an organization's identity source.
var (
	ErrOrgProviderNotFound = errors.New("organization has no identity source")
	ErrOrgProviderInvalid  = errors.New("identity source is incomplete or malformed")
	// ErrOrgProviderUnreachable means the provider's discovery could not be read, or did not check
	// out; the wrapped error says which.
	ErrOrgProviderUnreachable = errors.New("identity source discovery failed")
)

const (
	maxOrgProviderField  = 255
	maxOrgProviderSecret = 512
)

var (
	oidcClientMu sync.Mutex
	oidcClient   *oidc.Client
)

// OIDCClient is the process-wide OpenID Connect client. It goes out through the client that
// refuses private addresses and redirects (OutboundURL), so an issuer cannot point it inside.
func OIDCClient() *oidc.Client {
	oidcClientMu.Lock()
	defer oidcClientMu.Unlock()
	if oidcClient == nil {
		oidcClient = oidc.NewClient(NewSafeSystemDeliveryHTTPClient())
	}
	return oidcClient
}

// UseOIDCClient replaces the process-wide client and returns what puts the old one back; tests
// point it at a local provider.
func UseOIDCClient(client *oidc.Client) func() {
	oidcClientMu.Lock()
	previous := oidcClient
	oidcClient = client
	oidcClientMu.Unlock()
	return func() {
		oidcClientMu.Lock()
		oidcClient = previous
		oidcClientMu.Unlock()
	}
}

// OrgProviderInput is what the owner fills in. An empty secret keeps the one already saved.
type OrgProviderInput struct {
	IssuerURL    string
	ClientID     string
	ClientSecret string
}

// OrgProviderView is the identity source as the console shows it: never the secret, and with the
// callback address to register at the provider. The provider ID and the authorization endpoint
// go into the client's deployment.
type OrgProviderView struct {
	ProviderID            string    `json:"provider_id"`
	Kind                  string    `json:"kind"`
	IssuerURL             string    `json:"issuer_url"`
	ClientID              string    `json:"client_id"`
	AuthorizationEndpoint string    `json:"authorization_endpoint"`
	CallbackURL           string    `json:"callback_url"`
	UpdatedAt             time.Time `json:"updated_at"`
}

func orgProviderView(row *models.OrgProvider) *OrgProviderView {
	return &OrgProviderView{
		ProviderID: row.ProviderID, Kind: row.Kind, IssuerURL: row.IssuerURL, ClientID: row.ClientID,
		AuthorizationEndpoint: row.AuthorizationEndpoint, CallbackURL: OAuthCallbackURL(row.ProviderID), UpdatedAt: row.UpdatedAt,
	}
}

func plainField(value string, max int) (string, bool) {
	value = strings.TrimSpace(value)
	if value == "" || len(value) > max || strings.IndexFunc(value, unicode.IsSpace) >= 0 {
		return "", false
	}
	return value, true
}

// Provider returns the organization's identity source, or nil when it has none.
func (s *OrganizationService) Provider(appID, orgID string) (*OrgProviderView, error) {
	if _, err := s.Get(appID, orgID); err != nil {
		return nil, err
	}
	var row models.OrgProvider
	err := s.db.Where("organization_id = ?", orgID).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return orgProviderView(&row), nil
}

// SaveProvider sets the identity source of a per-user organization. The discovery is read fresh
// first, so an address that does not answer as an OpenID provider is never saved; the
// authorization endpoint it names is kept to show what the client deployment needs.
func (s *OrganizationService) SaveProvider(ctx context.Context, appID, orgID string, in OrgProviderInput, by string, now time.Time) (*OrgProviderView, error) {
	org, err := s.Get(appID, orgID)
	if err != nil {
		return nil, err
	}
	if !PerUser(org) {
		return nil, ErrOrganizationNotPerUser
	}
	issuer, err := oidc.NormalizeIssuer(in.IssuerURL)
	if err != nil || len(issuer) > maxOrgProviderField {
		return nil, ErrOrgProviderInvalid
	}
	clientID, ok := plainField(in.ClientID, maxOrgProviderField)
	if !ok {
		return nil, ErrOrgProviderInvalid
	}
	var existing models.OrgProvider
	err = s.db.Where("organization_id = ?", orgID).Take(&existing).Error
	found := err == nil
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
	}
	secret := existing.ClientSecret
	if strings.TrimSpace(in.ClientSecret) != "" || !found {
		plain, ok := plainField(in.ClientSecret, maxOrgProviderSecret)
		if !ok {
			return nil, ErrOrgProviderInvalid
		}
		if secret, err = kit.EncryptKey(plain); err != nil {
			return nil, err
		}
	}
	doc, err := OIDCClient().Discover(ctx, issuer, true)
	if err != nil {
		return nil, errors.Join(ErrOrgProviderUnreachable, err)
	}
	row := existing
	if !found {
		row = models.OrgProvider{
			ProviderID: models.OrgProviderIDPrefix + kit.NewProtocolID("")[:14], OrganizationID: orgID, AppID: appID,
			Kind: models.OrgProviderOIDC, CreatedAt: now,
		}
	}
	row.IssuerURL, row.ClientID, row.ClientSecret = issuer, clientID, secret
	row.AuthorizationEndpoint, row.UpdatedAt, row.UpdatedBy = doc.AuthorizationEndpoint, now, by
	if err := s.db.Save(&row).Error; err != nil {
		return nil, err
	}
	return orgProviderView(&row), nil
}

// RotateProviderSecret replaces only the client secret, which is all an enterprise admin may
// change.
func (s *OrganizationService) RotateProviderSecret(appID, orgID, secret, by string, now time.Time) (*OrgProviderView, error) {
	if _, err := s.Get(appID, orgID); err != nil {
		return nil, err
	}
	plain, ok := plainField(secret, maxOrgProviderSecret)
	if !ok {
		return nil, ErrOrgProviderInvalid
	}
	var row models.OrgProvider
	err := s.db.Where("organization_id = ?", orgID).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrOrgProviderNotFound
	}
	if err != nil {
		return nil, err
	}
	if row.ClientSecret, err = kit.EncryptKey(plain); err != nil {
		return nil, err
	}
	row.UpdatedAt, row.UpdatedBy = now, by
	if err := s.db.Model(&models.OrgProvider{}).Where("provider_id = ?", row.ProviderID).
		Updates(map[string]any{"client_secret": row.ClientSecret, "updated_at": now, "updated_by": by}).Error; err != nil {
		return nil, err
	}
	return orgProviderView(&row), nil
}

// OrgProviderSecret is an identity source ready to trade a code: its row, its organization and
// the secret in clear.
type OrgProviderSecret struct {
	Provider     models.OrgProvider
	Organization models.Organization
	ClientSecret string
}

// IsOrgProviderID reports whether a provider ID names an organization's identity source rather
// than one of the owner's personal sign-in apps.
func IsOrgProviderID(providerID string) bool {
	return len(providerID) == 16 && strings.HasPrefix(providerID, models.OrgProviderIDPrefix)
}

// OrgProviderForSignIn returns the identity source a sign-in names on a line, with its
// organization; ErrOrgProviderNotFound when the line has no such source.
func OrgProviderForSignIn(db *gorm.DB, appID, providerID string) (*OrgProviderSecret, error) {
	db = selectServiceDB(db)
	if !IsOrgProviderID(providerID) {
		return nil, ErrOrgProviderNotFound
	}
	var row models.OrgProvider
	err := db.Where("provider_id = ?", providerID).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) || (err == nil && appID != "" && row.AppID != appID) {
		return nil, ErrOrgProviderNotFound
	}
	if err != nil {
		return nil, err
	}
	org, err := getOrganizationInTx(db, row.AppID, row.OrganizationID)
	if errors.Is(err, ErrOrganizationNotFound) {
		return nil, ErrOrgProviderNotFound
	}
	if err != nil {
		return nil, err
	}
	secret, err := kit.DecryptKey(row.ClientSecret)
	if err != nil {
		return nil, err
	}
	return &OrgProviderSecret{Provider: row, Organization: *org, ClientSecret: secret}, nil
}
