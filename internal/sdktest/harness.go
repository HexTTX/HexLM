// Package sdktest runs the SDKs' session runtime against the real terminal server: bootstrap,
// session store, daily dispatcher and messages, over HTTP and on the real clock. The tests here
// drive the Go SDK; cmd/testserver serves the same server to the other SDKs' end-to-end tests.
// It is test tooling only and never part of the product build.
package sdktest

import (
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"sync"
	"sync/atomic"
	"time"

	"github.com/HexTTX/HexLM/sdk/go/codesign"
	"github.com/HexTTX/HexLM/sdk/go/termclient"
	"hexlm/api"
	"hexlm/config"
	"hexlm/database/core"
	"hexlm/database/models"
	"hexlm/internal/kit"
	"hexlm/internal/oauthlogin"
	"hexlm/internal/services"
	"hexlm/internal/termauth"
	"hexlm/internal/termops"
	"hexlm/internal/termserver"
	"hexlm/internal/termsession"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// LineID is the software line every server here publishes, as the console shows it.
const LineID = "Hex-5d6e-7f80"

// remoteAddr is the source address every frame is served from.
const remoteAddr = "198.51.100.20"

// Init sets the process up the way the servers here expect: errors logged to stderr, fresh
// server secrets, default config with a cheap password KDF and a one-second heartbeat, so a
// test can watch heartbeats bring messages in. Call it once before Start.
func Init() error {
	kit.Logger = zap.New(zapcore.NewCore(
		zapcore.NewConsoleEncoder(zap.NewDevelopmentEncoderConfig()), zapcore.AddSync(os.Stderr), zapcore.ErrorLevel,
	), zap.AddCaller())
	kit.SugaredLogger = kit.Logger.Sugar()
	secrets, err := kit.GenerateServerSecrets()
	if err != nil {
		return fmt.Errorf("generate server secrets: %w", err)
	}
	if err := kit.InstallServerSecrets(secrets); err != nil {
		return fmt.Errorf("install server secrets: %w", err)
	}
	config.ConfigData = config.DefaultConfig()
	config.ConfigData.Password.KdfMemory, config.ConfigData.Password.KdfTime = 8, 1
	config.ConfigData.TerminalSession.HeartbeatInterval = 1
	return nil
}

type memoryCache struct {
	mu     sync.Mutex
	values map[string]string
}

func (c *memoryCache) SetNX(_ context.Context, key string, value any, _ time.Duration) (bool, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if _, ok := c.values[key]; ok {
		return false, nil
	}
	c.values[key] = value.(string)
	return true, nil
}

func (c *memoryCache) Set(_ context.Context, key string, value any, _ time.Duration) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.values[key] = value.(string)
	return nil
}

func (c *memoryCache) Get(_ context.Context, key string, dest any) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	value, ok := c.values[key]
	if !ok {
		return kit.ErrCacheMiss
	}
	*dest.(*string) = value
	return nil
}

func (c *memoryCache) Delete(_ context.Context, key string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.values, key)
	return nil
}

type allowAll struct{}

func (allowAll) Allow(context.Context, string, int, int) (bool, error) { return true, nil }

// Options adjust the line and plug in the picture check and the code delivery.
type Options struct {
	App          func(*models.App)
	HumanCheck   termauth.HumanCheck
	CodeDelivery termauth.CodeDelivery
	// Platform is the platform of the first version, one of models.VersionPlatforms; empty
	// publishes it for all platforms.
	Platform string
}

// FakeHuman asks one picture question, "q1", whose right answer is "right".
type FakeHuman struct{}

// Ask implements termauth.HumanCheck.
func (FakeHuman) Ask(context.Context) (string, []byte, error) { return "q1", []byte("png"), nil }

// Check implements termauth.HumanCheck.
func (FakeHuman) Check(_ context.Context, proof string) (bool, error) {
	return proof == "q1:right", nil
}

// Inbox keeps the verification codes that would have gone out.
type Inbox struct {
	mu   sync.Mutex
	jobs []termauth.CodeJob
}

// Deliver implements termauth.CodeDelivery.
func (b *Inbox) Deliver(job termauth.CodeJob) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.jobs = append(b.jobs, job)
}

// Last returns the last code delivered, or "" when none was.
func (b *Inbox) Last() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	if len(b.jobs) == 0 {
		return ""
	}
	return b.jobs[len(b.jobs)-1].Code
}

// FakeExchanger answers each authorization code with one provider subject.
type FakeExchanger map[string]string

