package services

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"hexlm/database/models"
	"hexlm/internal/kit"

	"gorm.io/gorm"
)

// Identity states the admin console shows. Paused wins over the rest: while a freeze card runs,
// time does not count, whatever else the identity holds.
const (
	EndUserStateActive  = "active"
	EndUserStateExpired = "expired"
	EndUserStatePaused  = "paused"
)

// List filters: the three states, plus held for identities under a manual hold.
const EndUserFilterHeld = "held"

// Fields the admin can search by. Contacts and card numbers are stored as digests and hashes, so
// only the user name matches partially; everything else matches exactly.
const (
	EndUserSearchUserName = "user_name"
	EndUserSearchEmail    = "email"
	EndUserSearchPhone    = "phone"
	EndUserSearchCard     = "card"
	EndUserSearchDog      = "dog"
	EndUserSearchID       = "id"
)

// ErrEndUserFilterInvalid rejects an unknown status, mode or search field.
var ErrEndUserFilterInvalid = errors.New("invalid end user filter")

// EndUserListFilter selects a page of identities across the given lines.
type EndUserListFilter struct {
	AppIDs []string
	// AgentID narrows the page to the customers of one agent, for the agent portal: the identities
	// that redeemed a card from one of the agent's batches on these lines.
	AgentID  string
	Status   string
	Mode     string
	Field    string
	Keyword  string
	Page     int
	PageSize int
	Now      time.Time
}

// EndUserEntitlementView is what an identity holds, as the admin console shows it.
type EndUserEntitlementView struct {
	ExpiresAt       *time.Time `json:"expires_at"`
	ActiveTier      string     `json:"active_tier"`
	Permanent       bool       `json:"permanent"`
	CoinBalance     int64      `json:"coin_balance"`
	FreezeUntil     *time.Time `json:"freeze_until"`
	TrialGrant      bool       `json:"trial_grant"`
	ActiveEditionID *string    `json:"active_edition_id"`
}

// EndUserListItem is one identity row. Contacts are masked; card numbers are never shown.
type EndUserListItem struct {
	ID          string                 `json:"id"`
	AppID       string                 `json:"app_id"`
	Mode        string                 `json:"mode"`
	UserName    *string                `json:"user_name"`
	EmailMasked string                 `json:"email_masked"`
	PhoneMasked string                 `json:"phone_masked"`
	DogSerial   *string                `json:"dog_serial"`
	Level       int                    `json:"level"`
	CreatedAt   time.Time              `json:"created_at"`
	LastSeenAt  *time.Time             `json:"last_seen_at"`
	State       string                 `json:"state"`
	Held        bool                   `json:"held"`
	Entitlement EndUserEntitlementView `json:"entitlement"`
	// OAuthBindings are the third-party keys, in the order the issuers are shown.
	OAuthBindings []OAuthBindingView `json:"oauth_bindings"`
	// AccountLoginOpen says whether the identity's line takes account sign-ins, which setting an
	// account on a pure third-party identity needs.
	AccountLoginOpen bool `json:"account_login_open"`
}

// EndUserProfile is the detail page's first tab: the row plus what only the detail shows.
type EndUserProfile struct {
	EndUserListItem
	// DogID is the dog's public key and DogKeyVer its algorithm; the list shows the serial only.
	DogID             *string                   `json:"dog_id"`
	DogKeyVer         *string                   `json:"dog_key_ver"`
	OrganizationID    *string                   `json:"organization_id"`
	HasPassword       bool                      `json:"has_password"`
	ContactVerifiedAt *time.Time                `json:"contact_verified_at"`
	LevelPoints       int64                     `json:"level_points"`
	PromoOptOut       bool                      `json:"promo_opt_out"`
	Hold              *models.EnforcementRecord `json:"hold"`
	// ActiveEditionName names the edition the identity holds, so the page never shows a raw ID.
	ActiveEditionName *string `json:"active_edition_name"`
	// RenewWindow is the renewal window the identity is in, on the owner's page only: an agent is
	// not told which other agent brought someone.
	RenewWindow *RenewWindow `json:"renew_window,omitempty"`
	// Invites says who invited the identity and whom it invited, on the owner's page only.
	Invites *InviteCounts `json:"invites,omitempty"`
}

