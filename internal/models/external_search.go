package models

import "time"

type ExternalSearchPolicy struct {
	Scope    string `gorm:"primaryKey;size:16;autoIncrement:false"`
	ScopeID  int64  `gorm:"primaryKey;autoIncrement:false"`
	TenantID int64
	TeamID   int64
	OwnerID  int64
	Document string `gorm:"type:text;not null"`
	Version  int64
}

type ExternalSearchUsage struct {
	Scope   string `gorm:"primaryKey;size:16"`
	ScopeID int64  `gorm:"primaryKey;autoIncrement:false"`
	Period  string `gorm:"primaryKey;size:10"`
	Spent   int64
}

type ExternalSearchEvent struct {
	ID         int64 `gorm:"primaryKey"`
	AgentID    int64 `gorm:"index"`
	TenantID   int64 `gorm:"index"`
	OperatorID int64
	Scope      string `gorm:"size:16"`
	ScopeID    int64
	Provider   string `gorm:"size:16"`
	Code       string `gorm:"size:64"`
	Cost       int64
	CreatedAt  time.Time
}
