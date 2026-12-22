package bootstrap

import (
	"agent-desk/internal/models"
	"agent-desk/internal/pkg/constants"
	"agent-desk/internal/pkg/dto"
	"agent-desk/internal/pkg/enums"
	"encoding/json"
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
	registerDashboardAIAgentRoutes(router.Group("/api/dashboard/ai-agent"))
	request := func(method, path, body string, principal *dto.AuthPrincipal) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		currentPrincipal = principal
		router.ServeHTTP(w, r)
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
	const endpoint = "/api/dashboard/ai-agent/external_search"
	check := func(method, path, payload string, principal *dto.AuthPrincipal, allowed bool) {
		t.Helper()
		result := request(method, path, payload, principal)
		var envelope struct {
			Success   bool
			ErrorCode int
		}
		if json.Unmarshal(result.Body.Bytes(), &envelope) != nil || envelope.Success != allowed || (!allowed && envelope.ErrorCode == 0) {
			t.Fatalf("%s %s: unexpected response for principal %d", method, path, principal.UserID)
		}
	}
	owner := &dto.AuthPrincipal{UserID: 7}
	check(http.MethodGet, endpoint+"?agent_id="+id, "", owner, true)
	update := strings.Replace(body, `"version":0`, `"version":1`, 1)
	check(http.MethodPost, endpoint, update, owner, true)
	for _, tenant := range []int64{11, 12} {
		other := models.AIAgent{Name: "other", Status: enums.StatusOk}
		if err := db.Create(&other).Error; err != nil {
			t.Fatal(err)
		}
		otherID := strconv.FormatInt(other.ID, 10)
		payload := strings.NewReplacer(`"scope_id":`+id+",", `"scope_id":`+otherID+",", `"tenant_id":11`, `"tenant_id":`+strconv.FormatInt(tenant, 10), `"owner_id":7`, `"owner_id":9`).Replace(body)
		check(http.MethodPost, endpoint, payload, admin, true)
		check(http.MethodGet, endpoint+"?agent_id="+otherID, "", owner, false)
		check(http.MethodPost, endpoint, strings.Replace(payload, `"version":0`, `"version":1`, 1), owner, false)
	}
	member := &dto.AuthPrincipal{UserID: 8}
	if err := db.Create(&models.OrganizationMember{OrganizationID: 11, UserID: 8, Role: "MEMBER", Status: enums.StatusOk}).Error; err != nil {
		t.Fatal(err)
	}
	check(http.MethodGet, endpoint+"?agent_id="+id, "", member, false)
	check(http.MethodPost, endpoint, strings.Replace(body, `"version":0`, `"version":2`, 1), member, false)
	member.Permissions = []string{constants.PermissionAIAgentView.Code}
	check(http.MethodGet, endpoint+"?agent_id="+id, "", member, true)
	check(http.MethodGet, endpoint+"?agent_id=3", "", member, false)
}
