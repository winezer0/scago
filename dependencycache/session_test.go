package dependencycache

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func sessionRead(t *testing.T, ctx context.Context, client *Client, address, auth string) (int, string, string) {
	t.Helper()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		t.Fatal(err)
	}
	if auth != "" {
		req.Header.Set("Authorization", auth)
	}
	res, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	body, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	return res.StatusCode, string(body), res.Header.Get(OutcomeHeader)
}

func TestSessionSharesAcrossClientsAndScenarios(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		time.Sleep(10 * time.Millisecond)
		io.WriteString(w, pom)
	}))
	defer server.Close()
	ctx := WithSession(context.Background())
	var wg sync.WaitGroup
	for range 12 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, body, _ := sessionRead(t, context.WithValue(ctx, struct{}{}, true), New(server.Client(), Config{}), server.URL+"/a.pom", "")
			if body != pom {
				t.Error(body)
			}
		}()
	}
	wg.Wait()
	if calls.Load() != 1 {
		t.Fatalf("same metadata downloaded %d times", calls.Load())
	}
	_, body, outcome := sessionRead(t, ctx, New(server.Client(), Config{}), server.URL+"/a.pom", "")
	if body != pom || outcome != OutcomeMemory {
		t.Fatal(body, outcome)
	}
	sessionRead(t, WithSession(context.Background()), New(server.Client(), Config{}), server.URL+"/a.pom", "")
	if calls.Load() != 2 {
		t.Fatal("new task reused previous task snapshot")
	}
}

func TestSessionIsolatesCredentialsAndRoutes(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		io.WriteString(w, "<project><name>"+r.Header.Get("Authorization")+"</name></project>")
	}))
	defer server.Close()
	ctx := WithSession(context.Background())
	client := New(server.Client(), Config{})
	for _, auth := range []string{"alpha", "beta", "alpha", "beta"} {
		_, body, _ := sessionRead(t, ctx, client, server.URL+"/a.pom", auth)
		if body != "<project><name>"+auth+"</name></project>" {
			t.Fatal("credential context crossed", body)
		}
	}
	sessionRead(t, ctx, client, server.URL+"/b.pom", "alpha")
	if calls.Load() != 5 {
		t.Fatal(calls.Load())
	}
	request, _ := http.NewRequestWithContext(ctx, http.MethodGet, server.URL+"/a.pom", nil)
	request.Header.Set("Authorization", "alpha")
	request.Header.Set("Accept", "other")
	res, err := client.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if calls.Load() != 6 {
		t.Fatal("representation crossed")
	}
}

func TestSessionRespectsNonCacheableResponses(t *testing.T) {
	for _, tc := range []struct{ name, header, value, body string }{
		{"no-store", "Cache-Control", "no-store", pom},
		{"vary", "Vary", "*", pom}, {"invalid", "", "", "<html>login</html>"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var calls atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				if tc.header != "" {
					w.Header().Set(tc.header, tc.value)
				}
				io.WriteString(w, tc.body)
			}))
			defer server.Close()
			ctx := WithSession(context.Background())
			for range 2 {
				_, body, _ := sessionRead(t, ctx, New(server.Client(), Config{}), server.URL+"/a.pom", "")
				if body != tc.body {
					t.Fatal(body)
				}
			}
			if calls.Load() != 2 {
				t.Fatal("unsafe response was cached")
			}
		})
	}
}

func TestSessionFailureCooldownAndRecovery(t *testing.T) {
	for _, status := range []int{401, 403, 408, 429, 500, 502, 503, 504} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			var calls atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if calls.Add(1) <= 2 {
					w.WriteHeader(status)
					return
				}
				io.WriteString(w, pom)
			}))
			defer server.Close()
			ctx := WithSession(context.Background())
			client := New(server.Client(), Config{})
			now := time.Now()
			client.now = func() time.Time { return now }
			for attempt := 0; attempt < 2; attempt++ {
				code, _, _ := sessionRead(t, ctx, client, server.URL+"/a.pom", "")
				if code != status {
					t.Fatal(code)
				}
				now = now.Add(sessionRetryDelay)
			}
			code, _, outcome := sessionRead(t, ctx, client, server.URL+"/a.pom", "")
			if code != status || outcome != OutcomeCooldown || calls.Load() != 2 {
				t.Fatal(code, outcome, calls.Load())
			}
			now = now.Add(sessionFailureCooldown)
			code, body, _ := sessionRead(t, ctx, client, server.URL+"/a.pom", "")
			if code != 200 || body != pom || calls.Load() != 3 {
				t.Fatal(code, body, calls.Load())
			}
		})
	}
}

