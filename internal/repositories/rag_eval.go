package repositories

import (
	"agent-desk/internal/models"
	"gorm.io/gorm"
)

func EvaluationTargetsBelong(db *gorm.DB, base int64, model any, ids []int64) bool {
	if len(ids) == 0 {
		return true
	}
	var count int64
	return db.Model(model).Where("knowledge_base_id = ? AND id IN ?", base, ids).Count(&count).Error == nil && count == int64(len(ids))
}
func EvaluationCases(db *gorm.DB, base int64) ([]models.RAGEvalCase, error) {
	var rows []models.RAGEvalCase
	err := db.Where("knowledge_base_id = ?", base).Order("id").Find(&rows).Error
	return rows, err
}
func InsertEvaluationCase(db *gorm.DB, row *models.RAGEvalCase) error { return db.Create(row).Error }