// EndUserRedemption is one card the identity redeemed, with the batch it came from and what it
// granted. The card number is never shown again; OrderNo is the purchase's display code.
type EndUserRedemption struct {
	RedeemCodeID string          `json:"id"`
	PurchaseID   string          `json:"purchase_id"`
	Kind         string          `json:"kind"`
	RedeemedAt   *time.Time      `json:"redeemed_at"`
	OrderNo      string          `json:"order_no"`
	Source       string          `json:"source"`
	ItemType     string          `json:"item_type"`
	ItemCode     string          `json:"item_code"`
	Grant        *CardBatchGrant `json:"grant"`
}

// EndUserSession is one terminal session of the identity.
type EndUserSession struct {
	ID              string    `json:"id"`
	DeviceID        string    `json:"device_id"`
	DeviceInfo      string    `json:"device_info"`
	IP              string    `json:"ip"`
	Location        string    `json:"location"`
	Carrier         string    `json:"carrier"`
	Status          string    `json:"status"`
	LastHeartbeatAt time.Time `json:"last_heartbeat_at"`
	ExpiresAt       time.Time `json:"expires_at"`
	CreatedAt       time.Time `json:"created_at"`
}

// EndUserExport is everything the line holds about one identity, handed to that person on
// request. Contacts are in plaintext; secrets are only marked present.
type EndUserExport struct {
	ExportedAt   time.Time                  `json:"exported_at"`
	AppID        string                     `json:"app_id"`
	Identity     EndUserExportIdentity      `json:"identity"`
	Credential   EndUserExportCredential    `json:"credential"`
	Entitlement  EndUserEntitlementView     `json:"entitlement"`
	Redemptions  []EndUserRedemption        `json:"redemptions"`
	Enforcements []models.EnforcementRecord `json:"enforcements"`
	CoinSpends   []EndUserExportCoinSpend   `json:"coin_spends"`
	Sessions     []EndUserSession           `json:"sessions"`
	// OAuthBindings names the third-party keys; the provider's ID of the person stays inside.
	OAuthBindings []OAuthBindingView `json:"oauth_bindings"`
}

// EndUserExportIdentity is the identity part of an export.
type EndUserExportIdentity struct {
	ID          string     `json:"id"`
	Mode        string     `json:"mode"`
	CreatedAt   time.Time  `json:"created_at"`
	LastSeenAt  *time.Time `json:"last_seen_at"`
	Level       int        `json:"level"`
	LevelPoints int64      `json:"level_points"`
	PromoOptOut bool       `json:"promo_opt_out"`
}

// EndUserExportCredential is the credential part of an export.
type EndUserExportCredential struct {
	UserName          *string    `json:"user_name"`
	Email             string     `json:"email"`
	Phone             string     `json:"phone"`
	DogID             *string    `json:"dog_id"`
	DogSerial         *string    `json:"dog_serial"`
	DogKeyVer         *string    `json:"dog_key_ver"`
	OrganizationID    *string    `json:"organization_id"`
	HasPassword       bool       `json:"has_password"`
	HasCard           bool       `json:"has_card"`
	ContactVerifiedAt *time.Time `json:"contact_verified_at"`
}

// EndUserExportCoinSpend is one coin deduction in an export.
type EndUserExportCoinSpend struct {
	OpID      string    `json:"op_id"`
	Amount    int64     `json:"amount"`
	CreatedAt time.Time `json:"created_at"`
}

// EndUserAdminService is the admin console's read side of identities.
type EndUserAdminService struct {
	db *gorm.DB
}

