package services

import (
	"context"
	"crypto/hmac"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"hexlm/config"
	"hexlm/database/models"
	"hexlm/internal/kit"

	"github.com/google/uuid"
	"go.uber.org/zap"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Data hosting (DataHost): an identity keeps files on this server. The terminal protocol only signs
// a short-lived address; the bytes travel over plain HTTP to the transfer endpoint, sealed on disk
// with the storage key and bound to the line, the identity and the object.

var (
	// ErrDataHostOff means the line has no quota set, so it takes no uploads.
	ErrDataHostOff = errors.New("data hosting is off for the line")
	// ErrDataHostNotFound means the identity keeps no file by that key, or the file is gone.
	ErrDataHostNotFound = errors.New("hosted file not found")
	// ErrDataHostBusy means this instance already runs as many transfers as it may (XferCap).
	ErrDataHostBusy = errors.New("too many transfers running")
	// ErrDataHostPaused means the line's cloud switch is off.
	ErrDataHostPaused = errors.New("cloud services of the line are paused")
	// ErrDataHostLinkInvalid means a transfer address is malformed, forged or expired.
	ErrDataHostLinkInvalid = errors.New("transfer address is invalid or expired")
	// ErrDataHostSizeMismatch means an upload is not exactly the size it was signed for.
	ErrDataHostSizeMismatch = errors.New("upload size differs from the signed size")
	// ErrDataHostQuotaInvalid means a quota is not positive or exceeds the platform's bound.
	ErrDataHostQuotaInvalid = errors.New("quota out of range")
)

const (
	dataHostKeyMaxChars = 128
	dataHostURLPurpose  = "hexlm/data-host-url/v1"
	// DataHostTransferPath is where the transfer endpoint listens; the signed token follows it.
	DataHostTransferPath = "/api/xfer/"
	// DataHostConsoleUsers bounds the people one console page lists.
	DataHostConsoleUsers = 200
)

var dataHostKeyPattern = regexp.MustCompile(`^[A-Za-z0-9._-]+(/[A-Za-z0-9._-]+)*$`)

// validDataHostKey checks a key: 1 to 128 characters of letters, digits, dot, underscore and hyphen,
// with slashes between segments, none of them "." or "..".
func validDataHostKey(key string) bool {
	if key == "" || len(key) > dataHostKeyMaxChars || !dataHostKeyPattern.MatchString(key) {
		return false
	}
	for _, segment := range strings.Split(key, "/") {
		if segment == "." || segment == ".." {
			return false
		}
	}
	return true
}

// transferGate counts the transfers this instance runs; the limit is read on every call so a
// changed configuration applies at once.
type transferGate struct {
	mu      sync.Mutex
	running int
}

var dataHostTransfers = &transferGate{}

func (g *transferGate) full() bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.running >= config.GetPresignMaxTransfers()
}

func (g *transferGate) acquire() (release func(), ok bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.running >= config.GetPresignMaxTransfers() {
		return nil, false
	}
	g.running++
	var once sync.Once
	return func() {
		once.Do(func() {
			g.mu.Lock()
			g.running--
			g.mu.Unlock()
		})
	}, true
}

// DataHostService runs data hosting for terminals, the transfer endpoint and the console.
type DataHostService struct {
	db      *gorm.DB
	root    func() string
	cleanup *AppFileCleanupService
}

// NewDataHostService builds the service on db.
func NewDataHostService(db *gorm.DB) *DataHostService {
	return &DataHostService{db: db, root: config.GetDataHostRoot, cleanup: NewAppFileCleanupService(db)}
}

// WithContext returns a copy bound to ctx.
func (s *DataHostService) WithContext(ctx context.Context) *DataHostService {
	if ctx == nil {
		return s
	}
	copied := *s
	copied.db = s.db.WithContext(ctx)
	copied.cleanup = NewAppFileCleanupService(copied.db)
	copied.cleanup.dataHostRoot = s.root
	return &copied
}

// UseDataHostRoot points the service at another directory, for tests.
func (s *DataHostService) UseDataHostRoot(root string) *DataHostService {
	s.root = func() string { return root }
	s.cleanup.dataHostRoot = s.root
	return s
}

