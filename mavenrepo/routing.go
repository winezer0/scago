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
)

// Repository preserves routing identity and optional release/snapshot policy.
type Repository struct {
	ID        string `json:"id" xml:"id"`
	URL       string `json:"url" xml:"url"`
	Releases  *bool  `json:"releases,omitempty" xml:"-"`
	Snapshots *bool  `json:"snapshots,omitempty" xml:"-"`
}

// Mirror routes a matching repository to a different server identity.
type Mirror struct {
	ID       string `json:"id" xml:"id"`
	URL      string `json:"url" xml:"url"`
	MirrorOf string `json:"mirror_of" xml:"mirrorOf"`
	Blocked  bool   `json:"blocked" xml:"blocked"`
}

// Server contains runtime-only credentials. Callers must not expose it in reports.
type Server struct {
	ID       string `json:"id" xml:"id"`
	Username string `json:"username" xml:"username"`
	Password string `json:"password" xml:"password"`
}

// ValidateURL accepts HTTP repositories without embedded credentials or queries.
// Network address authorization is the caller's responsibility, including redirects.
func ValidateURL(address string) error {
	u, err := url.Parse(address)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || strings.ContainsAny(address, "\r\n\t") || strings.Contains(address, "${") {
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

// MirrorMatches applies exclusions before wildcard, external and exact-ID matches.
func MirrorMatches(pattern string, repository Repository) bool {
	matched := false
	for _, token := range strings.Split(pattern, ",") {
		token = strings.TrimSpace(token)
		if repository.ID != "" && token == "!"+repository.ID {
			return false
		}
		switch token {
		case "*":
			matched = true
		case External:
			matched = matched || ExternalRepository(repository.URL, false)
		case ExternalHTTP:
			matched = matched || ExternalRepository(repository.URL, true)
		default:
			matched = matched || repository.ID != "" && token == repository.ID
		}
	}
	return matched
}

// SelectMirror returns an index, preferring an exact ID over wildcard declarations.
// A negative result means that the repository is not mirrored.
func SelectMirror(mirrors []Mirror, repository Repository) int {
	for i, mirror := range mirrors {
		if repository.ID != "" && strings.TrimSpace(mirror.MirrorOf) == repository.ID {
			return i
		}
	}
	for i, mirror := range mirrors {
		if MirrorMatches(mirror.MirrorOf, repository) {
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
	type routeKey struct{ id, url, username, password string }
	seen := make(map[routeKey]int)
	for _, repository := range repositories {
		if i := SelectMirror(mirrors, repository); i >= 0 {
			mirror := mirrors[i]
			if mirror.Blocked {
				continue
			}
			repository.ID, repository.URL = mirror.ID, mirror.URL
		}
		route := Route{Repository: repository}
		for _, server := range servers {
			if server.ID == repository.ID {
				route.Username, route.Password = server.Username, server.Password
				break
			}
		}
		key := routeKey{repository.ID, repository.URL, route.Username, route.Password}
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
