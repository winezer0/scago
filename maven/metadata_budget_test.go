package maven

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/winezer0/scago/inventory"
	"github.com/winezer0/scago/mavenrepo"
)

func TestMetadataReadBoundaryAndFailedReads(t *testing.T) {
	for _, test := range []struct {
		name, input string
		limit, read int64
		limited     bool
	}{
		{"below", "ab", 3, 2, false},
		{"exact EOF", "abc", 3, 3, false},
		{"one probe", "abcd-more-input", 3, 4, true},
	} {
		t.Run(test.name, func(t *testing.T) {
			b := newMetadataBudget(inventory.MavenMetadataLimits{MaxReadBytes: test.limit})
			data, err := io.ReadAll(b.reader(strings.NewReader(test.input), "input"))
			if metadataFailure(err) != test.limited || b.read != test.read || len(data) != min(len(test.input), int(test.limit)) {
				t.Fatalf("read=%d data=%q err=%v", b.read, data, err)
			}
			if !test.limited {
				return
			}
			calls := 0
			_, err = b.fetch(func(context.Context, mavenrepo.Route, string) (io.ReadCloser, error) { calls++; return nil, nil })(context.Background(), mavenrepo.Route{}, "next")
			if calls != 0 || !metadataFailure(err) {
				t.Fatal("exhausted input budget issued another fetch")
			}
			if retryableMetadata(errors.Join(err, io.ErrUnexpectedEOF)) {
				t.Fatal("resource limit retried because cleanup also failed")
			}
		})
	}
	b := newMetadataBudget(inventory.MavenMetadataLimits{})
	_, err := io.ReadAll(b.reader(&failedMetadataReader{}, "failed"))
	if !errors.Is(err, io.ErrUnexpectedEOF) || b.read != 3 || len(b.issues) != 0 {
		t.Fatalf("failed read was not counted: %d %v", b.read, err)
	}
	if err := b.consume("callback", 7); err != nil || b.read != 10 {
		t.Fatal("callback input was not metered")
	}
}

type failedMetadataReader struct{}

func (*failedMetadataReader) Read(buffer []byte) (int, error) {
	return copy(buffer, "abc"), io.ErrUnexpectedEOF
}

func TestMetadataRetentionDeduplicationAndRelease(t *testing.T) {
	b := newMetadataBudget(inventory.MavenMetadataLimits{MaxRetainedBytes: 10})
	for range 2 {
		if err := b.retain("same", "same", 5); err != nil {
			t.Fatal(err)
		}
	}
	if b.retained != 5 {
		t.Fatal("cache reuse was double charged")
	}
	if err := b.retain("too-large", "too-large", 6); !metadataFailure(err) || b.retained != 5 || len(b.inputs) != 1 {
		t.Fatal("failed reservation changed retained inputs")
	}
	if err := b.retain("fits", "fits", 5); err != nil || b.retained != 10 {
		t.Fatal("smaller accepted input was blocked by an earlier failure")
	}
	sources := newProjectSources(fstest.MapFS{}, ResolveOptions{})
	sources.budget.metadata = b
	sources.release()
	if b.retained != 0 || b.inputs != nil || b.issues != nil || sources.accepted != nil || sources.descriptors != nil {
		t.Fatal("task retained metadata after release")
	}
	other := newMetadataBudget(inventory.MavenMetadataLimits{MaxRetainedBytes: 10})
	if other.retained != 0 || other.read != 0 || other.readBlocked {
		t.Fatal("new task inherited accounting state")
	}
	if err := other.retain("same", "same", 10); err != nil {
		t.Fatal(err)
	}
}

func TestCallbackInputCountsAllReturnedBytes(t *testing.T) {
	b := newMetadataBudget(inventory.MavenMetadataLimits{MaxReadBytes: 3})
	if err := b.consume("callback", 9); !metadataFailure(err) || b.read != 9 {
		t.Fatalf("returned callback bytes hidden: %d %v", b.read, err)
	}
}
