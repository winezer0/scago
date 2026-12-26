package mavenrepo

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
)

const unavailableCatalog = "Maven version catalog unavailable"

// Fetch reads one final routed metadata resource. Implementations own network,
// credential-scoped cache, offline behavior and cleanup. Never log Route secrets.
type Fetch func(context.Context, Route, string) (io.ReadCloser, error)

// Catalog queries native routes first; valid empty metadata suppresses public fallback.
// Fallback routes are explicit, carry no native credentials and only return releases.
type Catalog struct {
	Settings Settings
	Fallback []Repository
	Fetch    Fetch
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
	reader, err := catalog.Fetch(ctx, route, resource)
	if err != nil {
		return nil, err
	}
	values, readErr := ReadMetadata(reader, options)
	closeErr := reader.Close()
	if readErr != nil {
		return nil, readErr
	}
	return values, closeErr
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
			return nil, fmt.Errorf(unavailableCatalog)
		}
		if response.StatusCode != http.StatusOK {
			if err := response.Body.Close(); err != nil {
				return nil, fmt.Errorf(unavailableCatalog)
			}
			return nil, fmt.Errorf(unavailableCatalog)
		}
		return response.Body, nil
	}
}

func sameOrigin(left, right *url.URL) bool {
	return left.Scheme == right.Scheme && strings.EqualFold(left.Host, right.Host)
}
