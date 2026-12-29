package mavenrepo

import (
	"encoding/xml"
	"fmt"
	"maps"
	"slices"

	"github.com/winezer0/scago/inventory"
)

const (
	SettingsGlobal          = inventory.MavenSettingsGlobal
	SettingsUser            = inventory.MavenSettingsUser
	SettingsProject         = inventory.MavenSettingsProject
	DefaultSettingsBytes    = 4 << 20
	settingsNamespacePrefix = "http://maven.apache.org/SETTINGS/"
	invalidSettingsXML      = "invalid Maven settings XML"
	settingsLimit           = "Maven settings exceeds parser limits"
)

// SettingsDocument is caller-owned settings syntax, separate from active routing.
// Profiles retain expressions for the Maven resolver. It performs no activation,
// environment expansion, credential decryption or host discovery.
type SettingsDocument struct {
	Routing         Settings
	Offline         *bool
	LocalRepository string
	ActiveProfiles  []string
	Profiles        []SettingsProfile
	Proxies         []Proxy
	Sources         []inventory.MavenConfigurationSource
	Unsupported     []string
	DiscoverHost    bool
	// RoutingSources records winning declaration layers under repository:<id>
	// and mirror:<id>. ReadSettings/MergeSettings/Interpolate maintain this map;
	// retaining it preserves credential boundaries across SDK snapshots.
	RoutingSources map[string]string
}

// SettingsProfile retains one external profile and its original source evidence.
type SettingsProfile struct {
	ID      string
	Content string
	Source  inventory.Reference
}

// Proxy is a settings transport policy. Credentials are runtime-only secrets.
type Proxy struct {
	ID            string `xml:"id"`
	Active        *bool  `xml:"active"`
	Protocol      string `xml:"protocol"`
	Host          string `xml:"host"`
	Port          int    `xml:"port"`
	Username      string `xml:"username"`
	Password      string `xml:"password"`
	NonProxyHosts string `xml:"nonProxyHosts"`
}

// SettingsReadOptions identifies bounded, explicitly supplied XML bytes.
type SettingsReadOptions struct {
	Path     string
	Layer    string
	MaxBytes int
}

// Clone owns all mutable settings collections. Returned credentials remain secret.
func (document SettingsDocument) Clone() SettingsDocument {
	document.RoutingSources = maps.Clone(document.RoutingSources)
	document.Routing = document.Routing.Clone()
	document.ActiveProfiles = slices.Clone(document.ActiveProfiles)
	document.Profiles = slices.Clone(document.Profiles)
	for i := range document.Profiles {
		if document.Profiles[i].Source.Location != nil {
			location := *document.Profiles[i].Source.Location
			location.Line = ownSettingsCoordinate(location.Line)
			location.Column = ownSettingsCoordinate(location.Column)
			location.EndLine = ownSettingsCoordinate(location.EndLine)
			location.EndColumn = ownSettingsCoordinate(location.EndColumn)
			document.Profiles[i].Source.Location = &location
		}
	}
	document.Proxies = slices.Clone(document.Proxies)
	for i := range document.Proxies {
		if document.Proxies[i].Active != nil {
			value := *document.Proxies[i].Active
			document.Proxies[i].Active = &value
		}
	}
	if document.Offline != nil {
		value := *document.Offline
		document.Offline = &value
	}
	document.Sources = slices.Clone(document.Sources)
	document.Unsupported = slices.Clone(document.Unsupported)
	return document
}

func ownSettingsCoordinate(value *int) *int {
	if value == nil {
		return nil
	}
	owned := *value
	return &owned
}

// Clone owns runtime routing collections and nested policies/origin restrictions.
// Credentials remain runtime-only secrets in the returned independent copy.
func (settings Settings) Clone() Settings {
	settings.Repositories = slices.Clone(settings.Repositories)
	settings.Mirrors = slices.Clone(settings.Mirrors)
	settings.Servers = slices.Clone(settings.Servers)
	for i := range settings.Servers {
		settings.Servers[i].Origins = slices.Clone(settings.Servers[i].Origins)
	}
	for i := range settings.Repositories {
		r := &settings.Repositories[i]
		if r.Releases != nil {
			value := *r.Releases
			r.Releases = &value
		}
		if r.Snapshots != nil {
			value := *r.Snapshots
			r.Snapshots = &value
		}
	}
	return settings
}

// MergeSettings overlays dominant settings by ID, retaining unrelated entries.
// It returns independent ownership and never reads a file or activates profiles.
// Project settings cannot introduce host-local paths, proxies or credentials.
func MergeSettings(base, dominant SettingsDocument) SettingsDocument {
	result := base.Clone()
	dominant = dominant.Clone()
	result.RoutingSources = mergeRoutingOwnership(base, dominant)
	result.DiscoverHost = result.DiscoverHost || dominant.DiscoverHost
	project := len(dominant.Sources) > 0 && dominant.Sources[0].Kind == SettingsProject
	result.Routing.Repositories = mergeByID(dominant.Routing.Repositories, result.Routing.Repositories, func(v Repository) string { return v.ID })
	result.Routing.Mirrors = mergeByID(dominant.Routing.Mirrors, result.Routing.Mirrors, func(v Mirror) string { return v.ID })
	result.Profiles = mergeByID(dominant.Profiles, result.Profiles, func(v SettingsProfile) string { return v.ID })
	result.ActiveProfiles = mergeStrings(result.ActiveProfiles, dominant.ActiveProfiles)
	result.Sources = append(result.Sources, dominant.Sources...)
	result.Unsupported = mergeStrings(result.Unsupported, dominant.Unsupported)
	if dominant.Offline != nil {
		result.Offline = dominant.Offline
	}
	if !project {
		result.Routing.Servers = mergeByID(dominant.Routing.Servers, result.Routing.Servers, func(v Server) string { return v.ID })
		result.Proxies = mergeByID(dominant.Proxies, result.Proxies, func(v Proxy) string { return v.ID })
		if dominant.LocalRepository != "" {
			result.LocalRepository = dominant.LocalRepository
		}
	}
	return result
}

