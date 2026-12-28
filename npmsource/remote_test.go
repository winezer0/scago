package npmsource

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

func TestRemoteMetadataNeverDownloadsOrGuessesVersion(t *testing.T) {
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer server.Close()
	resolver := NewResolver(t.TempDir(), ".")
	source := server.URL + "/name@999.0.0.tgz"
	for _, tc := range []struct {
		name     string
		metadata Metadata
		wantErr  error
	}{
		{"locked", Metadata{Name: "fixture", Version: "0.20.3"}, nil},
		{"missing", Metadata{}, ErrRemoteMetadata},
		{"range", Metadata{Version: "^0.20.3"}, ErrRemoteMetadata},
		{"conflict", Metadata{Name: "different", Version: "0.20.3"}, ErrIdentityConflict},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := resolver.Resolve(t.Context(), "fixture", source, tc.metadata)
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("%+v err=%v want=%v", got, err, tc.wantErr)
			}
			if tc.wantErr == nil && (got.Version != "0.20.3" || got.VersionSource != VersionSourceRemoteLockfile) {
				t.Fatalf("remote metadata %+v", got)
			}
		})
	}
	if requests.Load() != 0 {
		t.Fatal("remote archive was downloaded")
	}
	for _, s := range []string{"https://example.invalid/archive.tgz", "http://example.invalid/p"} {
		if !IsSource(s) || !IsRemote(s) {
			t.Fatal(s)
		}
	}
	for _, s := range []string{"https:relative", "http:///missing-host", "git+https://example.invalid/repo", "1.0.0"} {
		if IsSource(s) || IsRemote(s) {
			t.Fatal(s)
		}
	}
	if !IsSource("file:vendor/pkg.tgz") || IsRemote("file:vendor/pkg.tgz") {
		t.Fatal("file source classification")
	}
}
