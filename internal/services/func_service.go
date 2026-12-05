package services

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode"

	"hexlm/config"
	"hexlm/database/models"
	"hexlm/internal/funcsts"
	"hexlm/internal/kit"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Errors of cloud functions.
var (
	ErrFuncAccountMissing = errors.New("line has no cloud vendor account")
	ErrFuncAccountInvalid = errors.New("cloud vendor account is incomplete or malformed")
	ErrFuncInvalid        = errors.New("cloud function is incomplete or malformed")
	ErrFuncIDTaken        = errors.New("function identifier is already used on the line")
	ErrFuncLimit          = errors.New("line holds as many functions as it may")
	ErrFuncNotFound       = errors.New("cloud function not found")
	// ErrFuncUnreachable means the vendor's STS could not be reached; trying again later may work.
	ErrFuncUnreachable = errors.New("vendor STS unreachable")
)

var (
	funcKeyIDPattern    = regexp.MustCompile(`^[A-Za-z0-9]{8,128}$`)
	funcRoleArnPattern  = regexp.MustCompile(`^acs:ram::(\d{6,32}):role/[A-Za-z0-9._-]{1,64}$`)
	funcIDPattern       = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)
	funcRegionPattern   = regexp.MustCompile(`^[a-z]{2,4}(-[a-z0-9]+){1,3}$`)
	funcNamePattern     = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_-]{0,127}$`)
	funcSTSMu           sync.Mutex
	funcSTSClient       *funcsts.Client
	funcTicketCacheMu   sync.Mutex
	funcTicketCache     = map[string]*funcsts.Credential{}
	funcTicketExchanges = map[string]*sync.Mutex{}
)

const (
	maxFuncSecretChars     = 128
	maxFuncRoleSessionName = 64
)

// FuncSTS is the process-wide STS client; tests point it at a local endpoint with UseFuncSTS.
func FuncSTS() *funcsts.Client {
	funcSTSMu.Lock()
	defer funcSTSMu.Unlock()
	if funcSTSClient == nil {
		funcSTSClient = funcsts.NewClient(NewSafeSystemDeliveryHTTPClient())
	}
	return funcSTSClient
}

// UseFuncSTS replaces the STS client, drops the cached credentials, and returns what puts the
// old client back.
func UseFuncSTS(client *funcsts.Client) func() {
	funcSTSMu.Lock()
	previous := funcSTSClient
	funcSTSClient = client
	funcSTSMu.Unlock()
	resetFuncTicketCache()
	return func() {
		funcSTSMu.Lock()
		funcSTSClient = previous
		funcSTSMu.Unlock()
		resetFuncTicketCache()
	}
}

func resetFuncTicketCache() {
	funcTicketCacheMu.Lock()
	funcTicketCache = map[string]*funcsts.Credential{}
	funcTicketExchanges = map[string]*sync.Mutex{}
	funcTicketCacheMu.Unlock()
}

// FuncService keeps a line's cloud vendor account and functions and trades them for temporary
// credentials (FuncTicket).
type FuncService struct {
	db *gorm.DB
}

// NewFuncService builds the service on the given database, or the default one.
func NewFuncService(db ...*gorm.DB) *FuncService {
	return &FuncService{db: selectServiceDB(db...)}
}

// WithContext returns a service whose database work honors the request context.
func (s *FuncService) WithContext(ctx context.Context) *FuncService {
	if ctx == nil {
		return s
	}
	return &FuncService{db: s.db.WithContext(ctx)}
}

// FuncAccountView is the account as the console shows it: the key ID masked, only the last four
// characters of the secret.
type FuncAccountView struct {
	Provider    string    `json:"provider"`
	KeyIDMasked string    `json:"key_id_masked"`
	SecretTail  string    `json:"secret_tail"`
	RoleArn     string    `json:"role_arn"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// FuncOverview is the cloud functions page: the account, the functions and how many there may be.
type FuncOverview struct {
	Account      *FuncAccountView        `json:"account"`
	Items        []models.FuncCredential `json:"items"`
	MaxFunctions int                     `json:"max_functions"`
}

func maskKeyID(keyID string) string {
	if len(keyID) <= 9 {
		return keyID[:min(3, len(keyID))] + "****"
	}
	return keyID[:6] + "****" + keyID[len(keyID)-3:]
}