// NewEndUserAdminService creates the service. A DB may be injected for tests.
func NewEndUserAdminService(db ...*gorm.DB) *EndUserAdminService {
	return &EndUserAdminService{db: selectServiceDB(db...)}
}

// WithContext returns a service whose database work honors ctx.
func (s *EndUserAdminService) WithContext(ctx context.Context) *EndUserAdminService {
	if ctx == nil {
		return s
	}
	return &EndUserAdminService{db: s.db.WithContext(ctx)}
}

// List returns one page of identities, newest first, with the total that matches.
func (s *EndUserAdminService) List(filter EndUserListFilter) ([]EndUserListItem, int64, error) {
	if len(filter.AppIDs) == 0 {
		return []EndUserListItem{}, 0, nil
	}
	if filter.Now.IsZero() {
		filter.Now = time.Now()
	}
	query, err := s.listQuery(filter)
	if err != nil {
		return nil, 0, err
	}
	var total int64
	if err := query.Session(&gorm.Session{}).Count(&total).Error; err != nil {
		return nil, 0, err
	}
	page, pageSize := filter.Page, filter.PageSize
	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 100 {
		pageSize = 20
	}
	var endUsers []models.EndUser
	if err := query.Select("end_users.*").Order("end_users.created_at DESC, end_users.end_user_id").
		Offset((page - 1) * pageSize).Limit(pageSize).Find(&endUsers).Error; err != nil {
		return nil, 0, err
	}
	items, err := s.buildItems(endUsers, filter.Now)
	if err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

func (s *EndUserAdminService) listQuery(filter EndUserListFilter) (*gorm.DB, error) {
	query := s.db.Model(&models.EndUser{}).
		Joins("JOIN entitlements ON entitlements.end_user_id = end_users.end_user_id").
		Joins("JOIN credentials ON credentials.end_user_id = end_users.end_user_id").
		Where("end_users.app_id IN ?", filter.AppIDs)
	if filter.AgentID != "" {
		query = query.Where("end_users.end_user_id IN (?)", agentCustomersQuery(s.db, filter.AppIDs, filter.AgentID).Select("redeemed_by_end_user_id"))
	}
	switch filter.Mode {
	case "":
	case models.EndUserModeAccount, models.EndUserModeOneCard, models.EndUserModeHardKey, models.EndUserModeOAuthID:
		query = query.Where("end_users.mode = ?", filter.Mode)
	default:
		return nil, ErrEndUserFilterInvalid
	}
	now := filter.Now
	paused := "entitlements.freeze_until IS NOT NULL AND entitlements.freeze_until > ?"
	// Guard expires_at against SQL NULL so NOT holds evaluates to TRUE for expired users without an expiry timestamp.
	holds := "(entitlements.active_tier = ? OR (entitlements.expires_at IS NOT NULL AND entitlements.expires_at > ?) OR entitlements.coin_balance > 0)"
	switch filter.Status {
	case "", "all":
	case EndUserStatePaused:
		query = query.Where(paused, now)
	case EndUserStateActive:
		query = query.Where("NOT ("+paused+") AND "+holds, now, models.TimeTierLife, now)
	case EndUserStateExpired:
		query = query.Where("NOT ("+paused+") AND NOT "+holds, now, models.TimeTierLife, now)
	case EndUserFilterHeld:
		query = query.Where("end_users.end_user_id IN (?)", activeHoldsQuery(s.db).Select("end_user_id"))
	default:
		return nil, ErrEndUserFilterInvalid
	}
	keyword := strings.TrimSpace(filter.Keyword)
	if filter.AgentID != "" && filter.Field == EndUserSearchCard && keyword != "" {
		return s.applyAgentCardSearch(query, filter, keyword), nil
	}
	return applyEndUserSearch(query, filter.Field, keyword)
}

// MatchingIDs returns the IDs of every identity the filter matches, for a send to all of them.
// The filter takes the line, the status and the mode; search fields do not apply.
func (s *EndUserAdminService) MatchingIDs(filter EndUserListFilter) ([]string, error) {
	if len(filter.AppIDs) == 0 {
		return nil, nil
	}
	if filter.Now.IsZero() {
		filter.Now = time.Now()
	}
	filter.Field, filter.Keyword = "", ""
	query, err := s.listQuery(filter)
	if err != nil {
		return nil, err
	}
	var ids []string
	err = query.Order("end_users.end_user_id").Pluck("end_users.end_user_id", &ids).Error
	return ids, err
}

// ItemsByIDs returns the rows of the given identities of one line, keyed by ID; identities
// erased since are missing.
func (s *EndUserAdminService) ItemsByIDs(appID string, ids []string, now time.Time) (map[string]EndUserListItem, error) {
	out := map[string]EndUserListItem{}
	if len(ids) == 0 {
		return out, nil
	}
	var endUsers []models.EndUser
	if err := s.db.Where("app_id = ? AND end_user_id IN ?", appID, ids).Find(&endUsers).Error; err != nil {
		return nil, err
	}
	items, err := s.buildItems(endUsers, now)
	if err != nil {
		return nil, err
	}
	for _, item := range items {
		out[item.ID] = item
	}
	return out, nil
}

// applyAgentCardSearch looks a card number up among the agent's own cards only: it finds the
// customer who redeemed the card or signs in with it. A card from anyone else's batch finds
// nobody, so the agent cannot learn who holds a card he did not issue.
func (s *EndUserAdminService) applyAgentCardSearch(query *gorm.DB, filter EndUserListFilter, keyword string) *gorm.DB {
	hash, err := kit.HashCardCode(keyword)
	if err != nil {
		return query.Where("1 = 0")
	}
	// Each subquery gets its own chain: gorm statements are shared by chained calls.
	agentCard := func() *gorm.DB {
		return agentRedeemCodesQuery(s.db, filter.AppIDs, filter.AgentID).Where("code_hash = ?", hash)
	}
	return query.Where("end_users.end_user_id IN (?) OR (credentials.card_number = ? AND EXISTS (?))",
		agentCard().Select("redeemed_by_end_user_id"), hash, agentCard().Select("1"))
}

func applyEndUserSearch(query *gorm.DB, field, keyword string) (*gorm.DB, error) {
	if keyword == "" {
		return query, nil
	}
	switch field {
	case "", EndUserSearchUserName:
		return query.Where("credentials.user_name LIKE ?", "%"+kit.SanitizeSearchKeyword(keyword)+"%"), nil
	case EndUserSearchEmail, EndUserSearchPhone:
		kind, column := kit.ContactEmail, "credentials.email_digest"
		if field == EndUserSearchPhone {
			kind, column = kit.ContactPhone, "credentials.phone_digest"
		}
		digest, err := kit.ContactDigest(kind, keyword)
		if err != nil {
			return query.Where("1 = 0"), nil
		}
		return query.Where(column+" = ?", digest), nil
	case EndUserSearchCard:
		hash, err := kit.HashCardCode(keyword)
		if err != nil {
			return query.Where("1 = 0"), nil
		}
		return query.Where("credentials.card_number = ?", hash), nil
	case EndUserSearchDog:
		// Serials are stored upper-cased, so a dog is found however its serial was typed.
		return query.Where("credentials.dog_serial = ?", strings.ToUpper(strings.TrimSpace(keyword))), nil
	case EndUserSearchID:
		return query.Where("end_users.end_user_id = ?", keyword), nil
	}
	return nil, ErrEndUserFilterInvalid
}

// activeHoldsQuery selects the manual holds in effect.
func activeHoldsQuery(db *gorm.DB) *gorm.DB {
	return db.Model(&models.EnforcementRecord{}).
		Where("end_user_id IS NOT NULL AND action = ? AND triggered_by_tag = ? AND status = ?",
			models.EnforceHold, models.EnforceTagManualHold, models.EnforceStatusActive)
}

// buildItems loads the credentials, entitlements and holds of a page of identities in three
// queries and assembles the rows in the page's order.
func (s *EndUserAdminService) buildItems(endUsers []models.EndUser, now time.Time) ([]EndUserListItem, error) {
	items := make([]EndUserListItem, 0, len(endUsers))
	if len(endUsers) == 0 {
		return items, nil
	}
	ids := make([]string, len(endUsers))
	for i := range endUsers {
		ids[i] = endUsers[i].EndUserID
	}
	var credentials []models.Credential
	if err := s.db.Where("end_user_id IN ?", ids).Find(&credentials).Error; err != nil {
		return nil, err
	}
	var entitlements []models.Entitlement
	if err := s.db.Where("end_user_id IN ?", ids).Find(&entitlements).Error; err != nil {
		return nil, err
	}
	var heldIDs []string
	if err := activeHoldsQuery(s.db).Where("end_user_id IN ?", ids).Pluck("end_user_id", &heldIDs).Error; err != nil {
		return nil, err
	}
	credentialByID := make(map[string]models.Credential, len(credentials))
	for _, credential := range credentials {
		credentialByID[credential.EndUserID] = credential
	}
	entitlementByID := make(map[string]models.Entitlement, len(entitlements))
	for _, entitlement := range entitlements {
		entitlementByID[entitlement.EndUserID] = entitlement
	}
	held := make(map[string]bool, len(heldIDs))
	for _, id := range heldIDs {
		held[id] = true
	}
	var bindings []models.OAuthBinding
	if err := s.db.Where("end_user_id IN ?", ids).Find(&bindings).Error; err != nil {
		return nil, err
	}
	bindingsByID := make(map[string][]models.OAuthBinding, len(bindings))
	for _, binding := range bindings {
		bindingsByID[binding.EndUserID] = append(bindingsByID[binding.EndUserID], binding)
	}
	accountOpen, err := s.accountLoginOpen(endUsers)
	if err != nil {
		return nil, err
	}
	for _, endUser := range endUsers {
		credential := credentialByID[endUser.EndUserID]
		entitlement := entitlementByID[endUser.EndUserID]
		item := endUserListItem(endUser, credential, entitlement, held[endUser.EndUserID], now)
		item.OAuthBindings = bindingViews(bindingsByID[endUser.EndUserID])
		item.AccountLoginOpen = accountOpen[endUser.AppID]
		items = append(items, item)
	}
	return items, nil
}

// accountLoginOpen reports, for each line of the identities, whether it takes account sign-ins.
func (s *EndUserAdminService) accountLoginOpen(endUsers []models.EndUser) (map[string]bool, error) {
	appIDs := make([]string, 0, len(endUsers))
	for _, endUser := range endUsers {
		if !slices.Contains(appIDs, endUser.AppID) {
			appIDs = append(appIDs, endUser.AppID)
		}
	}
	var apps []models.App
	if err := s.db.Select("app_id", "login_mode").Where("app_id IN ?", appIDs).Find(&apps).Error; err != nil {
		return nil, err
	}
	open := make(map[string]bool, len(apps))
	for i := range apps {
		open[apps[i].AppID] = LineOffersLogin(&apps[i], "account")
	}
	return open, nil
}

func endUserListItem(endUser models.EndUser, credential models.Credential, entitlement models.Entitlement, held bool, now time.Time) EndUserListItem {
	return EndUserListItem{
		ID: endUser.EndUserID, AppID: endUser.AppID, Mode: endUser.Mode,
		UserName: credential.UserName, EmailMasked: maskedContact(kit.ContactEmail, credential.Email),
		PhoneMasked: maskedContact(kit.ContactPhone, credential.Phone), DogSerial: credential.DogSerial,
		Level: endUser.Level, CreatedAt: endUser.CreatedAt, LastSeenAt: endUser.LastSeenAt,
		State: endUserState(&entitlement, now), Held: held, Entitlement: entitlementView(entitlement),
	}
}

func endUserState(entitlement *models.Entitlement, now time.Time) string {
	switch {
	case entitlementFrozen(entitlement, now):
		return EndUserStatePaused
	case EntitlementTimeActive(entitlement, now) || entitlement.CoinBalance > 0:
		return EndUserStateActive
	}
	return EndUserStateExpired
}

func entitlementView(entitlement models.Entitlement) EndUserEntitlementView {
	return EndUserEntitlementView{
		ExpiresAt: entitlement.ExpiresAt, ActiveTier: entitlement.ActiveTier,
		Permanent: entitlement.ActiveTier == models.TimeTierLife, CoinBalance: entitlement.CoinBalance,
		FreezeUntil: entitlement.FreezeUntil, TrialGrant: entitlement.TrialGrant, ActiveEditionID: entitlement.ActiveEditionID,
	}
}

// maskedContact decrypts a sealed contact only to mask it; a contact that cannot be opened is
// shown as masked stars rather than failing the whole page.
func maskedContact(kind kit.ContactKind, sealed *string) string {
	plaintext := openedContact(sealed)
	if plaintext == "" {
		if sealed != nil && *sealed != "" {
			return "****"
		}
		return ""
	}
	return kit.MaskContact(kind, plaintext)
}

func openedContact(sealed *string) string {
	if sealed == nil || *sealed == "" {
		return ""
	}
	plaintext, err := kit.OpenContact(*sealed)
	if err != nil {
		return ""
	}
	return plaintext
}

// OwnerAppIDs lists the lines an administrator owns, for a list that spans all of them.
func (s *EndUserAdminService) OwnerAppIDs(userID string) ([]string, error) {
	appIDs := []string{}
	err := s.db.Model(&models.App{}).Where("user_id = ?", userID).Pluck("app_id", &appIDs).Error
	return appIDs, err
}

// AppIDOf returns the line an identity belongs to, so the caller can check ownership first.
func (s *EndUserAdminService) AppIDOf(endUserID string) (string, error) {
	var endUser models.EndUser
	err := s.db.Select("app_id").Where("end_user_id = ?", endUserID).Take(&endUser).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return "", ErrEndUserNotFound
	}
	if err != nil {
		return "", err
	}
	return endUser.AppID, nil
}

