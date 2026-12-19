package services

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"

	"agent-desk/internal/models"
	"agent-desk/internal/pkg/constants"
	"agent-desk/internal/pkg/dto"
	"agent-desk/internal/pkg/dto/request"
	"agent-desk/internal/pkg/enums"
	"agent-desk/internal/pkg/errorsx"
	"agent-desk/internal/pkg/externalsearch"
	"agent-desk/internal/pkg/i18nx"
	"agent-desk/internal/repositories"
	"github.com/mlogclub/simple/sqls"
)

func SaveExternalSearchPolicy(operator *dto.AuthPrincipal, r request.SearchPolicyUpdate) error {
	invalid := errorsx.InvalidParamI18n("search.invalid")
	if !slices.Contains([]string{"global", "tenant", "team", "agent"}, r.Scope) || r.ScopeID < 0 || (r.Scope == "global") != (r.ScopeID == 0) || (r.Scope == "agent" && r.TenantID <= 0) {
		return invalid
	}
	if r.Policy.MaxQueries != nil && (*r.Policy.MaxQueries < 0 || *r.Policy.MaxQueries > 16) {
		return invalid
	}
	for _, limit := range []*int64{r.Policy.Budget.Daily, r.Policy.Budget.Monthly} {
		if limit != nil && *limit < 0 {
			return invalid
		}
	}
	seen := map[string]bool{}
	for _, p := range r.Policy.Providers {
		if seen[p.Name] || !slices.Contains([]string{"brave", "google"}, p.Name) || p.Weight < 1 || p.Weight > 1000 || p.Price <= 0 || p.Price > 1000000000 {
			return invalid
		}
		seen[p.Name] = true
	}
	doc, err := json.Marshal(r.Policy)
	if err != nil || len(doc) > 32768 {
		return invalid
	}
	return sqls.WithTransaction(func(tx *sqls.TxContext) error {
		old, err := repositories.SearchPolicy(tx.Tx, r.Scope, r.ScopeID)
		if err != nil {
			return invalid
		}
		admin := slices.Contains(operator.Roles, constants.RoleCodeAdmin) || slices.Contains(operator.Roles, constants.RoleCodeSuperAdmin)
		owner := old.OwnerID == operator.UserID && old.OwnerID > 0 && old.Scope != "global"
		if !admin && r.Scope == "tenant" {
			member := repositories.OrganizationMemberRepository.GetByOrgAndUser(tx.Tx, r.ScopeID, operator.UserID)
			owner = member != nil && member.Status == enums.StatusOk && member.Role == "OWNER"
		}
		if !admin && (!owner || r.OwnerID != old.OwnerID || r.TenantID != old.TenantID || r.TeamID != old.TeamID || old.Scope == "" || !samePrices(old.Document, r.Policy)) {
			return errorsx.ForbiddenI18n("search.forbidden")
		}
		row := models.ExternalSearchPolicy{Scope: r.Scope, ScopeID: r.ScopeID, TenantID: r.TenantID, TeamID: r.TeamID, OwnerID: r.OwnerID, Document: string(doc), Version: r.Version + 1}
		if !repositories.SaveSearchPolicy(tx.Tx, row, r.Version) {
			return invalid
		}
		ev := models.ExternalSearchEvent{OperatorID: operator.UserID, Scope: r.Scope, ScopeID: r.ScopeID, TenantID: r.TenantID, Code: "policy_updated"}
		if r.Scope == "agent" {
			ev.AgentID = r.ScopeID
		}
		if tx.Tx.Create(&ev).Error != nil {
			return invalid
		}
		return nil
	})
}

func samePrices(doc string, next externalsearch.Policy) bool {
	var prev externalsearch.Policy
	if json.Unmarshal([]byte(doc), &prev) != nil {
		return false
	}
	for _, p := range next.Providers {
		found := slices.ContainsFunc(prev.Providers, func(old externalsearch.Provider) bool { return old.Name == p.Name && old.Price == p.Price })
		if !found {
			return false
		}
	}
	return true
}

var quotaExceeded = errors.New("budget_exhausted")

func reserveSearch(agent, tenant int64, provider externalsearch.Provider, agentBudget, tenantBudget externalsearch.Budget) (models.ExternalSearchEvent, error) {
	attempt := models.ExternalSearchEvent{AgentID: agent, TenantID: tenant, Provider: provider.Name, Cost: provider.Price, Code: "reserved"}
	now := time.Now().UTC()
	err := sqls.WithTransaction(func(tx *sqls.TxContext) error {
		for _, scope := range []struct {
			name   string
			id     int64
			budget externalsearch.Budget
		}{{"tenant", tenant, tenantBudget}, {"agent", agent, agentBudget}} {
			for _, period := range []struct {
				key   string
				limit *int64
			}{{now.Format("2006-01-02"), scope.budget.Daily}, {now.Format("2006-01"), scope.budget.Monthly}} {
				ok, alert, err := repositories.ReserveSearchCost(tx.Tx, models.ExternalSearchUsage{Scope: scope.name, ScopeID: scope.id, Period: period.key}, provider.Price, period.limit)
				if err != nil {
					return err
				}
				if !ok {
					return quotaExceeded
				}
				if alert {
					event := models.ExternalSearchEvent{AgentID: agent, TenantID: tenant, Scope: scope.name, ScopeID: scope.id, Code: "budget_80_percent_" + period.key}
					if err := tx.Tx.Create(&event).Error; err != nil {
						return err
					}
				}
			}
		}
		return tx.Tx.Create(&attempt).Error
	})
	return attempt, err
}

