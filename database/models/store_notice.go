package models

import "time"

// How a store notice offers the seller's contact.
const (
	StoreNoticeContactUpload = "upload" // a picture uploaded to the platform
	StoreNoticeContactDirect = "direct" // a picture hosted elsewhere
	StoreNoticeContactLink   = "link"   // an address the store shows as a button
)

// StoreNotice is the notice on top of a line's store page: a title, restricted HTML and one way
// to reach the seller. A line has at most one row, overwritten on every save.
type StoreNotice struct {
	AppID     string    `gorm:"primaryKey;size:36;column:app_id" json:"-"`
	CreatedAt time.Time `gorm:"column:created_at" json:"-"`
	UpdatedAt time.Time `gorm:"column:updated_at" json:"updated_at"`

	// Enabled shows the notice; buyers see nothing while it is off or has nothing to show.
	Enabled bool   `gorm:"not null;default:false;column:enabled" json:"enabled"`
	Title   string `gorm:"size:200;not null;default:'';column:title" json:"title"`
	// Content is the HTML as sanitized on save.
	Content string `gorm:"type:text;column:content" json:"content"`

	// ContactValue holds the platform's address of an uploaded picture, a picture address or a
	// link, by ContactMode; an empty ContactLabel reads "联系客服".
	ContactEnabled bool   `gorm:"not null;default:false;column:contact_enabled" json:"contact_enabled"`
	ContactMode    string `gorm:"size:16;not null;default:'link';column:contact_mode" json:"contact_mode"`
	ContactLabel   string `gorm:"size:50;not null;default:'';column:contact_label" json:"contact_label"`
	ContactValue   string `gorm:"size:500;not null;default:'';column:contact_value" json:"contact_value"`

	UpdatedBy string `gorm:"size:36;not null;default:'';column:updated_by" json:"-"`
}

// TableName names the table.
func (StoreNotice) TableName() string {
	return "store_notices"
}
