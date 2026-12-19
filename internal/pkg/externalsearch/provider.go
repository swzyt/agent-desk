// Package externalsearch implements outbound public search adapters.
package externalsearch

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

type Result struct{ Title, URL, Snippet string }

var client = &http.Client{
	Timeout:       4 * time.Second,
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

func Configured(provider string) bool {
	switch provider {
	case "brave":
		return os.Getenv("EXTERNAL_SEARCH_BRAVE_KEY") != ""
	case "google":
		return os.Getenv("EXTERNAL_SEARCH_GOOGLE_KEY") != "" && os.Getenv("EXTERNAL_SEARCH_GOOGLE_ENGINE") != ""
	}
	return false
}

// Search sends only the supplied public keywords to a fixed provider endpoint.
// The caller owns authorization, privacy screening and quota reservation.
func Search(ctx context.Context, provider, keywords string) ([]Result, error) {
	return search(ctx, client, provider, keywords)
}

func search(ctx context.Context, httpClient *http.Client, provider, keywords string) ([]Result, error) {
	var endpoint, header, key string
	query := url.Values{}
	switch provider {
	case "brave":
		endpoint = "https://api.search.brave.com/res/v1/web/search"
		header, key = "X-Subscription-Token", os.Getenv("EXTERNAL_SEARCH_BRAVE_KEY")
		query.Set("q", keywords)
		query.Set("count", "5")
	case "google":
		endpoint = "https://customsearch.googleapis.com/customsearch/v1"
		header, key = "X-Goog-Api-Key", os.Getenv("EXTERNAL_SEARCH_GOOGLE_KEY")
		cx := os.Getenv("EXTERNAL_SEARCH_GOOGLE_ENGINE")
		if cx == "" {
			return nil, errors.New("provider_unconfigured")
		}
		query.Set("cx", cx)
		query.Set("q", keywords)
		query.Set("num", "5")
	default:
		return nil, errors.New("provider_unknown")
	}
	if key == "" {
		return nil, errors.New("provider_unconfigured")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint+"?"+query.Encode(), nil)
	if err != nil {
		return nil, errors.New("request_invalid")
	}
	req.Header.Set(header, key)
	req.Header.Set("Accept", "application/json")
	res, err := httpClient.Do(req)
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) {
			return nil, errors.New("provider_timeout")
		}
		return nil, errors.New("network_unavailable")
	}
	defer res.Body.Close()
	switch res.StatusCode {
	case http.StatusOK:
	case http.StatusUnauthorized, http.StatusForbidden:
		return nil, errors.New("provider_permission")
	case http.StatusTooManyRequests:
		return nil, errors.New("provider_rate_limit")
	default:
		return nil, errors.New("provider_failed")
	}
	const maxBody = 512 * 1024
	data, err := io.ReadAll(io.LimitReader(res.Body, maxBody+1))
	if err != nil || len(data) > maxBody {
		return nil, errors.New("provider_response_invalid")
	}
	return decode(provider, data)
}

func decode(provider string, data []byte) ([]Result, error) {
	var body struct {
		Web struct {
			Results []struct{ Title, URL, Description string }
		}
		Items []struct{ Title, Link, Snippet string }
	}
	if err := json.Unmarshal(data, &body); err != nil {
		return nil, errors.New("provider_response_invalid")
	}
	var results []Result
	appendResult := func(title, link, snippet string) {
		u, err := url.Parse(link)
		if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || strings.TrimSpace(title) == "" || len(results) >= 5 {
			return
		}
		results = append(results, Result{truncate(title, 120), link, truncate(snippet, 240)})
	}
	if provider == "brave" {
		for _, hit := range body.Web.Results {
			appendResult(hit.Title, hit.URL, hit.Description)
		}
	} else {
		for _, hit := range body.Items {
			appendResult(hit.Title, hit.Link, hit.Snippet)
		}
	}
	return results, nil
}

func truncate(value string, limit int) string {
	r := []rune(strings.Join(strings.Fields(value), " "))
	if len(r) > limit {
		return string(r[:limit])
	}
	return string(r)
}
