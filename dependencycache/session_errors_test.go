package dependencycache

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/cookiejar"
	"strings"
	"testing"
	"time"
)

type sessionTransport func(*http.Request) (*http.Response, error)

func (f sessionTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestSessionTransportFailurePreservesCauseAndRecovers(t *testing.T) {
	calls := 0
	base := &http.Client{Transport: sessionTransport(func(r *http.Request) (*http.Response, error) {
		calls++
		if calls <= 2 {
			return nil, io.ErrUnexpectedEOF
		}
		return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(pom))}, nil
	})}
	ctx := WithSession(context.Background())
	client := New(base, Config{})
	now := time.Now()
	client.now = func() time.Time { return now }
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, "https://test.invalid/a.pom", nil)
	if _, err := client.Do(req); !errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, ErrCooldown) {
		t.Fatal(err)
	}
	if _, err := client.Do(req); !errors.Is(err, io.ErrUnexpectedEOF) || !errors.Is(err, ErrCooldown) {
		t.Fatal(err)
	}
	now = now.Add(sessionRetryDelay)
	if _, err := client.Do(req); !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatal(err)
	}
	if _, err := client.Do(req); !errors.Is(err, ErrCooldown) || calls != 2 {
		t.Fatal(err, calls)
	}
	now = now.Add(sessionFailureCooldown)
	_, body, _ := sessionRead(t, ctx, client, req.URL.String(), "")
	if body != pom || calls != 3 {
		t.Fatal(body, calls)
	}
}

func TestSessionCanceledOwnerCanRetry(t *testing.T) {
	calls := 0
	base := &http.Client{Transport: sessionTransport(func(r *http.Request) (*http.Response, error) {
		calls++
		if calls == 1 {
			return nil, context.Canceled
		}
		return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(pom))}, nil
	})}
	ctx := WithSession(context.Background())
	client := New(base, Config{})
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, "https://test.invalid/a.pom", nil)
	if _, err := client.Do(req); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	_, body, _ := sessionRead(t, ctx, client, req.URL.String(), "")
	if body != pom || calls != 2 {
		t.Fatal(body, calls)
	}
}

func TestSessionRefreshAndCookieBoundaries(t *testing.T) {
	for _, tc := range []struct {
		name    string
		jar     bool
		refresh bool
		want    int
	}{
		{"refresh once per task", false, true, 1}, {"cookie jar bypass", true, false, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			base := &http.Client{Transport: sessionTransport(func(r *http.Request) (*http.Response, error) {
				calls++
				return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(pom))}, nil
			})}
			if tc.jar {
				var err error
				base.Jar, err = cookiejar.New(nil)
				if err != nil {
					t.Fatal(err)
				}
			}
			ctx := WithSession(context.Background())
			config := Config{Refresh: tc.refresh, Directory: t.TempDir()}
			for range 2 {
				sessionRead(t, ctx, New(base, config), "https://test.invalid/a.pom", "")
			}
			if calls != tc.want {
				t.Fatal(calls, tc.want)
			}
		})
	}
}

func TestSessionCookieResponseIsTaskLocalAndNeverReplaysCookies(t *testing.T) {
	for _, status := range []int{http.StatusOK, http.StatusNotFound, http.StatusTooManyRequests} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			calls := 0
			base := &http.Client{Transport: sessionTransport(func(r *http.Request) (*http.Response, error) {
				calls++
				return &http.Response{StatusCode: status, Header: http.Header{"Set-Cookie": {"session=private"}}, Body: io.NopCloser(strings.NewReader(pom))}, nil
			})}
			ctx := WithSession(context.Background())
			config := Config{Directory: t.TempDir()}
			now := time.Now()
			for attempt := range 2 {
				client := New(base, config)
				client.now = func() time.Time { return now }
				req, _ := http.NewRequestWithContext(ctx, http.MethodGet, "https://test.invalid/a.pom", nil)
				res, err := client.Do(req)
				if err != nil {
					t.Fatal(err)
				}
				res.Body.Close()
				if res.StatusCode != status || (attempt > 0 && res.Header.Get("Set-Cookie") != "") {
					t.Fatal("cookie replay or changed status", res.StatusCode, res.Header)
				}
			}
			if calls != 1 {
				t.Fatal("task-local response not reused", calls)
			}
			// The cookie-bearing response was never persisted for another task.
			sessionRead(t, WithSession(context.Background()), New(base, config), "https://test.invalid/a.pom", "")
			if calls != 2 {
				t.Fatal("cookie-bearing response leaked into disk cache", calls)
			}
		})
	}
}

func TestSessionNoStoreRateLimitStillHonorsRetryAfter(t *testing.T) {
	calls := 0
	base := &http.Client{Transport: sessionTransport(func(r *http.Request) (*http.Response, error) {
		calls++
		return &http.Response{StatusCode: http.StatusTooManyRequests,
			Header: http.Header{"Cache-Control": {"private, no-store"}, "Set-Cookie": {"session=secret"}, "Retry-After": {"900"}},
			Body:   io.NopCloser(strings.NewReader("private rate limit page"))}, nil
	})}
	ctx := WithSession(context.Background())
	client := New(base, Config{})
	now := time.Now()
	client.now = func() time.Time { return now }
	sessionRead(t, ctx, client, "https://test.invalid/a.pom", "")
	now = now.Add(899 * time.Second)
	code, body, outcome := sessionRead(t, ctx, client, "https://test.invalid/a.pom", "")
	if calls != 1 || code != http.StatusTooManyRequests || body != "" || outcome != OutcomeCooldown {
		t.Fatal(calls, code, body, outcome)
	}
	for _, entry := range sessionFrom(ctx).entries {
		if len(entry.body) != 0 || entry.header.Get("Set-Cookie") != "" || entry.header.Get("Cache-Control") != "" {
			t.Fatal("rate-limit response was retained", entry)
		}
	}
	now = now.Add(time.Second)
	sessionRead(t, ctx, client, "https://test.invalid/a.pom", "")
	if calls != 2 {
		t.Fatal("request did not recover after Retry-After", calls)
	}
}
