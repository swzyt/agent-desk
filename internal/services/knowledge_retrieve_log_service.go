package services

import (
	"agent-desk/internal/models"
	"agent-desk/internal/pkg/dto"
	"agent-desk/internal/pkg/dto/request"
	"agent-desk/internal/pkg/enums"
	"fmt"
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
		return nil, fmt.Errorf("invalid knowledge feedback")
	}
	if operator == nil {
		return nil, fmt.Errorf("operator is required")
	}
	logItem := s.Get(req.RetrieveLogID)
	if logItem == nil {
		return nil, fmt.Errorf("retrieve log not found")
	}
	item := &models.KnowledgeFeedback{
		RetrieveLogID:  req.RetrieveLogID,
		FeedbackType:   req.FeedbackType,
		FeedbackReason: req.FeedbackReason,
		UserID:         operator.UserID,
		Remark:         req.Remark,
		CreatedAt:      time.Now(),
	}
	if err := sqls.DB().Create(item).Error; err != nil {
		return nil, err
	}
	return item, nil
}