// Profile returns the detail page's first tab.
func (s *EndUserAdminService) Profile(appID, endUserID string, now time.Time) (*EndUserProfile, error) {
	identity, err := NewIdentityService(s.db).Get(appID, endUserID)
	if err != nil {
		return nil, err
	}
	hold, err := activeHoldInTx(s.db, appID, endUserID)
	if err != nil {
		return nil, err
	}
	credential := identity.Credential
	editionName, err := s.editionName(appID, identity.Entitlement.ActiveEditionID)
	if err != nil {
		return nil, err
	}
	item := endUserListItem(identity.EndUser, credential, identity.Entitlement, hold != nil, now)
	if item.OAuthBindings, err = NewIdentityService(s.db).OAuthBindings(appID, endUserID); err != nil {
		return nil, err
	}
	accountOpen, err := s.accountLoginOpen([]models.EndUser{identity.EndUser})
	if err != nil {
		return nil, err
	}
	item.AccountLoginOpen = accountOpen[appID]
	return &EndUserProfile{
		EndUserListItem:   item,
		DogID:             credential.DogID,
		DogKeyVer:         credential.DogKeyVer,
		OrganizationID:    credential.OrganizationID,
		HasPassword:       credential.PasswordHash != nil && *credential.PasswordHash != "",
		ContactVerifiedAt: credential.ContactVerifiedAt,
		LevelPoints:       identity.EndUser.LevelPoints,
		PromoOptOut:       identity.EndUser.PromoOptOut,
		Hold:              hold,
		ActiveEditionName: editionName,
	}, nil
}

