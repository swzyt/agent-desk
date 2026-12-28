package repositories

import (
	"agent-desk/internal/models"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// SaveKnowledgeFeedback serializes submissions for a log in the caller's transaction.
func SaveKnowledgeFeedback(db *gorm.DB, item *models.KnowledgeFeedback) error {
	var log models.KnowledgeRetrieveLog
	if db.Dialector.Name() == "sqlite" {
		// Acquire the SQLite write lock before reading to avoid a deferred lock upgrade.
		if err := db.Model(&log).Where("id = ?", item.RetrieveLogID).UpdateColumn("id", gorm.Expr("id")).Error; err != nil {
			return err
		}
	}
	if err := db.Clauses(clause.Locking{Strength: "UPDATE"}).Select("id").First(&log, item.RetrieveLogID).Error; err != nil {
		return err
	}
	// Return the earliest matching row, including feedback saved by older versions.
	return db.Where("retrieve_log_id = ? AND user_id = ? AND feedback_type = ? AND feedback_reason = ? AND remark = ?", item.RetrieveLogID, item.UserID, item.FeedbackType, item.FeedbackReason, item.Remark).FirstOrCreate(item).Error
}
