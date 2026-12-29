package mavenrepo

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/winezer0/scago/dependencycache"
	"github.com/winezer0/scago/inventory"
)

const unavailableCatalog = "Maven version catalog unavailable"
const headerRetryAfter = "Retry-After"

// Fetch reads one final routed metadata resource. Implementations own network,
// credential-scoped cache, offline behavior and cleanup. Never log Route secrets.
// Failures may use FetchError to preserve Retry-After; cache cooldown must retain
// dependencycache.ErrCooldown so consumers do not issue extra retries.
type Fetch func(context.Context, Route, string) (io.ReadCloser, error)

// Catalog queries native routes first; valid empty metadata suppresses public fallback.
// Fallback routes are explicit, carry no native credentials and only return releases.
type Catalog struct {
	Settings Settings
	Fallback []Repository
	Fetch    Fetch
	// AcceptMetadata optionally admits validated metadata into a caller-owned
	// task store. size is the complete raw input length, not parsed list size.
	// An admission error makes this route unavailable; the callback owns any
	// task-wide diagnostics. It must not retain or publish Route credentials.
	AcceptMetadata func(context.Context, Route, string, int64) error
}

// Versions returns the union of reachable native catalogs with route policies applied.
// An unavailable catalog returns an error rather than an invented empty success.
func (catalog Catalog) Versions(ctx context.Context, group, artifact string) ([]string, error) {
	if catalog.Fetch == nil || !validCoordinate(group) || !validCoordinate(artifact) {
		return nil, fmt.Errorf(unavailableCatalog)
	}
	resource := strings.ReplaceAll(group, ".", "/") + "/" + artifact + "/maven-metadata.xml"
	var versions []string
	available := false
	for _, route := range Routes(catalog.Settings.Repositories, catalog.Settings.Mirrors, catalog.Settings.Servers) {
		values, err := catalog.read(ctx, route, resource, MetadataOptions{Group: group, Artifact: artifact})
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if err != nil {
			continue
		}
		available = true
		for _, version := range values {
			if route.Repository.Allows(strings.HasSuffix(strings.ToUpper(version), "-SNAPSHOT")) {
				versions = append(versions, version)
			}
		}
	}
	if available {
		return uniqueVersions(versions), nil
	}
	for _, repository := range catalog.Fallback {
		values, err := catalog.read(ctx, Route{Repository: repository}, resource, MetadataOptions{Group: group, Artifact: artifact})
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if err != nil {
			continue
		}
		available = true
		for _, version := range values {
			if !strings.HasSuffix(strings.ToUpper(version), "-SNAPSHOT") {
				versions = append(versions, version)
			}
		}
	}
	if !available {
		return nil, fmt.Errorf(unavailableCatalog)
	}
	return uniqueVersions(versions), nil
}

func uniqueVersions(versions []string) []string {
	seen := make(map[string]bool, len(versions))
	result := make([]string, 0, len(versions))
	for _, version := range versions {
		if !seen[version] {
			seen[version] = true
			result = append(result, version)
		}
	}
	return result
}

func (catalog Catalog) read(ctx context.Context, route Route, resource string, options MetadataOptions) ([]string, error) {
	if err := route.Repository.ValidateLayout(); err != nil {
		return nil, err
	}
	reader, err := catalog.Fetch(ctx, route, resource)
	if err != nil {
		if reader != nil {
			err = errors.Join(err, reader.Close())
		}
		return nil, err
	}
	if reader == nil {
		return nil, fmt.Errorf(unavailableCatalog)
	}
	counted := &metadataCounter{Reader: reader}
	values, readErr := ReadMetadata(counted, options)
	closeErr := reader.Close()
	if err := errors.Join(readErr, closeErr, ctx.Err()); err != nil {
		return nil, err
	}
	if catalog.AcceptMetadata != nil {
		if err := catalog.AcceptMetadata(ctx, route, resource, counted.bytes); err != nil {
			return nil, err
		}
	}
	return values, nil
}

type metadataCounter struct {
	io.Reader
	bytes int64
}

func (reader *metadataCounter) Read(buffer []byte) (int, error) {
	n, err := reader.Reader.Read(buffer)
	reader.bytes += int64(n)
	return n, err
}

func validCoordinate(value string) bool {
	return value != "" && value != "." && value != ".." && !strings.ContainsAny(value, "/\\?#%:\x00\r\n\t ")
}

// HTTPFetcher clones the caller's client and disallows authenticated redirects to
// another origin. The caller retains transport ownership. Cache wrappers can wrap
// this Fetch; offline callers must not install an unguarded network fetcher.
func HTTPFetcher(base *http.Client) Fetch {
	if base == nil {
		base = http.DefaultClient
	}
	client := *base
	previous := base.CheckRedirect
	client.CheckRedirect = func(request *http.Request, via []*http.Request) error {
		if len(via) > 0 && via[0].Header.Get("Authorization") != "" && !sameOrigin(request.URL, via[0].URL) {
			return http.ErrUseLastResponse
		}
		if previous != nil {
			return previous(request, via)
		}
		if len(via) >= 10 {
			return http.ErrUseLastResponse
		}
		return nil
	}
	return func(ctx context.Context, route Route, resource string) (io.ReadCloser, error) {
		if err := route.Repository.ValidateLayout(); err != nil {
			return nil, err
		}
		if ValidateURL(route.Repository.URL) != nil {
			return nil, fmt.Errorf(unavailableCatalog)
		}
		request, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(route.Repository.URL, "/")+"/"+resource, nil)
		if err != nil {
			return nil, fmt.Errorf(unavailableCatalog)
		}
		if route.Username != "" || route.Password != "" {
			request.SetBasicAuth(route.Username, route.Password)
		}
		response, err := client.Do(request)
		if err != nil {
			return nil, &FetchError{Cause: err}
		}
		if response.StatusCode != http.StatusOK {
			closeErr := response.Body.Close()
			cause := errors.Join(inventory.MetadataHTTPError{Status: response.StatusCode}, closeErr)
			if response.Header.Get(dependencycache.OutcomeHeader) == dependencycache.OutcomeCooldown {
				cause = errors.Join(cause, dependencycache.ErrCooldown)
			}
			return nil, &FetchError{Cause: cause, RetryAfter: retryAfter(response.Header.Get(headerRetryAfter), time.Now())}
		}
		return response.Body, nil
	}
}

// FetchError retains typed transport/status causes and a minimum retry delay.
// Error omits addresses and credentials; callers must not log Cause directly.
// RetryAfter is advisory and never extends the consumer's context deadline.
type FetchError struct {
	Cause      error
	RetryAfter time.Duration
}

func (failure *FetchError) Error() string { return unavailableCatalog }
func (failure *FetchError) Unwrap() error { return failure.Cause }

func retryAfter(value string, now time.Time) time.Duration {
	if seconds, err := strconv.ParseInt(strings.TrimSpace(value), 10, 32); err == nil && seconds >= 0 {
		return time.Duration(seconds) * time.Second
	}
	if when, err := http.ParseTime(value); err == nil && when.After(now) {
		return when.Sub(now)
	}
	return 0
}

func sameOrigin(left, right *url.URL) bool {
	return strings.EqualFold(left.Scheme, right.Scheme) && strings.EqualFold(left.Hostname(), right.Hostname()) && originPort(left) == originPort(right)
}

func originPort(address *url.URL) string {
	if port := address.Port(); port != "" {
		return port
	}
	switch strings.ToLower(address.Scheme) {
	case httpScheme:
		return "80"
	case httpsScheme:
		return "443"
	default:
		return ""
	}
}
