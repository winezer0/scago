// Package dependencycache caches Maven HTTP metadata without changing repository routing.
package dependencycache

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"

	"github.com/winezer0/scago/cachetime"
)

const (
	formatDirectory = "v2"

	ReleaseNotFoundTTL = 12 * time.Hour

	FlagDirectory = "dependency-cache-dir"
	FlagRefresh   = "dependency-cache-refresh"
	FlagMaxBytes  = "dependency-cache-max-bytes"
	OutcomeLog    = "repository cache endpoint=%s outcome=%s"

	ReleaseTTL               = 30 * 24 * time.Hour
	MutableTTL               = time.Hour
	MutableNotFoundTTL       = 5 * time.Minute
	DefaultMaxBytes    int64 = 5 << 30
	maxBody                  = 4 << 20
	entrySuffix              = ".json"
	lockSuffix               = ".lock"
	formatVersion            = 2
	maxLockAge               = 2 * time.Minute
	lockPoll                 = 25 * time.Millisecond
	OutcomeHeader            = "X-Dependency-Cache"
	OutcomeHit               = "hit"
	OutcomeMiss              = "miss"
	OutcomeRevalidated       = "revalidated"
	headerETag               = "ETag"
	headerModified           = "Last-Modified"
	headerNoCache            = "Cache-Control"
)

// Config owns persistent storage. Empty Directory disables persistence; an
// explicitly installed task session can still reuse in-memory metadata.
// Refresh bypasses fresh reads; validation requests may still use stored validators.
type Config struct {
	Directory string `json:"directory"`
	Refresh   bool   `json:"refresh"`
	Offline   bool   `json:"-"`
	MaxBytes  int64  `json:"max_bytes"`
}

// Stats counts request operations, including disk failures which never fail a scan.
type Stats struct{ Hits, Misses, Downloads, Revalidations, Errors uint64 }

// Client wraps the complete Maven HTTP request, including checked redirects.
// Distinct instances/processes share disk locks.
type Client struct {
	config                                           Config
	base                                             *http.Client
	hits, misses, downloads, revalidations, failures atomic.Uint64
	now                                              func() time.Time
}

type entry struct {
	Version  int
	Status   int
	Stored   time.Time
	Body     []byte
	Digest   string
	ETag     string
	Modified string
}

// New wraps base without mutating it. The caller owns the HTTP client and transport.
// A cookie jar disables reuse because its request identity is not explicit.
// Requests with explicit headers use only task-local storage, never shared disk.
func New(base *http.Client, config Config) *Client {
	if base == nil {
		base = http.DefaultClient
	}
	if base.Jar != nil {
		config.Directory = ""
	}
	if config.MaxBytes <= 0 {
		config.MaxBytes = DefaultMaxBytes
	}
	return &Client{base: base, config: config, now: time.Now}
}

// Stats returns a concurrency-safe observation snapshot.
func (t *Client) Stats() Stats {
	return Stats{t.hits.Load(), t.misses.Load(), t.downloads.Load(), t.revalidations.Load(), t.failures.Load()}
}

// Do preserves status/errors and caches final Maven responses by the original route.
// Redirect validation and credential routing remain owned by the caller HTTP client.
func (t *Client) Do(r *http.Request) (*http.Response, error) {
	if s := sessionFrom(r.Context()); s != nil && t.base.Jar == nil && resourceTTL(r) != 0 {
		return s.do(t, r)
	}
	return t.do(r)
}

func (t *Client) do(r *http.Request) (*http.Response, error) {
	ttl := resourceTTL(r)
	if t.config.Directory == "" || ttl == 0 || len(r.Header) != 0 {
		return t.network(r)
	}
	if err := r.Context().Err(); err != nil {
		return nil, err
	}
	key := requestKey(r)
	dir := filepath.Join(t.config.Directory, formatDirectory, key[:2])
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.failures.Add(1)
		return t.network(r)
	}
	file := filepath.Join(dir, key+entrySuffix)
	if e := t.load(file); t.fresh(e, ttl) {
		t.hits.Add(1)
		return response(r, e), nil
	}
	if t.config.Offline {
		return nil, os.ErrNotExist
	}
	unlock, err := acquire(r.Context(), file+lockSuffix)
	if err != nil {
		if r.Context().Err() != nil {
			return nil, r.Context().Err()
		}
		t.failures.Add(1)
		return t.network(r)
	}
	defer func() {
		if err := unlock(); err != nil {
			t.failures.Add(1)
		}
	}()
	old := t.load(file)
	if t.fresh(old, ttl) {
		t.hits.Add(1)
		return response(r, old), nil
	}
	t.misses.Add(1)
	req := r.Clone(r.Context())
	if old != nil && old.Status == http.StatusOK {
		if old.ETag != "" {
			req.Header.Set("If-None-Match", old.ETag)
		}
		if old.Modified != "" {
			req.Header.Set("If-Modified-Since", old.Modified)
		}
	}
	t.downloads.Add(1)
	res, err := t.base.Do(req)
	if err != nil {
		return res, err
	}
	if res.StatusCode == http.StatusNotModified && old != nil && old.Status == http.StatusOK {
		if err := res.Body.Close(); err != nil {
			t.failures.Add(1)
		}
		old.Stored = t.now()
		t.save(file, old)
		t.revalidations.Add(1)
		cached := response(r, old)
		cached.Header.Set(OutcomeHeader, OutcomeRevalidated)
		return cached, nil
	}
	if res.Header == nil {
		res.Header = make(http.Header)
	}
	res.Header.Set(OutcomeHeader, OutcomeMiss)
	if res.StatusCode != http.StatusOK && res.StatusCode != http.StatusNotFound {
		return res, nil
	}
	if strings.Contains(strings.ToLower(res.Header.Get(headerNoCache)), "no-store") || res.Header.Get("Set-Cookie") != "" || res.Header.Get("Vary") == "*" {
		return res, nil
	}
	if res.ContentLength > maxBody {
		return res, nil
	}
	data, readErr := io.ReadAll(io.LimitReader(res.Body, maxBody+1))
	if readErr != nil {
		return nil, errors.Join(readErr, res.Body.Close())
	}
	if len(data) > maxBody {
		res.Body = &joinedBody{Reader: io.MultiReader(bytes.NewReader(data), res.Body), Closer: res.Body}
		return res, nil
	}
	if err := res.Body.Close(); err != nil {
		t.failures.Add(1)
	}
	res.Body = io.NopCloser(bytes.NewReader(data))
	if res.StatusCode == http.StatusOK && !validXML(data, r) {
		return res, nil
	}
	if r.Context().Err() != nil {
		return nil, r.Context().Err()
	}
	e := &entry{Version: formatVersion, Status: res.StatusCode, Stored: t.now(), Body: data, Digest: digest(data), ETag: res.Header.Get(headerETag), Modified: res.Header.Get(headerModified)}
	t.save(file, e)
	return res, nil
}

