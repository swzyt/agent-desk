package services

import (
	"agent-desk/internal/pkg/constants"
	"agent-desk/internal/pkg/dto"
	"agent-desk/internal/pkg/errorsx"
	"agent-desk/internal/repositories"
	"github.com/mlogclub/simple/sqls"
	"slices"

	"gorm.io/gorm"
)

const (
	KnowledgeAccessRead  = "read"
	KnowledgeAccessAdmin = "admin"
)

// KnowledgeEvalAccess checks the current grant against the resource owner.
// It deliberately performs a fresh query for every request so revocation also
// invalidates access to historical runs and generated export files.
func KnowledgeEvalAccess(db *gorm.DB, userID, knowledgeBaseID int64, globalAdmin bool, requiredRole string) bool {
	if db == nil || userID <= 0 || knowledgeBaseID <= 0 {
		return false
	}
	if requiredRole != KnowledgeAccessRead && requiredRole != KnowledgeAccessAdmin {
		return false
	}
	if globalAdmin {
		return true
	}
	roles := []string{KnowledgeAccessAdmin}
	if requiredRole == KnowledgeAccessRead {
		roles = append(roles, KnowledgeAccessRead)
	}
	return repositories.HasKnowledgeEvalRole(db, userID, knowledgeBaseID, roles)
}

func SetKnowledgeEvaluationRole(actor *dto.AuthPrincipal, userID, baseID int64, role string) error {
	if actor == nil || !slices.Contains(actor.Roles, constants.RoleCodeSuperAdmin) {
		return errorsx.ForbiddenI18n("error.e0225")
	}
	if userID <= 0 || baseID <= 0 || (role != "" && role != KnowledgeAccessRead && role != KnowledgeAccessAdmin) {
		return errorsx.InvalidParamI18n("error.eval_grant")
	}
	return sqls.WithTransaction(func(ctx *sqls.TxContext) error {
		if repositories.KnowledgeBaseRepository.Get(ctx.Tx, baseID) == nil || repositories.UserRepository.Get(ctx.Tx, userID) == nil {
			return errorsx.InvalidParamI18n("error.eval_grant")
		}
		if err := repositories.SetKnowledgeEvalRole(ctx.Tx, userID, baseID, actor.UserID, role); err != nil {
			return errorsx.BusinessErrorI18n(500, "error.eval_grant_save")
		}
		return nil
	})
}
