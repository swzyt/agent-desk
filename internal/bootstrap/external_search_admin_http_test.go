package bootstrap

import (
	"agent-desk/internal/handlers/dashboard"
	"agent-desk/internal/models"
	"agent-desk/internal/pkg/constants"
	"agent-desk/internal/pkg/dto"
	"agent-desk/internal/pkg/enums"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/mlogclub/simple/sqls"
	"gorm.io/gorm"
	"gorm.io/gorm/schema"
)

func TestExternalSearchAdminHTTPPostGetIsolation(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(t.TempDir()+"/admin.db"), &gorm.Config{NamingStrategy: schema.NamingStrategy{TablePrefix: "t_", SingularTable: true}})
	if err != nil {
		t.Fatal(err)
	}
	prior := sqls.DB()
	sqls.SetDB(db)
	defer sqls.SetDB(prior)
	if err := db.AutoMigrate(models.Models...); err != nil {
		t.Fatal(err)
	}
	agent := models.AIAgent{Name: "admin-http", Status: enums.StatusOk}
	if err := db.Create(&agent).Error; err != nil {
		t.Fatal(err)
	}

	router := gin.New()
	var currentPrincipal *dto.AuthPrincipal
	router.Use(func(ctx *gin.Context) { ctx.Set("authPrincipal", currentPrincipal); ctx.Next() })
	// The test middleware below supplies a principal per request without creating login credentials.
	router.GET("/api/dashboard/ai-agent/external_search", func(ctx *gin.Context) {
		dashboard.AIAgentGetExternalSearch(ctx)
	})
	router.POST("/api/dashboard/ai-agent/external_search", func(ctx *gin.Context) {
		dashboard.AIAgentPostExternalSearch(ctx)
	})
	request := func(method, path, body string, principal *dto.AuthPrincipal) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		currentPrincipal = principal
		c, _ := gin.CreateTestContext(w)
		c.Request = r
		c.Set("principal", principal)
		router.HandleContext(c)
		return w
	}
	admin := &dto.AuthPrincipal{UserID: 1, Roles: []string{constants.RoleCodeAdmin}}
	id := strconv.FormatInt(agent.ID, 10)
	body := `{"scope":"agent","scope_id":` + id + `,"tenant_id":11,"owner_id":7,"version":0,"external_search":{"enabled":true,"providers":[{"name":"brave","weight":2,"price_per_query":9}],"allowed_domains":["example.org"],"blocked_domains":["evil.org"],"allowed_users":[7],"allowed_scenes":["retrieval"],"public_keywords":["public"],"budget":{"daily":20,"monthly":100}}}`
	if w := request(http.MethodPost, "/api/dashboard/ai-agent/external_search", body, admin); w.Code != http.StatusOK {
		t.Fatalf("POST status %d body %s", w.Code, w.Body.String())
	}
	w := request(http.MethodGet, "/api/dashboard/ai-agent/external_search?agent_id="+id, "", admin)
	if w.Code != http.StatusOK {
		t.Fatalf("GET status %d body %s", w.Code, w.Body.String())
	}
	for _, field := range []string{"\"enabled\":true", "\"public_keywords\":[\"public\"]", "\"example.org\"", "\"evil.org\"", "\"daily\":20", "\"brave\""} {
		if !strings.Contains(w.Body.String(), field) {
			t.Fatalf("GET missing %s: %s", field, w.Body.String())
		}
	}
	if strings.Contains(w.Body.String(), "apiKey") || strings.Contains(w.Body.String(), "secret") || strings.Contains(w.Body.String(), "token") {
		t.Fatalf("sensitive field leaked: %s", w.Body.String())
	}
	member := &dto.AuthPrincipal{UserID: 8, Permissions: []string{constants.PermissionAIAgentView.Code}}
	if w := request(http.MethodGet, "/api/dashboard/ai-agent/external_search?agent_id="+id, "", member); strings.Contains(w.Body.String(), `"success":true`) {
		t.Fatal("unrelated member unexpectedly read agent policy")
	}
}
