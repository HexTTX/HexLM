package models

import "time"

// Cloud variable scopes. A line key is the owner's configuration for the whole line; a user key
// is what one identity stores for itself from its terminal.
const (
	CloudVarScopeLine = "system"
	CloudVarScopeUser = "user"
)

// CloudVarEntry is one cloud variable. Line keys leave EndUserID empty, so one unique index covers
// both scopes on every database.
type CloudVarEntry struct {
	EntryID   string `gorm:"primaryKey;size:36;column:entry_id" json:"entry_id"`
	AppID     string `gorm:"size:36;not null;uniqueIndex:idx_cloud_var_entries_key,priority:1;column:app_id" json:"app_id"`
	Scope     string `gorm:"size:8;not null;uniqueIndex:idx_cloud_var_entries_key,priority:2;column:scope" json:"scope"`
	EndUserID string `gorm:"size:36;not null;default:'';uniqueIndex:idx_cloud_var_entries_key,priority:3;column:end_user_id" json:"end_user_id,omitempty"`
	Key       string `gorm:"size:255;not null;uniqueIndex:idx_cloud_var_entries_key,priority:4;column:var_key" json:"key"`
	Value     string `gorm:"type:text;not null;column:var_value" json:"value"`
	// RequiredFeat locks a line key behind a feature code; user keys never carry one.
	RequiredFeat string `gorm:"size:64;not null;default:'';column:required_feat" json:"required_feat"`
	// Note is what the owner wrote down about a line key; terminals never receive it.
	Note      string    `gorm:"size:255;not null;default:'';column:note" json:"note"`
	CreatedAt time.Time `gorm:"not null;column:created_at" json:"created_at"`
	UpdatedAt time.Time `gorm:"not null;column:updated_at" json:"updated_at"`
}

// TableName returns the table of cloud variables.
func (CloudVarEntry) TableName() string {
	return "cloud_var_entries"
}

// LinkHostEntry is one hosted direct link of a line. The server stores the string only; it never
// fetches what the link points at.
type LinkHostEntry struct {
	EntryID      string `gorm:"primaryKey;size:36;column:entry_id" json:"entry_id"`
	AppID        string `gorm:"size:36;not null;uniqueIndex:idx_link_host_entries_key,priority:1;column:app_id" json:"app_id"`
	Key          string `gorm:"size:255;not null;uniqueIndex:idx_link_host_entries_key,priority:2;column:link_key" json:"key"`
	TargetURL    string `gorm:"type:text;not null;column:target_url" json:"target_url"`
	RequiredFeat string `gorm:"size:64;not null;default:'';column:required_feat" json:"required_feat"`
	// Note is what the owner wrote down about the link; terminals never receive it.
	Note      string    `gorm:"size:255;not null;default:'';column:note" json:"note"`
	CreatedAt time.Time `gorm:"not null;column:created_at" json:"created_at"`
	UpdatedAt time.Time `gorm:"not null;column:updated_at" json:"updated_at"`
}

// TableName returns the table of hosted links.
func (LinkHostEntry) TableName() string {
	return "link_host_entries"
}

// CredHostEntry is one entry of an identity's credential vault. FieldsCipher holds the fields
// sealed with the storage key, bound to the line, the identity and the key, so a row moved to
// another identity does not open. The key stays in plaintext to look entries up.
type CredHostEntry struct {
	EntryID      string    `gorm:"primaryKey;size:36;column:entry_id" json:"-"`
	AppID        string    `gorm:"size:36;not null;uniqueIndex:idx_cred_host_entries_key,priority:1;column:app_id" json:"-"`
	EndUserID    string    `gorm:"size:36;not null;uniqueIndex:idx_cred_host_entries_key,priority:2;column:end_user_id" json:"-"`
	Key          string    `gorm:"size:255;not null;uniqueIndex:idx_cred_host_entries_key,priority:3;column:cred_key" json:"-"`
	FieldsCipher string    `gorm:"type:text;not null;column:fields_cipher" json:"-"`
	CreatedAt    time.Time `gorm:"not null;column:created_at" json:"-"`
	UpdatedAt    time.Time `gorm:"not null;column:updated_at" json:"-"`
}

// TableName returns the table of the credential vault.
func (CredHostEntry) TableName() string {
	return "cred_host_entries"
}

// TelemetryEvent is one event a terminal reported. Events are not deduplicated: a resent batch is
// more data points. Retention and the event type window count from IngestedAt, never from the
// client's OccurredAt.
type TelemetryEvent struct {
	EventID   string `gorm:"primaryKey;size:36;column:event_id" json:"event_id"`
	AppID     string `gorm:"size:36;not null;index:idx_telemetry_events_app_ingested,priority:1;index:idx_telemetry_events_app_type,priority:1;index:idx_telemetry_events_app_user,priority:1;column:app_id" json:"app_id"`
	EndUserID string `gorm:"size:36;not null;index:idx_telemetry_events_app_user,priority:2;column:end_user_id" json:"end_user_id"`
	EventType string `gorm:"size:255;not null;index:idx_telemetry_events_app_type,priority:2;column:event_type" json:"event_type"`
	FeatCode  string `gorm:"size:255;not null;default:'';column:feat_code" json:"feat_code"`
	// Extra is the event's own fields as a JSON object of strings.
	Extra      string    `gorm:"type:text;not null;column:extra" json:"extra"`
	OccurredAt time.Time `gorm:"not null;column:occurred_at" json:"occurred_at"`
	IngestedAt time.Time `gorm:"not null;index:idx_telemetry_events_app_ingested,priority:2;index:idx_telemetry_events_app_type,priority:3;index:idx_telemetry_events_ingested;column:ingested_at" json:"ingested_at"`
}

// TableName returns the table of telemetry events.
func (TelemetryEvent) TableName() string {
	return "telemetry_events"
}
