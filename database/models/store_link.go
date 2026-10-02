package models

import "time"

// StoreLinkIDPrefix starts every StoreID: st plus 16 Base58 characters, a shadow of the line ID
// so the public store never shows the SoftwareID.
const StoreLinkIDPrefix = "st"

// Store link states: the owner's current link, or one replaced or taken back.
const (
	StoreLinkActive  = "Active"
	StoreLinkRetired = "Retired"
)

// StoreLink is one StoreID of a line. The owner has one Active link on each line and every agent
// at most one; replacing a link retires the old row and adds a new one, and a retired link keeps
// answering with a 301 to its owner's current link.
type StoreLink struct {
	StoreID string `gorm:"primaryKey;size:18;column:store_id" json:"store_id"`
	AppID   string `gorm:"size:36;not null;index:idx_store_links_app;column:app_id" json:"app_id"`
	// Empty for the owner's own link.
	AgentID *string `gorm:"size:36;index:idx_store_links_agent;column:agent_id" json:"agent_id,omitempty"`
	Status  string  `gorm:"size:16;not null;column:status" json:"status"`
	// ActiveKey is the line and the owner while the link is Active, and empty once retired. Its
	// unique index keeps one Active link per owner; an empty agent part stands for the owner, so
	// no database has to compare NULLs inside a unique index.
	ActiveKey *string   `gorm:"size:80;uniqueIndex:idx_store_links_active;column:active_key" json:"-"`
	CreatedAt time.Time `gorm:"not null;column:created_at" json:"created_at"`
}

// TableName returns the table of store links.
func (StoreLink) TableName() string {
	return "store_links"
}

// StoreLinkActiveKey is the ActiveKey of an owner's Active link on a line.
func StoreLinkActiveKey(appID string, agentID *string) string {
	if agentID == nil {
		return appID + ":"
	}
	return appID + ":" + *agentID
}
