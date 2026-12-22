package bootstrap

import (
	"agent-desk/internal/models"
	"agent-desk/internal/pkg/config"
	"agent-desk/internal/pkg/dto"
	"agent-desk/internal/pkg/enums"
	"agent-desk/internal/pkg/i18nx"
	"agent-desk/internal/pkg/openidentity"
	"agent-desk/internal/services"
	"encoding/json"
	"fmt"
	"github.com/glebarez/sqlite"
	"github.com/mlogclub/simple/sqls"
	"gorm.io/gorm"
	"gorm.io/gorm/schema"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

type searchLoopbackTransport struct {
	target string
	base   http.RoundTripper
}

func (s searchLoopbackTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.URL.Host == "api.search.brave.com" {
		r = r.Clone(r.Context())
		r.URL.Scheme = "http"
		r.URL.Host = s.target
	}
	if !strings.HasPrefix(r.URL.Host, "127.0.0.1:") {
		return nil, fmt.Errorf("unexpected non-loopback request")
	}
	return s.base.RoundTrip(r)
}

func TestExternalSearchHTTPAnswer(t *testing.T) {
	old := config.GetCurrent()
	defer config.SetCurrent(old)
	cfg := &config.Config{}
	cfg.Storage.Local.Root = t.TempDir()
	cfg.Storage.Local.BaseURL = "/storage"
	cfg.CustomerSession.Secret = "temporary-test-session-secret"
	config.SetCurrent(cfg)
	db, err := gorm.Open(sqlite.Open(t.TempDir()+"/search.db"), &gorm.Config{NamingStrategy: schema.NamingStrategy{TablePrefix: "t_", SingularTable: true}})
	if err != nil {
		t.Fatal(err)
	}
	conn, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	conn.SetMaxOpenConns(1)
	defer conn.Close()
	prior := sqls.DB()
	sqls.SetDB(db)
	defer sqls.SetDB(prior)
	if err := db.AutoMigrate(models.Models...); err != nil {
		t.Fatal(err)
	}
	var calls atomic.Int32
	var fail atomic.Bool
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/res/v1/web/search":
			calls.Add(1)
			if fail.Load() {
				http.Error(w, "offline", 503)
				return
			}
			if r.Header.Get("X-Subscription-Token") != "fixture" || r.URL.Query().Get("q") != "public" {
				t.Error("incorrect search request")
			}
			fmt.Fprint(w, `{"web":{"results":[{"title":"Source","url":"https://example.org/docs","description":"Evidence"}]}}`)
		case "/v1/chat/completions":
			var body struct{ Messages []struct{ Role string } }
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Error(err)
				return
			}
			if body.Messages[len(body.Messages)-1].Role == "tool" {
				fmt.Fprint(w, `{"choices":[{"index":0,"message":{"role":"assistant","content":"Internal answer"},"finish_reason":"stop"}]}`)
				return
			}
			fmt.Fprint(w, `{"choices":[{"index":0,"message":{"role":"assistant","tool_calls":[{"id":"call_test","type":"function","function":{"name":"tool_search","arguments":"{\"toolCode\":\"builtin/knowledge_retrieve\",\"arguments\":{\"query\":\"public\"}}"}}]},"finish_reason":"tool_calls"}]}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer upstream.Close()
	base := http.DefaultTransport
	http.DefaultTransport = searchLoopbackTransport{strings.TrimPrefix(upstream.URL, "http://"), base}
	defer func() { http.DefaultTransport = base }()
	t.Setenv("EXTERNAL_SEARCH_BRAVE_KEY", "fixture")
	model := models.AIConfig{Name: "local", BaseURL: upstream.URL + "/v1", APIKey: "fixture", ModelName: "local", Status: enums.StatusOk}
	create := func(row any) {
		t.Helper()
		if err := db.Create(row).Error; err != nil {
			t.Fatal(err)
		}
	}
	create(&model)
	agent := models.AIAgent{Name: "test", Status: enums.StatusOk, AIConfigID: model.ID, ServiceMode: enums.IMConversationServiceModeAIOnly}
	create(&agent)
	rev, err := services.AgentRevisionService.PublishSnapshot(db, &agent, &dto.AuthPrincipal{UserID: 1})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Model(&agent).Update("published_revision_id", rev.ID).Error; err != nil {
		t.Fatal(err)
	}
	channel := models.Channel{ChannelID: "local", ChannelType: "web", Status: enums.StatusOk, AIAgentID: agent.ID}
	create(&channel)
	ext := openidentity.ExternalUser{ExternalSource: enums.ExternalSourceExternal, ExternalID: "visitor", ExternalName: "Visitor"}
	session, err := services.CustomerSessionService.Exchange(&channel, ext)
	if err != nil {
		t.Fatal(err)
	}
	conv, err := services.ConversationService.Create(ext, channel.ID, agent.ID)
	if err != nil {
		t.Fatal(err)
	}
	policy := models.ExternalSearchPolicy{Scope: "agent", ScopeID: agent.ID, TenantID: 2, Document: fmt.Sprintf(`{"enabled":true,"allowed_users":[%d],"public_keywords":["public"],"providers":[{"name":"brave","price_per_query":2,"weight":1}]}`, conv.CustomerID)}
	app, err := NewServer()
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(app)
	defer server.Close()
	send := func(token string) bool {
		t.Helper()
		r, err := http.NewRequest("POST", server.URL+"/api/message/send", strings.NewReader(fmt.Sprintf(`{"conversationId":%d,"content":"private public","messageType":"text","clientMsgId":"qa-%d"}`, conv.ID, time.Now().UnixNano())))
		if err != nil {
			t.Fatal(err)
		}
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("X-Channel-ID", "local")
		r.Header.Set("Authorization", "Bearer "+token)
		res, err := server.Client().Do(r)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		var result struct {
			Success   bool
			Message   string
			ErrorCode int
		}
		if err := json.NewDecoder(res.Body).Decode(&result); err != nil {
			t.Fatal(err)
		}

		return result.Success
	}
	if send("") {
		t.Fatal("unexpected message authorization result")
	}
	var lastID int64
	check := func(want string, count int32) {
		t.Helper()
		if !send(session.CustomerSessionToken) {
			t.Fatal("send failed")
		}
		for end := time.Now().Add(6 * time.Second); time.Now().Before(end); {
			var reply models.Message
			if err := db.Where("conversation_id = ? AND sender_type = ? AND id > ?", conv.ID, enums.IMSenderTypeAI, lastID).Limit(1).Find(&reply).Error; err != nil {
				t.Fatal(err)
			}
			if reply.ID != 0 {
				lastID = reply.ID
				if reply.Content != want || calls.Load() != count {
					t.Fatalf("answer: %q", reply.Content)
				}
				list, err := http.NewRequest("GET", fmt.Sprintf("%s/api/message/list?conversationId=%d", server.URL, conv.ID), nil)
				if err != nil {
					t.Fatal(err)
				}
				list.Header.Set("Authorization", "Bearer "+session.CustomerSessionToken)
				list.Header.Set("X-Channel-ID", channel.ChannelID)
				response, err := server.Client().Do(list)
				if err != nil {
					t.Fatal(err)
				}
				defer response.Body.Close()
				body, err := io.ReadAll(response.Body)
				if err != nil || !strings.Contains(string(body), "Internal answer") {
					t.Fatalf("missing source in customer message list: %v", err)
				}
				return
			}
			time.Sleep(20 * time.Millisecond)
		}
		t.Fatal("AI reply did not arrive")
	}
	check("Internal answer", 0)
	other := policy
	other.ScopeID = agent.ID + 1
	create(&other)
	check("Internal answer", 0)
	create(&policy)
	check("Internal answer\n\n"+i18nx.T(nil, "search.sources")+"\nSource\nhttps://example.org/docs\nEvidence", 1)
	fail.Store(true)
	check("Internal answer\n\n"+i18nx.T(nil, "search.unavailable"), 2)
	var event models.ExternalSearchEvent
	if err := db.Where("agent_id = ? AND code = ?", agent.ID, "provider_failed").First(&event).Error; err != nil || event.Provider != "brave" || event.Cost != 2 {
		t.Fatalf("failure audit: %+v %v", event, err)
	}
}
