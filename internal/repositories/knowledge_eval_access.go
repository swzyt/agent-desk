package repositories

import (
	"agent-desk/internal/models"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"time"
)

func HasKnowledgeEvalRole(db *gorm.DB, userID, baseID int64, roles []string) bool {
	var count int64
	err := db.Model(&models.KnowledgeBaseAccess{}).Where("user_id = ? AND knowledge_base_id = ? AND revoked_at IS NULL AND role IN ?", userID, baseID, roles).Count(&count).Error
	return err == nil && count == 1
}

func SetKnowledgeEvalRole(db *gorm.DB, userID, baseID, actorID int64, role string) error {
	if role == "" {
		return db.Model(&models.KnowledgeBaseAccess{}).Where("knowledge_base_id = ? AND user_id = ?", baseID, userID).Updates(map[string]any{"revoked_at": time.Now(), "update_user_id": actorID}).Error
	}
	grant := models.KnowledgeBaseAccess{UserID: userID, KnowledgeBaseID: baseID, GrantedBy: actorID, Role: role}
	return db.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "knowledge_base_id"}, {Name: "user_id"}}, DoUpdates: clause.AssignmentColumns([]string{"role", "granted_by", "revoked_at", "updated_at"})}).Create(&grant).Error
}
