package services

import (
	"agent-desk/internal/ai/rag"
	"agent-desk/internal/ai/rag/evaluation"
	"agent-desk/internal/models"
	"agent-desk/internal/pkg/dto"
	"agent-desk/internal/pkg/dto/request"
	"agent-desk/internal/pkg/errorsx"
	"agent-desk/internal/repositories"
	"context"
	"encoding/json"
	"time"

	"github.com/mlogclub/simple/sqls"
)

func evalStorageError() error { return errorsx.BusinessErrorI18n(500, "error.eval_storage") }
func RunEvaluation(ctx context.Context, actor *dto.AuthPrincipal, base int64) (int64, error) {
	var samples []models.RAGEvalCase
	var options request.KnowledgeAnswerRequest
	now := time.Now()
	run := models.RAGEvalRun{KnowledgeBaseID: base, StartedAt: &now, Status: "running"}
	err := sqls.WithTransaction(func(tx *sqls.TxContext) error {
		if err := requireEvaluationRole(tx.Tx, actor, base, KnowledgeAccessAdmin); err != nil {
			return err
		}
		kb := repositories.KnowledgeBaseRepository.Get(tx.Tx, base)
		if kb == nil {
			return errorsx.InvalidParamI18n("error.e0283")
		}
		var err error
		samples, err = repositories.EvaluationCases(tx.Tx, base)
		if err != nil {
			return evalStorageError()
		}
		if len(samples) == 0 {
			return errorsx.InvalidParamI18n("error.eval_empty")
		}
		options = request.KnowledgeAnswerRequest{KnowledgeBaseIDs: []int64{base}, TopK: kb.DefaultTopK, RerankLimit: kb.DefaultRerankLimit, ScoreThreshold: kb.DefaultScoreThreshold, AnswerMode: kb.AnswerMode, Channel: "evaluation", Scene: "qa"}
		frozen, err := json.Marshal(struct {
			Options request.KnowledgeAnswerRequest
			Samples []models.RAGEvalCase
		}{options, samples})
		if err != nil {
			return evalStorageError()
		}
		run.ConfigJSON = string(frozen)
		run.CreatedBy = actor.UserID
		if repositories.CreateEvaluationRun(tx.Tx, &run) != nil {
			return evalStorageError()
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	observations := make([]evaluation.Observation, 0, len(samples))
	results := make([]models.RAGEvalResult, 0, len(samples))
	for _, sample := range samples {
		if err := requireEvaluationRole(sqls.DB(), actor, base, KnowledgeAccessAdmin); err != nil {
			_, _ = failEvaluationRun(run, evalStorageError())
			return 0, err
		}
		options.Question = sample.Question
		item := models.RAGEvalResult{RunID: run.ID, CaseID: sample.ID, KnowledgeBaseID: base}
		frozen, _ := json.Marshal(sample)
		item.SampleJSON = string(frozen)
		obs := evaluation.Observation{Positive: sample.IsPositive}
		var targets evaluation.Targets
		resultsForSample, err := rag.Retrieve.RetrieveWithRerank(ctx, rag.RetrieveRequest{KnowledgeBaseIDs: options.KnowledgeBaseIDs, Query: options.Question, TopK: options.TopK, ScoreThreshold: options.ScoreThreshold}, options.RerankLimit)
		if err != nil || json.Unmarshal([]byte(sample.PositiveChunkIDs), &targets.ChunkIDs) != nil || json.Unmarshal([]byte(sample.PositiveDocumentIDs), &targets.DocumentIDs) != nil || json.Unmarshal([]byte(sample.PositiveFAQIDs), &targets.FaqIDs) != nil {
			obs.Failed = true
			item.ErrorMessage = "evaluation_failed"
		} else {
			hits := make([]evaluation.Hit, 0, len(resultsForSample))
			contextHits := make([]map[string]any, 0, len(resultsForSample))
			for _, hit := range resultsForSample {
				hits = append(hits, evaluation.Hit{ChunkID: hit.ChunkID, DocumentID: hit.DocumentID, FaqID: hit.FaqID})
				contextHits = append(contextHits, map[string]any{"chunkId": hit.ChunkID, "documentId": hit.DocumentID, "faqId": hit.FaqID, "title": hit.Title, "content": hit.Content, "score": hit.Score})
			}
			obs.Ranking = evaluation.Score(targets, hits)
			obs.Empty = len(hits) == 0
			obs.Fallback = obs.Empty
			retrievalMs := int64(0)
			obs.RetrievalMs = &retrievalMs
			content, err := json.Marshal(contextHits)
			if err != nil {
				return failEvaluationRun(run, evalStorageError())
			}
			item.ContextJSON = string(content)
			item.HitsJSON = string(content)
		}
		record, _ := json.Marshal(obs)
		item.ObservationJSON = string(record)
		observations = append(observations, obs)
		results = append(results, item)
	}
	summary, _ := json.Marshal(evaluation.Summarize(observations))
	run.SummaryJSON = string(summary)
	run.Status = "completed"
	now = time.Now()
	run.FinishedAt = &now
	if err := sqls.WithTransaction(func(tx *sqls.TxContext) error { return repositories.RecordEvaluationResults(tx.Tx, &run, results) }); err != nil {
		return failEvaluationRun(run, evalStorageError())
	}
	return run.ID, nil
}

func failEvaluationRun(run models.RAGEvalRun, cause error) (int64, error) {
	now := time.Now()
	run.Status = "failed"
	run.FinishedAt = &now
	if err := sqls.WithTransaction(func(tx *sqls.TxContext) error {
		return repositories.RecordEvaluationResults(tx.Tx, &run, nil)
	}); err != nil {
		return 0, evalStorageError()
	}
	return run.ID, cause
}