func TestSessionRetryAfterAndMissingArtifact(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.URL.Path == "/missing.pom" {
			w.WriteHeader(404)
			return
		}
		w.Header().Set("Retry-After", "60")
		w.WriteHeader(429)
	}))
	defer server.Close()
	ctx := WithSession(context.Background())
	client := New(server.Client(), Config{})
	now := time.Now()
	client.now = func() time.Time { return now }
	sessionRead(t, ctx, client, server.URL+"/a.pom", "")
	now = now.Add(59 * time.Second)
	_, _, outcome := sessionRead(t, ctx, client, server.URL+"/a.pom", "")
	if outcome != OutcomeCooldown || calls.Load() != 1 {
		t.Fatal(outcome, calls.Load())
	}
	now = now.Add(time.Second)
	sessionRead(t, ctx, client, server.URL+"/a.pom", "")
	for range 2 {
		code, _, _ := sessionRead(t, ctx, client, server.URL+"/missing.pom", "")
		if code != 404 {
			t.Fatal(code)
		}
	}
	if calls.Load() != 3 {
		t.Fatal("404 not reused or rate limit poisoned another artifact", calls.Load())
	}
}

func TestSessionCanceledWaiterDoesNotPoisonOwner(t *testing.T) {
	entered, release := make(chan struct{}), make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { close(entered); <-release; io.WriteString(w, pom) }))
	defer server.Close()
	ctx := WithSession(context.Background())
	client := New(server.Client(), Config{})
	done := make(chan error, 1)
	go func() {
		r, _ := http.NewRequestWithContext(ctx, "GET", server.URL+"/a.pom", nil)
		res, e := client.Do(r)
		if res != nil {
			res.Body.Close()
		}
		done <- e
	}()
	<-entered
	waiter, cancel := context.WithTimeout(ctx, 20*time.Millisecond)
	defer cancel()
	req, _ := http.NewRequestWithContext(waiter, "GET", server.URL+"/a.pom", nil)
	_, err := client.Do(req)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal(err)
	}
	close(release)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	_, body, outcome := sessionRead(t, ctx, client, server.URL+"/a.pom", "")
	if body != pom || outcome != OutcomeMemory {
		t.Fatal(body, outcome)
	}
}

func TestSessionLocalSnapshotAndRecovery(t *testing.T) {
	ctx := WithSession(context.Background())
	path := filepath.Join(t.TempDir(), "a.pom")
	if _, err := ReadFile(ctx, path); !os.IsNotExist(err) {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(pom), 0600); err != nil {
		t.Fatal(err)
	}
	data, err := ReadFile(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	data[0] = '!'
	if err := os.WriteFile(path, []byte("<project/>"), 0600); err != nil {
		t.Fatal(err)
	}
	data, err = ReadFile(ctx, path)
	if err != nil || string(data) != pom {
		t.Fatal(string(data), err)
	}
	data, err = ReadFile(WithSession(context.Background()), path)
	if err != nil || string(data) != "<project/>" {
		t.Fatal(string(data), err)
	}
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err = ReadFile(canceled, path); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

func TestSessionCapacityFallsBackWithoutFailure(t *testing.T) {
	ctx := WithSession(context.Background())
	s := sessionFrom(ctx)
	s.bytes = sessionMaxBytes
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { calls.Add(1); io.WriteString(w, pom) }))
	defer server.Close()
	for range 2 {
		_, body, _ := sessionRead(t, ctx, New(server.Client(), Config{}), server.URL+"/a.pom", "")
		if !strings.Contains(body, "<project>") {
			t.Fatal(body)
		}
	}
	if calls.Load() != 2 || len(s.entries) != 0 {
		t.Fatal(calls.Load(), len(s.entries))
	}
}