func mergeByID[T any](dominant, base []T, id func(T) string) []T {
	result := slices.Clone(dominant)
	seen := map[string]bool{}
	for _, value := range dominant {
		seen[id(value)] = true
	}
	for _, value := range base {
		if !seen[id(value)] {
			result = append(result, value)
			seen[id(value)] = true
		}
	}
	return result
}

func mergeStrings(base, added []string) []string {
	seen := map[string]bool{}
	var result []string
	for _, value := range append(slices.Clone(base), added...) {
		if !seen[value] {
			result = append(result, value)
			seen[value] = true
		}
	}
	return result
}

// Validate checks administrator settings before profile activation. Servers may
// name inactive profiles; BindRouting binds them only to selected endpoints.
func (document SettingsDocument) Validate() error {
	routing := document.Routing
	routing.Servers = nil
	if err := routing.Validate(); err != nil {
		return err
	}
	if err := validateServers(document.Routing.Servers, nil); err != nil {
		return err
	}
	seen := map[string]bool{}
	for _, profile := range document.Profiles {
		if !validID(profile.ID) || seen[profile.ID] {
			return fmt.Errorf(invalidSettings)
		}
		seen[profile.ID] = true
	}
	return nil
}

// BindRouting overlays explicit runtime routes on document routes and binds
// credentials to their selected IDs. Call Validate before using the result.
// It does not activate profiles, interpolate expressions or authorize URLs.
func (document SettingsDocument) BindRouting(explicit Settings, selected []Repository) Settings {
	result := explicit.Clone()
	result.Repositories = mergeByID(result.Repositories, selected, func(v Repository) string { return v.ID })
	result.Repositories = mergeByID(result.Repositories, document.Routing.Repositories, func(v Repository) string { return v.ID })
	result.Mirrors = mergeByID(result.Mirrors, document.Routing.Mirrors, func(v Mirror) string { return v.ID })
	servers := mergeByID(result.Servers, document.Routing.Servers, func(v Server) string { return v.ID })
	ids := map[string]bool{}
	for _, repository := range result.Repositories {
		ids[repository.ID] = true
	}
	for _, mirror := range result.Mirrors {
		ids[mirror.ID] = true
	}
	result.Servers = nil
	for _, server := range servers {
		if !ids[server.ID] {
			continue
		}
		server = document.bindServer(explicit, server)
		result.Servers = append(result.Servers, server)
	}
	return result
}

func (document SettingsDocument) bindServer(explicit Settings, server Server) Server {
	server.Origins = slices.Clone(server.Origins)
	if explicitServer(explicit.Servers, server.ID) {
		return server
	}
	server.Origins = mergeStrings(server.Origins, document.credentialOrigins(explicit, server.ID))
	if server.Origins == nil {
		server.Origins = []string{}
	}
	return server
}

func explicitServer(servers []Server, id string) bool {
	for _, server := range servers {
		if server.ID == id {
			return true
		}
	}
	return false
}

// Source-project settings can change routing but cannot widen the origins of
// administrator credentials. All literal administrator declarations are trusted,
// independently of their current activation; selected routes alone are not.
func (document SettingsDocument) credentialOrigins(explicit Settings, id string) []string {
	repositories := slices.Clone(explicit.Repositories)
	for _, repository := range document.Routing.Repositories {
		if !document.projectRoute(settingsRepositoryRoute, repository.ID) {
			repositories = append(repositories, repository)
		}
	}
	for _, profile := range document.Profiles {
		if document.projectProfile(profile) {
			continue
		}
		var wire struct {
			Repositories []repositoryWire `xml:"repositories>repository"`
		}
		if xml.Unmarshal([]byte("<profile>"+profile.Content+"</profile>"), &wire) != nil {
			continue
		}
		for _, repository := range wire.Repositories {
			repositories = append(repositories, repository.route())
		}
	}
	mirrors := slices.Clone(explicit.Mirrors)
	for _, mirror := range document.Routing.Mirrors {
		if !document.projectRoute(settingsMirrorRoute, mirror.ID) {
			mirrors = append(mirrors, mirror)
		}
	}
	for _, mirror := range mirrors {
		repositories = append(repositories, Repository{ID: mirror.ID, URL: mirror.URL})
	}
	var origins []string
	for _, repository := range repositories {
		if repository.ID == id && ValidateURL(repository.URL) == nil {
			origins = append(origins, repositoryOrigin(repository.URL))
		}
	}
	return origins
}

func (document SettingsDocument) projectProfile(profile SettingsProfile) bool {
	for _, source := range document.Sources {
		if profile.Source.InputSnapshot == source.SHA256 && profile.Source.Location != nil && profile.Source.Location.Path == source.Path {
			return source.Kind == SettingsProject
		}
	}
	return false
}
