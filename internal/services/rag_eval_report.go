package services

import (
	"agent-desk/internal/pkg/dto/request"
	"crypto/sha256"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"agent-desk/internal/ai/rag/evaluation"
	"agent-desk/internal/models"
	"agent-desk/internal/pkg/dto"
	"agent-desk/internal/repositories"
	"github.com/mlogclub/simple/sqls"
)

type EvaluationReport struct {
	DatasetVersion string                         `json:"datasetVersion"`
	Config         request.KnowledgeAnswerRequest `json:"config"`
	ID             int64                          `json:"id"`
	Status         string                         `json:"status"`
	StartedAt      *time.Time                     `json:"startedAt"`
	Metrics        evaluation.Summary             `json:"metrics"`
}

func EvaluationReports(actor *dto.AuthPrincipal, base int64) ([]EvaluationReport, error) {
	db := sqls.DB()
	if err := requireEvaluationRole(db, actor, base, KnowledgeAccessRead); err != nil {
		return nil, err
	}
	runs, err := repositories.EvaluationRuns(db, base)
	if err != nil {
		return nil, evalStorageError()
	}
	reports := make([]EvaluationReport, 0, len(runs))
	for _, row := range runs {
		r := EvaluationReport{ID: row.ID, Status: row.Status, StartedAt: row.StartedAt}
		var snapshot struct {
			Options request.KnowledgeAnswerRequest
			Samples json.RawMessage
		}
		if row.ConfigJSON != "" {
			if json.Unmarshal([]byte(row.ConfigJSON), &snapshot) != nil {
				return nil, evalStorageError()
			}
			r.Config = snapshot.Options
			r.DatasetVersion = fmt.Sprintf("%x", sha256.Sum256(snapshot.Samples))
		}
		if row.SummaryJSON != "" && json.Unmarshal([]byte(row.SummaryJSON), &r.Metrics) != nil {
			return nil, evalStorageError()
		}
		reports = append(reports, r)
	}
	return reports, nil
}

type EvaluationDetail struct {
	Gold           evaluation.Targets     `json:"gold"`
	Retrieved      []map[string]any       `json:"retrieved"`
	CaseID         int64                  `json:"caseId"`
	Question       string                 `json:"question"`
	ExpectedAnswer string                 `json:"expectedAnswer"`
	Answer         string                 `json:"answer"`
	Context        []map[string]any       `json:"context"`
	Observation    evaluation.Observation `json:"observation"`
}

func EvaluationDetails(actor *dto.AuthPrincipal, base, runID int64) ([]EvaluationDetail, error) {
	db := sqls.DB()
	if err := requireEvaluationRole(db, actor, base, KnowledgeAccessRead); err != nil {
		return nil, err
	}
	rows, err := repositories.EvaluationResults(db, base, runID)
	if err != nil {
		return nil, evalStorageError()
	}
	details := make([]EvaluationDetail, 0, len(rows))
	for _, row := range rows {
		var sample models.RAGEvalCase
		detail := EvaluationDetail{CaseID: row.CaseID}
		if json.Unmarshal([]byte(row.SampleJSON), &sample) != nil || json.Unmarshal([]byte(row.ObservationJSON), &detail.Observation) != nil {
			return nil, evalStorageError()
		}
		if detail.Observation.ReviewStatus == "" {
			detail.Observation.ReviewStatus = "pending"
		}
		if row.AnswerJSON != "" && json.Unmarshal([]byte(row.AnswerJSON), &detail.Answer) != nil {
			return nil, evalStorageError()
		}
		for _, field := range []struct {
			raw string
			ids *[]int64
		}{{sample.PositiveChunkIDs, &detail.Gold.ChunkIDs}, {sample.PositiveDocumentIDs, &detail.Gold.DocumentIDs}, {sample.PositiveFAQIDs, &detail.Gold.FaqIDs}} {
			if field.raw != "" && json.Unmarshal([]byte(field.raw), field.ids) != nil {
				return nil, evalStorageError()
			}
		}
		if row.HitsJSON != "" && json.Unmarshal([]byte(row.HitsJSON), &detail.Retrieved) != nil {
			return nil, evalStorageError()
		}
		if row.ContextJSON != "" && json.Unmarshal([]byte(row.ContextJSON), &detail.Context) != nil {
			return nil, evalStorageError()
		}
		if detail.Context == nil {
			detail.Context = []map[string]any{}
		}
		if detail.Retrieved == nil {
			detail.Retrieved = []map[string]any{}
		}
		for i, hit := range detail.Retrieved {
			hit["rank"] = i + 1
		}
		for i, hit := range detail.Context {
			hit["rank"] = i + 1
		}
		detail.Question = sample.Question
		detail.ExpectedAnswer = sample.ExpectedAnswer
		details = append(details, detail)
	}
	return details, nil
}
func NewEvaluationExport(actor *dto.AuthPrincipal, base, runID int64) (int64, error) {
	if _, err := EvaluationDetails(actor, base, runID); err != nil {
		return 0, err
	}
	export := models.RAGEvalExport{KnowledgeBaseID: base, RunID: runID}
	if repositories.CreateEvaluationExport(sqls.DB(), &export) != nil {
		return 0, evalStorageError()
	}
	return export.ID, nil
}
func DownloadEvaluationExport(actor *dto.AuthPrincipal, base, id int64) (string, error) {
	db := sqls.DB()
	if err := requireEvaluationRole(db, actor, base, KnowledgeAccessRead); err != nil {
		return "", err
	}
	export, err := repositories.EvaluationExport(db, base, id)
	if err != nil {
		return "", evalStorageError()
	}
	rows, err := EvaluationDetails(actor, base, export.RunID)
	if err != nil {
		return "", err
	}
	var buf strings.Builder
	w := csv.NewWriter(&buf)
	buf.WriteString("\xef\xbb\xbf")
	observations := make([]evaluation.Observation, 0, len(rows))
	for _, row := range rows {
		observations = append(observations, row.Observation)
	}
	summary, _ := json.Marshal(evaluation.Summarize(observations))
	records := [][]string{{"case_id", "question", "expected_answer", "answer", "hit_at_5", "failed", "gold", "retrieved", "rank", "label", "status", "summary", "grounded", "consistent"}}
	for _, row := range rows {
		fields := []string{strconv.FormatInt(row.CaseID, 10), row.Question, row.ExpectedAnswer, row.Answer, strconv.FormatBool(row.Observation.Ranking.HitAt5), strconv.FormatBool(row.Observation.Failed)}
		gold, _ := json.Marshal(row.Gold)
		retrieved, _ := json.Marshal(row.Retrieved)
		ranks := make([]string, 0, len(row.Retrieved))
		for i := range row.Retrieved {
			ranks = append(ranks, strconv.Itoa(i+1))
		}
		grounded, _ := json.Marshal(row.Observation.Grounded)
		consistent, _ := json.Marshal(row.Observation.Consistent)
		fields = append(fields, string(gold), string(retrieved), strings.Join(ranks, ","), strconv.FormatBool(row.Observation.Positive), row.Observation.ReviewStatus, string(summary), string(grounded), string(consistent))
		for i, field := range fields {
			trimmed := strings.TrimLeft(field, " \t\r\n")
			if strings.ContainsRune("=+-@", firstRune(trimmed)) || strings.HasPrefix(field, "\t") || strings.HasPrefix(field, "\r") {
				fields[i] = "'" + field
			}
		}
		records = append(records, fields)
	}
	if w.WriteAll(records) != nil {
		return "", evalStorageError()
	}
	return buf.String(), nil
}

func firstRune(value string) rune { r, _ := utf8.DecodeRuneInString(value); return r }
