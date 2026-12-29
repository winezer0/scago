package maven

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/winezer0/scago/dependencycache"
	"github.com/winezer0/scago/inventory"
	"github.com/winezer0/scago/mavenrepo"
)

func TestRepositoryRetainsSnapshotFailureReasons(t *testing.T) {
	repository := Repository{Settings: mavenrepo.Settings{Repositories: []mavenrepo.Repository{{ID: "source", URL: "https://source.example"}}}, Fetch: func(_ context.Context, _ mavenrepo.Route, resource string) (io.ReadCloser, error) {
		if strings.HasSuffix(resource, metadataFilename) {
			return nil, inventory.MetadataHTTPError{Status: http.StatusNotFound}
		}
		return nil, inventory.MetadataHTTPError{Status: http.StatusUnauthorized}
	}}
	result, err := repository.ResolvePOM(context.Background(), Artifact{Group: "fixture", Name: "library", Version: "1.0-SNAPSHOT"})
	if err != nil || result.POM != nil || len(result.Diagnostics) != 2 {
		t.Fatalf("lost source failure: %+v %v", result, err)
	}
	codes := map[string]bool{}
	for _, issue := range result.Diagnostics {
		codes[issue.Code] = true
		if issue.POM != "fixture:library:1.0-SNAPSHOT" || !issue.Incomplete() {
			t.Fatalf("missing failure owner/coverage: %+v", issue)
		}
	}
	if !codes[inventory.MetadataAuthentication] || !codes[inventory.MetadataNotFound] {
		t.Fatalf("wrong failure classes: %v", codes)
	}
}

func TestRepositoryRetryAfterDoesNotConsumeFallbackBudget(t *testing.T) {
	var calls []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls = append(calls, r.URL.Path)
		if strings.HasPrefix(r.URL.Path, "/limited/") {
			w.Header().Set("Retry-After", "3600")
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		io.WriteString(w, strings.ReplaceAll(descriptorPOM, "1.0-SNAPSHOT", "1"))
	}))
	defer server.Close()
	repository := Repository{Settings: mavenrepo.Settings{Repositories: []mavenrepo.Repository{{ID: "limited", URL: server.URL + "/limited"}, {ID: "backup", URL: server.URL + "/backup"}}}, Fetch: mavenrepo.HTTPFetcher(server.Client()), AttemptTimeout: time.Second}
	result, err := repository.ResolvePOM(context.Background(), Artifact{Group: "fixture", Name: "library", Version: "1"})
	if err != nil || result.RepositoryID != "backup" || len(result.Diagnostics) != 0 || !reflect.DeepEqual(calls, []string{"/limited/fixture/library/1/library-1.pom", "/backup/fixture/library/1/library-1.pom"}) {
		t.Fatalf("fallback=%+v %v calls=%v", result, err, calls)
	}
}

func TestRepositoryCooldownAndInterruptedRead(t *testing.T) {
	for _, tc := range []struct {
		name      string
		failure   error
		wantCalls int
	}{
		{"transport cooldown", errors.Join(io.ErrUnexpectedEOF, dependencycache.ErrCooldown), 1},
		{"status cooldown", errors.Join(inventory.MetadataHTTPError{Status: http.StatusServiceUnavailable}, dependencycache.ErrCooldown), 1},
		{"interrupted body", io.ErrUnexpectedEOF, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls, closed := 0, 0
			repository := Repository{Settings: mavenrepo.Settings{Repositories: []mavenrepo.Repository{{ID: "source", URL: "https://source.example"}}}, Fetch: func(context.Context, mavenrepo.Route, string) (io.ReadCloser, error) {
				calls++
				body := &failingBody{Reader: strings.NewReader(descriptorPOM), readErr: tc.failure, closed: &closed}
				if tc.wantCalls == 1 {
					return body, tc.failure
				}
				return body, nil
			}}
			result, err := repository.ResolvePOM(context.Background(), Artifact{Group: "fixture", Name: "library", Version: "1"})
			if err != nil || result.POM != nil || len(result.Diagnostics) != 1 || calls != tc.wantCalls || closed != calls {
				t.Fatalf("result=%+v %v calls=%d closed=%d", result, err, calls, closed)
			}
		})
	}
}

