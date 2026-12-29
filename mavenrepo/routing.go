// Package mavenrepo owns Maven repository routing shared by scanners and catalogs.
// Project/profile activation remains the responsibility of the calling resolver.
package mavenrepo

import (
	"fmt"
	"net"
	"net/url"
	"strings"
)

const (
	External     = "external:*"
	ExternalHTTP = "external:http:*"
	invalidURL   = "invalid Maven repository URL"
	httpScheme   = "http"
	httpsScheme  = "https"
)

// Repository preserves routing identity, layout and release/snapshot policy.
// An empty Layout is equivalent to LayoutDefault.
type Repository struct {
	ID        string `json:"id" xml:"id"`
	URL       string `json:"url" xml:"url"`
	Layout    string `json:"layout,omitempty" xml:"layout,omitempty"`
	Releases  *bool  `json:"releases,omitempty" xml:"-"`
	Snapshots *bool  `json:"snapshots,omitempty" xml:"-"`
}

// Mirror routes a matching repository to a different server identity.
// Empty Layout preserves the original layout; empty MirrorOfLayouts matches any
// layout. XML decoding separately applies the Maven settings model defaults.
type Mirror struct {
	ID              string `json:"id" xml:"id"`
	URL             string `json:"url" xml:"url"`
	Layout          string `json:"layout,omitempty" xml:"layout"`
	MirrorOf        string `json:"mirror_of" xml:"mirrorOf"`
	MirrorOfLayouts string `json:"mirror_of_layouts,omitempty" xml:"mirrorOfLayouts"`
	Blocked         bool   `json:"blocked" xml:"blocked"`
}

// Server contains runtime-only credentials. Callers must not expose it in reports.
type Server struct {
	ID       string `json:"id" xml:"id"`
	Username string `json:"username" xml:"username"`
	Password string `json:"password" xml:"password"`
	// Origins constrains credentials to authorized scheme/host/port tuples.
	// Nil keeps explicit runtime Settings ID scoping; nonnil empty denies use.
	Origins []string `json:"origins" xml:"repositoryOrigins>repositoryOrigin,omitempty"`
}

// ValidateURL accepts HTTP repositories without embedded credentials or queries.
// Network address authorization is the caller's responsibility, including redirects.
func ValidateURL(address string) error {
	u, err := url.Parse(address)
	if err != nil || (u.Scheme != httpScheme && u.Scheme != httpsScheme) || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || strings.ContainsAny(address, "\r\n\t") || strings.Contains(address, "${") {
		return fmt.Errorf(invalidURL)
	}
	return nil
}

// ExternalRepository implements Maven's external repository host classification.
func ExternalRepository(address string, httpOnly bool) bool {
	u, err := url.Parse(address)
	if err != nil || u.Host == "" || u.Scheme == "file" || httpOnly && u.Scheme != "http" {
		return false
	}
	ip := net.ParseIP(u.Hostname())
	return !strings.EqualFold(u.Hostname(), "localhost") && !(ip != nil && ip.IsLoopback())
}

// MirrorMatches applies Maven's ordered exact, exclusion and wildcard rules.
// Pattern tokens are not whitespace-trimmed, matching native Maven settings.
func MirrorMatches(pattern string, repository Repository) bool {
	return mirrorPatternMatches(pattern, repository.ID, func(token string) bool {
		switch token {
		case External:
			return ExternalRepository(repository.URL, false)
		case ExternalHTTP:
			return ExternalRepository(repository.URL, true)
		default:
			return false
		}
	})
}

// SelectMirror returns an index, preferring an exact ID over wildcard declarations.
// A negative result means that the repository is not mirrored.
func SelectMirror(mirrors []Mirror, repository Repository) int {
	for i, mirror := range mirrors {
		if repository.ID != "" && mirror.MirrorOf == repository.ID && mirrorLayoutMatches(mirror, repository) {
			return i
		}
	}
	for i, mirror := range mirrors {
		if MirrorMatches(mirror.MirrorOf, repository) && mirrorLayoutMatches(mirror, repository) {
			return i
		}
	}
	return -1
}

// Allows reports whether the repository permits a release or mutable snapshot.
func (repository Repository) Allows(snapshot bool) bool {
	enabled := repository.Releases
	if snapshot {
		enabled = repository.Snapshots
	}
	return enabled == nil || *enabled
}

// Route is a final endpoint with credentials selected after mirror substitution.
type Route struct {
	Repository Repository
	Username   string
	Password   string
}

// Routes preserves repository ordering and combines policies for identical final
// endpoints, removing blocked mirrors and repeated mirror requests.
// Original-server credentials never follow a mirror to a different server ID.
func Routes(repositories []Repository, mirrors []Mirror, servers []Server) []Route {
	var routes []Route
	type routeKey struct{ id, url, layout, username, password string }
	seen := make(map[routeKey]int)
	for _, repository := range repositories {
		if i := SelectMirror(mirrors, repository); i >= 0 {
			mirror := mirrors[i]
			if mirror.Blocked {
				continue
			}
			repository.ID, repository.URL = mirror.ID, mirror.URL
			if mirror.Layout != "" {
				repository.Layout = mirror.Layout
			}
		}
		route := Route{Repository: repository}
		for _, server := range servers {
			if server.ID != repository.ID {
				continue
			}
			if serverAllows(server, repository.URL) {
				route.Username, route.Password = server.Username, server.Password
			}
			break
		}
		key := routeKey{repository.ID, repository.URL, repository.effectiveLayout(), route.Username, route.Password}
		if index, ok := seen[key]; ok {
			releases := routes[index].Repository.Allows(false) || repository.Allows(false)
			snapshots := routes[index].Repository.Allows(true) || repository.Allows(true)
			routes[index].Repository.Releases = &releases
			routes[index].Repository.Snapshots = &snapshots
			continue
		}
		seen[key] = len(routes)
		routes = append(routes, route)
	}
	return routes
}

func serverAllows(server Server, address string) bool {
	if server.Origins == nil {
		return true
	}
	target, err := url.Parse(address)
	if err != nil {
		return false
	}
	for _, origin := range server.Origins {
		allowed, err := url.Parse(origin)
		if err == nil && sameOrigin(target, allowed) {
			return true
		}
	}
	return false
}

func repositoryOrigin(address string) string {
	parsed, err := url.Parse(address)
	if err != nil {
		return ""
	}
	return (&url.URL{Scheme: parsed.Scheme, Host: parsed.Host}).String()
}