// Exchange implements oauthlogin.Exchanger.
func (f FakeExchanger) Exchange(_ context.Context, _ services.OAuthAppSecret, code, _ string) (string, error) {
	if subject, ok := f[code]; ok {
		return subject, nil
	}
	return "", oauthlogin.ErrExchangeRefused
}

// Server is one terminal server over an in-memory database, serving POST /term on a loopback
// port. Mux carries /term and takes any extra routes.
type Server struct {
	DB      *gorm.DB
	Store   *termsession.MemoryStore
	Version *models.Version
	URL     string
	Tickets *oauthlogin.Tickets
	Mux     *http.ServeMux

	web     *http.Server
	restore func()
	// undo puts back the process globals HostData replaced, last first.
	undo []func()
}

var databases atomic.Int64

// Start builds the line, publishes its first version and serves it until Close.
func Start(opts Options) (*Server, error) {
	db, err := gorm.Open(sqlite.Open(fmt.Sprintf("file:sdktest-%d?mode=memory&cache=shared", databases.Add(1))), &gorm.Config{
		Logger: logger.New(log.New(os.Stderr, "\n", log.LstdFlags), logger.Config{
			SlowThreshold: 200 * time.Millisecond, LogLevel: logger.Warn, IgnoreRecordNotFoundError: true,
		}),
	})
	if err != nil {
		return nil, fmt.Errorf("open database: %w", err)
	}
	s := &Server{DB: db}
	if err := s.build(opts); err != nil {
		_ = s.Close()
		return nil, err
	}
	return s, nil
}

func (s *Server) build(opts Options) error {
	if err := s.DB.AutoMigrate(
		&models.App{}, &models.Version{}, &models.EndUser{}, &models.Credential{}, &models.OAuthBinding{}, &models.OAuthApp{}, &models.Entitlement{},
		&models.EnforcementRecord{}, &models.WebhookConfig{}, &models.WebhookDelivery{}, &models.LevelPolicy{}, &models.LevelCredit{}, &models.LevelTrial{},
		&models.LevelLedger{}, &models.ActiveDay{}, &models.InviteReward{}, &models.Appeal{}, &models.RedeemCode{}, &models.Purchase{}, &models.Device{},
		&models.ReissueCredential{}, &models.BootNonce{}, &models.LoginLog{}, &models.EditionBase{}, &models.Edition{}, &models.TierFeatureMap{},
		&models.CoinSpend{}, &models.TimeSpend{}, &models.PushMessage{}, &models.PushSend{}, &models.SignupPolicy{}, &models.SenderConfig{},
		&models.VerifyCode{}, &models.CodeSendLog{}, &models.RiskSignal{}, &models.Organization{}, &models.SeatGrant{}, &models.OrgProvider{},
		&models.SeatLog{}, &models.Pricing{}, &models.Coupon{}, &models.PriceSale{}, &models.MerchantConfig{}, &models.PayCapBucket{},
		&models.CloudVarEntry{}, &models.LinkHostEntry{}, &models.CredHostEntry{}, &models.TelemetryEvent{},
		&models.DataHostCfg{}, &models.DataHostObject{}, &models.AppFileCleanupTask{},
	); err != nil {
		return fmt.Errorf("migrate: %w", err)
	}
	app := models.App{
		AppID: LineID, UserID: "owner", Name: "Line", LoginMode: "account,card", BillingMode: models.BillingModeTime,
		Status: models.AppStatusActive, DeviceQuota: 1, PinPolicy: "strict", CloudEnabled: true,
	}
	if opts.App != nil {
		opts.App(&app)
	}
	if err := s.DB.Session(&gorm.Session{SkipHooks: true}).Create(&app).Error; err != nil {
		return fmt.Errorf("create line: %w", err)
	}
	version, err := services.NewVersionService(s.DB).PublishVersion(LineID, services.PublishVersionInput{
		VersionNumber: "1.0.0", VersionCode: 1, Platform: opts.Platform,
	}, time.Now())
	if err != nil {
		return fmt.Errorf("publish version: %w", err)
	}
	s.Version = version

	s.Store = termsession.NewMemoryStore()
	s.restore = termsession.SetDefault(s.Store)
	cache := &memoryCache{values: map[string]string{}}
	backoff := config.PasswordBackoff{Window: 15 * time.Minute, SourceThreshold: 20, AccountThreshold: 20, Base: 30 * time.Second, Max: 15 * time.Minute, MissFloor: time.Millisecond}
	bootstrap := termauth.New(termauth.Options{DB: s.DB, Store: s.Store, Cache: cache, Backoff: &backoff, HumanCheck: opts.HumanCheck, Codes: opts.CodeDelivery})
	s.Tickets = bootstrap.Tickets()
	frames := termserver.New(termserver.Options{
		Store: s.Store, Cache: cache, Limiter: allowAll{},
		FirstAuth: bootstrap.FirstAuth(), Reissue: bootstrap.Reissue(), Releases: bootstrap,
		RejectSigner: bootstrap.SignReject, GraceRefresher: bootstrap.RefreshGraceGrant,
		Daily: termops.New(termops.Options{DB: s.DB, Cache: cache, Passwords: bootstrap, Tickets: s.Tickets}),
	})
	s.Mux = http.NewServeMux()
	s.Mux.HandleFunc("POST /term", func(w http.ResponseWriter, r *http.Request) {
		status, frame := frames.Serve(r.Context(), remoteAddr, r.Body)
		if frame == nil {
			w.WriteHeader(status)
			return
		}
		w.Header().Set("Content-Type", termserver.ContentType)
		w.WriteHeader(status)
		_, _ = w.Write(frame)
	})

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return fmt.Errorf("listen: %w", err)
	}
	s.URL = "http://" + listener.Addr().String()
	s.web = &http.Server{Handler: s.Mux, ReadHeaderTimeout: 10 * time.Second}
	go func() {
		if err := s.web.Serve(listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
			kit.Logger.Error("sdktest server stopped", zap.Error(err))
		}
	}()
	return nil
}

