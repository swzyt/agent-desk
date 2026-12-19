package externalsearch

import "testing"

func TestDefaultPolicyIsDisabled(t *testing.T) {
	got := Resolve(7, "qa")
	if got.Enabled || got.Query("public") != "" || len(got.Order()) != 0 {
		t.Fatal("default policy must make zero outbound requests")
	}
}

func TestResolveAgentOverridesAndTenantForceDisable(t *testing.T) {
	tenantEnabled := true
	agentEnabled := false
	got := Resolve(7, "qa", Policy{Enabled: &tenantEnabled, Providers: []Provider{{Name: "brave", Weight: 1}}}, Policy{Enabled: &agentEnabled})
	if got.Enabled {
		t.Fatal("agent policy should override the inherited enabled value")
	}
	force := Resolve(7, "qa", Policy{Enabled: &tenantEnabled, ForceDisabled: true})
	if force.Enabled {
		t.Fatal("force-disabled tenant should remain disabled")
	}
}

func TestPermitsAppliesBlockedAndAllowedDomains(t *testing.T) {
	enabled := true
	got := Resolve(1, "retrieval", Policy{Enabled: &enabled, AllowedDomains: []string{"example.com"}, BlockedDomains: []string{"private.example.com"}})
	if !got.Permits("https://docs.example.com/page") {
		t.Fatal("allowed subdomain should pass")
	}
	if got.Permits("https://private.example.com/page") {
		t.Fatal("blocked subdomain should fail")
	}
	if got.Permits("http://example.com/page") {
		t.Fatal("non-HTTPS source should fail")
	}
}

func TestQueryOnlyReturnsApprovedKeyword(t *testing.T) {
	enabled := true
	got := Resolve(1, "qa", Policy{Enabled: &enabled, PublicKeywords: []string{"pricing"}})
	if got.Query("What is your pricing?") != "pricing" || got.Query("customer email is a@b.example") != "" {
		t.Fatal("query should be restricted to approved public keywords")
	}
}
