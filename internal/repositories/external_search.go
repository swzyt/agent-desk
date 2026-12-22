package repositories

import (
	"agent-desk/internal/models"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func SearchPolicy(db *gorm.DB, scope string, id int64) (models.ExternalSearchPolicy, error) {
	var row models.ExternalSearchPolicy
	err := db.Where("scope = ? AND scope_id = ?", scope, id).Limit(1).Find(&row).Error
	return row, err
}
func SaveSearchPolicy(db *gorm.DB, row models.ExternalSearchPolicy, version int64) bool {
	if version == 0 {
		return db.Create(&row).Error == nil
	}
	res := db.Model(&models.ExternalSearchPolicy{}).Where("scope = ? AND scope_id = ? AND version = ?", row.Scope, row.ScopeID, version).Select("Document", "TenantID", "TeamID", "OwnerID", "Version").Updates(&row)
	return res.Error == nil && res.RowsAffected == 1
}
func ReserveSearchCost(db *gorm.DB, row models.ExternalSearchUsage, cost int64, limit *int64) (bool, bool, error) {
	if err := db.Clauses(clause.OnConflict{DoNothing: true}).Create(&row).Error; err != nil {
		return false, false, err
	}
	q := db.Model(&models.ExternalSearchUsage{}).Where("scope = ? AND scope_id = ? AND period = ?", row.Scope, row.ScopeID, row.Period)
	if limit != nil {
		q = q.Where("spent <= ?", *limit-cost)
	}
	res := q.Update("spent", gorm.Expr("spent + ?", cost))
	if res.Error != nil || res.RowsAffected != 1 {
		return false, false, res.Error
	}
	if limit == nil {
		return true, false, nil
	}
	if err := db.First(&row).Error; err != nil {
		return false, false, err
	}
	threshold := *limit - *limit/5
	return true, row.Spent >= threshold && row.Spent-cost < threshold, nil
}
