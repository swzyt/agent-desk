package externalsearch

import (
	"math/rand/v2"
	"net/url"
	"slices"
	"strings"
)

type Provider struct {
	Name   string `json:"name"`
	Weight int    `json:"weight"`
	Price  int64  `json:"price_per_query"`
}
type Budget struct {
	Daily   *int64 `json:"daily,omitempty"`
	Monthly *int64 `json:"monthly,omitempty"`
}
type Policy struct {
	Enabled        *bool      `json:"enabled,omitempty"`
	ForceDisabled  bool       `json:"force_disabled,omitempty"`
	Providers      []Provider `json:"providers,omitempty"`
	MaxQueries     *int       `json:"max_queries_per_response,omitempty"`
	AllowedDomains []string   `json:"allowed_domains"`
	BlockedDomains []string   `json:"blocked_domains"`
	AllowedUsers   []int64    `json:"allowed_users"`
	AllowedScenes  []string   `json:"allowed_scenes"`
	PublicKeywords []string   `json:"public_keywords"`
	Budget         Budget     `json:"budget"`
}

type Effective struct {
	Enabled     bool
	Providers   []Provider
	MaxQueries  int
	DomainRules []Policy
	Keywords    []string
	Budget      Budget
}

// Resolve takes layers from global to agent. Audience and domain restrictions
// accumulate while optional settings inherit field by field.
func Resolve(user int64, scene string, layers ...Policy) Effective {
	p := Effective{MaxQueries: 1}
	denied := scene != "qa" && scene != "retrieval"
	for _, l := range layers {
		denied = denied || l.ForceDisabled || (l.AllowedUsers != nil && !slices.Contains(l.AllowedUsers, user)) || (l.AllowedScenes != nil && !slices.Contains(l.AllowedScenes, scene))
		if l.Enabled != nil {
			p.Enabled = *l.Enabled
		}
		if l.Providers != nil {
			p.Providers = l.Providers
		}
		if l.MaxQueries != nil {
			p.MaxQueries = *l.MaxQueries
		}
		if l.PublicKeywords != nil {
			p.Keywords = l.PublicKeywords
		}
		if l.Budget.Daily != nil {
			p.Budget.Daily = l.Budget.Daily
		}
		if l.Budget.Monthly != nil {
			p.Budget.Monthly = l.Budget.Monthly
		}
		p.DomainRules = append(p.DomainRules, l)
	}
	p.Enabled = p.Enabled && !denied
	return p
}

// Query uses administrator-approved public phrases only. Conversation text,
// internal evidence and identifiers never become provider parameters.
func (p Effective) Query(message string) string {
	message = strings.ToLower(message)
	for _, term := range p.Keywords {
		if term != "" && strings.Contains(message, strings.ToLower(term)) {
			return term
		}
	}
	return ""
}
func matches(host string, domains []string) bool {
	for _, domain := range domains {
		domain = strings.ToLower(strings.TrimSuffix(domain, "."))
		if host == domain || strings.HasSuffix(host, "."+domain) {
			return true
		}
	}
	return false
}
func (p Effective) Permits(link string) bool {
	u, err := url.Parse(link)
	if err != nil || u.Scheme != "https" || u.User != nil || u.Hostname() == "" {
		return false
	}
	host := strings.ToLower(strings.TrimSuffix(u.Hostname(), "."))
	for _, rule := range p.DomainRules {
		if matches(host, rule.BlockedDomains) || (rule.AllowedDomains != nil && !matches(host, rule.AllowedDomains)) {
			return false
		}
	}
	return true
}
func (p Effective) Order() []Provider {
	pool := slices.Clone(p.Providers)
	var result []Provider
	for len(pool) > 0 {
		total := 0
		for _, provider := range pool {
			total += provider.Weight
		}
		if total <= 0 {
			break
		}
		ticket := rand.IntN(total)
		for i, provider := range pool {
			ticket -= provider.Weight
			if ticket < 0 {
				result = append(result, provider)
				pool = slices.Delete(pool, i, i+1)
				break
			}
		}
	}
	return result
}