// Queue enqueues a mandatory push message for one end user of the line.
func (s *Server) Queue(endUserID, content string) error {
	_, err := services.NewPushService(s.DB).Enqueue(services.PushInput{
		AppID: LineID, EndUserID: endUserID, Priority: models.PushPriorityMandatory, Content: content, Now: time.Now(),
	})
	return err
}

// Sessions lists the live terminal sessions of the line.
func (s *Server) Sessions() []termsession.Session {
	return s.Store.List(termsession.Match{AppIDs: []string{LineID}}, time.Now())
}

// Flush removes every terminal session of the line from the store and reports how many went.
func (s *Server) Flush() int {
	return s.Store.Remove(termsession.Match{AppIDs: []string{LineID}})
}

// Chains counts the device chains stored for the line.
func (s *Server) Chains() (int64, error) {
	var chains int64
	err := s.DB.Model(&models.ReissueCredential{}).Where("app_id = ?", LineID).Count(&chains).Error
	return chains, err
}

// AddSender registers the owner's enabled sender for channel, so the line can send codes over it.
func (s *Server) AddSender(channel, provider string) error {
	secret, err := kit.EncryptKey("secret")
	if err != nil {
		return err
	}
	return s.DB.Create(&models.SenderConfig{
		ID: channel + "-sender", UserID: "owner", Channel: channel, Provider: provider, Name: channel, Secret: secret, Enabled: true,
	}).Error
}

// SetSignupMode replaces the line's sign-up policy: account mode takes email sign-ups under the
// agreement https://example.com/terms, scan mode takes wechat scans. Both grant a short sign-up
// trial so newly registered E2E accounts hold active time for cloud primitive checks.
func (s *Server) SetSignupMode(mode string) error {
	policy := models.SignupPolicy{AppID: LineID, SignupMode: mode, GiftEnabled: true, GiftMinutes: 60}
	switch mode {
	case models.SignupModeAccount:
		policy.AccountKinds, policy.AgreementURL = "email", "https://example.com/terms"
	case models.SignupModeScan:
		policy.ScanIssuers = "wechat"
	default:
		return fmt.Errorf("unknown sign-up mode %q", mode)
	}
	return s.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("app_id = ?", LineID).Delete(&models.SignupPolicy{}).Error; err != nil {
			return err
		}
		return tx.Create(&policy).Error
	})
}

// AddWechatApp registers the owner's wechat OAuth app, "app-wechat" with secret "secret-wechat".
func (s *Server) AddWechatApp() error {
	secret := "secret-wechat"
	_, err := services.NewOAuthAppService(s.DB).SaveOAuthApp("owner", models.OAuthIssuerWechat, "app-wechat", &secret, true)
	return err
}

// CompleteOAuth makes the callback the provider would make once the user authorized: the
// authorization code for the ticket behind state, which exchange turns into the provider subject.
func (s *Server) CompleteOAuth(ctx context.Context, issuer, state, code string, exchange oauthlogin.Exchanger) oauthlogin.Page {
	cb := &oauthlogin.Callback{DB: s.DB, Tickets: s.Tickets, Exchange: exchange}
	return cb.Handle(ctx, issuer, url.Values{"state": {state}, "code": {code}}, time.Now())
}

