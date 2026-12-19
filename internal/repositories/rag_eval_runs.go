package repositories

import (
	"agent-desk/internal/models"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func CreateEvaluationRun(db *gorm.DB, run *models.RAGEvalRun) error { return db.Create(run).Error }
func RecordEvaluationResults(db *gorm.DB, run *models.RAGEvalRun, results []models.RAGEvalResult) error {
	if err := db.CreateInBatches(results, 20).Error; err != nil {
		return err
	}
	return db.Model(run).Select("status", "summary_json", "finished_at").Updates(run).Error
}
func EvaluationRuns(db *gorm.DB, base int64) ([]models.RAGEvalRun, error) {
	var rows []models.RAGEvalRun
	err := db.Select("id", "status", "config_json", "summary_json", "started_at", "finished_at").Where("knowledge_base_id = ?", base).Order("id DESC").Find(&rows).Error
	return rows, err
}
func EvaluationResults(db *gorm.DB, base, run int64) ([]models.RAGEvalResult, error) {
	var parent models.RAGEvalRun
	if err := db.Where("knowledge_base_id = ? AND id = ?", base, run).First(&parent).Error; err != nil {
		return nil, err
	}
	var rows []models.RAGEvalResult
	err := db.Where("knowledge_base_id = ? AND run_id = ?", base, run).Order("id").Find(&rows).Error
	return rows, err
}
func CreateEvaluationExport(db *gorm.DB, row *models.RAGEvalExport) error {
	return db.Create(row).Error
}
func EvaluationExport(db *gorm.DB, base, id int64) (models.RAGEvalExport, error) {
	var row models.RAGEvalExport
	err := db.Where("knowledge_base_id = ? AND id = ?", base, id).First(&row).Error
	return row, err
}

func LockEvaluationRun(db *gorm.DB, base, run int64) error {
	return db.Clauses(clause.Locking{Strength: "UPDATE"}).Where("knowledge_base_id = ? AND id = ?", base, run).First(&models.RAGEvalRun{}).Error
}
func SaveEvaluationReview(db *gorm.DB, row *models.RAGEvalResult) error {
	return db.Model(row).Select("observation_json", "grounded", "consistent").Updates(row).Error
}
func UpdateEvaluationSummary(db *gorm.DB, run int64, summary string) error {
	return db.Model(&models.RAGEvalRun{}).Where("id = ?", run).Update("summary_json", summary).Error
}