func (s *FuncService) accountView(row *models.FuncAccount) (*FuncAccountView, error) {
	secret, err := kit.DecryptKey(row.VendorKey)
	if err != nil {
		return nil, err
	}
	tail := secret
	if len(tail) > 4 {
		tail = tail[len(tail)-4:]
	}
	return &FuncAccountView{
		Provider: row.Provider, KeyIDMasked: maskKeyID(row.KeyID), SecretTail: tail, RoleArn: row.RoleArn, UpdatedAt: row.UpdatedAt,
	}, nil
}

func (s *FuncService) account(appID string) (*models.FuncAccount, error) {
	var row models.FuncAccount
	err := s.db.Where("app_id = ?", appID).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrFuncAccountMissing
	}
	if err != nil {
		return nil, err
	}
	return &row, nil
}

// Overview returns the line's account, or nil without one, and its functions by identifier.
func (s *FuncService) Overview(appID string) (*FuncOverview, error) {
	overview := &FuncOverview{Items: []models.FuncCredential{}, MaxFunctions: config.GetFuncMaxFunctions()}
	row, err := s.account(appID)
	switch {
	case err == nil:
		if overview.Account, err = s.accountView(row); err != nil {
			return nil, err
		}
	case !errors.Is(err, ErrFuncAccountMissing):
		return nil, err
	}
	if err := s.db.Where("app_id = ?", appID).Order("function_id").Find(&overview.Items).Error; err != nil {
		return nil, err
	}
	return overview, nil
}

// FuncAccountInput is what the owner fills in for the account. An empty secret keeps the saved one.
type FuncAccountInput struct {
	KeyID   string
	Secret  string
	RoleArn string
}

func plainSecret(value string) (string, bool) {
	value = strings.TrimSpace(value)
	if value == "" || len(value) > maxFuncSecretChars || strings.IndexFunc(value, unicode.IsSpace) >= 0 {
		return "", false
	}
	return value, true
}

// SaveAccount sets the line's Aliyun account. Nothing is traded on save; "test" does that.
func (s *FuncService) SaveAccount(appID string, in FuncAccountInput, by string, now time.Time) (*FuncAccountView, error) {
	keyID, roleArn := strings.TrimSpace(in.KeyID), strings.TrimSpace(in.RoleArn)
	if !funcKeyIDPattern.MatchString(keyID) || !funcRoleArnPattern.MatchString(roleArn) {
		return nil, ErrFuncAccountInvalid
	}
	existing, err := s.account(appID)
	if err != nil && !errors.Is(err, ErrFuncAccountMissing) {
		return nil, err
	}
	row := models.FuncAccount{AppID: appID, Provider: models.FuncProviderAliyun}
	if existing != nil {
		row = *existing
	}
	if strings.TrimSpace(in.Secret) != "" || existing == nil {
		secret, ok := plainSecret(in.Secret)
		if !ok {
			return nil, ErrFuncAccountInvalid
		}
		if row.VendorKey, err = kit.EncryptKey(secret); err != nil {
			return nil, err
		}
	}
	row.KeyID, row.RoleArn, row.UpdatedAt, row.UpdatedBy = keyID, roleArn, now, by
	if err := s.db.Save(&row).Error; err != nil {
		return nil, err
	}
	return s.accountView(&row)
}

// RotateSecret replaces only the account's secret.
func (s *FuncService) RotateSecret(appID, secret, by string, now time.Time) (*FuncAccountView, error) {
	plain, ok := plainSecret(secret)
	if !ok {
		return nil, ErrFuncAccountInvalid
	}
	row, err := s.account(appID)
	if err != nil {
		return nil, err
	}
	if row.VendorKey, err = kit.EncryptKey(plain); err != nil {
		return nil, err
	}
	row.UpdatedAt, row.UpdatedBy = now, by
	if err := s.db.Model(&models.FuncAccount{}).Where("app_id = ?", appID).
		Updates(map[string]any{"vendor_key": row.VendorKey, "updated_at": now, "updated_by": by}).Error; err != nil {
		return nil, err
	}
	return s.accountView(row)
}

// accountID is the vendor account the role belongs to, which every function's address names.
func accountID(roleArn string) string {
	match := funcRoleArnPattern.FindStringSubmatch(roleArn)
	if match == nil {
		return ""
	}
	return match[1]
}

func (s *FuncService) request(row *models.FuncAccount, sessionName, policy string) (funcsts.Request, error) {
	secret, err := kit.DecryptKey(row.VendorKey)
	if err != nil {
		return funcsts.Request{}, err
	}
	return funcsts.Request{
		KeyID: row.KeyID, Secret: secret, RoleArn: row.RoleArn, SessionName: sessionName, Policy: policy,
		Duration: config.GetFuncTicketTTL(),
	}, nil
}