// editionName looks up the name of an edition of the line; a deleted edition has no name.
func (s *EndUserAdminService) editionName(appID string, editionID *string) (*string, error) {
	if editionID == nil || *editionID == "" {
		return nil, nil
	}
	var edition models.Edition
	err := s.db.Select("name").Where("app_id = ? AND edition_id = ?", appID, *editionID).Take(&edition).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &edition.Name, nil
}

// AgentCustomerAppID returns the line of an identity the agent brought in on one of appIDs. Anyone
// else, an identity on a line the agent may not see included, reads as ErrEndUserNotFound, so the
// agent cannot tell someone else's customer from an identity that does not exist.
func (s *EndUserAdminService) AgentCustomerAppID(agentID string, appIDs []string, endUserID string) (string, error) {
	if agentID == "" || len(appIDs) == 0 || endUserID == "" {
		return "", ErrEndUserNotFound
	}
	var endUser models.EndUser
	err := s.db.Select("app_id").
		Where("end_user_id = ? AND app_id IN ?", endUserID, appIDs).
		Where("end_user_id IN (?)", agentCustomersQuery(s.db, appIDs, agentID).Select("redeemed_by_end_user_id")).
		Take(&endUser).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return "", ErrEndUserNotFound
	}
	if err != nil {
		return "", err
	}
	return endUser.AppID, nil
}

