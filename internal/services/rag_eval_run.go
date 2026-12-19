package services

import (
	"agent-desk/internal/ai/rag"
	"agent-desk/internal/ai/rag/evaluation"
	"agent-desk/internal/models"
	"agent-desk/internal/pkg/dto"
	"agent-desk/internal/pkg/dto/request"
	"agent-desk/internal/pkg/enums"
	"agent-desk/internal/pkg/errorsx"
	"agent-desk/internal/repositories"
	"context"
	"encoding/json"
	"strings"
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
		obs.ReviewStatus = "pending"
		answer, err := rag.Answer.DebugAnswer(ctx, options, actor)
		if err != nil || json.Unmarshal([]byte(sample.PositiveChunkIDs), &targets.ChunkIDs) != nil || json.Unmarshal([]byte(sample.PositiveDocumentIDs), &targets.DocumentIDs) != nil || json.Unmarshal([]byte(sample.PositiveFAQIDs), &targets.FaqIDs) != nil {
			obs.Failed = true
			item.ErrorMessage = "evaluation_failed"
		} else {
			hits := make([]evaluation.Hit, 0, len(answer.Hits))
			for _, hit := range answer.Hits {
				hits = append(hits, evaluation.Hit{ChunkID: hit.ChunkID, DocumentID: hit.DocumentID, FaqID: hit.FaqID})
			}
			obs.Ranking = evaluation.Score(targets, hits)
			obs.Empty = len(hits) == 0
			obs.Fallback = answer.AnswerStatus != int(enums.KnowledgeAnswerStatusNormal)
			obs.RetrievalMs = &answer.RetrieveMs
			item.LatencyMs = answer.LatencyMs
			if obs.Fallback {
				consistent := !sample.IsPositive && obs.Empty
				obs.Consistent = &consistent
				grounded := false
				obs.Grounded = &grounded
			} else {
				actual := strings.TrimSpace(answer.Answer)
				for _, evidence := range answer.ContextHits {
					if actual != "" && strings.Contains(evidence.Content, actual) {
						grounded := true
						obs.Grounded = &grounded
						break
					}
				}
				if expected := strings.TrimSpace(sample.ExpectedAnswer); expected != "" && actual == expected {
					consistent := true
					obs.Consistent = &consistent
				}
			}
			item.Grounded, item.Consistent = obs.Grounded, obs.Consistent
			answerJSON, _ := json.Marshal(answer.Answer)
			item.AnswerJSON = string(answerJSON)
			ranked, err := json.Marshal(answer.Hits)
			if err != nil {
				return failEvaluationRun(run, evalStorageError())
			}
			item.HitsJSON = string(ranked)
			used, err := json.Marshal(answer.ContextHits)
			if err != nil {
				return failEvaluationRun(run, evalStorageError())
			}
			item.ContextJSON = string(used)
		}
		record, _ := json.Marshal(obs)
		item.ObservationJSON = string(record)
		observations = append(observations, obs)
		results = append(results, item)
	}
	metrics := evaluation.Summarize(observations)
	summary, _ := json.Marshal(metrics)
	run.SummaryJSON = string(summary)
	run.Status = "completed"
	if metrics.Failures > 0 {
		run.Status = "failed"
	}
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

func ReviewEvaluation(actor *dto.AuthPrincipal, base, run int64, review request.EvaluationReview) error {
	return sqls.WithTransaction(func(tx *sqls.TxContext) error {
		if err := requireEvaluationRole(tx.Tx, actor, base, KnowledgeAccessAdmin); err != nil {
			return err
		}
		invalid := errorsx.InvalidParamI18n("error.eval_review")
		if review.ReviewStatus != "confirmed" && review.ReviewStatus != "pending" {
			return invalid
		}
		if repositories.LockEvaluationRun(tx.Tx, base, run) != nil {
			return evalStorageError()
		}
		rows, err := repositories.EvaluationResults(tx.Tx, base, run)
		if err != nil {
			return evalStorageError()
		}
		found := false
		observations := make([]evaluation.Observation, 0, len(rows))
		for _, row := range rows {
			var obs evaluation.Observation
			if json.Unmarshal([]byte(row.ObservationJSON), &obs) != nil {
				return evalStorageError()
			}
			if row.CaseID == review.CaseID {
				found = true
				obs.ReviewStatus = review.ReviewStatus
				if review.Grounded != nil {
					obs.Grounded = review.Grounded
				}
				if review.Consistent != nil {
					obs.Consistent = review.Consistent
				}
				if obs.ReviewStatus == "confirmed" && !obs.Failed && (obs.Consistent == nil || (obs.Positive && obs.Ranking.HitAt5 && obs.Grounded == nil)) {
					return invalid
				}
				record, _ := json.Marshal(obs)
				row.ObservationJSON = string(record)
				row.Grounded, row.Consistent = obs.Grounded, obs.Consistent
				if repositories.SaveEvaluationReview(tx.Tx, &row) != nil {
					return evalStorageError()
				}
			}
			observations = append(observations, obs)
		}
		if !found {
			return invalid
		}
		summary, _ := json.Marshal(evaluation.Summarize(observations))
		if repositories.UpdateEvaluationSummary(tx.Tx, run, string(summary)) != nil {
			return evalStorageError()
		}
		return nil
	})
}
