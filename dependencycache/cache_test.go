package dependencycache

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

const pom = "<project><modelVersion>4.0.0</modelVersion><groupId>g</groupId><artifactId>a</artifactId><version>1</version></project>"
const metadata = "<metadata><versioning><versions><version>1</version></versions></versioning></metadata>"

func read(t *testing.T, tr *Client, address, auth string) (int, string) {
	t.Helper()
	r, _ := http.NewRequest(http.MethodGet, address, nil)
	if auth != "" {
		r.Header.Set("Authorization", auth)
	}
	res, err := tr.Do(r)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	b, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	return res.StatusCode, string(b)
}
func TestPersistenceExpiryAndIsolation(t *testing.T) {
	for _, tc := range []struct {
		name, path, body string
		ttl              time.Duration
	}{
		{"release", "/g/a/1/a-1.pom", pom, ReleaseTTL},
		{"snapshot", "/g/a/1-SNAPSHOT/a-1-20260101.010101-1.pom", pom, MutableTTL},
		{"metadata", "/g/a/maven-metadata.xml", metadata, MutableTTL},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var n atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { n.Add(1); io.WriteString(w, tc.body) }))
			defer server.Close()
			config := Config{Directory: t.TempDir()}
			now := time.Now()
			tr := New(nil, config)
			tr.now = func() time.Time { return now }
			if _, b := read(t, tr, server.URL+tc.path, ""); b != tc.body {
				t.Fatal(b)
			}
			// New instance simulates a restarted process; no memory entries survive.
			tr = New(nil, config)
			tr.now = func() time.Time { return now.Add(tc.ttl - time.Second) }
			read(t, tr, server.URL+tc.path, "")
			if n.Load() != 1 {
				t.Fatal(n.Load())
			}
			read(t, tr, server.URL+tc.path, "Basic beta")
			if n.Load() != 2 {
				t.Fatal("credential cache leak")
			}
			tr.now = func() time.Time { return now.Add(tc.ttl) }
			read(t, tr, server.URL+tc.path, "")
			if n.Load() != 3 {
				t.Fatal("entry not expired")
			}
		})
	}
}
func TestRevalidationRefreshAndCorruption(t *testing.T) {
	var n atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n.Add(1)
		if r.Header.Get("If-None-Match") == `"v1"` {
			w.WriteHeader(304)
			return
		}
		w.Header().Set("ETag", `"v1"`)
		io.WriteString(w, pom)
	}))
	defer server.Close()
	cfg := Config{Directory: t.TempDir()}
	tr := New(nil, cfg)
	read(t, tr, server.URL+"/a.pom", "")
	cfg.Refresh = true
	tr = New(nil, cfg)
	if _, b := read(t, tr, server.URL+"/a.pom", ""); b != pom {
		t.Fatal(b)
	}
	if n.Load() != 2 || tr.Stats().Revalidations != 1 {
		t.Fatal(tr.Stats())
	}
	files, _ := filepath.Glob(filepath.Join(cfg.Directory, formatDirectory, "*", "*.json"))
	if len(files) != 1 {
		t.Fatal(files)
	}
	if err := os.WriteFile(files[0], []byte("broken"), 0600); err != nil {
		t.Fatal(err)
	}
	cfg.Refresh = false
	tr = New(nil, cfg)
	read(t, tr, server.URL+"/a.pom", "")
	if n.Load() != 3 || tr.Stats().Errors == 0 {
		t.Fatal(tr.Stats())
	}
}
func TestStatusAndValidationPolicy(t *testing.T) {
	for _, tc := range []struct {
		name   string
		status int
		body   string
		cache  bool
	}{
		{"404", 404, "missing", true}, {"401", 401, "unauthorized", false}, {"503", 503, "busy", false},
		{"html", 200, "<html>login</html>", false}, {"truncated", 200, "<project>", false},
		{"multiple", 200, "<project/><project/>", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var n atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				n.Add(1)
				w.WriteHeader(tc.status)
				io.WriteString(w, tc.body)
			}))
			defer server.Close()
			tr := New(nil, Config{Directory: t.TempDir()})
			for i := 0; i < 2; i++ {
				status, b := read(t, tr, server.URL+"/a.pom", "")
				if status != tc.status || b != tc.body {
					t.Fatal(status, b)
				}
			}
			want := int32(2)
			if tc.cache {
				want = 1
			}
			if n.Load() != want {
				t.Fatal(n.Load())
			}
		})
	}
}
func TestConcurrentInstancesAndOffline(t *testing.T) {
	var n atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n.Add(1)
		time.Sleep(20 * time.Millisecond)
		io.WriteString(w, pom)
	}))
	defer server.Close()
	cfg := Config{Directory: t.TempDir()}
	var wg sync.WaitGroup
	stats := make([]Stats, 12)
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			client := New(nil, cfg)
			read(t, client, server.URL+"/a.pom", "")
			stats[i] = client.Stats()
		}()
	}
	wg.Wait()
	if n.Load() != 1 {
		t.Fatal(n.Load(), stats)
	}
	cfg.Offline = true
	tr := New(nil, cfg)
	read(t, tr, server.URL+"/a.pom", "")
	req, _ := http.NewRequest("GET", server.URL+"/missing.pom", nil)
	if _, err := tr.Do(req); err == nil {
		t.Fatal("offline miss succeeded")
	}
	if n.Load() != 1 {
		t.Fatal("offline network access")
	}
}
func TestCancellationAndStorageFailure(t *testing.T) {
	var n atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { n.Add(1); io.WriteString(w, pom) }))
	defer server.Close()
	directory := t.TempDir()
	tr := New(nil, Config{Directory: directory})
	req, _ := http.NewRequest("GET", server.URL+"/a.pom", nil)
	key := requestKey(req)
	lock := filepath.Join(directory, formatDirectory, key[:2], key+entrySuffix+lockSuffix)
	os.MkdirAll(lock, 0700)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	if _, err := tr.Do(req.WithContext(ctx)); err == nil {
		t.Fatal("wait ignored cancellation")
	}
	if n.Load() != 0 {
		t.Fatal(n.Load())
	}
	bad := filepath.Join(t.TempDir(), "file")
	os.WriteFile(bad, []byte("x"), 0600)
	read(t, New(nil, Config{Directory: bad}), server.URL+"/a.pom", "")
	if n.Load() != 1 {
		t.Fatal("cache failure changed scan")
	}
}
func TestBoundsAndEviction(t *testing.T) {
	large := strings.Repeat("x", maxBody+10)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "large") {
			io.WriteString(w, large)
			return
		}
		fmt.Fprint(w, pom)
	}))
	defer server.Close()
	cfg := Config{Directory: t.TempDir(), MaxBytes: 1000}
	tr := New(nil, cfg)
	if _, b := read(t, tr, server.URL+"/large.pom", ""); len(b) != len(large) {
		t.Fatal(len(b))
	}
	for i := 0; i < 10; i++ {
		read(t, tr, fmt.Sprintf("%s/%d.pom", server.URL, i), "")
	}
	marker := filepath.Join(cfg.Directory, formatDirectory, evictionMarker)
	old := time.Now().Add(-2 * evictionInterval)
	if err := os.Chtimes(marker, old, old); err != nil {
		t.Fatal(err)
	}
	tr.prune()
	var total int64
	filepath.WalkDir(cfg.Directory, func(p string, d os.DirEntry, e error) error {
		if e == nil && !d.IsDir() {
			info, _ := d.Info()
			total += info.Size()
		}
		return e
	})
	// Last entry is protected by its writer lock until the request returns.
	if total > cfg.MaxBytes {
		t.Fatal(total)
	}
}

