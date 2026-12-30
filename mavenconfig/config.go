// Package mavenconfig assembles explicit Maven settings, local sources and HTTP
// transport for both SDK and CLI. Static model semantics belong to maven; this
// package performs no builds and never discovers host configuration by default.
package mavenconfig

import (
	"net/http"
	"os"
	"sync"

	"github.com/winezer0/scago/maven"
)

const (
	CentralID                = "central"
	CentralURL               = "https://repo.maven.apache.org/maven2/"
	invalidConfiguration     = "invalid Maven configuration"
	settingsReadFailure      = "Maven settings could not be read"
	localOpenFailure         = "Maven local repository could not be opened"
	proxyTransportRequired   = "Maven settings proxy configuration requires an HTTP transport"
	settingsFilename         = "settings.xml"
	mavenDirectory           = ".m2"
	mavenConfigDirectory     = "conf"
	localRepositoryDirectory = "repository"
	mavenHomeVariable        = "MAVEN_HOME"
	mavenHomeLegacyVariable  = "M2_HOME"
	userHomeProperty         = "user.home"
	environmentPrefix        = "env."
)

// Config composes one analysis. Resolve owns domain settings; the other fields
// identify explicit host resources. Nonempty paths must exist. DiscoverHost opts
// into missing conventional settings and default local-repository discovery.
// UserHome/MavenHome are explicit interpolation/discovery roots. Client remains
// caller-owned; a custom Resolve.Repository.Fetch takes precedence over Client.
// With settings proxies, Prepare clones an *http.Transport from Client (or the
// default transport), retaining its other policies. An opaque RoundTripper
// cannot be composed with proxies and returns an error. No client is mutated.
type Config struct {
	Resolve         maven.ResolveOptions
	GlobalSettings  string
	UserSettings    string
	ProjectSettings string
	LocalRepository string
	UserHome        string
	MavenHome       string
	DiscoverHost    bool
	Client          *http.Client
}

// Session owns only resources opened by Prepare. Options can be passed directly
// to maven.Resolve or mavenexec.Options.Resolve; keep the session open until
// resolution finishes. Close is
// idempotent. Caller-provided clients, sources and callbacks remain caller-owned.
type Session struct {
	Options   maven.ResolveOptions
	local     *os.Root
	transport *http.Transport
	once      sync.Once
	closeErr  error
}

// Close releases the explicit local root and owned idle HTTP connections.
func (session *Session) Close() error {
	session.once.Do(func() {
		if session.local != nil {
			session.closeErr = session.local.Close()
		}
		if session.transport != nil {
			session.transport.CloseIdleConnections()
		}
	})
	return session.closeErr
}