type joinedBody struct {
	io.Reader
	io.Closer
}

func requestKey(r *http.Request) string {
	// Repository URL and artifact path identify the downloaded resource. Headers,
	// including credentials, never enter the key or shared storage identity.
	return digest([]byte(r.URL.String()))
}
func digest(b []byte) string { s := sha256.Sum256(b); return hex.EncodeToString(s[:]) }
func resourceTTL(r *http.Request) time.Duration {
	if r.Method != http.MethodGet || r.URL.RawQuery != "" || r.URL.User != nil || r.Header.Get("Range") != "" {
		return 0
	}
	p := strings.ToLower(r.URL.Path)
	if strings.HasSuffix(p, "/maven-metadata.xml") {
		return MutableTTL
	}
	if !strings.HasSuffix(p, ".pom") {
		return 0
	}
	if strings.Contains(strings.ToUpper(p), "-SNAPSHOT/") {
		return MutableTTL
	}
	return ReleaseTTL
}
func validXML(data []byte, r *http.Request) bool {
	expected := "project"
	if strings.HasSuffix(r.URL.Path, "maven-metadata.xml") {
		expected = "metadata"
	}
	d := xml.NewDecoder(bytes.NewReader(data))
	depth, roots := 0, 0
	for {
		token, err := d.Token()
		if err == io.EOF {
			return depth == 0 && roots == 1
		}
		if err != nil {
			return false
		}
		switch v := token.(type) {
		case xml.StartElement:
			if depth == 0 {
				roots++
				if roots != 1 || v.Name.Local != expected {
					return false
				}
			}
			depth++
		case xml.EndElement:
			depth--
		case xml.CharData:
			if depth == 0 && strings.TrimSpace(string(v)) != "" {
				return false
			}
		}
	}
}
func (t *Client) fresh(e *entry, ttl time.Duration) bool {
	if e == nil || t.config.Refresh {
		return false
	}
	if e.Status == http.StatusNotFound {
		if ttl == ReleaseTTL {
			ttl = ReleaseNotFoundTTL
		} else {
			ttl = MutableNotFoundTTL
		}
	}
	age, valid := cachetime.Age(e.Stored, t.now())
	return valid && age < ttl
}
func (t *Client) load(file string) *entry {
	f, err := os.Open(file)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		t.failures.Add(1)
		return nil
	}
	defer func() {
		if err := f.Close(); err != nil {
			t.failures.Add(1)
		}
	}()
	var e entry
	err = json.NewDecoder(io.LimitReader(f, 2*maxBody)).Decode(&e)
	if err != nil || e.Version != formatVersion || digest(e.Body) != e.Digest || (e.Status != http.StatusOK && e.Status != http.StatusNotFound) {
		t.failures.Add(1)
		return nil
	}
	// mtime is access time for eviction only, never freshness.
	if err := os.Chtimes(file, t.now(), t.now()); err != nil {
		t.failures.Add(1)
	}
	return &e
}
func response(r *http.Request, e *entry) *http.Response {
	h := make(http.Header)
	h.Set(OutcomeHeader, OutcomeHit)
	h.Set(headerETag, e.ETag)
	h.Set(headerModified, e.Modified)
	return &http.Response{StatusCode: e.Status, Status: fmt.Sprintf("%d %s", e.Status, http.StatusText(e.Status)), Header: h, Body: io.NopCloser(bytes.NewReader(e.Body)), ContentLength: int64(len(e.Body)), Request: r}
}

func (t *Client) network(r *http.Request) (*http.Response, error) {
	if t.config.Offline {
		return nil, os.ErrNotExist
	}
	return t.base.Do(r)
}
