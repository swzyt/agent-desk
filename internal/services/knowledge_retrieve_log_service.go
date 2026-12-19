package services

import (
	"agent-desk/internal/models"
	"agent-desk/internal/pkg/dto"
	"agent-desk/internal/pkg/dto/request"
	"agent-desk/internal/pkg/enums"
	"agent-desk/internal/pkg/errorsx"
	"agent-desk/internal/repositories"
	"time"

	"agent-desk/internal/pkg/httpx/params"

	"github.com/mlogclub/simple/sqls"
)

var KnowledgeRetrieveLogService = newKnowledgeRetrieveLogService()

func newKnowledgeRetrieveLogService() *knowledgeRetrieveLogService {
	return &knowledgeRetrieveLogService{}
}

type knowledgeRetrieveLogService struct {
}

func (s *knowledgeRetrieveLogService) Get(id int64) *models.KnowledgeRetrieveLog {
	ret := &models.KnowledgeRetrieveLog{}
	if err := sqls.DB().First(ret, "id = ?", id).Error; err != nil {
		return nil
	}
	return ret
}

func (s *knowledgeRetrieveLogService) FindPageByParams(params *params.QueryParams) (list []models.KnowledgeRetrieveLog, paging *sqls.Paging) {
	cnd := &params.Cnd
	cnd.Find(sqls.DB(), &list)
	count := cnd.Count(sqls.DB(), &models.KnowledgeRetrieveLog{})
	paging = &sqls.Paging{
		Page:  cnd.Paging.Page,
		Limit: cnd.Paging.Limit,
		Total: count,
	}
	return
}

func (s *knowledgeRetrieveLogService) FindHitsByRetrieveLogID(retrieveLogID int64) []models.KnowledgeRetrieveHit {
	if retrieveLogID <= 0 {
		return nil
	}
	var list []models.KnowledgeRetrieveHit
	sqls.DB().Where("retrieve_log_id = ?", retrieveLogID).Order("rank_no asc, id asc").Find(&list)
	return list
}

func (s *knowledgeRetrieveLogService) CreateFeedback(req request.CreateKnowledgeFeedbackRequest, operator *dto.AuthPrincipal) (*models.KnowledgeFeedback, error) {
	if req.RetrieveLogID <= 0 || req.FeedbackType < int(enums.KnowledgeFeedbackTypeLike) || req.FeedbackType > int(enums.KnowledgeFeedbackTypeOther) {
		return nil, errorsx.InvalidParamI18n("error.knowledgeFeedback.invalid")
	}
	if operator == nil {
		return nil, errorsx.UnauthorizedI18n("error.auth.expired")
	}
	item := &models.KnowledgeFeedback{
		RetrieveLogID:  req.RetrieveLogID,
		FeedbackType:   req.FeedbackType,
		FeedbackReason: req.FeedbackReason,
		UserID:         operator.UserID,
		Remark:         req.Remark,
		CreatedAt:      time.Now(),
	}
	err := sqls.WithTransaction(func(ctx *sqls.TxContext) error {
		return repositories.SaveKnowledgeFeedback(ctx.Tx, item)
	})
	if err != nil {
		return nil, errorsx.BusinessErrorI18n(500, "error.knowledgeFeedback.saveFailed")
	}
	return item, nil
}
