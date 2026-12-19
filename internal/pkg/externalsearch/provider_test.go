package externalsearch

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
)

func TestDecode(t *testing.T) {
	for _, c := range []struct{ provider, body string }{
		{"brave", `{"web":{"results":[{"title":"文档","url":"https://example.org","description":"摘要"},{"title":"unsafe","url":"file:///tmp"}]}}`},
		{"google", `{"items":[{"title":"文档","link":"https://example.org","snippet":"摘要"}]}`},
	} {
		hits, err := decode(c.provider, []byte(c.body))
		if err != nil || len(hits) != 1 || hits[0].Snippet != "摘要" {
			t.Fatalf("%s: %#v %v", c.provider, hits, err)
		}
	}
	if got := truncate(strings.Repeat("字", 300), 240); len([]rune(got)) != 240 {
		t.Fatal("snippet limit")
	}
}

type localTransport struct{ target *url.URL }

func (t localTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	local := r.Clone(r.Context())
	local.URL.Scheme = t.target.Scheme
	local.URL.Host = t.target.Host
	return http.DefaultTransport.RoundTrip(local)
}

func TestProviderHTTP(t *testing.T) {
	t.Setenv("EXTERNAL_SEARCH_BRAVE_KEY", "brave-fixture")
	t.Setenv("EXTERNAL_SEARCH_GOOGLE_KEY", "google-fixture")
	t.Setenv("EXTERNAL_SEARCH_GOOGLE_ENGINE", "engine")
	for _, provider := range []string{"brave", "google"} {
		t.Run(provider, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Query().Get("q") != "public docs" {
					t.Error("keywords missing")
				}
				if provider == "google" {
					if r.URL.Path != "/customsearch/v1" || r.Header.Get("X-Goog-Api-Key") != "google-fixture" || r.URL.Query().Get("cx") != "engine" {
						t.Error("google request mismatch")
					}
					fmt.Fprint(w, `{"items":[{"title":"Docs","link":"https://example.org","snippet":"Public"}]}`)
				} else {
					if r.URL.Path != "/res/v1/web/search" || r.Header.Get("X-Subscription-Token") != "brave-fixture" {
						t.Error("brave request mismatch")
					}
					fmt.Fprint(w, `{"web":{"results":[{"title":"Docs","url":"https://example.org","description":"Public"}]}}`)
				}
			}))
			defer srv.Close()
			target, _ := url.Parse(srv.URL)
			hits, err := search(t.Context(), &http.Client{Transport: localTransport{target}}, provider, "public docs")
			if err != nil || len(hits) != 1 || hits[0].Title != "Docs" {
				t.Fatalf("unexpected response %#v %v", hits, err)
			}
		})
	}
}

type statusTransport struct{ status int }

func (t statusTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	return &http.Response{StatusCode: t.status, Body: http.NoBody, Header: make(http.Header), Request: r}, nil
}

func TestProviderFailureReturnsStableError(t *testing.T) {
	t.Setenv("EXTERNAL_SEARCH_BRAVE_KEY", "fixture")
	_, err := search(t.Context(), &http.Client{Transport: statusTransport{status: http.StatusServiceUnavailable}}, "brave", "public")
	if err == nil || err.Error() != "provider_failed" {
		t.Fatalf("expected provider_failed, got %v", err)
	}
}

func TestLiveProvider(t *testing.T) {
	provider := os.Getenv("EXTERNAL_SEARCH_LIVE_PROVIDER")
	if provider == "" {
		t.Skip("live provider not selected")
	}
	hits, err := Search(context.Background(), provider, "Go programming language documentation")
	if err != nil || len(hits) == 0 {
		t.Fatalf("live provider returned %d results, error %v", len(hits), err)
	}
}
