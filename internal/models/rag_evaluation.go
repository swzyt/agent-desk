package models

import "time"

// KnowledgeBaseAccess is an explicit per-user grant. Absence means denied.
type KnowledgeBaseAccess struct {
	ID              int64      `gorm:"primaryKey;autoIncrement"`
	KnowledgeBaseID int64      `gorm:"type:bigint;not null;index;uniqueIndex:uk_kb_access_user"`
	UserID          int64      `gorm:"type:bigint;not null;index;uniqueIndex:uk_kb_access_user"`
	Role            string     `gorm:"type:varchar(20);not null;default:'read';index"`
	GrantedBy       int64      `gorm:"type:bigint;not null;default:0"`
	RevokedAt       *time.Time `gorm:"index"`
	AuditFields
}

// RAGEvalCase is a frozen, user-authored retrieval sample.
type RAGEvalCase struct {
	ID                  int64  `gorm:"primaryKey;autoIncrement"`
	KnowledgeBaseID     int64  `gorm:"type:bigint;not null;index"`
	Question            string `gorm:"type:text;not null"`
	ExpectedAnswer      string `gorm:"type:text"`
	PositiveChunkIDs    string `gorm:"type:text"`
	PositiveDocumentIDs string `gorm:"type:text"`
	PositiveFAQIDs      string `gorm:"type:text"`
	IsPositive          bool   `gorm:"not null;index"`
	AuditFields
}

// RAGEvalRun freezes execution inputs and owns result rows.
type RAGEvalRun struct {
	ID              int64  `gorm:"primaryKey;autoIncrement"`
	KnowledgeBaseID int64  `gorm:"type:bigint;not null;index"`
	CreatedBy       int64  `gorm:"type:bigint;not null;index"`
	Status          string `gorm:"type:varchar(20);not null;default:'pending';index"`
	ConfigJSON      string `gorm:"type:text"`
	SummaryJSON     string `gorm:"type:text"`
	StartedAt       *time.Time
	FinishedAt      *time.Time
	AuditFields
}

// RAGEvalResult stores ranked hits and judgment evidence for one sample.
type RAGEvalResult struct {
	ID              int64  `gorm:"primaryKey;autoIncrement"`
	RunID           int64  `gorm:"type:bigint;not null;index"`
	CaseID          int64  `gorm:"type:bigint;not null;index"`
	KnowledgeBaseID int64  `gorm:"type:bigint;not null;index"`
	SampleJSON      string `gorm:"type:text"`
	AnswerJSON      string `gorm:"type:text"`
	ObservationJSON string `gorm:"type:text"`
	HitsJSON        string `gorm:"type:text"`
	ContextJSON     string `gorm:"type:text"`
	ErrorMessage    string `gorm:"type:text"`
	LatencyMs       int64  `gorm:"type:bigint;not null;default:0"`
	Grounded        *bool
	Consistent      *bool
	AuditFields
}

type RAGEvalExport struct {
	ID              int64 `gorm:"primaryKey;autoIncrement"`
	KnowledgeBaseID int64 `gorm:"not null;index"`
	RunID           int64 `gorm:"not null;index"`
	AuditFields
}
