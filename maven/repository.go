package maven

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"syscall"
	"time"

	"github.com/winezer0/scago/dependencycache"
	"github.com/winezer0/scago/inventory"
	"github.com/winezer0/scago/mavenrepo"
)

const (
	defaultAttemptTimeout      = 30 * time.Second
	repositoryRetryDelay       = 250 * time.Millisecond
	repositoryMaxAttempts      = 2
	metadataUnavailableMessage = "Maven POM metadata unavailable"
	invalidRepositoryOptions   = "invalid Maven descriptor repository options"
	diagnosticMetadataCleanup  = "mvn_metadata_cleanup_failed"
	metadataCleanupMessage     = "Maven metadata was read completely but response cleanup failed."
	unsupportedLayoutMessage   = "A required repository uses a layout unsupported by static resolution."
)

// LocalPOM supplies caller-owned local/reactor-source bytes. It must bound reads
// before allocating the returned bytes and honor cancellation. This package
// reads no filesystem or host Maven configuration.
type LocalPOM func(context.Context, Artifact) ([]byte, error)

// Repository supplies explicit sources for descriptor retrieval. Fetch owns the
// credential-scoped cache/transport and honors context cancellation. There are no
// implicit public endpoints or network clients. Offline permits Local and an
// explicitly supplied LocalRepository; neither is discovered here.
type Repository struct {
	Settings mavenrepo.Settings
	Fetch    mavenrepo.Fetch
	Local    LocalPOM
	// LocalRepository is an explicit repository FS. Local callbacks take priority.
	LocalRepository *mavenrepo.LocalRepository
	Offline         bool
	MaxBytes        int
	MaxDepth        int
	AttemptTimeout  time.Duration
	session         *projectSources
}

// ModelResult owns the raw accepted model and descriptor evidence. Diagnostics
// contain terminal coverage gaps or noncoverage cleanup notices; recovered source
// failures stay silent.
// A nonnil POM establishes descriptor identity, not a resolved dependency graph.
type ModelResult struct {
	inputBytes   int64
	POM          *POM
	RepositoryID string
	Resource     string
	SHA256       string
	Diagnostics  []inventory.Diagnostic
}

// ResolvePOM tries local sources first, then configured routes in order. Mutable
// SNAPSHOTs try base POM, metadata, selected POM within one repository before
// moving to the next. Timestamp pins keep their base directory. Missing, invalid
// and unavailable descriptors return coverage diagnostics with nil error so an
// audit can continue. Errors are reserved for bad configuration/cancellation.
// Standalone calls retain no task cache. Resolve composes an internal store of
// accepted source models; canceled/failed reads never enter that store.
func (repository Repository) ResolvePOM(ctx context.Context, artifact Artifact) (ModelResult, error) {
	return repository.resolvePOM(ctx, artifact, func(pom POM, artifact Artifact, _ string) error { return validateDescriptor(pom, artifact) })
}

type descriptorValidator func(POM, Artifact, string) error

func (repository Repository) resolvePOM(ctx context.Context, artifact Artifact, validate descriptorValidator) (ModelResult, error) {
	if err := ctx.Err(); err != nil {
		return ModelResult{}, err
	}
	artifact = artifact.normalized()
	if repository.MaxBytes < 0 || repository.MaxDepth < 0 || repository.AttemptTimeout < 0 {
		return ModelResult{}, fmt.Errorf(invalidRepositoryOptions)
	}
	if err := repository.Settings.Validate(); err != nil {
		return ModelResult{}, err
	}
	if repository.LocalRepository != nil {
		if err := repository.LocalRepository.Validate(); err != nil {
			return ModelResult{}, err
		}
	}
	if repository.MaxBytes == 0 {
		repository.MaxBytes = DefaultMaxBytes
	}
	if repository.MaxDepth == 0 {
		repository.MaxDepth = DefaultMaxDepth
	}
	if repository.AttemptTimeout == 0 {
		repository.AttemptTimeout = defaultAttemptTimeout
	}
	if !artifact.valid() {
		return failedModel(artifact, []string{inventory.MetadataInvalid}), nil
	}
	var codes []string
	if repository.Local != nil || repository.LocalRepository != nil {
		result, err := repository.localModel(ctx, artifact, validate)
		if err == nil {
			return result, ctx.Err()
		}
		codes = append(codes, descriptorFailureCode(err))
	}
	if err := ctx.Err(); err != nil {
		return ModelResult{}, err
	}
	if !repository.Offline && repository.Fetch != nil {
		for _, route := range mavenrepo.Routes(repository.Settings.Repositories, repository.Settings.Mirrors, repository.Settings.Servers) {
			if !route.Repository.Allows(mutableSnapshot(artifact.Version) || baseVersion(artifact.Version) != artifact.Version) {
				continue
			}
			result, failures := repository.resolveRoute(ctx, route, artifact, validate)
			if ctx.Err() != nil {
				return ModelResult{}, ctx.Err()
			}
			if result.POM != nil {
				return result, nil
			}
			codes = append(codes, failures...)
		}
	}
	return failedModel(artifact, codes), nil
}