func TestNotFoundExpiryAndNoStaleOnError(t *testing.T) {
	var status atomic.Int32
	status.Store(404)
	var n atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n.Add(1)
		w.WriteHeader(int(status.Load()))
		io.WriteString(w, pom)
	}))
	defer server.Close()
	cfg := Config{Directory: t.TempDir()}
	tr := New(nil, cfg)
	now := time.Now()
	tr.now = func() time.Time { return now }
	read(t, tr, server.URL+"/a.pom", "")
	status.Store(200)
	tr.now = func() time.Time { return now.Add(ReleaseNotFoundTTL - time.Second) }
	statusCode, _ := read(t, tr, server.URL+"/a.pom", "")
	if statusCode != 404 || n.Load() != 1 {
		t.Fatal(statusCode, n.Load())
	}
	now = now.Add(ReleaseNotFoundTTL)
	if statusCode, _ = read(t, tr, server.URL+"/a.pom", ""); statusCode != 200 {
		t.Fatal(statusCode)
	}
	status.Store(503)
	now = now.Add(ReleaseTTL)
	if statusCode, _ = read(t, tr, server.URL+"/a.pom", ""); statusCode != 503 {
		t.Fatal("served stale success", statusCode)
	}
	status.Store(200)
	read(t, tr, server.URL+"/a.pom", "")
	if n.Load() != 4 {
		t.Fatal("failure persisted", n.Load())
	}
}
func TestNoStoreAndUncacheableResources(t *testing.T) {
	for _, route := range []string{"/a.pom", "/a.jar", "/a.pom?token=secret"} {
		t.Run(route, func(t *testing.T) {
			var n atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				n.Add(1)
				w.Header().Set("Cache-Control", "no-store")
				io.WriteString(w, pom)
			}))
			defer server.Close()
			tr := New(nil, Config{Directory: t.TempDir()})
			read(t, tr, server.URL+route, "")
			read(t, tr, server.URL+route, "")
			if n.Load() != 2 {
				t.Fatal(n.Load())
			}
		})
	}
}

func TestClientOwnershipAndDefaultCapacity(t *testing.T) {
	client := &http.Client{Transport: http.DefaultTransport.(*http.Transport).Clone()}
	tr := New(client, Config{})
	if tr.base != client || tr.config.MaxBytes != DefaultMaxBytes {
		t.Fatal("client ownership changed")
	}
	if New(nil, Config{}).base != http.DefaultClient {
		t.Fatal("default client changed")
	}
}