// Redemptions lists the cards the identity redeemed, newest first, with the order each came from.
func (s *EndUserAdminService) Redemptions(appID, endUserID string) ([]EndUserRedemption, error) {
	return s.redemptions(s.db.Model(&models.RedeemCode{}).Where("app_id = ?", appID), endUserID)
}

// AgentRedemptions lists only the cards from the agent's own batches that the identity redeemed;
// what the owner's store sold it stays out of the agent's view.
func (s *EndUserAdminService) AgentRedemptions(agentID, appID, endUserID string) ([]EndUserRedemption, error) {
	if agentID == "" {
		return []EndUserRedemption{}, nil
	}
	return s.redemptions(agentRedeemCodesQuery(s.db, []string{appID}, agentID), endUserID)
}

func (s *EndUserAdminService) redemptions(cardScope *gorm.DB, endUserID string) ([]EndUserRedemption, error) {
	var cards []models.RedeemCode
	if err := cardScope.Where("redeemed_by_end_user_id = ?", endUserID).
		Order("redeemed_at DESC, redeem_code_id").Find(&cards).Error; err != nil {
		return nil, err
	}
	purchaseIDs := make([]string, 0, len(cards))
	for _, card := range cards {
		purchaseIDs = append(purchaseIDs, card.PurchaseID)
	}
	purchases := map[string]models.Purchase{}
	if len(purchaseIDs) > 0 {
		var found []models.Purchase
		if err := s.db.Select("purchase_id", "display_code", "channel", "item_type", "item_code", "edition_id").
			Where("purchase_id IN ?", purchaseIDs).Find(&found).Error; err != nil {
			return nil, err
		}
		for _, purchase := range found {
			purchases[purchase.PurchaseID] = purchase
		}
	}
	redemptions := make([]EndUserRedemption, 0, len(cards))
	for _, card := range cards {
		redemption := EndUserRedemption{
			RedeemCodeID: card.RedeemCodeID, PurchaseID: card.PurchaseID, Kind: card.Kind, RedeemedAt: card.RedeemedAt,
		}
		if purchase, found := purchases[card.PurchaseID]; found {
			redemption.OrderNo, redemption.Source = purchase.DisplayCode, CardBatchSourceOf(purchase.Channel)
			redemption.ItemType, redemption.ItemCode = purchase.ItemType, purchase.ItemCode
			redemption.Grant = cardBatchGrantOf(&purchase)
		}
		redemptions = append(redemptions, redemption)
	}
	return redemptions, nil
}

