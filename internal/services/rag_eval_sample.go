package services

import (
	"agent-desk/internal/models"
	"agent-desk/internal/pkg/constants"
	"agent-desk/internal/pkg/dto"
	"agent-desk/internal/pkg/dto/request"
	"agent-desk/internal/pkg/errorsx"
	"agent-desk/internal/repositories"
	"encoding/json"
	"github.com/mlogclub/simple/sqls"
	"gorm.io/gorm"
	"slices"
	"strings"
)

func requireEvaluationRole(db *gorm.DB, actor *dto.AuthPrincipal, base int64, role string) error {
	if actor == nil || !KnowledgeEvalAccess(db, actor.UserID, base, slices.Contains(actor.Roles, constants.RoleCodeSuperAdmin), role) {
		return errorsx.ForbiddenI18n("error.e0225")
	}
	return nil
}

func CreateEvaluationSample(actor *dto.AuthPrincipal, base int64, s request.RetrievalSample) (int64, error) {
	var id int64
	err := sqls.WithTransaction(func(ctx *sqls.TxContext) error {
		if err := requireEvaluationRole(ctx.Tx, actor, base, KnowledgeAccessAdmin); err != nil {
			return err
		}
		s.Question = strings.TrimSpace(s.Question)
		labels := len(s.ChunkIDs) + len(s.DocumentIDs) + len(s.FAQIDs)
		if s.Question == "" || len(s.Question) > 16000 || labels > 100 || s.Positive != (labels > 0) || repositories.KnowledgeBaseRepository.Get(ctx.Tx, base) == nil {
			return errorsx.InvalidParamI18n("error.eval_sample")
		}
		if !repositories.EvaluationTargetsBelong(ctx.Tx, base, &models.KnowledgeChunk{}, s.ChunkIDs) || !repositories.EvaluationTargetsBelong(ctx.Tx, base, &models.KnowledgeDocument{}, s.DocumentIDs) || !repositories.EvaluationTargetsBelong(ctx.Tx, base, &models.KnowledgeFAQ{}, s.FAQIDs) {
			return errorsx.InvalidParamI18n("error.eval_sample")
		}
		encode := func(ids []int64) string { data, _ := json.Marshal(ids); return string(data) }
		row := models.RAGEvalCase{KnowledgeBaseID: base, Question: s.Question, ExpectedAnswer: s.ExpectedAnswer, IsPositive: s.Positive, PositiveChunkIDs: encode(s.ChunkIDs), PositiveDocumentIDs: encode(s.DocumentIDs), PositiveFAQIDs: encode(s.FAQIDs)}
		if err := repositories.InsertEvaluationCase(ctx.Tx, &row); err != nil {
			return errorsx.BusinessErrorI18n(500, "error.eval_storage")
		}
		id = row.ID
		return nil
	})
	return id, err
}
