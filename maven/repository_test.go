package maven

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/winezer0/scago/inventory"
	"github.com/winezer0/scago/mavenrepo"
)

const descriptorPOM = `<project><modelVersion>4.0.0</modelVersion><groupId>fixture</groupId><artifactId>library</artifactId><version>1.0-SNAPSHOT</version></project>`
const snapshotMetadata = `<metadata><groupId>fixture</groupId><artifactId>library</artifactId><version>1.0-SNAPSHOT</version><versioning><snapshotVersions><snapshotVersion><extension>jar</extension><value>1.0-20261219.120000-3</value><updated>20261219120000</updated></snapshotVersion><snapshotVersion><extension>pom</extension><classifier>sources</classifier><value>1.0-20261219.120000-3</value></snapshotVersion><snapshotVersion><extension>pom</extension><value>1.0-20261219.110000-2</value><updated>20261219110000</updated></snapshotVersion></snapshotVersions></versioning></metadata>`

func TestRepositorySnapshotTransactions(t *testing.T) {
	const plain = "fixture/library/1.0-SNAPSHOT/library-1.0-SNAPSHOT.pom"
	const metadata = "fixture/library/1.0-SNAPSHOT/maven-metadata.xml"
	const unique = "fixture/library/1.0-SNAPSHOT/library-1.0-20261219.110000-2.pom"
	for _, tc := range []struct {
		name, version string
		resources     map[string]string
		want          []string
	}{
		{"base first", "1.0-SNAPSHOT", map[string]string{plain: descriptorPOM}, []string{plain}},
		{"unclassified descriptor", "1.0-SNAPSHOT", map[string]string{metadata: snapshotMetadata, unique: descriptorPOM}, []string{plain, metadata, unique}},
		{"legacy", "1.0-SNAPSHOT", map[string]string{metadata: `<metadata><versioning><snapshot><timestamp>20261219.110000</timestamp><buildNumber>2</buildNumber></snapshot></versioning></metadata>`, unique: descriptorPOM}, []string{plain, metadata, unique}},
		{"timestamp pin", "1.0-20261219.110000-2", map[string]string{unique: descriptorPOM}, []string{unique}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var calls []string
			repository := Repository{Settings: mavenrepo.Settings{Repositories: []mavenrepo.Repository{{ID: "source", URL: "https://source.example"}}}, Fetch: func(_ context.Context, route mavenrepo.Route, resource string) (io.ReadCloser, error) {
				calls = append(calls, resource)
				if data, ok := tc.resources[resource]; ok {
					return io.NopCloser(strings.NewReader(data)), nil
				}
				return nil, fs.ErrNotExist
			}}
			result, err := repository.ResolvePOM(context.Background(), Artifact{Group: "fixture", Name: "library", Version: tc.version, Type: "test-jar", Classifier: "tests"})
			if err != nil || result.POM == nil || result.SHA256 == "" || len(result.Diagnostics) != 0 || result.RepositoryID != "source" || !reflect.DeepEqual(calls, tc.want) {
				t.Fatalf("result=%+v err=%v calls=%v", result, err, calls)
			}
		})
	}
}

