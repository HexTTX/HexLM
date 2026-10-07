package models

import "time"

// Providers a line's cloud functions can run on. Only Aliyun is built; the other vendors of the
// design come one by one when an owner needs them.
const FuncProviderAliyun = "aliyun"

// FuncAccount is the cloud vendor account of a line, at most one: the server signs in as KeyID and
// assumes RoleArn to hand out temporary credentials for one function at a time. The secret is
// stored encrypted and never returned.
type FuncAccount struct {
	AppID     string    `gorm:"primaryKey;size:36;column:app_id" json:"app_id"`
	Provider  string    `gorm:"size:16;not null;column:provider" json:"provider"`
	KeyID     string    `gorm:"size:128;not null;column:key_id" json:"-"`
	VendorKey string    `gorm:"type:text;not null;column:vendor_key" json:"-"`
	RoleArn   string    `gorm:"size:255;not null;column:role_arn" json:"role_arn"`
	UpdatedAt time.Time `gorm:"not null;column:updated_at" json:"updated_at"`
	UpdatedBy string    `gorm:"size:36;not null;default:'';column:updated_by" json:"-"`
}

// TableName returns the table of cloud vendor accounts.
func (FuncAccount) TableName() string {
	return "func_accounts"
}

// FuncCredential is one cloud function of a line. FunctionID is the owner's name for it, which
// the client asks a credential for; Region and FunctionName locate it at the vendor. The last
// failure to trade a credential stays on the row for the console.
type FuncCredential struct {
	ID           string     `gorm:"primaryKey;size:36;column:id" json:"id"`
	AppID        string     `gorm:"size:36;not null;uniqueIndex:idx_func_credentials_app_function,priority:1;column:app_id" json:"app_id"`
	FunctionID   string     `gorm:"size:64;not null;uniqueIndex:idx_func_credentials_app_function,priority:2;column:function_id" json:"function_id"`
	Region       string     `gorm:"size:32;not null;column:region" json:"region"`
	FunctionName string     `gorm:"size:128;not null;column:function_name" json:"function_name"`
	RequiredFeat string     `gorm:"size:64;not null;default:'';column:required_feat" json:"required_feat"`
	LastFailure  string     `gorm:"size:512;not null;default:'';column:last_failure" json:"last_failure"`
	LastFailedAt *time.Time `gorm:"column:last_failed_at" json:"last_failed_at"`
	CreatedAt    time.Time  `gorm:"not null;column:created_at" json:"created_at"`
	UpdatedAt    time.Time  `gorm:"not null;column:updated_at" json:"updated_at"`
}

// TableName returns the table of cloud functions.
func (FuncCredential) TableName() string {
	return "func_credentials"
}
