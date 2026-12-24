package dependencycache

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
)

func TestResourceKeyExcludesHeadersAndCredentials(t *testing.T) {
	req, err := http.NewRequest(http.MethodGet, "https://repo.invalid/g/a/1/a-1.pom", nil)
	if err != nil {
		t.Fatal(err)
	}
	want := requestKey(req)
	req.Header.Set("Authorization", "Basic private")
	req.Header.Set("Accept", "application/xml")
	if got := requestKey(req); got != want {
		t.Fatal("headers changed resource key", got, want)
	}
	req.URL.Host = "fallback.invalid"
	if requestKey(req) == want {
		t.Fatal("different repositories share a key")
	}
	req.URL.Host = "repo.invalid"
	req.URL.Path = "/g/a/2/a-2.pom"
	if requestKey(req) == want {
		t.Fatal("different artifacts share a key")
	}
}

func TestAuthenticatedMetadataIsTaskLocalWithoutCredentialKeys(t *testing.T) {
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		io.WriteString(w, "<project><name>"+r.Header.Get("Authorization")+"</name></project>")
	}))
	defer server.Close()
	config := Config{Directory: t.TempDir()}
	ctx := WithSession(context.Background())
	for _, auth := range []string{"Basic first", "Basic first", "Basic second", "Basic second"} {
		_, body, _ := sessionRead(t, ctx, New(server.Client(), config), server.URL+"/a.pom", auth)
		if body != "<project><name>"+auth+"</name></project>" {
			t.Fatal("request context reused another credential's result")
		}
	}
	if calls != 2 || len(sessionFrom(ctx).entries) != 1 {
		t.Fatal("resource was partitioned by credentials or not reused", calls, len(sessionFrom(ctx).entries))
	}
	entries, err := filepath.Glob(filepath.Join(config.Directory, formatDirectory, "*", "*.json"))
	if err != nil || len(entries) != 0 {
		t.Fatal("authenticated response persisted", entries, err)
	}
	sessionRead(t, WithSession(context.Background()), New(server.Client(), config), server.URL+"/a.pom", "Basic second")
	if calls != 3 {
		t.Fatal("authenticated response shared across tasks", calls)
	}
	// Anonymous metadata still persists and is reusable by a new task.
	for range 2 {
		_, body, _ := sessionRead(t, WithSession(context.Background()), New(server.Client(), config), server.URL+"/a.pom", "")
		if body != "<project><name></name></project>" {
			t.Fatal("anonymous request received authenticated content")
		}
	}
	if calls != 4 {
		t.Fatal("anonymous disk reuse regressed", calls)
	}
}
