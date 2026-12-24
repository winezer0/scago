package dependencycache

import (
	"bytes"
	"context"
	"errors"
	"io"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	OutcomeMemory          = "memory"
	OutcomeCooldown        = "cooldown"
	sessionMaxBytes        = 64 << 20
	sessionMaxEntries      = 4096
	sessionRetryDelay      = 250 * time.Millisecond
	sessionFailureCooldown = 30 * time.Second
	headerRetryAfter       = "Retry-After"
	sessionCooldownMessage = "repository request temporarily cooling down"
	sessionFilePrefix      = "file:"
	sessionHTTPPrefix      = "http:"
	sessionEntryOverhead   = 256
)

// ErrCooldown accompanies an original transport error reused during task-local
// cooldown. Callers must preserve its cause and proceed to repository fallback.
var ErrCooldown = errors.New(sessionCooldownMessage)

type sessionKey struct{}
type session struct {
	mu      sync.Mutex
	entries map[string]*sessionEntry
	pending map[string]chan struct{}
	bytes   int
}
type sessionEntry struct {
	body     []byte
	header   http.Header
	status   int
	err      error
	expires  time.Time
	failures int
	// Task-only guards are values, not cache keys. A changed request context
	// replaces the entry; credentials are never hashed or written to disk.
	requestHeaders http.Header
	config         Config
}

func (e *sessionEntry) matchesRequest(config Config, headers http.Header) bool {
	return e.config == config && maps.EqualFunc(e.requestHeaders, headers, slices.Equal[[]string])
}

// WithSession starts an isolated, bounded metadata snapshot for one scan. Call
// it once at the task boundary and derive all scenario contexts from its result.
// No goroutines, transports, credentials on disk, or process-global state are owned.
func WithSession(ctx context.Context) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	return context.WithValue(ctx, sessionKey{}, &session{entries: map[string]*sessionEntry{}, pending: map[string]chan struct{}{}})
}

func sessionFrom(ctx context.Context) *session {
	if ctx == nil {
		return nil
	}
	s, _ := ctx.Value(sessionKey{}).(*session)
	return s
}

// ReadFile freezes successful local Maven metadata reads within a scan. Returned
// bytes belong to the caller. Missing files and read errors are never retained,
// so a subsequently available local artifact can still be recovered.
func ReadFile(ctx context.Context, path string) ([]byte, error) {
	if ctx != nil && ctx.Err() != nil {
		return nil, ctx.Err()
	}
	s := sessionFrom(ctx)
	if s == nil {
		return os.ReadFile(path)
	}
	absolute, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	key := sessionFilePrefix + absolute
	e, done, err := s.acquire(ctx, key, time.Now, nil)
	if err != nil {
		return nil, err
	}
	if e != nil {
		return bytes.Clone(e.body), nil
	}
	defer done()
	body, err := os.ReadFile(absolute)
	if err == nil && ctx.Err() == nil && len(body) <= maxBody {
		s.store(key, &sessionEntry{body: bytes.Clone(body)})
	}
	return body, err
}

func (s *session) acquire(ctx context.Context, key string, now func() time.Time, compatible func(*sessionEntry) bool) (*sessionEntry, func(), error) {
	for {
		if err := ctx.Err(); err != nil {
			return nil, nil, err
		}
		s.mu.Lock()
		if e := s.entries[key]; e != nil && (e.expires.IsZero() || now().Before(e.expires)) && (compatible == nil || compatible(e)) {
			s.mu.Unlock()
			return e, nil, nil
		}
		if pending := s.pending[key]; pending != nil {
			s.mu.Unlock()
			select {
			case <-ctx.Done():
				return nil, nil, ctx.Err()
			case <-pending:
			}
			continue
		}
		pending := make(chan struct{})
		s.pending[key] = pending
		s.mu.Unlock()
		return nil, func() { s.mu.Lock(); delete(s.pending, key); close(pending); s.mu.Unlock() }, nil
	}
}

func (s *session) store(key string, e *sessionEntry) {
	s.mu.Lock()
	defer s.mu.Unlock()
	old := s.entries[key]
	size := sessionEntrySize(key, e)
	oldSize := 0
	if old != nil {
		oldSize = sessionEntrySize(key, old)
	}
	if s.bytes-oldSize+size > sessionMaxBytes || (old == nil && len(s.entries) >= sessionMaxEntries) {
		return
	}
	if old != nil && e.failures > 0 && old.matchesRequest(e.config, e.requestHeaders) {
		e.failures += old.failures
	}
	s.entries[key] = e
	s.bytes += size - oldSize
}

func sessionEntrySize(key string, e *sessionEntry) int {
	size := len(key) + len(e.body) + len(e.config.Directory) + sessionEntryOverhead
	return size + sessionHeaderSize(e.header) + sessionHeaderSize(e.requestHeaders)
}

func sessionHeaderSize(header http.Header) int {
	size := 0
	for name, values := range header {
		size += len(name)
		for _, value := range values {
			size += len(value)
		}
	}
	return size
}

