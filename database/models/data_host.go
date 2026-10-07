package models

import "time"

// DataHostCfg is the quota per person an owner set for a line's hosted files; the row being there is
// what turns data hosting on. Removing it only stops new uploads: what people keep stays theirs to
// list, download and delete.
type DataHostCfg struct {
	AppID        string    `gorm:"primaryKey;size:36;column:app_id" json:"app_id"`
	PerUserBytes int64     `gorm:"not null;column:per_user_bytes" json:"per_user_bytes"`
	UpdatedAt    time.Time `gorm:"not null;column:updated_at" json:"updated_at"`
	UpdatedBy    string    `gorm:"size:36;not null;default:'';column:updated_by" json:"-"`
}

// TableName returns the table of data hosting quotas.
func (DataHostCfg) TableName() string {
	return "data_host_cfgs"
}

// DataHostObject is one file an identity keeps on the server. Key is the name the client gave it
// and never part of the path: the file lies under the line and identity, named by ObjectID, sealed
// with the storage key. A row is written only once the upload is complete.
type DataHostObject struct {
	ObjectID   string    `gorm:"primaryKey;size:36;column:object_id" json:"object_id"`
	AppID      string    `gorm:"size:36;not null;uniqueIndex:idx_data_host_objects_owner_key,priority:1;column:app_id" json:"app_id"`
	EndUserID  string    `gorm:"size:36;not null;uniqueIndex:idx_data_host_objects_owner_key,priority:2;column:end_user_id" json:"end_user_id"`
	Key        string    `gorm:"size:128;not null;uniqueIndex:idx_data_host_objects_owner_key,priority:3;column:object_key" json:"key"`
	SizeBytes  int64     `gorm:"not null;column:size_bytes" json:"size_bytes"`
	UploadedAt time.Time `gorm:"not null;column:uploaded_at" json:"uploaded_at"`
}

// TableName returns the table of hosted files.
func (DataHostObject) TableName() string {
	return "data_host_objects"
}
