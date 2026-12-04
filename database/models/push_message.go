package models

import "time"

// Priorities of an in-client message. A mandatory one reaches the identity whatever it turned
// off; a promotional one obeys the marketing switch, the daily cap and the quiet period.
const (
	PushPriorityMandatory = "mandatory"
	PushPriorityPromo     = "promo"
)

// Scenes the server writes in-client messages for; a message an owner sends by hand has none.
const (
	PushSceneExpiryAhead  = "expiry_ahead"
	PushSceneFreezeEnding = "freeze_ending"
	// PushSceneEnforceNotice tells an identity it is under an enforcement; mandatory, and it rides
	// along until the enforcement ends.
	PushSceneEnforceNotice = "enforce_notice"
	// PushSceneAppealResult tells an identity how its appeal ended; mandatory, one text for each
	// verdict, stored as the variant.
	PushSceneAppealResult = "appeal_result"
)

// PushMessage is one in-client message waiting under one identity. It rides along on the next
// daily response, or on a fetch when the terminal is idle, until the terminal acknowledges it or
// it is withdrawn; there is no delivery count, riding along is not a delivery of its own.
type PushMessage struct {
	MsgID     string    `gorm:"primaryKey;size:36;column:msg_id" json:"msg_id"`
	AppID     string    `gorm:"size:36;not null;index:idx_push_messages_app;column:app_id" json:"app_id"`
	EndUserID string    `gorm:"size:36;not null;index:idx_push_messages_pending,priority:1;uniqueIndex:idx_push_messages_scene,priority:1;column:end_user_id" json:"end_user_id"`
	StyleID   uint32    `gorm:"not null;column:style_id" json:"style_id"`
	Priority  string    `gorm:"size:16;not null;column:priority" json:"priority"`
	Content   string    `gorm:"type:text;not null;column:content" json:"content"`
	CreatedAt time.Time `gorm:"not null;index:idx_push_messages_pending,priority:2;index:idx_push_messages_created;column:created_at" json:"created_at"`
	// AckedAt settles the message: the terminal showed it.
	AckedAt *time.Time `gorm:"index:idx_push_messages_acked_at;column:acked_at" json:"acked_at,omitempty"`
	// WithdrawnAt stops the message riding along without an acknowledgement: the owner withdrew
	// it, the reason for a scene message went away, or a manual one waited too long.
	WithdrawnAt *time.Time `gorm:"index:idx_push_messages_withdrawn_at;column:withdrawn_at" json:"withdrawn_at,omitempty"`
	// Scene is why the server wrote the message; empty for one an owner sent.
	Scene string `gorm:"size:32;not null;default:'';uniqueIndex:idx_push_messages_scene,priority:2;column:scene" json:"scene"`
	// SceneKey is the moment the scene is about: the expiry for an expiry reminder, the end of the
	// freeze for a freeze reminder, the moment the enforcement took effect for an enforcement
	// notice. With the identity and the scene it is unique, so one cause
	// yields one message even across a restart; empty for manual messages, which never collide.
	SceneKey *time.Time `gorm:"uniqueIndex:idx_push_messages_scene,priority:3;column:scene_key" json:"scene_key,omitempty"`
	// RecordID names the enforcement a notice is about; only enforcement notices carry it.
	RecordID *string `gorm:"size:36;column:record_id" json:"record_id,omitempty"`
	// SendID is the owner's send the message came from.
	SendID *string `gorm:"size:36;index:idx_push_messages_send;column:send_id" json:"send_id,omitempty"`
}

// TableName returns the table of in-client messages.
func (PushMessage) TableName() string {
	return "push_messages"
}

// PushSend is one send by an owner, to one identity or to everyone a filter matched at that
// moment; its messages point back at it. The counts stay after the messages are purged.
type PushSend struct {
	SendID          string `gorm:"primaryKey;size:36;column:send_id" json:"send_id"`
	AppID           string `gorm:"size:36;not null;index:idx_push_sends_app_created,priority:1;column:app_id" json:"app_id"`
	SenderAccountID string `gorm:"size:36;not null;column:sender_account_id" json:"sender_account_id"`
	Priority        string `gorm:"size:16;not null;column:priority" json:"priority"`
	StyleID         uint32 `gorm:"not null;column:style_id" json:"style_id"`
	Content         string `gorm:"type:text;not null;column:content" json:"content"`
	TargetCount     int    `gorm:"not null;column:target_count" json:"target_count"`
	QueuedCount     int    `gorm:"not null;column:queued_count" json:"queued_count"`
	// The four reasons a matched identity got nothing: marketing turned off, a marketing message
	// already received in the last day, a full queue, a manual hold.
	SkipOptOut int       `gorm:"not null;column:skip_opt_out" json:"skip_opt_out"`
	SkipCapped int       `gorm:"not null;column:skip_capped" json:"skip_capped"`
	SkipFull   int       `gorm:"not null;column:skip_full" json:"skip_full"`
	SkipHeld   int       `gorm:"not null;column:skip_held" json:"skip_held"`
	SeenCount  int       `gorm:"not null;column:seen_count" json:"seen_count"`
	CreatedAt  time.Time `gorm:"not null;index:idx_push_sends_app_created,priority:2;column:created_at" json:"created_at"`
	// EndUserID is the one identity sent to; empty for a filtered send, or once it is erased.
	EndUserID *string `gorm:"size:36;column:end_user_id" json:"end_user_id,omitempty"`
	// Filter is the filter of a filtered send as JSON, empty for a send to one identity.
	Filter      string     `gorm:"size:255;not null;default:'';column:filter" json:"filter"`
	WithdrawnAt *time.Time `gorm:"column:withdrawn_at" json:"withdrawn_at,omitempty"`
}

// TableName returns the table of owner sends.
func (PushSend) TableName() string {
	return "push_sends"
}

// ReachSceneText is what an owner wants said for one scene on one line. Without an enabled row a
// promotional scene sends nothing.
type ReachSceneText struct {
	TextID  string `gorm:"primaryKey;size:36;column:text_id" json:"text_id"`
	AppID   string `gorm:"size:36;not null;uniqueIndex:idx_reach_scene_texts_scene,priority:1;column:app_id" json:"app_id"`
	Scene   string `gorm:"size:32;not null;uniqueIndex:idx_reach_scene_texts_scene,priority:2;column:scene" json:"scene"`
	Variant string `gorm:"size:16;not null;default:'';uniqueIndex:idx_reach_scene_texts_scene,priority:3;column:variant" json:"variant"`
	Enabled bool   `gorm:"not null;column:enabled" json:"enabled"`
	StyleID uint32 `gorm:"not null;column:style_id" json:"style_id"`
	// Content may hold the scene's placeholders; they are filled in when a message is written.
	Content   string    `gorm:"type:text;not null;column:content" json:"content"`
	UpdatedAt time.Time `gorm:"not null;column:updated_at" json:"updated_at"`
}

// TableName returns the table of scene texts.
func (ReachSceneText) TableName() string {
	return "reach_scene_texts"
}