func TestEvictionSweepsAreCoordinatedAndRateLimited(t *testing.T) {
	cfg := Config{Directory: t.TempDir(), MaxBytes: 1000}
	tr := New(nil, cfg)
	root := filepath.Join(cfg.Directory, formatDirectory)
	if err := os.MkdirAll(filepath.Join(root, "aa"), 0700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, "aa", "resource.json")
	now := time.Now()
	tr.now = func() time.Time { return now }
	if err := writeEntry(path, &entry{Version: formatVersion, Status: 200, Body: []byte(strings.Repeat("x", 1200))}); err != nil {
		t.Fatal(err)
	}
	tr.prune()
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("first sweep did not evict oversized entry", err)
	}
	if err := writeEntry(path, &entry{Version: formatVersion, Status: 200, Body: []byte(strings.Repeat("x", 1200))}); err != nil {
		t.Fatal(err)
	}
	New(nil, cfg).prune()
	if _, err := os.Stat(path); err != nil {
		t.Fatal("another process swept before interval", err)
	}
	now = now.Add(evictionInterval)
	tr.prune()
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("next sweep did not enforce capacity", err)
	}
}

func TestReleaseAndMutableNegativeLifetimes(t *testing.T) {
	for _, tc := range []struct {
		route string
		ttl   time.Duration
	}{
		{"/g/a/1/a-1.pom", ReleaseNotFoundTTL},
		{"/g/a/1-SNAPSHOT/a-1-SNAPSHOT.pom", MutableNotFoundTTL},
		{"/g/a/maven-metadata.xml", MutableNotFoundTTL},
	} {
		t.Run(tc.route, func(t *testing.T) {
			var n atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { n.Add(1); w.WriteHeader(404) }))
			defer server.Close()
			cfg := Config{Directory: t.TempDir()}
			tr := New(nil, cfg)
			now := time.Now()
			tr.now = func() time.Time { return now }
			read(t, tr, server.URL+tc.route, "")
			restarted := New(nil, cfg)
			restarted.now = func() time.Time { return now.Add(tc.ttl - time.Second) }
			read(t, restarted, server.URL+tc.route, "")
			if n.Load() != 1 {
				t.Fatal("negative cache expired early", n.Load())
			}
			restarted.now = func() time.Time { return now.Add(tc.ttl) }
			read(t, restarted, server.URL+tc.route, "")
			if n.Load() != 2 {
				t.Fatal("negative cache outlived approved TTL", n.Load())
			}
			cfg.Refresh = true
			read(t, New(nil, cfg), server.URL+tc.route, "")
			if n.Load() != 3 {
				t.Fatal("refresh did not bypass negative cache", n.Load())
			}
		})
	}
}

func TestCompleteRedirectChainIsCachedByOriginalRoute(t *testing.T) {
	for _, status := range []int{200, 404} {
		t.Run(fmt.Sprint(status), func(t *testing.T) {
			var initial, final atomic.Int32
			target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				final.Add(1)
				w.WriteHeader(status)
				io.WriteString(w, pom)
			}))
			defer target.Close()
			origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				initial.Add(1)
				http.Redirect(w, r, target.URL+r.URL.Path, http.StatusPermanentRedirect)
			}))
			defer origin.Close()
			cfg := Config{Directory: t.TempDir()}
			for i := 0; i < 2; i++ {
				code, body := read(t, New(nil, cfg), origin.URL+"/a.pom", "")
				if code != status || body != pom {
					t.Fatal(code, body)
				}
			}
			if initial.Load() != 1 || final.Load() != 1 {
				t.Fatal("cache hit repeated redirect network request", initial.Load(), final.Load())
			}
		})
	}
}
func TestRedirectCredentialChecksRemainAuthoritative(t *testing.T) {
	var targetRequests atomic.Int32
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { targetRequests.Add(1); io.WriteString(w, pom) }))
	defer target.Close()
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, target.URL+r.URL.Path, http.StatusFound)
	}))
	defer origin.Close()
	var checks atomic.Int32
	base := &http.Client{CheckRedirect: func(r *http.Request, via []*http.Request) error { checks.Add(1); return http.ErrUseLastResponse }}
	tr := New(base, Config{Directory: t.TempDir()})
	for i := 0; i < 2; i++ {
		code, _ := read(t, tr, origin.URL+"/a.pom", "Basic secret")
		if code != 302 {
			t.Fatal(code)
		}
	}
	if targetRequests.Load() != 0 || checks.Load() != 2 {
		t.Fatal("redirect security check bypassed")
	}
}

func TestImplicitCookieIdentityIsNotPersisted(t *testing.T) {
	var n atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { n.Add(1); io.WriteString(w, pom) }))
	defer server.Close()
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	directory := t.TempDir()
	client := New(&http.Client{Jar: jar}, Config{Directory: directory})
	for i := 0; i < 2; i++ {
		read(t, client, server.URL+"/a.pom", "")
	}
	entries, err := os.ReadDir(directory)
	if err != nil || len(entries) != 0 || n.Load() != 2 {
		t.Fatal("implicit cookie identity used persistent cache", n.Load(), entries, err)
	}
}