// TestAccount trades the account for a credential of the role once, so the owner sees whether it
// works; the credential is thrown away. A refusal comes back as *funcsts.RefusedError.
func (s *FuncService) TestAccount(ctx context.Context, appID string) (time.Time, error) {
	row, err := s.account(appID)
	if err != nil {
		return time.Time{}, err
	}
	req, err := s.request(row, "hexlm-test", "")
	if err != nil {
		return time.Time{}, err
	}
	credential, err := FuncSTS().AssumeRole(ctx, req)
	if err != nil {
		if errors.Is(err, funcsts.ErrUnreachable) {
			return time.Time{}, errors.Join(ErrFuncUnreachable, err)
		}
		return time.Time{}, err
	}
	return credential.Expiration, nil
}

// FuncInput is a function as the owner fills it in. FunctionID is only read on create.
type FuncInput struct {
	FunctionID   string
	Region       string
	FunctionName string
	RequiredFeat string
}

func (s *FuncService) checkFunction(appID string, in *FuncInput) error {
	in.FunctionID, in.Region = strings.TrimSpace(in.FunctionID), strings.TrimSpace(in.Region)
	in.FunctionName, in.RequiredFeat = strings.TrimSpace(in.FunctionName), strings.TrimSpace(in.RequiredFeat)
	if !funcRegionPattern.MatchString(in.Region) || !funcNamePattern.MatchString(in.FunctionName) {
		return ErrFuncInvalid
	}
	if in.RequiredFeat == "" {
		return nil
	}
	codes, err := LineFeatCodes(s.db, appID)
	if err != nil {
		return err
	}
	for _, code := range codes {
		if code == in.RequiredFeat {
			return nil
		}
	}
	return ErrCloudFeatureUnknown
}

// CreateFunction adds a function under the line's account.
func (s *FuncService) CreateFunction(appID string, in FuncInput, now time.Time) (*models.FuncCredential, error) {
	if err := s.checkFunction(appID, &in); err != nil {
		return nil, err
	}
	if !funcIDPattern.MatchString(in.FunctionID) {
		return nil, ErrFuncInvalid
	}
	if _, err := s.account(appID); err != nil {
		return nil, err
	}
	row := &models.FuncCredential{
		ID: uuid.NewString(), AppID: appID, FunctionID: in.FunctionID, Region: in.Region, FunctionName: in.FunctionName,
		RequiredFeat: in.RequiredFeat, CreatedAt: now, UpdatedAt: now,
	}
	err := s.db.Transaction(func(tx *gorm.DB) error {
		// Lock the line's vendor account row so concurrent creates serialize the per-line
		// function limit check before inserting.
		var account models.FuncAccount
		err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Select("app_id").Where("app_id = ?", appID).Take(&account).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrFuncAccountMissing
		}
		if err != nil {
			return err
		}
		var count int64
		if err := tx.Model(&models.FuncCredential{}).Where("app_id = ?", appID).Count(&count).Error; err != nil {
			return err
		}
		if count >= int64(config.GetFuncMaxFunctions()) {
			return ErrFuncLimit
		}
		var taken int64
		if err := tx.Model(&models.FuncCredential{}).Where("app_id = ? AND function_id = ?", appID, in.FunctionID).Count(&taken).Error; err != nil {
			return err
		}
		if taken > 0 {
			return ErrFuncIDTaken
		}
		return tx.Create(row).Error
	})
	if err != nil {
		if isUniqueViolationOn(err, "func_credentials", "idx_func_credentials_app_function", "function_id") {
			return nil, ErrFuncIDTaken
		}
		return nil, err
	}
	return row, nil
}

// FunctionByID returns a function by its row ID alone, so a caller can check who owns its line.
func (s *FuncService) FunctionByID(id string) (*models.FuncCredential, error) {
	var row models.FuncCredential
	err := s.db.Where("id = ?", id).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrFuncNotFound
	}
	if err != nil {
		return nil, err
	}
	return &row, nil
}

func (s *FuncService) function(appID, id string) (*models.FuncCredential, error) {
	var row models.FuncCredential
	err := s.db.Where("app_id = ? AND id = ?", appID, id).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrFuncNotFound
	}
	if err != nil {
		return nil, err
	}
	return &row, nil
}