func dataHostAAD(appID, endUserID, objectID string) []byte {
	return []byte("hexlm/data-host/v1\x00" + appID + "\x00" + endUserID + "\x00" + objectID)
}

func (s *DataHostService) quota(appID string) (*models.DataHostCfg, error) {
	var cfg models.DataHostCfg
	err := s.db.Where("app_id = ?", appID).Take(&cfg).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return &cfg, err
}

// checkRoom refuses a write of size bytes under key when it would take the identity past its quota
// or file count, or the line past its total; a write over an existing key counts what it replaces.
func checkRoom(tx *gorm.DB, appID, endUserID, key string, size, perUser int64, limits config.DataHostLimits) error {
	var replaced models.DataHostObject
	err := tx.Where("app_id = ? AND end_user_id = ? AND object_key = ?", appID, endUserID, key).Take(&replaced).Error
	exists := err == nil
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return err
	}
	var mine struct {
		Bytes int64
		Count int64
	}
	if err := tx.Model(&models.DataHostObject{}).Select("COALESCE(SUM(size_bytes), 0) AS bytes, COUNT(*) AS count").
		Where("app_id = ? AND end_user_id = ?", appID, endUserID).Scan(&mine).Error; err != nil {
		return err
	}
	var line int64
	if err := tx.Model(&models.DataHostObject{}).Select("COALESCE(SUM(size_bytes), 0)").Where("app_id = ?", appID).Scan(&line).Error; err != nil {
		return err
	}
	count := mine.Count
	if exists {
		mine.Bytes -= replaced.SizeBytes
		line -= replaced.SizeBytes
	} else {
		count++
	}
	if mine.Bytes+size > perUser || count > int64(limits.MaxUserObjects) || line+size > limits.MaxLineBytes {
		return ErrCloudQuotaFull
	}
	return nil
}

// DataHostAddress is a signed transfer address and when it stops working.
type DataHostAddress struct {
	URL       string
	ExpiresAt time.Time
}

// transferClaim is what a transfer address carries, signed.
type transferClaim struct {
	Method    string `json:"m"`
	AppID     string `json:"a"`
	EndUserID string `json:"u"`
	Key       string `json:"k"`
	Size      int64  `json:"s,omitempty"`
	ObjectID  string `json:"o,omitempty"`
	Expires   int64  `json:"e"`
}

func signTransfer(claim transferClaim) (string, error) {
	payload, err := json.Marshal(claim)
	if err != nil {
		return "", err
	}
	encoded := base64.RawURLEncoding.EncodeToString(payload)
	mac, err := kit.StorageMAC(dataHostURLPurpose, []byte(encoded))
	if err != nil {
		return "", err
	}
	return encoded + "." + base64.RawURLEncoding.EncodeToString(mac), nil
}

func openTransfer(token, method string, now time.Time) (*transferClaim, error) {
	encoded, signature, ok := strings.Cut(token, ".")
	if !ok || len(token) > 2048 {
		return nil, ErrDataHostLinkInvalid
	}
	given, err := base64.RawURLEncoding.DecodeString(signature)
	if err != nil {
		return nil, ErrDataHostLinkInvalid
	}
	want, err := kit.StorageMAC(dataHostURLPurpose, []byte(encoded))
	if err != nil {
		return nil, err
	}
	if !hmac.Equal(given, want) {
		return nil, ErrDataHostLinkInvalid
	}
	payload, err := base64.RawURLEncoding.DecodeString(encoded)
	if err != nil {
		return nil, ErrDataHostLinkInvalid
	}
	var claim transferClaim
	if err := json.Unmarshal(payload, &claim); err != nil || claim.Method != method || now.Unix() >= claim.Expires {
		return nil, ErrDataHostLinkInvalid
	}
	return &claim, nil
}

func transferURL(token string) string {
	return config.GetAppPublicBaseURL() + DataHostTransferPath + token
}