func TestRepositoryFallbackAndTerminalDiagnostics(t *testing.T) {
	for _, tc := range []struct {
		name      string
		first     error
		body      string
		recovered bool
		wantCode  string
		wantCalls int
	}{
		{"auth recovered", inventory.MetadataHTTPError{Status: 401}, "", true, "", 2},
		{"invalid POM recovered", nil, "<project>", true, "", 2},
		{"wrong identity recovered", nil, strings.ReplaceAll(descriptorPOM, "library", "other"), true, "", 2},
		{"transient retried", inventory.MetadataHTTPError{Status: 503}, "", true, "", 3},
		{"all auth failures", inventory.MetadataHTTPError{Status: 401}, "", false, inventory.MetadataAuthentication, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			repository := Repository{Settings: mavenrepo.Settings{Repositories: []mavenrepo.Repository{{ID: "first", URL: "https://first.example"}, {ID: "second", URL: "https://second.example"}}}}
			repository.Fetch = func(_ context.Context, route mavenrepo.Route, _ string) (io.ReadCloser, error) {
				calls++
				if route.Repository.ID == "first" || !tc.recovered {
					if tc.first != nil {
						return nil, tc.first
					}
					return io.NopCloser(strings.NewReader(tc.body)), nil
				}
				return io.NopCloser(strings.NewReader(strings.ReplaceAll(descriptorPOM, "1.0-SNAPSHOT", "1"))), nil
			}
			result, err := repository.ResolvePOM(context.Background(), Artifact{Group: "fixture", Name: "library", Version: "1"})
			if err != nil || (result.POM != nil) != tc.recovered || calls != tc.wantCalls {
				t.Fatalf("result=%+v err=%v calls=%d", result, err, calls)
			}
			if tc.recovered {
				if len(result.Diagnostics) != 0 {
					t.Fatalf("recovered failure became coverage gap: %+v", result)
				}
				return
			}
			if len(result.Diagnostics) != 1 || result.Diagnostics[0].Code != tc.wantCode || !result.Diagnostics[0].Incomplete() {
				t.Fatalf("terminal diagnostic=%+v", result.Diagnostics)
			}
		})
	}
}

func TestRepositoryKeepsSnapshotResourcesTogether(t *testing.T) {
	var calls []string
	repository := Repository{Settings: mavenrepo.Settings{Repositories: []mavenrepo.Repository{{ID: "first", URL: "https://first.example"}, {ID: "second", URL: "https://second.example"}}}}
	repository.Fetch = func(_ context.Context, route mavenrepo.Route, resource string) (io.ReadCloser, error) {
		calls = append(calls, route.Repository.ID+":"+resource)
		if strings.HasSuffix(resource, metadataFilename) {
			return io.NopCloser(strings.NewReader(snapshotMetadata)), nil
		}
		if route.Repository.ID == "second" && strings.Contains(resource, "20261219") {
			return io.NopCloser(strings.NewReader(descriptorPOM)), nil
		}
		return nil, fs.ErrNotExist
	}
	result, err := repository.ResolvePOM(context.Background(), Artifact{Group: "fixture", Name: "library", Version: "1.0-SNAPSHOT"})
	if err != nil || result.RepositoryID != "second" || len(calls) != 6 || len(result.Diagnostics) != 0 {
		t.Fatalf("result=%+v err=%v calls=%v", result, err, calls)
	}
	for i := 0; i < 3; i++ {
		if strings.TrimPrefix(calls[i], "first:") != strings.TrimPrefix(calls[i+3], "second:") {
			t.Fatal("metadata was reused across repositories")
		}
	}
}

