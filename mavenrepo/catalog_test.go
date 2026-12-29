package mavenrepo

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestCatalogMetadataAdmissionAndCleanup(t *testing.T) {
	const body = `<metadata><versioning><versions><version>1</version></versions></versioning></metadata>`
	for _, mode := range []string{"accepted", "rejected", "invalid", "fetch failure", "nil reader"} {
		t.Run(mode, func(t *testing.T) {
			closed, admitted := 0, 0
			catalog := Catalog{Settings: Settings{Repositories: []Repository{{ID: "explicit", URL: "https://repo.example.invalid"}}}, Fetch: func(context.Context, Route, string) (io.ReadCloser, error) {
				if mode == "nil reader" {
					return nil, nil
				}
				input := body
				if mode == "invalid" {
					input = `<not-metadata/>`
				}
				reader := &admissionReader{Reader: strings.NewReader(input), closed: &closed}
				if mode == "fetch failure" {
					return reader, errors.New("unavailable")
				}
				return reader, nil
			}, AcceptMetadata: func(_ context.Context, _ Route, resource string, size int64) error {
				admitted++
				if resource != "g/library/maven-metadata.xml" || size != int64(len(body)) {
					t.Fatalf("resource=%s size=%d", resource, size)
				}
				if mode == "rejected" {
					return errors.New("admission rejected")
				}
				return nil
			}}
			values, err := catalog.Versions(context.Background(), "g", "library")
			if mode == "accepted" && (err != nil || len(values) != 1) || mode != "accepted" && err == nil {
				t.Fatalf("values=%v err=%v", values, err)
			}
			wantAdmission, wantClose := 0, 1
			if mode == "accepted" || mode == "rejected" {
				wantAdmission = 1
			}
			if mode == "nil reader" {
				wantClose = 0
			}
			if admitted != wantAdmission || closed != wantClose {
				t.Fatalf("admitted=%d closed=%d", admitted, closed)
			}
		})
	}
}

type admissionReader struct {
	io.Reader
	closed *int
}

func (reader *admissionReader) Close() error { *reader.closed++; return nil }

func TestCatalogPrivateMirrorAndEmptyFallback(t *testing.T) {
	for _, empty := range []bool{false, true} {
		t.Run(map[bool]string{true: "empty", false: "populated"}[empty], func(t *testing.T) {
			fallbackCalls := 0
			fallback := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				fallbackCalls++
				t.Error("public fallback after valid native metadata")
			}))
			defer fallback.Close()
			calls := 0
			mirror := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls++
				user, password, ok := r.BasicAuth()
				if !ok || user != "reader" || password != "secret" {
					w.WriteHeader(http.StatusUnauthorized)
					return
				}
				if r.URL.Path != "/org/example/library/maven-metadata.xml" {
					t.Error(r.URL.Path)
				}
				versions := ""
				if !empty {
					versions = "<version>1.0</version><version>2.0-SNAPSHOT</version>"
				}
				_, _ = io.WriteString(w, "<metadata><versioning><versions>"+versions+"</versions></versioning></metadata>")
			}))
			defer mirror.Close()
			off := false
			catalog := Catalog{Settings: Settings{Repositories: []Repository{{ID: "origin", URL: "https://unreachable.invalid", Snapshots: &off}}, Mirrors: []Mirror{{ID: "mirror", URL: mirror.URL, MirrorOf: "*"}}, Servers: []Server{{ID: "origin", Password: "must-not-follow"}, {ID: "mirror", Username: "reader", Password: "secret"}}}, Fallback: []Repository{{ID: "fallback", URL: fallback.URL}}, Fetch: HTTPFetcher(mirror.Client())}
			versions, err := catalog.Versions(context.Background(), "org.example", "library")
			if err != nil || calls != 1 || fallbackCalls != 0 {
				t.Fatalf("calls=%d fallback=%d err=%v", calls, fallbackCalls, err)
			}
			if !empty && (len(versions) != 1 || versions[0] != "1.0") {
				t.Fatalf("versions=%v", versions)
			}
		})
	}
}

func TestCatalogUnavailableNativeFallsBackWithoutCredentials(t *testing.T) {
	calls := 0
	catalog := Catalog{
		Settings: Settings{Repositories: []Repository{{ID: "private", URL: "https://private.example"}}, Servers: []Server{{ID: "private", Password: "private-secret"}}},
		Fallback: []Repository{{ID: "public", URL: "https://public.example"}},
		Fetch: func(_ context.Context, route Route, _ string) (io.ReadCloser, error) {
			calls++
			if route.Repository.ID == "private" {
				return nil, errors.New("unavailable")
			}
			if route.Password != "" || route.Username != "" {
				t.Fatal("native credentials reached fallback")
			}
			return io.NopCloser(strings.NewReader(`<metadata><versioning><versions><version>1</version><version>1</version><version>2-SNAPSHOT</version></versions></versioning></metadata>`)), nil
		},
	}
	versions, err := catalog.Versions(context.Background(), "org.example", "library")
	if err != nil || calls != 2 || len(versions) != 1 || versions[0] != "1" {
		t.Fatalf("fallback versions=%v calls=%d err=%v", versions, calls, err)
	}
	catalog.Fallback = nil
	if _, err := catalog.Versions(context.Background(), "org.example", "library"); err == nil {
		t.Fatal("unavailable native catalog reported success")
	}
}

func TestSettingsRejectAmbiguousAndUnsupportedCredentials(t *testing.T) {
	for _, tc := range []struct {
		name     string
		settings Settings
	}{
		{"duplicate repository", Settings{Repositories: []Repository{{ID: "same", URL: "https://one.example"}, {ID: "same", URL: "https://two.example"}}}},
		{"empty mirror pattern", Settings{Mirrors: []Mirror{{ID: "mirror", URL: "https://mirror.example"}}}},
		{"encrypted password", Settings{Repositories: []Repository{{ID: "private", URL: "https://private.example"}}, Servers: []Server{{ID: "private", Password: "{unsupported}"}}}},
		{"interpolated password", Settings{Repositories: []Repository{{ID: "private", URL: "https://private.example"}}, Servers: []Server{{ID: "private", Password: "${env.PASSWORD}"}}}},
		{"interpolated endpoint", Settings{Repositories: []Repository{{ID: "private", URL: "https://private.example/${env.TOKEN}"}}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := tc.settings.XML(); err == nil {
				t.Fatal("invalid settings accepted")
			}
		})
	}
}

func TestAuthenticatedRedirectStopsAtOrigin(t *testing.T) {
	targetCalls := 0
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { targetCalls++ }))
	defer target.Close()
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, target.URL, http.StatusFound) }))
	defer origin.Close()
	reader, err := HTTPFetcher(origin.Client())(context.Background(), Route{Repository: Repository{ID: "origin", URL: origin.URL}, Password: "secret"}, "metadata")
	if reader != nil {
		reader.Close()
	}
	if err == nil || targetCalls != 0 || strings.Contains(err.Error(), "secret") {
		t.Fatalf("redirect escaped credential origin")
	}
}

func TestSettingsRenderAndValidate(t *testing.T) {
	settings := Settings{Repositories: []Repository{{ID: "private", URL: "https://repo.example/maven"}}, Servers: []Server{{ID: "private", Username: "reader", Password: "<&>"}}}
	data, err := settings.XML()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "&lt;&amp;&gt;") || !strings.Contains(string(data), "<activeProfile>"+managedProfile+"</activeProfile>") {
		t.Fatal("missing escaped credentials or activation")
	}
	settings.Servers[0].ID = "unknown"
	if settings.Validate() == nil {
		t.Fatal("unknown credential scope accepted")
	}
}
