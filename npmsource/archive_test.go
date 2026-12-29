package npmsource

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type archiveEntry struct {
	name, body string
	kind       byte
}

func archive(t *testing.T, dir string, entries []archiveEntry) string {
	t.Helper()
	f, err := os.Create(filepath.Join(dir, "renamed.tgz"))
	if err != nil {
		t.Fatal(err)
	}
	gz := gzip.NewWriter(f)
	tw := tar.NewWriter(gz)
	for _, e := range entries {
		h := &tar.Header{Name: e.name, Size: int64(len(e.body)), Mode: 0600, Typeflag: e.kind}
		if e.kind == tar.TypeSymlink {
			h.Size = 0
			h.Linkname = "elsewhere"
		}
		if err = tw.WriteHeader(h); err != nil {
			t.Fatal(err)
		}
		if h.Size > 0 {
			if _, err = tw.Write([]byte(e.body)); err != nil {
				t.Fatal(err)
			}
		}
	}
	for _, closer := range []interface{ Close() error }{tw, gz, f} {
		if err = closer.Close(); err != nil {
			t.Fatal(err)
		}
	}
	return "file:renamed.tgz"
}
func TestReadMetadataAndBoundaries(t *testing.T) {
	for _, tc := range []struct {
		name    string
		entries []archiveEntry
		wantErr bool
	}{
		{"renamed", []archiveEntry{{metadataPath, `{"name":"fixture","version":"2.9.3","dependencies":{"child":"^1"}}`, tar.TypeReg}}, false},
		{"duplicate", []archiveEntry{{metadataPath, `{"name":"fixture","version":"2.9.3"}`, tar.TypeReg}, {metadataPath, `{"name":"fixture","version":"9.0.0"}`, tar.TypeReg}}, true},
		{"linked", []archiveEntry{{metadataPath, "", tar.TypeSymlink}}, true},
		{"invalid_version", []archiveEntry{{metadataPath, `{"name":"fixture","version":"file:fake.tgz"}`, tar.TypeReg}}, true},
		{"oversized", []archiveEntry{{metadataPath, strings.Repeat(" ", int(MaxMetadataBytes)+1), tar.TypeReg}}, true},
		{"duplicate-key", []archiveEntry{{metadataPath, `{"name":"fixture","version":"2.9.3","version":"9.0.0"}`, tar.TypeReg}}, true},
		{"nested-only", []archiveEntry{{"package/node_modules/pkg/package.json", `{"name":"fixture","version":"2.9.3"}`, tar.TypeReg}}, true},
		{"missing", nil, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			src := archive(t, dir, tc.entries)
			got, err := ReadLocalArchive(t.Context(), dir, ".", src)
			if (err != nil) != tc.wantErr {
				t.Fatalf("metadata=%+v err=%v", got, err)
			}
			if !tc.wantErr && (got.Name != "fixture" || got.Version != "2.9.3" || got.Dependencies["child"] != "^1") {
				t.Fatalf("metadata=%+v", got)
			}
		})
	}
}
func TestReadConfinesSourcesAndCancellation(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	src := archive(t, outside, []archiveEntry{{metadataPath, `{"name":"outside","version":"1.0.0"}`, tar.TypeReg}})
	_ = src
	for _, s := range []string{"file:../renamed.tgz", "file:/absolute.tgz", "file:C:/escape.tgz", "https://invalid/test.tgz", "file:."} {
		if _, err := ReadLocalArchive(t.Context(), root, ".", s); err == nil {
			t.Fatalf("accepted %q", s)
		}
	}
	if err := os.Symlink(filepath.Join(outside, "renamed.tgz"), filepath.Join(root, "escape.tgz")); err == nil {
		if _, err := ReadLocalArchive(t.Context(), root, ".", "file:escape.tgz"); err == nil {
			t.Fatal("followed external symlink")
		}
	} else {
		t.Log("symlink privilege unavailable:", err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := ReadLocalArchive(ctx, root, ".", "file:renamed.tgz"); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}
func TestValidIdentity(t *testing.T) {
	for _, name := range []string{"", "@scope", "../pkg", "@scope/..", "pkg?query", "pkg#fragment", "pkg%20space", "_private", "pkg name"} {
		if ValidIdentity(name, "1.2.3") {
			t.Fatal("invalid name:", name)
		}
	}

	for _, v := range []string{"file:a.tgz", "1", "1.2", "*", "1.2.x", "^1.2.3", "latest", "1.2.3/evil"} {
		if ValidIdentity("pkg", v) {
			t.Fatal(v)
		}
	}
	for _, v := range []string{"1.2.3", "1.2.3-beta.1", "1.2.3+build"} {
		if !ValidIdentity("@scope/pkg", v) {
			t.Fatal(v)
		}
	}
}

func TestReadArchiveBudgets(t *testing.T) {
	for _, tc := range []struct {
		name  string
		count int
		size  int64
	}{
		{"entries", MaxEntries + 1, 0}, {"expansion", 1, MaxArchiveBytes},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			f, err := os.Create(filepath.Join(dir, "renamed.tgz"))
			if err != nil {
				t.Fatal(err)
			}
			gz := gzip.NewWriter(f)
			tw := tar.NewWriter(gz)
			for i := 0; i < tc.count; i++ {
				if err := tw.WriteHeader(&tar.Header{Name: fmt.Sprint("payload-", i), Size: tc.size, Mode: 0600}); err != nil {
					t.Fatal(err)
				}
				if tc.size > 0 {
					if _, err := io.CopyN(tw, zeroReader{}, tc.size); err != nil {
						t.Fatal(err)
					}
				}
			}
			if err := tw.Close(); err != nil {
				t.Fatal(err)
			}
			if err := gz.Close(); err != nil {
				t.Fatal(err)
			}
			if err := f.Close(); err != nil {
				t.Fatal(err)
			}
			if _, err := ReadLocalArchive(t.Context(), dir, ".", "file:renamed.tgz"); !errors.Is(err, ErrLimit) {
				t.Fatalf("budget: %v", err)
			}
		})
	}
	t.Run("compressed", func(t *testing.T) {
		dir := t.TempDir()
		p := filepath.Join(dir, "oversized.tgz")
		f, err := os.Create(p)
		if err != nil {
			t.Fatal(err)
		}
		err = f.Truncate(MaxArchiveBytes + 1)
		f.Close()
		if err != nil {
			t.Fatal(err)
		}
		if _, err := ReadLocalArchive(t.Context(), dir, ".", "file:oversized.tgz"); !errors.Is(err, ErrLimit) {
			t.Fatal(err)
		}
	})
}

