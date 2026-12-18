package request

import "agent-desk/internal/pkg/externalsearch"

type SearchPolicyUpdate struct {
	Scope    string                `json:"scope"`
	ScopeID  int64                 `json:"scope_id"`
	TenantID int64                 `json:"tenant_id"`
	TeamID   int64                 `json:"team_id"`
	OwnerID  int64                 `json:"owner_id"`
	Version  int64                 `json:"version"`
	Policy   externalsearch.Policy `json:"external_search"`
}