// UpdateFunction changes where a function is and its lock; its identifier stays. The last failure
// is cleared, since it was about the old settings.
func (s *FuncService) UpdateFunction(appID, id string, in FuncInput, now time.Time) (*models.FuncCredential, error) {
	row, err := s.function(appID, id)
	if err != nil {
		return nil, err
	}
	if err := s.checkFunction(appID, &in); err != nil {
		return nil, err
	}
	row.Region, row.FunctionName, row.RequiredFeat = in.Region, in.FunctionName, in.RequiredFeat
	row.LastFailure, row.LastFailedAt, row.UpdatedAt = "", nil, now
	if err := s.db.Model(&models.FuncCredential{}).Where("id = ?", id).Updates(map[string]any{
		"region": row.Region, "function_name": row.FunctionName, "required_feat": row.RequiredFeat,
		"last_failure": "", "last_failed_at": nil, "updated_at": now,
	}).Error; err != nil {
		return nil, err
	}
	return row, nil
}

// DeleteFunction removes a function and returns it. Credentials already handed out live on until
// they expire.
func (s *FuncService) DeleteFunction(appID, id string) (*models.FuncCredential, error) {
	row, err := s.function(appID, id)
	if err != nil {
		return nil, err
	}
	if err := s.db.Where("id = ?", id).Delete(&models.FuncCredential{}).Error; err != nil {
		return nil, err
	}
	return row, nil
}

// FuncTicket is what the client calls the function with.
type FuncTicket struct {
	Provider     string
	Endpoint     string
	Region       string
	FunctionName string
	Credential   funcsts.Credential
}

// FuncEndpoint is the address of a function: the vendor account's Function Compute endpoint in the
// function's region.
func FuncEndpoint(roleArn, region string) string {
	return fmt.Sprintf("https://%s.%s.fc.aliyuncs.com", accountID(roleArn), region)
}

// Ticket hands out a temporary credential for one function of the line. The function's lock is
// checked first, so a credential cached for someone who holds the feature never reaches someone
// who does not. One credential per function is shared by everyone until it nears its end; any
// change to the account or the function retires it. A refusal is kept on the function's row.
func (s *FuncService) Ticket(ctx context.Context, appID, functionID string, holds FeatureCheck, now time.Time) (*FuncTicket, error) {
	var row models.FuncCredential
	err := s.db.Where("app_id = ? AND function_id = ?", appID, strings.TrimSpace(functionID)).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrFuncNotFound
	}
	if err != nil {
		return nil, err
	}
	if row.RequiredFeat != "" {
		held, err := holds(row.RequiredFeat)
		if err != nil {
			return nil, err
		}
		if !held {
			return nil, ErrCloudFeatureLocked
		}
	}
	account, err := s.account(appID)
	if err != nil {
		return nil, err
	}
	key := fmt.Sprintf("%s|%d|%d", row.ID, row.UpdatedAt.UnixNano(), account.UpdatedAt.UnixNano())
	credential, err := s.cachedCredential(ctx, key, account, &row, now)
	if err != nil {
		return nil, err
	}
	return &FuncTicket{
		Provider: account.Provider, Endpoint: FuncEndpoint(account.RoleArn, row.Region), Region: row.Region,
		FunctionName: row.FunctionName, Credential: *credential,
	}, nil
}

func (s *FuncService) cachedCredential(ctx context.Context, key string, account *models.FuncAccount, row *models.FuncCredential, now time.Time) (*funcsts.Credential, error) {
	// With Redis the whole line shares one credential per function; while Redis is down each
	// instance keeps its own, which costs exchanges but nothing else.
	if client, err := kit.Shared().Client(); client != nil && err == nil {
		if cache := kit.GlobalCacheManager(); cache != nil {
			return s.sharedCredential(ctx, cache, key, account, row, now)
		}
	}
	fresh := func() *funcsts.Credential {
		funcTicketCacheMu.Lock()
		defer funcTicketCacheMu.Unlock()
		if cached := funcTicketCache[key]; cached != nil && cached.Expiration.Sub(now) > config.GetFuncTicketRenewBefore() {
			return cached
		}
		return nil
	}
	if cached := fresh(); cached != nil {
		return cached, nil
	}
	// One exchange per function at a time: the others wait for it and take what it brought.
	funcTicketCacheMu.Lock()
	exchange := funcTicketExchanges[key]
	if exchange == nil {
		exchange = &sync.Mutex{}
		funcTicketExchanges[key] = exchange
	}
	funcTicketCacheMu.Unlock()
	exchange.Lock()
	defer exchange.Unlock()
	if cached := fresh(); cached != nil {
		return cached, nil
	}
	credential, err := s.exchange(ctx, account, row, now)
	if err != nil {
		return nil, err
	}
	funcTicketCacheMu.Lock()
	funcTicketCache[key] = credential
	funcTicketCacheMu.Unlock()
	return credential, nil
}