func failedModel(artifact Artifact, codes []string) ModelResult {
	if len(codes) == 0 {
		codes = []string{inventory.MetadataUnavailable}
	}
	result := ModelResult{}
	for _, code := range codes {
		if code == diagnosticResolutionLimit {
			result.Diagnostics = append(result.Diagnostics, budgetDiagnostic(artifact.gav()))
			continue
		}
		if code == inventory.MetadataLayout {
			result.Diagnostics = append(result.Diagnostics, diagnostic(code, unsupportedLayoutMessage, artifact.gav()))
			continue
		}
		result.Diagnostics = append(result.Diagnostics, diagnostic(code, metadataUnavailableMessage, artifact.gav()))
	}
	result.Diagnostics = inventory.NormalizeDiagnostics(result.Diagnostics)
	return result
}

func (repository Repository) resolveRoute(ctx context.Context, route mavenrepo.Route, artifact Artifact, validate descriptorValidator) (ModelResult, []string) {
	resource := artifact.pomPath(artifact.Version)
	result, err := repository.readPOM(ctx, route, artifact, resource, validate)
	if err == nil {
		return result, nil
	}
	codes := []string{descriptorFailureCode(err)}
	if !mutableSnapshot(artifact.Version) || ctx.Err() != nil {
		return ModelResult{}, codes
	}
	selected, err := repository.snapshotSelection(ctx, route, artifact)
	if err != nil {
		return ModelResult{}, append(codes, descriptorFailureCode(err))
	}
	result, err = repository.readPOM(ctx, route, artifact, artifact.pomPath(selected.version), validate)
	if err != nil {
		return ModelResult{}, append(codes, descriptorFailureCode(err))
	}
	if selected.cleanupFailed {
		result.Diagnostics = inventory.NormalizeDiagnostics(append(result.Diagnostics, cleanupDiagnostic(artifact)))
	}
	repository.rememberSnapshot(ctx, route, artifact, selected)
	return result, nil
}

func (repository Repository) readPOM(ctx context.Context, route mavenrepo.Route, artifact Artifact, resource string, validate descriptorValidator) (ModelResult, error) {
	key := descriptorSourceKey(route, resource)
	if cached, exists, err := repository.accepted(ctx, key, artifact, validate); exists {
		return cached, err
	}
	data, cleanupFailed, err := repository.read(ctx, route, resource)
	if err != nil {
		return ModelResult{}, err
	}
	result, err := repository.accept(ctx, data, artifact, validate)
	if err == nil {
		result.RepositoryID, result.Resource = route.Repository.ID, resource
		if cleanupFailed {
			result.Diagnostics = append(result.Diagnostics, cleanupDiagnostic(artifact))
		}
		if err := repository.remember(ctx, key, result); err != nil {
			return ModelResult{}, err
		}
	}
	return result, err
}