func (s *session) do(t *Client, r *http.Request) (*http.Response, error) {
	key := sessionHTTPPrefix + requestKey(r)
	compatible := func(e *sessionEntry) bool {
		return e.matchesRequest(t.config, r.Header)
	}
	e, done, err := s.acquire(r.Context(), key, t.now, compatible)
	if err != nil {
		return nil, err
	}
	if e != nil {
		return e.response(r)
	}
	defer done()
	res, err := t.do(r)
	if err != nil {
		if r.Context().Err() == nil && !errors.Is(err, context.Canceled) && !errors.Is(err, context.DeadlineExceeded) {
			s.storeFailure(key, &sessionEntry{err: err, failures: 1, requestHeaders: r.Header.Clone(), config: t.config}, t.now())
		}
		return res, err
	}
	if res == nil || res.Body == nil {
		return res, nil
	}
	if res.StatusCode == http.StatusUnauthorized || res.StatusCode == http.StatusForbidden || res.StatusCode == http.StatusRequestTimeout || res.StatusCode == http.StatusTooManyRequests || res.StatusCode >= http.StatusInternalServerError {
		// This is request backoff, not response caching. Honor Retry-After even
		// when a rate-limit page says no-store; retain no page, cookie or other
		// response headers. The caller still receives the original failure.
		header := make(http.Header)
		header.Set(headerRetryAfter, res.Header.Get(headerRetryAfter))
		s.storeFailure(key, &sessionEntry{header: header, status: res.StatusCode, failures: 1, requestHeaders: r.Header.Clone(), config: t.config}, t.now())
		return res, nil
	}
	if sessionCacheable(res) && (res.StatusCode == http.StatusOK || res.StatusCode == http.StatusNotFound) {
		return s.capture(t, r, key, res)
	}
	return res, nil
}

func sessionCacheable(res *http.Response) bool {
	// A session is used only with a nil cookie jar: response cookies cannot affect
	// subsequent requests. Keep the response bytes but never retain cookies. Disk
	// caching remains stricter; no-store and unkeyed representations still bypass.
	return !strings.Contains(strings.ToLower(res.Header.Get(headerNoCache)), "no-store") && res.Header.Get("Vary") != "*"
}

func sessionHeaders(header http.Header) http.Header {
	cloned := header.Clone()
	cloned.Del("Set-Cookie")
	return cloned
}

func (s *session) capture(t *Client, r *http.Request, key string, res *http.Response) (*http.Response, error) {
	if res.ContentLength > maxBody {
		return res, nil
	}
	body, err := io.ReadAll(io.LimitReader(res.Body, maxBody+1))
	if err != nil {
		return nil, errors.Join(err, res.Body.Close())
	}
	if len(body) > maxBody {
		res.Body = &joinedBody{Reader: io.MultiReader(bytes.NewReader(body), res.Body), Closer: res.Body}
		return res, nil
	}
	if err := res.Body.Close(); err != nil {
		t.failures.Add(1)
	}
	res.Body = io.NopCloser(bytes.NewReader(body))
	if r.Context().Err() != nil {
		return nil, r.Context().Err()
	}
	if res.StatusCode == http.StatusOK && !validXML(body, r) {
		return res, nil
	}
	ttl := resourceTTL(r)
	if res.StatusCode == http.StatusNotFound {
		ttl = MutableNotFoundTTL
		if resourceTTL(r) == ReleaseTTL {
			ttl = ReleaseNotFoundTTL
		}
	}
	s.store(key, &sessionEntry{body: body, header: sessionHeaders(res.Header), status: res.StatusCode, expires: t.now().Add(ttl), requestHeaders: r.Header.Clone(), config: t.config})
	return res, nil
}

func (s *session) storeFailure(key string, e *sessionEntry, now time.Time) {
	delay := sessionRetryDelay
	s.mu.Lock()
	previous := s.entries[key]
	if previous != nil && previous.failures > 0 && previous.matchesRequest(e.config, e.requestHeaders) {
		delay = sessionFailureCooldown
	}
	s.mu.Unlock()
	if seconds, err := strconv.ParseInt(strings.TrimSpace(e.header.Get(headerRetryAfter)), 10, 32); err == nil && seconds > 0 {
		delay = max(delay, time.Duration(seconds)*time.Second)
	} else if at, err := http.ParseTime(e.header.Get(headerRetryAfter)); err == nil {
		delay = max(delay, at.Sub(now))
	}
	e.expires = now.Add(delay)
	s.store(key, e)
}

func (e *sessionEntry) response(r *http.Request) (*http.Response, error) {
	if e.err != nil {
		return nil, errors.Join(e.err, ErrCooldown)
	}
	header := e.header.Clone()
	if header == nil {
		header = make(http.Header)
	}
	outcome := OutcomeMemory
	if e.failures > 0 {
		outcome = OutcomeCooldown
	}
	header.Set(OutcomeHeader, outcome)
	return &http.Response{StatusCode: e.status, Header: header, Body: io.NopCloser(bytes.NewReader(e.body)), ContentLength: int64(len(e.body)), Request: r}, nil
}
