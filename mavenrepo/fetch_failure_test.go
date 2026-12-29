package mavenrepo

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/winezer0/scago/dependencycache"
	"github.com/winezer0/scago/inventory"
)

func TestHTTPFetcherPreservesTypedFailures(t *testing.T) {
	for _, tc := range []struct {
		status int
		code   string
	}{{401, inventory.MetadataAuthentication}, {403, inventory.MetadataAuthorization}, {404, inventory.MetadataNotFound}, {503, inventory.MetadataUnavailable}} {
		t.Run(http.StatusText(tc.status), func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(tc.status) }))
			defer server.Close()
			reader, err := HTTPFetcher(server.Client())(context.Background(), Route{Repository: Repository{URL: server.URL}, Password: "secret"}, "private-path")
			if reader != nil || err == nil || inventory.MetadataFailureCode(err) != tc.code || strings.Contains(err.Error(), "private-path") || strings.Contains(err.Error(), "secret") {
				t.Fatalf("err=%v", err)
			}
		})
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := HTTPFetcher(nil)(ctx, Route{Repository: Repository{URL: "https://example.invalid"}}, "private-path")
	if !errors.Is(err, context.Canceled) || inventory.MetadataFailureCode(err) != inventory.MetadataCanceled {
		t.Fatalf("cancellation lost: %v", err)
	}
}

func TestHTTPFetcherRetainsRetryAndCooldownHints(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Retry-After", "60")
		w.Header().Set(dependencycache.OutcomeHeader, dependencycache.OutcomeCooldown)
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer server.Close()
	_, err := HTTPFetcher(server.Client())(context.Background(), Route{Repository: Repository{URL: server.URL}}, "library.pom")
	var failure *FetchError
	if !errors.As(err, &failure) || failure.RetryAfter != time.Minute || !errors.Is(err, dependencycache.ErrCooldown) {
		t.Fatalf("retry hints lost: %+v %v", failure, err)
	}
	now := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		value string
		want  time.Duration
	}{{"0", 0}, {"invalid", 0}, {"-1", 0}, {now.Add(time.Minute).Format(http.TimeFormat), time.Minute}, {now.Add(-time.Minute).Format(http.TimeFormat), 0}} {
		if got := retryAfter(tc.value, now); got != tc.want {
			t.Fatalf("Retry-After %q: %s != %s", tc.value, got, tc.want)
		}
	}
}
