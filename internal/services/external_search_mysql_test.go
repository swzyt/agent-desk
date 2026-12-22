package services

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"agent-desk/internal/models"
	"github.com/mlogclub/simple/sqls"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/schema"
)

type searchMockTransport struct {
	mock      *url.URL
	transport http.RoundTripper
}

func (s searchMockTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.URL.Host != "api.search.brave.com" {
		return nil, fmt.Errorf("unexpected provider host")
	}
	local := r.Clone(r.Context())
	local.URL.Host = s.mock.Host
	local.URL.Scheme = s.mock.Scheme
	return s.transport.RoundTrip(local)
}

func TestExternalSearchMySQLConcurrentAnswers(t *testing.T) {
	dsn := os.Getenv("EXTERNAL_SEARCH_TEST_MYSQL_DSN")
	if dsn == "" {
		t.Skip("requires isolated MySQL")
	}
	db, err := gorm.Open(mysql.Open(dsn), &gorm.Config{NamingStrategy: schema.NamingStrategy{TablePrefix: fmt.Sprintf("qa%d_", time.Now().UnixNano()), SingularTable: true}})
	if err != nil {
		t.Fatal(err)
	}
	tables := []any{&models.ExternalSearchUsage{}, &models.ExternalSearchPolicy{}, &models.ExternalSearchEvent{}}
	if err := db.AutoMigrate(tables...); err != nil {
		t.Fatal(err)
	}
	defer db.Migrator().DropTable(tables...)
	previous := sqls.DB()
	sqls.SetDB(db)
	defer sqls.SetDB(previous)
	binding := models.ExternalSearchPolicy{Scope: "agent", ScopeID: 1, TenantID: 2, Document: `{"enabled":true,"allowed_users":[3],"public_keywords":["public"],"budget":{"monthly":16},"providers":[{"name":"brave","price_per_query":2,"weight":1}]}`}
	if err := db.Create(&binding).Error; err != nil {
		t.Fatal(err)
	}
	t.Setenv("EXTERNAL_SEARCH_BRAVE_KEY", "fixture")
	var calls atomic.Int32
	mock := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("q") != "public" || r.Header.Get("X-Subscription-Token") != "fixture" || r.URL.Path != "/res/v1/web/search" {
			t.Error("provider request did not match")
		}
		calls.Add(1)
		fmt.Fprint(w, `{"web":{"results":[{"title":"Docs","url":"https://example.org","description":"Public"}]}}`)
	}))
	defer mock.Close()
	target, err := url.Parse(mock.URL)
	if err != nil {
		t.Fatal(err)
	}
	previousTransport := http.DefaultTransport
	http.DefaultTransport = searchMockTransport{target, previousTransport}
	defer func() { http.DefaultTransport = previousTransport }()
	if answer := AppendExternalSearch(t.Context(), 1, 4, "qa", "private public", "answer"); answer != "answer" {
		t.Fatal("unexpected restricted answer")
	}
	start := make(chan struct{})
	results := make(chan string, 32)
	for range 32 {
		go func() { <-start; results <- AppendExternalSearch(t.Context(), 1, 3, "qa", "private public", "answer") }()
	}
	close(start)
	accepted := 0
	for range 32 {
		if strings.Contains(<-results, "https://example.org") {
			accepted++
		}
	}
	if accepted != 8 || calls.Load() != 8 {
		t.Fatalf("answers=%d calls=%d", accepted, calls.Load())
	}
	var usage []models.ExternalSearchUsage
	if err := db.Find(&usage).Error; err != nil || len(usage) != 4 {
		t.Fatalf("usage=%v err=%v", usage, err)
	}
	for _, row := range usage {
		if row.Spent != 16 {
			t.Errorf("partial rollback: %+v", row)
		}
	}
	for code, want := range map[string]int64{"success": 8, "budget_exhausted": 24, "reserved": 0, "reservation_failed": 0} {
		var count int64
		if err := db.Model(&models.ExternalSearchEvent{}).Where("code = ?", code).Count(&count).Error; err != nil || count != want {
			t.Errorf("%s: %d want %d err=%v", code, count, want, err)
		}
	}
}