// AppendExternalSearch runs after the internal answer is complete.
func AppendExternalSearch(ctx context.Context, agent, user int64, scene, message, answer string) string {
	db := sqls.DB()
	if db == nil {
		return answer
	}
	binding, err := repositories.SearchPolicy(db, "agent", agent)
	if err != nil || binding.TenantID <= 0 {
		return answer
	}
	var layers []externalsearch.Policy
	var tenantBudget externalsearch.Budget
	for _, s := range []struct {
		name string
		id   int64
	}{{"global", 0}, {"tenant", binding.TenantID}, {"team", binding.TeamID}, {"agent", agent}} {
		if s.name == "team" && s.id == 0 {
			continue
		}
		row := binding
		if s.name != "agent" {
			row, err = repositories.SearchPolicy(db, s.name, s.id)
		}
		if err != nil {
			return answer
		}
		if row.Scope == "" {
			continue
		}
		if s.name == "team" && row.TenantID != binding.TenantID {
			return answer
		}
		var policy externalsearch.Policy
		if json.Unmarshal([]byte(row.Document), &policy) != nil {
			return answer
		}
		layers = append(layers, policy)
		if s.name == "global" || s.name == "tenant" {
			tenantBudget = externalsearch.Resolve(user, scene, layers...).Budget
		}
	}
	policy := externalsearch.Resolve(user, scene, layers...)
	query := policy.Query(message)
	if !policy.Enabled || query == "" || policy.MaxQueries <= 0 {
		return answer
	}
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	sent := 0
	for _, p := range policy.Order() {
		if sent >= policy.MaxQueries || ctx.Err() != nil {
			break
		}
		event := models.ExternalSearchEvent{AgentID: agent, TenantID: binding.TenantID, Provider: p.Name}
		if !externalsearch.Configured(p.Name) {
			event.Code = "provider_unconfigured"
			if err := db.Create(&event).Error; err != nil {
				slog.Error("external search audit insert failed", "agent_id", agent)
				break
			}
			continue
		}
		attempt, err := reserveSearch(agent, binding.TenantID, p, policy.Budget, tenantBudget)
		if err != nil {
			code := "reservation_failed"
			if errors.Is(err, quotaExceeded) {
				code = quotaExceeded.Error()
			}
			event.Code = code
			if err := db.Create(&event).Error; err != nil {
				slog.Error("external search audit insert failed", "agent_id", agent)
			}
			break
		}
		sent++
		hits, err := externalsearch.Search(ctx, p.Name, query)
		code := "success"
		if err != nil {
			code = err.Error()
		}
		if e := db.Model(&attempt).Update("code", code).Error; e != nil {
			slog.Error("external search audit update failed", "attempt_id", attempt.ID)
		}
		if err != nil {
			continue
		}
		var lines []string
		for _, hit := range hits {
			if policy.Permits(hit.URL) {
				lines = append(lines, fmt.Sprintf("%s\n%s\n%s", hit.Title, hit.URL, hit.Snippet))
			}
		}
		if len(lines) > 0 {
			return answer + "\n\n" + i18nx.T(nil, "search.sources") + "\n" + strings.Join(lines, "\n\n")
		}
	}
	return answer + "\n\n" + i18nx.T(nil, "search.unavailable")
}

// AgentSearchSettings returns local overrides for editing. Nil fields inherit
// the parent policy and must survive an edit without becoming explicit values.
type AgentSearchSettings struct {
	request.SearchPolicyUpdate
	Configured bool `json:"configured"`
	CanEdit    bool `json:"can_edit"`
}

func ReadAgentSearchSettings(operator *dto.AuthPrincipal, id int64) (*AgentSearchSettings, error) {
	db := sqls.DB()
	row, err := repositories.SearchPolicy(db, "agent", id)
	if err != nil {
		return nil, errorsx.InvalidParamI18n("search.invalid")
	}
	admin := slices.Contains(operator.Roles, constants.RoleCodeAdmin) || slices.Contains(operator.Roles, constants.RoleCodeSuperAdmin)
	owner := row.OwnerID > 0 && row.OwnerID == operator.UserID
	if !admin && !owner {
		if row.TenantID <= 0 || !slices.Contains(operator.Permissions, constants.PermissionAIAgentView.Code) {
			return nil, errorsx.ForbiddenI18n("search.forbidden")
		}
		member := repositories.OrganizationMemberRepository.GetByOrgAndUser(db, row.TenantID, operator.UserID)
		if member == nil || member.Status != enums.StatusOk {
			return nil, errorsx.ForbiddenI18n("search.forbidden")
		}
	}
	if repositories.AIAgentRepository.Get(db, id) == nil {
		return nil, errorsx.InvalidParamI18n("search.invalid")
	}
	result := &AgentSearchSettings{Configured: row.Scope != "", CanEdit: admin || owner, SearchPolicyUpdate: request.SearchPolicyUpdate{Scope: "agent", ScopeID: id, TenantID: row.TenantID, OwnerID: row.OwnerID, TeamID: row.TeamID, Version: row.Version}}
	if result.Configured && json.Unmarshal([]byte(row.Document), &result.Policy) != nil {
		return nil, errorsx.InvalidParamI18n("search.invalid")
	}
	return result, nil
}
