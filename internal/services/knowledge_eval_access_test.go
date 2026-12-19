package services

import (
	"agent-desk/internal/ai/rag/evaluation"
	"agent-desk/internal/models"
	"agent-desk/internal/pkg/dto"
	"agent-desk/internal/repositories"
	"encoding/json"
	"github.com/glebarez/sqlite"
	"github.com/mlogclub/simple/sqls"
	"gorm.io/gorm"
	"strings"
	"testing"
)

func TestEvaluationGrantLifecycle(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err = db.AutoMigrate(&models.KnowledgeBaseAccess{}, &models.RAGEvalRun{}, &models.RAGEvalResult{}, &models.RAGEvalExport{}); err != nil {
		t.Fatal(err)
	}
	check := func(baseID int64, role string, want bool) {
		t.Helper()
		if got := KnowledgeEvalAccess(db, 7, baseID, false, role); got != want {
			t.Fatalf("base %d role %s: got %t, want %t", baseID, role, got, want)
		}
	}
	grant := func(role string) {
		t.Helper()
		if err := repositories.SetKnowledgeEvalRole(db, 7, 9, 1, role); err != nil {
			t.Fatal(err)
		}
	}
	check(9, KnowledgeAccessRead, false)
	grant(KnowledgeAccessRead)
	check(9, KnowledgeAccessRead, true)
	check(9, KnowledgeAccessAdmin, false)
	grant(KnowledgeAccessAdmin)
	check(9, KnowledgeAccessAdmin, true)
	check(10, KnowledgeAccessRead, false)
	grant("")
	check(9, KnowledgeAccessRead, false)
	grant(KnowledgeAccessRead)
	check(9, KnowledgeAccessRead, true)
	check(9, KnowledgeAccessAdmin, false)
}

func TestEvaluationRunDetailsAndCSVFormulaSafety(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err = db.AutoMigrate(&models.KnowledgeBaseAccess{}, &models.RAGEvalRun{}, &models.RAGEvalResult{}, &models.RAGEvalExport{}); err != nil {
		t.Fatal(err)
	}
	sqls.SetDB(db)
	defer sqls.SetDB(nil)
	actor := &dto.AuthPrincipal{UserID: 7}
	if err := repositories.SetKnowledgeEvalRole(db, 7, 9, 1, KnowledgeAccessRead); err != nil {
		t.Fatal(err)
	}
	run := models.RAGEvalRun{KnowledgeBaseID: 9, Status: "completed", SummaryJSON: "{}"}
	if err := db.Create(&run).Error; err != nil {
		t.Fatal(err)
	}
	sample, _ := json.Marshal(models.RAGEvalCase{ID: 2, Question: "=SUM(1,1)", ExpectedAnswer: "@unsafe"})
	obs, _ := json.Marshal(evaluation.Observation{Positive: true, Ranking: evaluation.Ranking{HitAt5: true}})
	if err := db.Create(&models.RAGEvalResult{RunID: run.ID, CaseID: 2, KnowledgeBaseID: 9, SampleJSON: string(sample), ObservationJSON: string(obs), ContextJSON: "[]"}).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := EvaluationDetails(actor, 9, run.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := EvaluationDetails(actor, 10, run.ID); err == nil {
		t.Fatal("cross-base historical run access was allowed")
	}
	export := models.RAGEvalExport{KnowledgeBaseID: 9, RunID: run.ID}
	if err := db.Create(&export).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := DownloadEvaluationExport(actor, 10, export.ID); err == nil {
		t.Fatal("cross-base historical export access was allowed")
	}
	csv, err := DownloadEvaluationExport(actor, 9, export.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(csv, "\xef\xbb\xbf") || !strings.Contains(csv, "'=SUM") || !strings.Contains(csv, "'@unsafe") {
		t.Fatalf("unsafe export: %q", csv)
	}
	if err := repositories.SetKnowledgeEvalRole(db, 7, 9, 1, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := EvaluationDetails(actor, 9, run.ID); err == nil {
		t.Fatal("revoked user retained detail access")
	}
	if _, err := DownloadEvaluationExport(actor, 9, export.ID); err == nil {
		t.Fatal("revoked user retained export access")
	}
}