// Presign signs an address to upload size bytes under key, or to download the file kept under key.
// Room is checked here and again when the upload lands; a full transfer gate refuses rather than
// queues, so the authentication path is never starved.
func (s *DataHostService) Presign(appID, endUserID, key string, upload bool, size int64, now time.Time) (*DataHostAddress, error) {
	if !validDataHostKey(key) {
		return nil, ErrCloudKeyInvalid
	}
	if err := dataHostStopped(); err != nil {
		return nil, err
	}
	expires := now.Add(config.GetPresignTTL())
	claim := transferClaim{AppID: appID, EndUserID: endUserID, Key: key, Expires: expires.Unix()}
	if upload {
		cfg, err := s.quota(appID)
		if err != nil {
			return nil, err
		}
		if cfg == nil {
			return nil, ErrDataHostOff
		}
		limits := config.GetDataHostLimits()
		if size < 0 || size > limits.MaxFileBytes {
			return nil, ErrCloudDataTooLarge
		}
		if err := checkRoom(s.db, appID, endUserID, key, size, cfg.PerUserBytes, limits); err != nil {
			return nil, err
		}
		claim.Method, claim.Size = "PUT", size
	} else {
		var object models.DataHostObject
		err := s.db.Where("app_id = ? AND end_user_id = ? AND object_key = ?", appID, endUserID, key).Take(&object).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrDataHostNotFound
		}
		if err != nil {
			return nil, err
		}
		claim.Method, claim.ObjectID = "GET", object.ObjectID
	}
	if dataHostTransfers.full() {
		return nil, ErrDataHostBusy
	}
	token, err := signTransfer(claim)
	if err != nil {
		return nil, err
	}
	return &DataHostAddress{URL: transferURL(token), ExpiresAt: time.Unix(claim.Expires, 0)}, nil
}

// DataHostListing is what an identity keeps, with its usage and the bounds it lives under.
type DataHostListing struct {
	Objects      []models.DataHostObject
	UsedBytes    int64
	QuotaBytes   int64
	MaxFileBytes int64
	MaxObjects   int
}

// List returns the identity's files, newest first. A line that stopped taking uploads still lists
// them, with a quota of zero.
func (s *DataHostService) List(appID, endUserID string) (*DataHostListing, error) {
	cfg, err := s.quota(appID)
	if err != nil {
		return nil, err
	}
	limits := config.GetDataHostLimits()
	listing := &DataHostListing{MaxFileBytes: limits.MaxFileBytes, MaxObjects: limits.MaxUserObjects}
	if cfg != nil {
		listing.QuotaBytes = cfg.PerUserBytes
	}
	if err := s.db.Where("app_id = ? AND end_user_id = ?", appID, endUserID).
		Order("uploaded_at DESC, object_key").Find(&listing.Objects).Error; err != nil {
		return nil, err
	}
	for _, object := range listing.Objects {
		listing.UsedBytes += object.SizeBytes
	}
	return listing, nil
}

// Delete removes the identity's file kept under key.
func (s *DataHostService) Delete(appID, endUserID, key string) error {
	if !validDataHostKey(key) {
		return ErrCloudKeyInvalid
	}
	var object models.DataHostObject
	err := s.db.Where("app_id = ? AND end_user_id = ? AND object_key = ?", appID, endUserID, key).Take(&object).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return ErrDataHostNotFound
	}
	if err != nil {
		return err
	}
	return s.removeObject(&object)
}

// removeObject deletes the row and queues its file in one transaction, then removes the file;
// a removal that fails is retried by the cleanup schedule.
func (s *DataHostService) removeObject(object *models.DataHostObject) error {
	var taskID string
	err := s.db.Transaction(func(tx *gorm.DB) error {
		deleted := tx.Where("object_id = ?", object.ObjectID).Delete(&models.DataHostObject{})
		if deleted.Error != nil {
			return deleted.Error
		}
		if deleted.RowsAffected == 0 {
			return ErrDataHostNotFound
		}
		task, err := s.cleanup.CreateDataHostFileTask(tx, object.AppID, object.EndUserID, object.ObjectID)
		if err != nil {
			return err
		}
		taskID = task.ID
		return nil
	})
	if err != nil {
		return err
	}
	s.processCleanup(taskID)
	return nil
}

func (s *DataHostService) processCleanup(taskID string) {
	if _, err := s.cleanup.ProcessTask(taskID); err != nil && kit.Logger != nil {
		kit.Logger.Warn("hosted file cleanup will be retried", zap.String("task_id", taskID), zap.Error(err))
	}
}