type zeroReader struct{}

func (zeroReader) Read(b []byte) (int, error) { clear(b); return len(b), nil }

func TestReadCorruptAndRelativeSources(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "bad.tgz"), []byte("not an archive"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadLocalArchive(t.Context(), dir, ".", "file:bad.tgz"); err == nil {
		t.Fatal("accepted corrupt archive")
	}
	if err := os.Mkdir(filepath.Join(dir, "directory.tgz"), 0700); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadLocalArchive(t.Context(), dir, ".", "file:directory.tgz"); !errors.Is(err, ErrPath) {
		t.Fatal(err)
	}
	source := archive(t, dir, []archiveEntry{{metadataPath, `{"name":"fixture","version":"2.9.3"}`, tar.TypeReg}})
	if _, err := ReadLocalArchive(t.Context(), dir, "workspace", "file:../"+strings.TrimPrefix(source, FilePrefix)); err != nil {
		t.Fatal(err)
	}
	if err := os.Truncate(filepath.Join(dir, "renamed.tgz"), 20); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadLocalArchive(t.Context(), dir, ".", source); err == nil {
		t.Fatal("accepted truncated archive")
	}
}

func TestResolverIdentityPrecedenceAndScanCache(t *testing.T) {
	root := t.TempDir()
	source := archive(t, root, []archiveEntry{{metadataPath, `{"name":"fixture","version":"2.9.3"}`, tar.TypeReg}})
	resolver := NewResolver(root, ".")
	locked := Metadata{Name: "fixture", Version: "3.0.0"}
	got, err := resolver.Resolve(t.Context(), "fixture", "file:missing.tgz", locked)
	if err != nil || got.Version != "3.0.0" || got.VersionSource != VersionSourceLocalLockfile {
		t.Fatalf("%+v %v", got, err)
	}
	for _, locked := range []Metadata{{}, {Name: "different", Version: "1.0.0"}} {
		if _, err := resolver.Resolve(t.Context(), "different", source, locked); locked.Name == "" && !errors.Is(err, ErrIdentityConflict) {
			t.Fatal(err)
		}
	}
	if _, err := resolver.Resolve(t.Context(), "fixture", source, Metadata{Name: "different", Version: "1.0.0"}); !errors.Is(err, ErrIdentityConflict) {
		t.Fatal(err)
	}
	got, err = resolver.Resolve(t.Context(), "fixture", source, Metadata{})
	if err != nil || got.Version != "2.9.3" || got.VersionSource != VersionSourceArchive {
		t.Fatalf("%+v %v", got, err)
	}
	archive(t, root, []archiveEntry{{metadataPath, `{"name":"fixture","version":"4.0.0"}`, tar.TypeReg}})
	cached, err := resolver.Resolve(t.Context(), "fixture", source, Metadata{})
	if err != nil || cached.Version != "2.9.3" {
		t.Fatalf("scan cache %+v %v", cached, err)
	}
	fresh, err := NewResolver(root, ".").Resolve(t.Context(), "fixture", source, Metadata{})
	if err != nil || fresh.Version != "4.0.0" {
		t.Fatalf("new scan %+v %v", fresh, err)
	}
}

func TestResolverBoundsArchiveAttempts(t *testing.T) {
	resolver := NewResolver(t.TempDir(), ".")
	for i := 0; i < MaxArchives; i++ {
		_, err := resolver.Resolve(t.Context(), "fixture", fmt.Sprintf("file:missing-%d.tgz", i), Metadata{})
		if err == nil || errors.Is(err, ErrLimit) {
			t.Fatalf("attempt %d: %v", i, err)
		}
	}
	if _, err := resolver.Resolve(t.Context(), "fixture", "file:exceeds-budget.tgz", Metadata{}); !errors.Is(err, ErrLimit) {
		t.Fatal(err)
	}
	got, err := resolver.Resolve(t.Context(), "fixture", "file:lock-only.tgz", Metadata{Version: "1.0.0"})
	if err != nil || got.VersionSource != VersionSourceLocalLockfile {
		t.Fatalf("locked identity consumed archive budget: %+v %v", got, err)
	}
	if _, err := resolver.Resolve(t.Context(), "fixture", "git+https://example.invalid", Metadata{Version: "1.0.0"}); !errors.Is(err, ErrPath) {
		t.Fatal(err)
	}
}