// Enforcements lists the enforcement records of the identity, newest first.
func (s *EndUserAdminService) Enforcements(appID, endUserID string) ([]models.EnforcementRecord, error) {
	records := []models.EnforcementRecord{}
	err := s.db.Where("app_id = ? AND end_user_id = ?", appID, endUserID).
		Order("occurred_at DESC, record_id").Find(&records).Error
	return records, err
}

// Sessions lists the terminal sessions of the identity, most recent heartbeat first. A session
// whose heartbeat stopped reads as lost until it expires, like the session monitor shows it.
func (s *EndUserAdminService) Sessions(appID, endUserID string, now time.Time) ([]EndUserSession, error) {
	sessions := EndUserSessions(appID, endUserID, now)
	cutoff := adminSessionOnlineCutoff(now)
	views := make([]EndUserSession, 0, len(sessions))
	for _, session := range sessions {
		metadata := ResolveIPDisplayMetadata(session.IP)
		views = append(views, EndUserSession{
			ID: session.SessionID, DeviceID: session.DeviceID, DeviceInfo: session.DeviceInfo, IP: session.IP,
			Location: metadata.Location, Carrier: metadata.Carrier, Status: sessionStatus(session, cutoff),
			LastHeartbeatAt: session.LastSeenAt, ExpiresAt: session.ExpiresAt, CreatedAt: session.CreatedAt,
		})
	}
	return views, nil
}