func (s *DataHostService) paused(appID string) error {
	var app models.App
	if err := s.db.Select("app_id", "cloud_enabled").Where("app_id = ?", appID).Take(&app).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrDataHostLinkInvalid
		}
		return err
	}
	if !app.CloudEnabled {
		return ErrDataHostPaused
	}
	return nil
}

func (s *DataHostService) objectPath(appID, endUserID, objectID string) (string, error) {
	if err := dataHostStopped(); err != nil {
		return "", err
	}
	return appFileCleanupDataHostFile(s.root(), appID, endUserID, objectID)
}

// Upload takes the bytes for a signed upload address: exactly the signed size, sealed, written
// beside the final name and moved into place once the row is in. Room is checked again in the same
// transaction, since other uploads may have landed since the address was signed.
func (s *DataHostService) Upload(token string, contentLength int64, body io.Reader, now time.Time) (*models.DataHostObject, error) {
	claim, err := openTransfer(token, "PUT", now)
	if err != nil {
		return nil, err
	}
	if contentLength != claim.Size {
		return nil, ErrDataHostSizeMismatch
	}
	if err := dataHostStopped(); err != nil {
		return nil, err
	}
	if err := s.paused(claim.AppID); err != nil {
		return nil, err
	}
	release, ok := dataHostTransfers.acquire()
	if !ok {
		return nil, ErrDataHostBusy
	}
	defer release()
	data, err := io.ReadAll(io.LimitReader(body, claim.Size+1))
	if err != nil {
		return nil, fmt.Errorf("read upload: %w", err)
	}
	if int64(len(data)) != claim.Size {
		return nil, ErrDataHostSizeMismatch
	}
	object := &models.DataHostObject{
		ObjectID: uuid.NewString(), AppID: claim.AppID, EndUserID: claim.EndUserID, Key: claim.Key, SizeBytes: claim.Size, UploadedAt: now,
	}
	sealed, err := kit.SealBoundBytes(data, dataHostAAD(object.AppID, object.EndUserID, object.ObjectID))
	if err != nil {
		return nil, err
	}
	target, err := s.objectPath(object.AppID, object.EndUserID, object.ObjectID)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Dir(target), 0o750); err != nil {
		return nil, fmt.Errorf("prepare hosted file folder: %w", err)
	}
	partial := target + ".part"
	if err := os.WriteFile(partial, sealed, 0o600); err != nil {
		_ = os.Remove(partial)
		return nil, fmt.Errorf("write hosted file: %w", err)
	}
	if err := os.Rename(partial, target); err != nil {
		_ = os.Remove(partial)
		return nil, fmt.Errorf("place hosted file: %w", err)
	}
	var replacedTask string
	err = s.db.Transaction(func(tx *gorm.DB) error {
		// Lock the line's hosting config row so concurrent uploads serialize both per-user
		// and per-line byte/object quota checks before inserting.
		var cfg models.DataHostCfg
		err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("app_id = ?", object.AppID).Take(&cfg).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrDataHostOff
		}
		if err != nil {
			return err
		}
		if err := checkRoom(tx, object.AppID, object.EndUserID, object.Key, object.SizeBytes, cfg.PerUserBytes, config.GetDataHostLimits()); err != nil {
			return err
		}
		var replaced models.DataHostObject
		err = tx.Where("app_id = ? AND end_user_id = ? AND object_key = ?", object.AppID, object.EndUserID, object.Key).Take(&replaced).Error
		switch {
		case err == nil:
			if err := tx.Where("object_id = ?", replaced.ObjectID).Delete(&models.DataHostObject{}).Error; err != nil {
				return err
			}
			task, err := s.cleanup.CreateDataHostFileTask(tx, replaced.AppID, replaced.EndUserID, replaced.ObjectID)
			if err != nil {
				return err
			}
			replacedTask = task.ID
		case !errors.Is(err, gorm.ErrRecordNotFound):
			return err
		}
		return tx.Create(object).Error
	})
	if err != nil {
		_ = os.Remove(target)
		return nil, err
	}
	if replacedTask != "" {
		s.processCleanup(replacedTask)
	}
	return object, nil
}