func (repository Repository) accept(ctx context.Context, data []byte, artifact Artifact, validate descriptorValidator) (ModelResult, error) {
	pom, err := Parse(ctx, data, Options{MaxBytes: repository.MaxBytes, MaxDepth: repository.MaxDepth})
	if ctx.Err() != nil {
		return ModelResult{}, ctx.Err()
	}
	if err != nil {
		return ModelResult{}, invalidMetadata()
	}
	digest := sha256.Sum256(data)
	snapshot := hex.EncodeToString(digest[:])
	if err := validate(pom, artifact, snapshot); err != nil {
		return ModelResult{}, err
	}
	return ModelResult{POM: &pom, SHA256: snapshot, inputBytes: int64(len(data))}, nil
}

func (repository Repository) read(ctx context.Context, route mavenrepo.Route, resource string) ([]byte, bool, error) {
	if err := route.Repository.ValidateLayout(); err != nil {
		return nil, false, err
	}
	attemptCtx, cancel := context.WithTimeout(ctx, repository.AttemptTimeout)
	defer cancel()
	for attempt := 0; ; attempt++ {
		if err := attemptCtx.Err(); err != nil {
			return nil, false, err
		}
		data, cleanupFailed, err := repository.readOnce(attemptCtx, route, resource)
		if err == nil || attempt+1 >= repositoryMaxAttempts || !retryableMetadata(err) {
			return data, cleanupFailed, err
		}
		delay := repositoryRetryDelay
		var failure *mavenrepo.FetchError
		if errors.As(err, &failure) {
			delay = max(delay, failure.RetryAfter)
		}
		if deadline, ok := attemptCtx.Deadline(); ok && time.Until(deadline) <= delay {
			return nil, false, err
		}
		timer := time.NewTimer(delay)
		select {
		case <-attemptCtx.Done():
			timer.Stop()
			return nil, false, attemptCtx.Err()
		case <-timer.C:
		}
	}
}

func (repository Repository) readOnce(ctx context.Context, route mavenrepo.Route, resource string) ([]byte, bool, error) {
	reader, err := repository.Fetch(ctx, route, resource)
	if err != nil {
		if reader != nil {
			err = errors.Join(err, reader.Close())
		}
		return nil, false, err
	}
	if reader == nil {
		return nil, false, errors.New(metadataUnavailableMessage)
	}
	data, readErr := io.ReadAll(io.LimitReader(reader, int64(repository.MaxBytes)+1))
	closeErr := reader.Close()
	if err := ctx.Err(); err != nil {
		return nil, false, err
	}
	if len(data) > repository.MaxBytes {
		return nil, false, invalidMetadata()
	}
	if readErr != nil {
		return nil, false, errors.Join(readErr, closeErr)
	}
	return data, closeErr != nil, nil
}

func cleanupDiagnostic(artifact Artifact) inventory.Diagnostic {
	return inventory.Diagnostic{Code: diagnosticMetadataCleanup, Message: metadataCleanupMessage,
		Ecosystem: Ecosystem, POM: artifact.gav(), Category: inventory.DiagnosticExecution,
		CoverageImpact: inventory.CoverageNone, Severity: inventory.DiagnosticSeverityWarning}
}

func retryableMetadata(err error) bool {
	if metadataFailure(err) || errors.Is(err, dependencycache.ErrCooldown) || errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return false
	}
	var status inventory.MetadataHTTPError
	if errors.As(err, &status) {
		switch status.Status {
		case http.StatusRequestTimeout, http.StatusTooManyRequests, http.StatusBadGateway, http.StatusServiceUnavailable, http.StatusGatewayTimeout:
			return true
		default:
			return false
		}
	}
	var network interface{ Timeout() bool }
	if errors.As(err, &network) && network.Timeout() {
		return true
	}
	return errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) ||
		errors.Is(err, syscall.ECONNRESET) || errors.Is(err, syscall.ECONNABORTED) || errors.Is(err, syscall.EPIPE)
}

func descriptorFailureCode(err error) string {
	if errors.Is(err, mavenrepo.ErrUnsupportedLayout) {
		return inventory.MetadataLayout
	}
	var limit *metadataLimitError
	if errors.As(err, &limit) {
		return limit.code
	}
	if errors.Is(err, errResolutionBudget) {
		return diagnosticResolutionLimit
	}
	if errors.Is(err, errUnresolvedDescriptor) {
		return diagnosticUnknownCoordinate
	}
	return inventory.MetadataFailureCode(err)
}
