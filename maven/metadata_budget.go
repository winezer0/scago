package maven

import (
	"context"
	"errors"
	"fmt"
	"io"
	"math"

	"github.com/winezer0/scago/inventory"
	"github.com/winezer0/scago/mavenrepo"
)

const (
	diagnosticMetadataReadLimit      = "mvn_metadata_read_limit"
	diagnosticMetadataRetentionLimit = "mvn_metadata_retention_limit"
	metadataReadLimitMessage         = "Cumulative Maven metadata input limit reached"
	metadataRetentionLimitMessage    = "Retained Maven metadata logical byte limit reached"
	metadataLimitDetails             = "%s: observed %d bytes, limit %d bytes; additional metadata remains unknown."
)

type metadataLimitError struct {
	code, resource  string
	observed, limit int64
}

func (e *metadataLimitError) Error() string {
	message := metadataReadLimitMessage
	if e.code == diagnosticMetadataRetentionLimit {
		message = metadataRetentionLimitMessage
	}
	return fmt.Sprintf(metadataLimitDetails, message, e.observed, e.limit)
}

func (e *metadataLimitError) Unwrap() error { return errResolutionBudget }
func (e *metadataLimitError) diagnostic() inventory.Diagnostic {
	return diagnostic(e.code, e.Error(), e.resource)
}

// metadataBudget is owned by a Resolve call. Raw input identity, not scenario or
// derived object count, determines retained logical bytes. No global store or
// effective-model cache is introduced. Readers and returned callback data are
// metered before parsing; accepted input reservations are made before caching.
type metadataBudget struct {
	limits         inventory.MavenMetadataLimits
	read, retained int64
	readBlocked    bool
	inputs         map[string]int64
	reported       map[string]bool
	issues         []inventory.Diagnostic
}

func newMetadataBudget(limits inventory.MavenMetadataLimits) *metadataBudget {
	return &metadataBudget{limits: limits.Defaults(), inputs: map[string]int64{}, reported: map[string]bool{}}
}

func (b *metadataBudget) failure(code, resource string, observed, limit int64) error {
	err := &metadataLimitError{code: code, resource: resource, observed: observed, limit: limit}
	if code == diagnosticMetadataReadLimit {
		b.readBlocked = true
	}
	key := code + ":" + resource
	if !b.reported[key] {
		b.reported[key] = true
		b.issues = append(b.issues, err.diagnostic())
	}
	return err
}

func (b *metadataBudget) retain(key, resource string, size int64) error {
	if _, exists := b.inputs[key]; exists {
		return nil
	}
	if size > b.limits.MaxRetainedBytes-b.retained {
		return b.failure(diagnosticMetadataRetentionLimit, resource, saturatingBytes(b.retained, size), b.limits.MaxRetainedBytes)
	}
	b.inputs[key] = size
	b.retained += size
	return nil
}

// consume counts only inputs returned to the SDK. A callback's private I/O and
// allocations remain caller-owned and cannot be inferred from its return value.
func (b *metadataBudget) consume(resource string, size int64) error {
	remaining := b.limits.MaxReadBytes - b.read
	if size > remaining {
		// Returned callback input is already present: count all of it, rather
		// than pretending that only the quota remainder was consumed.
		b.read = saturatingBytes(b.read, size)
		return b.failure(diagnosticMetadataReadLimit, resource, b.read, b.limits.MaxReadBytes)
	}
	b.read += size
	return nil
}

func saturatingBytes(current, added int64) int64 {
	if added > math.MaxInt64-current {
		return math.MaxInt64
	}
	return current + added
}

func (b *metadataBudget) reader(reader io.Reader, resource string) io.Reader {
	return &metadataReader{Reader: reader, budget: b, resource: resource}
}

type metadataReader struct {
	io.Reader
	budget   *metadataBudget
	resource string
}

func (r *metadataReader) Read(buffer []byte) (int, error) {
	if len(buffer) == 0 {
		return r.Reader.Read(buffer)
	}
	b := r.budget
	remaining := b.limits.MaxReadBytes - b.read
	if b.readBlocked {
		return 0, b.failure(diagnosticMetadataReadLimit, r.resource, b.read, b.limits.MaxReadBytes)
	}
	// One probe byte distinguishes an exactly complete input from truncation.
	// The byte is accounted even though no truncated payload is accepted.
	if remaining == 0 {
		var probe [1]byte
		n, err := r.Reader.Read(probe[:])
		b.read = saturatingBytes(b.read, int64(n))
		if n > 0 {
			return 0, b.failure(diagnosticMetadataReadLimit, r.resource, b.read, b.limits.MaxReadBytes)
		}
		return 0, err
	}
	if int64(len(buffer)) > remaining {
		buffer = buffer[:int(remaining)]
	}
	n, err := r.Reader.Read(buffer)
	b.read += int64(n)
	return n, err
}

type metadataReadCloser struct {
	io.Reader
	io.Closer
}

func (b *metadataBudget) fetch(fetch mavenrepo.Fetch) mavenrepo.Fetch {
	if fetch == nil {
		return nil
	}
	return func(ctx context.Context, route mavenrepo.Route, resource string) (io.ReadCloser, error) {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if b.readBlocked {
			return nil, b.failure(diagnosticMetadataReadLimit, resource, b.read, b.limits.MaxReadBytes)
		}
		reader, err := fetch(ctx, route, resource)
		if reader == nil {
			return nil, err
		}
		return metadataReadCloser{Reader: b.reader(reader, resource), Closer: reader}, err
	}
}

func metadataFailure(err error) bool {
	var limit *metadataLimitError
	return errors.As(err, &limit)
}

func (sources *projectSources) publishResources(result inventory.Result) (inventory.Result, error) {
	if len(sources.budget.metadata.issues) == 0 {
		return result, nil
	}
	result.Document.Diagnostics = append(result.Document.Diagnostics, sources.budget.metadata.issues...)
	return result.Normalize()
}

// No project fact has been accepted when the entry cannot be admitted. Publish
// an explicit partial result rather than labeling the input invalid or silently
// executing the declaration-only scanner under a different resolution contract.
func (sources *projectSources) limitedResult(ctx context.Context, options ResolveOptions) (inventory.Result, error) {
	if err := ctx.Err(); err != nil {
		return inventory.Result{}, err
	}
	callerSnapshot := options.Origin.InputSnapshot
	bound, err := sourceOptions(nil, options.Options)
	if err != nil {
		return inventory.Result{}, err
	}
	bound.Origin.InputSnapshot = callerSnapshot
	return inventory.NewResult(inventory.Document{Origin: bound.Origin, Source: inventory.SourceGenerated, Resolution: options.resolutionContext, Diagnostics: sources.budget.metadata.issues}, inventory.Execution{Status: inventory.StatusPartial})
}