// Telemetry counts the telemetry events stored for the line.
func (s *Server) Telemetry() (int64, error) {
	var events int64
	err := s.DB.Model(&models.TelemetryEvent{}).Where("app_id = ?", LineID).Count(&events).Error
	return events, err
}

// AddDog creates the hardware key end user of one dog: its key version, its public key in hex as
// the dog encodes it, and the serial printed on it.
func (s *Server) AddDog(keyVer, publicKey, serial string) (*services.Identity, error) {
	return services.NewIdentityService(s.DB).CreateEndUser(services.CreateEndUserInput{
		AppID: LineID, Mode: models.EndUserModeHardKey, DogSerial: serial, DogID: publicKey, DogKeyVer: keyVer, Now: time.Now(),
	})
}

// Release is a newer build to publish: its version code and platform, and its package and where
// terminals download it.
type Release struct {
	VersionCode int64
	Platform    string
	DownloadURL string
	Package     []byte
}

// PublishRelease publishes the version and hands in its manifest signed with key, which must be
// the line's code signing key. The version is numbered <code>.0.0 and installs over any code.
func (s *Server) PublishRelease(key ed25519.PrivateKey, r Release) (*models.Version, error) {
	versions := services.NewVersionService(s.DB)
	number := fmt.Sprintf("%d.0.0", r.VersionCode)
	version, err := versions.PublishVersion(LineID, services.PublishVersionInput{
		VersionNumber: number, VersionCode: r.VersionCode, Platform: r.Platform, Title: "Build " + number, Notes: "What changed in " + number,
	}, time.Now())
	if err != nil {
		return nil, fmt.Errorf("publish version: %w", err)
	}
	sum := sha256.Sum256(r.Package)
	raw, err := codesign.Encode(&codesign.Manifest{
		Format: codesign.Format, SoftwareID: termclient.WireID(LineID), VersionID: termclient.WireID(version.VersionID),
		VersionNumber: number, VersionCode: r.VersionCode, Platform: version.Platform,
		DownloadURL: r.DownloadURL, SizeBytes: int64(len(r.Package)), SHA256: hex.EncodeToString(sum[:]),
	})
	if err != nil {
		return nil, fmt.Errorf("encode manifest: %w", err)
	}
	version, err = versions.SubmitManifest(version.VersionID, raw, codesign.Sign(key, raw))
	if err != nil {
		return nil, fmt.Errorf("submit manifest: %w", err)
	}
	return version, nil
}

// HostData turns data hosting on for the line: files are kept under root, each identity may keep
// perUserBytes, and the transfer endpoint the presigned addresses name, PUT and GET
// /api/xfer/{token}, is served by the api handlers the public router wires there (without its
// rate limit). Those handlers reach the database through the process's active one, which stays
// this server's until Close, as the configured hosting root does.
func (s *Server) HostData(root string, perUserBytes int64) error {
	previousRoot, previousDB := config.ConfigData.DataHost.Root, core.ActiveDB()
	config.ConfigData.DataHost.Root = root
	core.SetActiveDB(s.DB)
	s.undo = append(s.undo, func() {
		config.ConfigData.DataHost.Root = previousRoot
		core.SetActiveDB(previousDB)
	})
	if _, err := services.NewDataHostService(s.DB).SaveQuota(LineID, perUserBytes, "owner", time.Now()); err != nil {
		return fmt.Errorf("save data hosting quota: %w", err)
	}
	// Release mode keeps gin from printing its routes to stdout.
	gin.SetMode(gin.ReleaseMode)
	transfers := gin.New()
	transfers.PUT(services.DataHostTransferPath+":token", api.PutDataHostTransfer)
	transfers.GET(services.DataHostTransferPath+":token", api.GetDataHostTransfer)
	s.Mux.Handle(services.DataHostTransferPath, transfers)
	return nil
}

// Close stops serving, puts the previous default session store back and drops the database.
func (s *Server) Close() error {
	var err error
	if s.web != nil {
		err = s.web.Close()
	}
	if s.restore != nil {
		s.restore()
		s.restore = nil
	}
	for i := len(s.undo) - 1; i >= 0; i-- {
		s.undo[i]()
	}
	s.undo = nil
	if sqlDB, dbErr := s.DB.DB(); dbErr == nil {
		err = errors.Join(err, sqlDB.Close())
	}
	return err
}