// funcRoleSessionName keeps Aliyun STS RoleSessionName within its 64-character limit while
// preserving the readable "hexlm-<id>" form for identifiers up to 58 characters.
func funcRoleSessionName(functionID string) string {
	name := "hexlm-" + functionID
	if len(name) <= maxFuncRoleSessionName {
		return name
	}
	sum := sha256.Sum256([]byte(functionID))
	suffix := "-" + hex.EncodeToString(sum[:8])
	return name[:maxFuncRoleSessionName-len(suffix)] + suffix
}

// exchange trades the account for a credential that invokes one function, recording a refusal on
// the function's row.
func (s *FuncService) exchange(ctx context.Context, account *models.FuncAccount, row *models.FuncCredential, now time.Time) (*funcsts.Credential, error) {
	req, err := s.request(account, funcRoleSessionName(row.FunctionID), funcsts.InvokePolicy(row.Region, accountID(account.RoleArn), row.FunctionName))
	if err != nil {
		return nil, err
	}
	credential, err := FuncSTS().AssumeRole(ctx, req)
	var refused *funcsts.RefusedError
	switch {
	case errors.As(err, &refused):
		failure := strings.TrimSpace(refused.Code + " " + refused.Message)
		if len(failure) > 500 {
			failure = failure[:500]
		}
		if recordErr := s.db.Model(&models.FuncCredential{}).Where("id = ?", row.ID).
			Updates(map[string]any{"last_failure": failure, "last_failed_at": now}).Error; recordErr != nil && kit.Logger != nil {
			kit.Logger.Warn("cloud function could not record a refused exchange: " + recordErr.Error())
		}
		if kit.Logger != nil {
			kit.Logger.Warn("vendor STS refused a cloud function credential: " + failure)
		}
		return nil, err
	case errors.Is(err, funcsts.ErrUnreachable):
		return nil, errors.Join(ErrFuncUnreachable, err)
	case err != nil:
		return nil, err
	}
	return credential, nil
}

// funcTicketLockTTL bounds how long one instance holds the right to exchange for a function.
const funcTicketLockTTL = 10 * time.Second

func funcTicketAAD(key string) []byte {
	return []byte("hexlm/func-ticket/v1\x00" + key)
}

// sharedCredential keeps the credential sealed in the shared cache. The instance that takes the
// short lock exchanges; the others wait a moment for what it brings, and exchange themselves only
// if it does not come.
func (s *FuncService) sharedCredential(ctx context.Context, cache *kit.CacheManager, key string, account *models.FuncAccount, row *models.FuncCredential, now time.Time) (*funcsts.Credential, error) {
	cacheKey := "ft:" + key
	fresh := func() *funcsts.Credential {
		var sealed string
		if err := cache.Get(ctx, cacheKey, &sealed); err != nil {
			return nil
		}
		plain, err := kit.OpenBound(sealed, funcTicketAAD(key))
		if err != nil {
			return nil
		}
		var credential funcsts.Credential
		if json.Unmarshal(plain, &credential) != nil || credential.Expiration.Sub(now) <= config.GetFuncTicketRenewBefore() {
			return nil
		}
		return &credential
	}
	if cached := fresh(); cached != nil {
		return cached, nil
	}
	lockToken := kit.NewLockToken()
	locked, err := cache.SetNX(ctx, cacheKey+":lock", lockToken, funcTicketLockTTL)
	if err == nil && !locked {
		for range 50 {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(100 * time.Millisecond):
			}
			if cached := fresh(); cached != nil {
				return cached, nil
			}
		}
	}
	if locked {
		defer kit.ReleaseLock(context.WithoutCancel(ctx), cache, cacheKey+":lock", lockToken)
		// Another instance may have stored a credential and let the lock go between the check
		// above and taking the lock; trading again would cost an exchange the line need not make.
		if cached := fresh(); cached != nil {
			return cached, nil
		}
	}
	credential, err := s.exchange(ctx, account, row, now)
	if err != nil {
		return nil, err
	}
	if plain, err := json.Marshal(credential); err == nil {
		if sealed, err := kit.SealBound(plain, funcTicketAAD(key)); err == nil {
			_ = cache.Set(ctx, cacheKey, sealed, time.Until(credential.Expiration))
		}
	}
	return credential, nil
}