// Export gathers everything the line holds about one identity.
func (s *EndUserAdminService) Export(appID, endUserID string, now time.Time) (*EndUserExport, error) {
	identity, err := NewIdentityService(s.db).Get(appID, endUserID)
	if err != nil {
		return nil, err
	}
	redemptions, err := s.Redemptions(appID, endUserID)
	if err != nil {
		return nil, err
	}
	enforcements, err := s.Enforcements(appID, endUserID)
	if err != nil {
		return nil, err
	}
	sessions, err := s.Sessions(appID, endUserID, now)
	if err != nil {
		return nil, err
	}
	var spends []models.CoinSpend
	if err := s.db.Where("app_id = ? AND end_user_id = ?", appID, endUserID).Order("created_at").Find(&spends).Error; err != nil {
		return nil, err
	}
	bindings, err := NewIdentityService(s.db).OAuthBindings(appID, endUserID)
	if err != nil {
		return nil, err
	}
	coinSpends := make([]EndUserExportCoinSpend, 0, len(spends))
	for _, spend := range spends {
		coinSpends = append(coinSpends, EndUserExportCoinSpend{OpID: spend.OpID, Amount: spend.Amount, CreatedAt: spend.CreatedAt})
	}
	endUser, credential := identity.EndUser, identity.Credential
	return &EndUserExport{
		ExportedAt: now, AppID: appID,
		Identity: EndUserExportIdentity{
			ID: endUser.EndUserID, Mode: endUser.Mode, CreatedAt: endUser.CreatedAt, LastSeenAt: endUser.LastSeenAt,
			Level: endUser.Level, LevelPoints: endUser.LevelPoints, PromoOptOut: endUser.PromoOptOut,
		},
		Credential: EndUserExportCredential{
			UserName: credential.UserName, Email: openedContact(credential.Email), Phone: openedContact(credential.Phone),
			DogID: credential.DogID, DogSerial: credential.DogSerial, DogKeyVer: credential.DogKeyVer,
			OrganizationID:    credential.OrganizationID,
			HasPassword:       credential.PasswordHash != nil && *credential.PasswordHash != "",
			HasCard:           credential.CardNumber != nil && *credential.CardNumber != "",
			ContactVerifiedAt: credential.ContactVerifiedAt,
		},
		Entitlement: entitlementView(identity.Entitlement), Redemptions: redemptions,
		Enforcements: enforcements, CoinSpends: coinSpends, Sessions: sessions, OAuthBindings: bindings,
	}, nil
}
