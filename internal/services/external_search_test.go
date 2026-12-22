package services

import (
	"agent-desk/internal/models"
	"agent-desk/internal/pkg/externalsearch"
	"context"
	"errors"
	"testing"
)

func TestExternalSearchAccounting(t *testing.T) {
	db := setupAgentRunServiceTestDB(t)
	if err := db.AutoMigrate(&models.ExternalSearchEvent{}, &models.ExternalSearchUsage{}, &models.ExternalSearchPolicy{}); err != nil {
		t.Fatal(err)
	}
	limit := int64(10)
	provider := externalsearch.Provider{Name: "brave", Price: 8}
	budget := externalsearch.Budget{Daily: &limit, Monthly: &limit}
	if _, err := reserveSearch(1, 2, provider, budget, externalsearch.Budget{}); err != nil {
		t.Fatal(err)
	}
	if _, err := reserveSearch(1, 2, provider, budget, externalsearch.Budget{}); !errors.Is(err, quotaExceeded) {
		t.Fatalf("second reservation: %v", err)
	}
	var usage []models.ExternalSearchUsage
	if err := db.Find(&usage).Error; err != nil || len(usage) != 4 {
		t.Fatalf("usage rows %v: %v", usage, err)
	}
	for _, row := range usage {
		if row.Spent != 8 {
			t.Errorf("partial reservation: %+v", row)
		}
	}
	binding := models.ExternalSearchPolicy{Scope: "agent", ScopeID: 1, TenantID: 2, Document: `{"enabled":true,"public_keywords":["public"],"allowed_users":[3],"providers":[{"name":"brave","price_per_query":8,"weight":1}]}`}
	if err := db.Create(&binding).Error; err != nil {
		t.Fatal(err)
	}
	t.Setenv("EXTERNAL_SEARCH_BRAVE_KEY", "")
	for _, scene := range []string{"qa", "retrieval"} {
		if got := AppendExternalSearch(context.Background(), 1, 4, scene, "public", "answer"); got != "answer" {
			t.Fatalf("restricted answer: %q", got)
		}
		AppendExternalSearch(context.Background(), 1, 3, scene, "public", "answer")
	}
	var events []models.ExternalSearchEvent
	if err := db.Where("code = ?", "provider_unconfigured").Find(&events).Error; err != nil || len(events) != 2 {
		t.Fatalf("configuration audit: %+v %v", events, err)
	}
	for _, event := range events {
		if event.Cost != 0 {
			t.Errorf("unexpected charge: %+v", event)
		}
	}
}
