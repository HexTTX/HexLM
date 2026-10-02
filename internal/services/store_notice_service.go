package services

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"path/filepath"
	"regexp"
	"strings"

	"hexlm/config"
	"hexlm/database/models"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var (
	// ErrStoreNoticeInvalid is a notice that cannot be saved; the message says why.
	ErrStoreNoticeInvalid = errors.New("store notice is invalid")
	// ErrStoreNoticeImageNotFound is a picture name no saved notice shows.
	ErrStoreNoticeImageNotFound = errors.New("store notice image not found")
)

// StoreNoticeInvalid carries what is wrong with a notice in words for the owner.
type StoreNoticeInvalid struct{ Words string }

func (e *StoreNoticeInvalid) Error() string { return "store notice is invalid: " + e.Words }

// Is lets callers match any refusal with ErrStoreNoticeInvalid.
func (e *StoreNoticeInvalid) Is(target error) bool { return target == ErrStoreNoticeInvalid }

// Limits of a notice (data model StoreNotice).
const (
	StoreNoticeTitleMax   = 200
	StoreNoticeTextMax    = 5000
	storeNoticeHTMLMax    = 20000
	storeNoticeLabelMax   = 50
	storeNoticeValueMax   = 500
	storeNoticeLabelWords = "联系客服"
)

// StoreNoticeImagePrefix is where an uploaded contact picture is read from. The address holds
// the random file name alone, never the line.
const StoreNoticeImagePrefix = "/api/store/notice-image/"

var storeNoticeImageName = regexp.MustCompile(`^[a-f0-9]{32}\.(?:png|jpg|webp)$`)

// IsStoreNoticeImageName reports whether name is one the platform gives uploaded pictures.
func IsStoreNoticeImageName(name string) bool {
	return storeNoticeImageName.MatchString(name)
}

// NewStoreNoticeImageName draws a random file name for an uploaded picture of the given kind:
// "png", "jpg" or "webp".
func NewStoreNoticeImageName(kind string) (string, error) {
	random := make([]byte, 16)
	if _, err := rand.Read(random); err != nil {
		return "", err
	}
	return hex.EncodeToString(random) + "." + kind, nil
}

// StoreNoticeImageDir is the folder of a line's uploaded pictures; deleting the line removes it.
// A line ID that could leave the folder of all notices gives "".
func StoreNoticeImageDir(appID string) string {
	if appID == "" || appID == "." || appID == ".." || strings.ContainsAny(appID, `/\:`) {
		return ""
	}
	return filepath.Join(config.ResolvePath(filepath.Join("uploads", "store-notices")), appID)
}

// StoreNoticeService keeps the store notices of lines.
type StoreNoticeService struct {
	db *gorm.DB
}

// NewStoreNoticeService creates the service. A DB may be injected for tests.
func NewStoreNoticeService(db ...*gorm.DB) *StoreNoticeService {
	return &StoreNoticeService{db: selectServiceDB(db...)}
}

// Get reads a line's notice; a line that never saved one gets a blank one.
func (s *StoreNoticeService) Get(appID string) (models.StoreNotice, error) {
	var notice models.StoreNotice
	err := s.db.Where("app_id = ?", appID).Take(&notice).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return models.StoreNotice{AppID: appID, ContactMode: models.StoreNoticeContactLink}, nil
	}
	return notice, err
}

// Save checks a notice and overwrites the line's row with it, the content as sanitized.
func (s *StoreNoticeService) Save(notice models.StoreNotice) (models.StoreNotice, error) {
	notice, err := normalizeStoreNotice(notice)
	if err != nil {
		return models.StoreNotice{}, err
	}
	err = s.db.Clauses(clause.OnConflict{
		Columns: []clause.Column{{Name: "app_id"}},
		DoUpdates: clause.AssignmentColumns([]string{
			"updated_at", "enabled", "title", "content",
			"contact_enabled", "contact_mode", "contact_label", "contact_value", "updated_by",
		}),
	}).Create(&notice).Error
	if err != nil {
		return models.StoreNotice{}, err
	}
	return s.Get(notice.AppID)
}