// Download opens the file a signed download address names. The caller writes it out and then calls
// release, which frees the transfer slot.
func (s *DataHostService) Download(token string, now time.Time) (data []byte, name string, release func(), err error) {
	claim, err := openTransfer(token, "GET", now)
	if err != nil {
		return nil, "", nil, err
	}
	if err := s.paused(claim.AppID); err != nil {
		return nil, "", nil, err
	}
	var object models.DataHostObject
	err = s.db.Where("object_id = ? AND app_id = ? AND end_user_id = ?", claim.ObjectID, claim.AppID, claim.EndUserID).Take(&object).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, "", nil, ErrDataHostNotFound
	}
	if err != nil {
		return nil, "", nil, err
	}
	release, ok := dataHostTransfers.acquire()
	if !ok {
		return nil, "", nil, ErrDataHostBusy
	}
	path, err := s.objectPath(object.AppID, object.EndUserID, object.ObjectID)
	if err != nil {
		release()
		return nil, "", nil, err
	}
	sealed, err := os.ReadFile(path) // #nosec G304 -- the path is built from validated identifiers under the hosting root
	if errors.Is(err, os.ErrNotExist) {
		release()
		return nil, "", nil, ErrDataHostNotFound
	}
	if err != nil {
		release()
		return nil, "", nil, fmt.Errorf("read hosted file: %w", err)
	}
	data, err = kit.OpenBoundBytes(sealed, dataHostAAD(object.AppID, object.EndUserID, object.ObjectID))
	if err != nil {
		release()
		return nil, "", nil, fmt.Errorf("open hosted file: %w", err)
	}
	segments := strings.Split(object.Key, "/")
	return data, segments[len(segments)-1], release, nil
}

// DataHostQuotaView is the quota an owner set.
type DataHostQuotaView struct {
	PerUserBytes int64     `json:"per_user_bytes"`
	UpdatedAt    time.Time `json:"updated_at"`
}

// DataHostLimitsView is the platform's bounds as the console shows them.
type DataHostLimitsView struct {
	MaxFileBytes   int64 `json:"max_file_bytes"`
	MaxUserBytes   int64 `json:"max_user_bytes"`
	MaxUserObjects int   `json:"max_user_objects"`
	MaxLineBytes   int64 `json:"max_line_bytes"`
}

// DataHostUsage is what one identity keeps.
type DataHostUsage struct {
	EndUserID      string           `json:"end_user_id"`
	User           *EndUserListItem `json:"user"`
	UsedBytes      int64            `json:"used_bytes"`
	ObjectCount    int64            `json:"object_count"`
	LastUploadedAt time.Time        `json:"last_uploaded_at"`
}

// DataHostOverview is the console page: the quota, the bounds, the line's usage and the people who
// keep files, most used first.
type DataHostOverview struct {
	Config      *DataHostQuotaView `json:"config"`
	Limits      DataHostLimitsView `json:"limits"`
	UsedBytes   int64              `json:"used_bytes"`
	ObjectCount int64              `json:"object_count"`
	UserCount   int64              `json:"user_count"`
	Users       []DataHostUsage    `json:"users"`
}

func dataHostLimitsView() DataHostLimitsView {
	limits := config.GetDataHostLimits()
	return DataHostLimitsView{
		MaxFileBytes: limits.MaxFileBytes, MaxUserBytes: limits.MaxUserBytes, MaxUserObjects: limits.MaxUserObjects, MaxLineBytes: limits.MaxLineBytes,
	}
}

