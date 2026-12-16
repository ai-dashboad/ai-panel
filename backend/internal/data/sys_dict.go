package data

import "time"

// SysDictType is a system dictionary category (admin-maintainable).
type SysDictType struct {
	ID        int64     `gorm:"primaryKey"`
	TypeCode  string    `gorm:"column:type_code;size:64;uniqueIndex;not null"`
	Name      string    `gorm:"size:128;not null"`
	Remark    string    `gorm:"size:512"`
	Enabled   bool      `gorm:"default:true"`
	CreatedAt time.Time `gorm:"not null"`
	UpdatedAt time.Time `gorm:"not null"`
}

func (SysDictType) TableName() string { return "t_sys_dict_type" }

// SysDictItem is one entry under a dictionary type.
type SysDictItem struct {
	ID        int64     `gorm:"primaryKey"`
	TypeCode  string    `gorm:"column:type_code;size:64;uniqueIndex:uk_sys_dict_item;not null;index"`
	ItemCode  string    `gorm:"column:item_code;size:128;uniqueIndex:uk_sys_dict_item;not null"`
	Label     string    `gorm:"size:256;not null"`
	Value     string    `gorm:"type:text"` // plain text or JSON
	Sort      int       `gorm:"default:0"`
	Enabled   bool      `gorm:"default:true"`
	Remark    string    `gorm:"size:512"`
	CreatedAt time.Time `gorm:"not null"`
	UpdatedAt time.Time `gorm:"not null"`
}

func (SysDictItem) TableName() string { return "t_sys_dict_item" }

// Well-known dictionary type codes.
const (
	DictModelFeature  = "model_feature"
	DictParamProfile  = "param_profile"
	DictContextPolicy = "context_policy"
	DictModelAlias    = "model_alias"
	DictGatewayFlag   = "gateway_flag"
)

// Context policy item codes / values.
const (
	DictItemContextMode = "mode"
	ContextPolicySoft   = "soft"
	ContextPolicyClosed = "fail_closed"
)
