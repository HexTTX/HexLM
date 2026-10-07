// Package sdktest runs the SDKs' session runtime against the real terminal server: bootstrap,
// session store, daily dispatcher and messages, over HTTP and on the real clock. The tests here
// drive the Go SDK; cmd/testserver serves the same server to the other SDKs' end-to-end tests.
// It is test tooling only and never part of the product build.
package sdktest

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"sync"
	"sync/atomic"
	"time"

	"hexlm/config"
	"hexlm/database/models"
	"hexlm/internal/kit"
	"hexlm/internal/oauthlogin"
	"hexlm/internal/services"
	"hexlm/internal/termauth"
	"hexlm/internal/termops"
	"hexlm/internal/termserver"
	"hexlm/internal/termsession"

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
	version, err := services.NewVersionService(s.DB).PublishVersion(LineID, services.PublishVersionInput{VersionNumber: "1.0.0", VersionCode: 1}, time.Now())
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
	if sqlDB, dbErr := s.DB.DB(); dbErr == nil {
		err = errors.Join(err, sqlDB.Close())
	}
	return err
}