// Overview returns the console page of a line; search narrows the people to user names containing it.
func (s *DataHostService) Overview(appID, search string, now time.Time) (*DataHostOverview, error) {
	overview := &DataHostOverview{Limits: dataHostLimitsView(), Users: []DataHostUsage{}}
	cfg, err := s.quota(appID)
	if err != nil {
		return nil, err
	}
	if cfg != nil {
		overview.Config = &DataHostQuotaView{PerUserBytes: cfg.PerUserBytes, UpdatedAt: cfg.UpdatedAt}
	}
	var totals struct {
		Bytes int64
		Count int64
		Users int64
	}
	if err := s.db.Model(&models.DataHostObject{}).
		Select("COALESCE(SUM(size_bytes), 0) AS bytes, COUNT(*) AS count, COUNT(DISTINCT end_user_id) AS users").
		Where("app_id = ?", appID).Scan(&totals).Error; err != nil {
		return nil, err
	}
	overview.UsedBytes, overview.ObjectCount, overview.UserCount = totals.Bytes, totals.Count, totals.Users
	query := s.db.Model(&models.DataHostObject{}).
		Select("end_user_id, SUM(size_bytes) AS used_bytes, COUNT(*) AS object_count").
		Where("app_id = ?", appID)
	if term := strings.TrimSpace(search); term != "" {
		named := s.db.Model(&models.Credential{}).Select("end_user_id").
			Where("app_id = ? AND user_name LIKE ?", appID, "%"+kit.SanitizeSearchKeyword(term)+"%")
		query = query.Where("end_user_id IN (?)", named)
	}
	var rows []struct {
		EndUserID   string
		UsedBytes   int64
		ObjectCount int64
	}
	if err := query.Group("end_user_id").Order("used_bytes DESC, end_user_id").Limit(DataHostConsoleUsers).Scan(&rows).Error; err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(rows))
	for _, row := range rows {
		ids = append(ids, row.EndUserID)
	}
	items, err := NewEndUserAdminService(s.db).ItemsByIDs(appID, ids, now)
	if err != nil {
		return nil, err
	}
	// Aggregated times come back as text on some drivers, so the newest upload is read as rows.
	var uploads []models.DataHostObject
	if err := s.db.Select("end_user_id", "uploaded_at").Where("app_id = ? AND end_user_id IN ?", appID, ids).
		Order("uploaded_at DESC").Find(&uploads).Error; err != nil {
		return nil, err
	}
	newest := map[string]time.Time{}
	for _, upload := range uploads {
		if _, seen := newest[upload.EndUserID]; !seen {
			newest[upload.EndUserID] = upload.UploadedAt
		}
	}
	for _, row := range rows {
		usage := DataHostUsage{EndUserID: row.EndUserID, UsedBytes: row.UsedBytes, ObjectCount: row.ObjectCount}
		if item, ok := items[row.EndUserID]; ok {
			usage.User = &item
		}
		usage.LastUploadedAt = newest[row.EndUserID]
		overview.Users = append(overview.Users, usage)
	}
	return overview, nil
}

// SaveQuota sets the quota per person, which turns data hosting on.
func (s *DataHostService) SaveQuota(appID string, perUser int64, by string, now time.Time) (*DataHostQuotaView, error) {
	if perUser <= 0 || perUser > config.GetDataHostLimits().MaxUserBytes {
		return nil, ErrDataHostQuotaInvalid
	}
	cfg := models.DataHostCfg{AppID: appID, PerUserBytes: perUser, UpdatedAt: now, UpdatedBy: by}
	if err := s.db.Save(&cfg).Error; err != nil {
		return nil, err
	}
	return &DataHostQuotaView{PerUserBytes: perUser, UpdatedAt: now}, nil
}

// DisableQuota removes the quota: no more uploads; what people keep stays theirs.
func (s *DataHostService) DisableQuota(appID string) error {
	return s.db.Where("app_id = ?", appID).Delete(&models.DataHostCfg{}).Error
}

// Objects lists the files one identity of the line keeps, newest first.
func (s *DataHostService) Objects(appID, endUserID string) ([]models.DataHostObject, error) {
	objects := []models.DataHostObject{}
	err := s.db.Where("app_id = ? AND end_user_id = ?", appID, endUserID).Order("uploaded_at DESC, object_key").Find(&objects).Error
	return objects, err
}

// ObjectByID loads one file by its object ID.
func (s *DataHostService) ObjectByID(objectID string) (*models.DataHostObject, error) {
	var object models.DataHostObject
	err := s.db.Where("object_id = ?", objectID).Take(&object).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrDataHostNotFound
	}
	return &object, err
}

// RemoveObject deletes one file from the console.
func (s *DataHostService) RemoveObject(object *models.DataHostObject) error {
	return s.removeObject(object)
}