func TestRepositoryLocalOfflineBoundsAndCancellation(t *testing.T) {
	artifact := Artifact{Group: "fixture", Name: "library", Version: "1.0-SNAPSHOT"}
	local := func(context.Context, Artifact) ([]byte, error) { return []byte(descriptorPOM), nil }
	repository := Repository{Offline: true, Local: local, Fetch: func(context.Context, mavenrepo.Route, string) (io.ReadCloser, error) {
		t.Fatal("offline network access")
		return nil, nil
	}}
	result, err := repository.ResolvePOM(context.Background(), artifact)
	if err != nil || result.POM == nil {
		t.Fatalf("local result=%+v %v", result, err)
	}
	repository.MaxBytes = 1
	result, err = repository.ResolvePOM(context.Background(), artifact)
	if err != nil || result.POM != nil || result.Diagnostics[0].Code != inventory.MetadataInvalid {
		t.Fatalf("oversize accepted: %+v %v", result, err)
	}
	repository.MaxBytes = 0
	repository.Local = func(context.Context, Artifact) ([]byte, error) { return nil, fs.ErrNotExist }
	result, err = repository.ResolvePOM(context.Background(), artifact)
	if err != nil || result.Diagnostics[0].Code != inventory.MetadataNotFound {
		t.Fatalf("missing local: %+v %v", result, err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := repository.ResolvePOM(ctx, artifact); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled=%v", err)
	}
	for _, invalid := range []Artifact{{Group: "../escape", Name: "library", Version: "1"}, {Group: "fixture", Name: "library", Version: "[1,2)"}} {
		result, err := repository.ResolvePOM(context.Background(), invalid)
		if err != nil || result.Diagnostics[0].Code != inventory.MetadataInvalid {
			t.Fatalf("invalid accepted: %+v %v", result, err)
		}
	}
	repository.MaxBytes = -1
	if _, err := repository.ResolvePOM(context.Background(), artifact); err == nil {
		t.Fatal("negative budget accepted")
	}
}

func TestRepositoryCancellationDoesNotPoisonLaterCall(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	calls := 0
	repository := Repository{Settings: mavenrepo.Settings{Repositories: []mavenrepo.Repository{{ID: "first", URL: "https://first.example"}, {ID: "second", URL: "https://second.example"}}}}
	repository.Fetch = func(_ context.Context, route mavenrepo.Route, _ string) (io.ReadCloser, error) {
		calls++
		if calls == 1 {
			cancel()
			return nil, context.Canceled
		}
		return io.NopCloser(strings.NewReader(descriptorPOM)), nil
	}
	artifact := Artifact{Group: "fixture", Name: "library", Version: "1.0-SNAPSHOT"}
	if _, err := repository.ResolvePOM(ctx, artifact); !errors.Is(err, context.Canceled) || calls != 1 {
		t.Fatalf("cancellation err=%v calls=%d", err, calls)
	}
	result, err := repository.ResolvePOM(context.Background(), artifact)
	if err != nil || result.POM == nil || calls != 2 {
		t.Fatalf("poisoned result=%+v %v calls=%d", result, err, calls)
	}
}

func TestRepositoryMirrorCredentialsAndTimeout(t *testing.T) {
	for _, timeout := range []bool{false, true} {
		t.Run(map[bool]string{false: "credentials", true: "attempt timeout"}[timeout], func(t *testing.T) {
			origin := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { t.Error("mirror bypassed") }))
			defer origin.Close()
			mirror := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if timeout {
					<-r.Context().Done()
					return
				}
				u, p, _ := r.BasicAuth()
				if u != "reader" || p != "mirror-secret" {
					t.Error("wrong credential routing")
				}
				io.WriteString(w, descriptorPOM)
			}))
			defer mirror.Close()
			budget := time.Second
			if timeout {
				budget = 30 * time.Millisecond
			}
			repository := Repository{Settings: mavenrepo.Settings{Repositories: []mavenrepo.Repository{{ID: "origin", URL: origin.URL}}, Mirrors: []mavenrepo.Mirror{{ID: "mirror", URL: mirror.URL, MirrorOf: "*"}}, Servers: []mavenrepo.Server{{ID: "origin", Password: "origin-secret"}, {ID: "mirror", Username: "reader", Password: "mirror-secret"}}}, Fetch: mavenrepo.HTTPFetcher(mirror.Client()), AttemptTimeout: budget}
			result, err := repository.ResolvePOM(context.Background(), Artifact{Group: "fixture", Name: "library", Version: "1.0-SNAPSHOT"})
			if err != nil {
				t.Fatal(err)
			}
			if !timeout && (result.POM == nil || result.RepositoryID != "mirror") {
				t.Fatalf("result=%+v", result)
			}
			if timeout && (result.POM != nil || len(result.Diagnostics) != 1 || result.Diagnostics[0].Code != inventory.MetadataTimeout) {
				t.Fatalf("result=%+v", result)
			}
		})
	}
}