type failingBody struct {
	io.Reader
	readErr, closeErr error
	closed            *int
}

func (body *failingBody) Read(p []byte) (int, error) {
	if body.readErr != nil {
		return 0, body.readErr
	}
	return body.Reader.Read(p)
}

func (body *failingBody) Close() error { *body.closed++; return body.closeErr }

func TestRepositoryIdentityAndReadBoundaries(t *testing.T) {
	const parentIdentity = `<project><parent><groupId>fixture</groupId><artifactId>parent</artifactId><version>1</version></parent><artifactId>library</artifactId></project>`
	for _, tc := range []struct {
		name, data, code string
		maxBytes         int
		closeErr         error
	}{
		{"literal inherited identity", parentIdentity, "", 0, nil},
		{"unresolved identity", strings.Replace(parentIdentity, "<version>1</version>", "<version>${revision}</version>", 1), diagnosticUnknownCoordinate, 0, nil},
		{"wrong inherited identity", strings.Replace(parentIdentity, "fixture", "other", 1), inventory.MetadataInvalid, 0, nil},
		{"byte limit", parentIdentity, inventory.MetadataInvalid, len(parentIdentity) - 1, nil},
		{"exact byte limit", parentIdentity, "", len(parentIdentity), nil},
		{"close error", parentIdentity, "", 0, errors.New("close failed")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			closed := 0
			repository := Repository{MaxBytes: tc.maxBytes, Settings: mavenrepo.Settings{Repositories: []mavenrepo.Repository{{ID: "source", URL: "https://source.example"}}}, Fetch: func(context.Context, mavenrepo.Route, string) (io.ReadCloser, error) {
				return &failingBody{Reader: strings.NewReader(tc.data), closeErr: tc.closeErr, closed: &closed}, nil
			}}
			result, err := repository.ResolvePOM(context.Background(), Artifact{Group: "fixture", Name: "library", Version: "1"})
			if err != nil || closed != 1 || (result.POM != nil) != (tc.code == "") {
				t.Fatalf("result=%+v %v closed=%d", result, err, closed)
			}
			if tc.code != "" && (len(result.Diagnostics) != 1 || result.Diagnostics[0].Code != tc.code) {
				t.Fatalf("diagnostic=%+v", result.Diagnostics)
			}
			if tc.closeErr != nil && (len(result.Diagnostics) != 1 || result.Diagnostics[0].Code != diagnosticMetadataCleanup || result.Diagnostics[0].Incomplete()) {
				t.Fatalf("cleanup discarded usable model or degraded coverage: %+v", result)
			}
		})
	}
}

func TestRepositoryPoliciesAndBlockedMirror(t *testing.T) {
	off := false
	for _, settings := range []mavenrepo.Settings{
		{Repositories: []mavenrepo.Repository{{ID: "source", URL: "https://source.example", Snapshots: &off}}},
		{Repositories: []mavenrepo.Repository{{ID: "source", URL: "https://source.example"}}, Mirrors: []mavenrepo.Mirror{{ID: "blocked", URL: "https://blocked.example", MirrorOf: "*", Blocked: true}}},
	} {
		repository := Repository{Settings: settings, Fetch: func(context.Context, mavenrepo.Route, string) (io.ReadCloser, error) {
			t.Fatal("blocked/disallowed source accessed")
			return nil, nil
		}}
		result, err := repository.ResolvePOM(context.Background(), Artifact{Group: "fixture", Name: "library", Version: "1.0-20261219.110000-2"})
		if err != nil || result.POM != nil || len(result.Diagnostics) != 1 || result.Diagnostics[0].Code != inventory.MetadataUnavailable {
			t.Fatalf("result=%+v %v", result, err)
		}
	}
}