func normalizeStoreNotice(notice models.StoreNotice) (models.StoreNotice, error) {
	invalid := func(words string) (models.StoreNotice, error) {
		return models.StoreNotice{}, &StoreNoticeInvalid{Words: words}
	}
	notice.Title = strings.TrimSpace(notice.Title)
	if len([]rune(notice.Title)) > StoreNoticeTitleMax {
		return invalid("标题最多 200 字")
	}
	notice.Content = normalizeStoreNoticeContent(notice.Content)
	if storeNoticeTextLength(notice.Content) == 0 {
		notice.Content = ""
	}
	if storeNoticeTextLength(notice.Content) > StoreNoticeTextMax || len(notice.Content) > storeNoticeHTMLMax {
		return invalid("正文最多 5000 字")
	}
	notice.ContactLabel = strings.TrimSpace(notice.ContactLabel)
	if len([]rune(notice.ContactLabel)) > storeNoticeLabelMax {
		return invalid("按钮文字最多 50 字")
	}
	notice.ContactValue = strings.TrimSpace(notice.ContactValue)
	if len(notice.ContactValue) > storeNoticeValueMax {
		return invalid("客服地址太长")
	}
	if notice.ContactMode == "" {
		notice.ContactMode = models.StoreNoticeContactLink
	}
	switch notice.ContactMode {
	case models.StoreNoticeContactUpload:
		name, ok := strings.CutPrefix(notice.ContactValue, StoreNoticeImagePrefix)
		if notice.ContactValue != "" && (!ok || !IsStoreNoticeImageName(name)) {
			return invalid("客服图片要重新上传")
		}
	case models.StoreNoticeContactDirect, models.StoreNoticeContactLink:
		if notice.ContactValue != "" && !isHTTPURL(notice.ContactValue) {
			return invalid("客服地址要以 http:// 或 https:// 开头")
		}
	default:
		return invalid("客服入口的方式不对")
	}
	if notice.ContactEnabled && notice.ContactValue == "" {
		return invalid("客服入口开着要有图片或地址")
	}
	if notice.Enabled && notice.Content == "" && !notice.ContactEnabled {
		return invalid("公告开着要有正文或客服入口")
	}
	return notice, nil
}

// StoreNoticeContact is the way to reach the seller a store page offers.
type StoreNoticeContact struct {
	Mode  string `json:"mode"`
	Label string `json:"label"`
	Value string `json:"value"`
}

// StoreNoticeView is what a store page shows of the notice. It is empty while the notice is
// off, has nothing to show or the store is closed, so a draft never shows.
type StoreNoticeView struct {
	Title   string              `json:"title,omitempty"`
	Content string              `json:"content,omitempty"`
	Contact *StoreNoticeContact `json:"contact,omitempty"`
}

// Public reads the notice a store address shows.
func (s *StoreNoticeService) Public(storeID string) (*StoreNoticeView, error) {
	link, app, err := NewStoreCheckoutService(s.db).openStore(storeID)
	if err != nil {
		return nil, err
	}
	view := &StoreNoticeView{}
	if !storeOpen(app, link) {
		return view, nil
	}
	notice, err := s.Get(app.AppID)
	if err != nil || !notice.Enabled {
		return view, err
	}
	view.Title, view.Content = notice.Title, notice.Content
	if notice.ContactEnabled && notice.ContactValue != "" {
		label := notice.ContactLabel
		if label == "" {
			label = storeNoticeLabelWords
		}
		view.Contact = &StoreNoticeContact{Mode: notice.ContactMode, Label: label, Value: notice.ContactValue}
	}
	if view.Content == "" && view.Contact == nil {
		return &StoreNoticeView{}, nil
	}
	return view, nil
}

// ImageLine finds the line whose saved notice shows the uploaded picture name.
func (s *StoreNoticeService) ImageLine(name string) (string, error) {
	if !IsStoreNoticeImageName(name) {
		return "", ErrStoreNoticeImageNotFound
	}
	var notice models.StoreNotice
	err := s.db.Select("app_id").
		Where("contact_mode = ? AND contact_value = ?", models.StoreNoticeContactUpload, StoreNoticeImagePrefix+name).
		Take(&notice).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return "", ErrStoreNoticeImageNotFound
	}
	return notice.AppID, err
}
