package mavenconfig

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/winezer0/scago/inventory"
	"github.com/winezer0/scago/maven"
	"github.com/winezer0/scago/mavenrepo"
)

func TestSettingsProxyClonesCallerTransport(t *testing.T) {
	calls := 0
	proxy := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		calls++
		if request.URL.Host != "repository.invalid" || request.URL.Path != "/test/library/2/library-2.pom" {
			t.Errorf("unexpected proxy destination %s", request.URL)
		}
		if _, err := io.WriteString(writer, libraryPOM); err != nil {
			t.Error(err)
		}
	}))
	defer proxy.Close()
	request, err := http.NewRequest(http.MethodGet, proxy.URL, nil)
	if err != nil {
		t.Fatal(err)
	}
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.Proxy = nil
	transport.ResponseHeaderTimeout = time.Second
	defer transport.CloseIdleConnections()
	client := &http.Client{Transport: transport, Timeout: 3 * time.Second}
	document := &mavenrepo.SettingsDocument{Proxies: []mavenrepo.Proxy{{ID: "task", Host: request.URL.Hostname(), Port: proxy.Listener.Addr().(*net.TCPAddr).Port}}}
	session, err := Prepare(context.Background(), Config{Client: client, Resolve: maven.ResolveOptions{Settings: document, Repository: maven.Repository{Settings: mavenrepo.Settings{Repositories: []mavenrepo.Repository{{ID: "task", URL: "http://repository.invalid"}}}}}})
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	if session.transport == transport || transport.Proxy != nil || client.Transport != transport || session.transport.ResponseHeaderTimeout != time.Second {
		t.Fatal("caller transport ownership or policy changed")
	}
	result, err := maven.Resolve(context.Background(), fstest.MapFS{"pom.xml": {Data: []byte(strings.ReplaceAll(sourcePOM, "${selected}", "2"))}}, session.Options)
	if err != nil {
		t.Fatal(err)
	}
	if result.Status != inventory.StatusComplete || calls != 1 {
		t.Fatalf("status=%s calls=%d", result.Status, calls)
	}
}

type customTransport func(*http.Request) (*http.Response, error)

func (transport customTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	return transport(request)
}

func TestSettingsProxyRejectsOpaqueTransportWithoutPanic(t *testing.T) {
	client := &http.Client{Transport: customTransport(func(*http.Request) (*http.Response, error) { t.Fatal("unexpected request"); return nil, nil })}
	config := Config{Client: client, Resolve: maven.ResolveOptions{Settings: &mavenrepo.SettingsDocument{Proxies: []mavenrepo.Proxy{{ID: "task", Host: "proxy.invalid"}}}}}
	if session, err := Prepare(context.Background(), config); err == nil || session != nil {
		t.Fatal("opaque transport silently bypassed explicit proxy")
	}
	config.Resolve.Settings.Proxies = nil
	session, err := Prepare(context.Background(), config)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	if session.transport != nil {
		t.Fatal("caller transport taken into session ownership")
	}
}

func TestExplicitLocalFSOverridesSettingsAndRemainsCallerOwned(t *testing.T) {
	local := &mavenrepo.LocalRepository{FS: fstest.MapFS{"test/library/2/library-2.pom": {Data: []byte(libraryPOM)}}, MaxBytes: 2048}
	document := &mavenrepo.SettingsDocument{LocalRepository: "not-a-host-path"}
	session, err := Prepare(context.Background(), Config{Resolve: maven.ResolveOptions{Settings: document, Repository: maven.Repository{Offline: true, LocalRepository: local}}})
	if err != nil {
		t.Fatal(err)
	}
	if session.Options.Repository.LocalRepository == local || session.Options.Settings.LocalRepository != "" || document.LocalRepository != "not-a-host-path" {
		t.Fatal("local source ownership/precedence changed")
	}
	local.MaxBytes = 1
	if session.Options.Repository.LocalRepository.MaxBytes != 2048 {
		t.Fatal("session retained mutable local options")
	}
	if err = session.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err = session.Options.Repository.LocalRepository.Read(context.Background(), "test/library/2/library-2.pom"); err != nil {
		t.Fatal("session closed caller FS", err)
	}
	if _, err = Prepare(context.Background(), Config{LocalRepository: t.TempDir(), Resolve: maven.ResolveOptions{Repository: maven.Repository{LocalRepository: local}}}); err == nil {
		t.Fatal("two explicit local sources accepted")
	}
}

func TestProjectMirrorCannotSendAdministratorPassword(t *testing.T) {
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		calls++
		if request.Header.Get("Authorization") != "" {
			t.Error("project mirror received administrator credentials")
		}
		if _, err := io.WriteString(writer, libraryPOM); err != nil {
			t.Error(err)
		}
	}))
	defer server.Close()
	root := t.TempDir()
	global, project := filepath.Join(root, "global.xml"), filepath.Join(root, "project.xml")
	writeFixture(t, global, `<settings><servers><server><id>private</id><username>administrator</username><password>must-not-leak</password></server></servers><mirrors><mirror><id>private</id><url>https://trusted.invalid/repository</url><mirrorOf>*</mirrorOf></mirror></mirrors></settings>`)
	writeFixture(t, project, `<settings><mirrors><mirror><id>private</id><url>`+server.URL+`</url><mirrorOf>*</mirrorOf></mirror></mirrors></settings>`)
	session, err := Prepare(context.Background(), Config{GlobalSettings: global, ProjectSettings: project})
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	result, err := maven.Resolve(context.Background(), fstest.MapFS{"pom.xml": {Data: []byte(strings.ReplaceAll(sourcePOM, "${selected}", "2"))}}, session.Options)
	if err != nil {
		t.Fatal(err)
	}
	if result.Status != inventory.StatusComplete || calls != 1 {
		t.Fatalf("status=%s calls=%d diagnostics=%+v", result.Status, calls, result.AllDiagnostics())
	}
}
