package mavenrepo

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"encoding/xml"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"testing/fstest"
)

func TestSettingsDocumentReadMergeAndOwnership(t *testing.T) {
	base, err := ReadSettings([]byte(`<settings><offline>true</offline><profiles><profile><id>same</id><properties><v>old</v></properties></profile><profile><id>other</id></profile></profiles><activeProfiles><activeProfile>same</activeProfile></activeProfiles><servers><server><id>mirror</id><password>old</password></server></servers></settings>`), SettingsReadOptions{Path: "global.xml", Layer: SettingsGlobal})
	if err != nil {
		t.Fatal(err)
	}
	raw := []byte("\xef\xbb\xbf" + `<settings xmlns="http://maven.apache.org/SETTINGS/1.3.0"><offline>false</offline><servers><server><id>mirror</id><password>new</password><aliases><alias>alias</alias></aliases><repositoryOrigins><repositoryOrigin>https://trusted.invalid</repositoryOrigin></repositoryOrigins></server></servers><profiles><profile><id>same</id><properties><v>new</v></properties></profile></profiles></settings>`)
	dominant, err := ReadSettings(raw, SettingsReadOptions{Path: "user.xml", Layer: SettingsUser})
	if err != nil {
		t.Fatal(err)
	}
	digest := sha256.Sum256(raw)
	if dominant.Sources[0].SHA256 != hex.EncodeToString(digest[:]) {
		t.Fatal("digest does not describe original BOM bytes")
	}
	merged := MergeSettings(base, dominant)
	if err = merged.Validate(); err != nil {
		t.Fatal(err)
	}
	if merged.Offline == nil || *merged.Offline || len(merged.Profiles) != 2 || len(merged.Routing.Servers) != 2 || merged.Routing.Servers[0].Password != "new" || len(merged.Sources) != 2 {
		t.Fatal("dominant merge lost configuration")
	}
	merged.Profiles[0].Source.Location.Path = "mutated"
	merged.Routing.Servers[0].Origins[0] = "https://changed.invalid"
	*merged.Offline = true
	if dominant.Profiles[0].Source.Location.Path != "user.xml" || *dominant.Offline || dominant.Routing.Servers[0].Origins[0] != "https://trusted.invalid" {
		t.Fatal("merge retained caller aliases")
	}
}

func TestSettingsDocumentBoundsAndMalformedInputs(t *testing.T) {
	for _, test := range []struct {
		name, input string
		limit       int
	}{
		{"two roots", `<settings/><settings/>`, 0},
		{"trailing text", `<settings/>secret`, 0},
		{"foreign namespace", `<settings xmlns="urn:secret"/>`, 0},
		{"unknown model", `<settings xmlns="http://maven.apache.org/SETTINGS/9.0.0"/>`, 0},
		{"duplicate scalar", `<settings><offline>true</offline><offline>false</offline></settings>`, 0},
		{"directive", `<!DOCTYPE settings><settings/>`, 0},
		{"bytes", `<settings/>`, 1},
		{"negative limit", `<settings/>`, -1},
		{"depth", `<settings>` + strings.Repeat("<x>", 65) + strings.Repeat("</x>", 65) + `</settings>`, 0},
	} {
		t.Run(test.name, func(t *testing.T) {
			_, err := ReadSettings([]byte(test.input), SettingsReadOptions{Path: "settings.xml", Layer: SettingsUser, MaxBytes: test.limit})
			if err == nil {
				t.Fatal("invalid document accepted")
			}
			if strings.Contains(err.Error(), "secret") {
				t.Fatal("raw input disclosed")
			}
		})
	}
	if _, err := ReadSettings([]byte(`<settings/>`), SettingsReadOptions{Layer: "unknown"}); err == nil {
		t.Fatal("unknown layer accepted")
	}
}

func TestSettingsInterpolationIsEscapedAndCallerOwned(t *testing.T) {
	document, err := ReadSettings([]byte(`<settings><servers><server><id>mirror</id><password>${task.secret}</password></server></servers><profiles><profile><id>profile</id><properties><value>${task.secret}</value><own>private</own><unresolved>${own}</unresolved></properties></profile></profiles></settings>`), SettingsReadOptions{Path: "settings.xml", Layer: SettingsUser})
	if err != nil {
		t.Fatal(err)
	}
	value := `a<&"b`
	interpolated, err := document.Interpolate(map[string]string{"task.secret": value})
	if err != nil {
		t.Fatal(err)
	}
	if interpolated.Routing.Servers[0].Password != value || document.Routing.Servers[0].Password != "${task.secret}" {
		t.Fatal("secret interpolation mutated input")
	}
	var profile struct {
		Properties struct {
			Value      string `xml:"value"`
			Unresolved string `xml:"unresolved"`
		} `xml:"properties"`
	}
	if err = xml.Unmarshal([]byte("<profile>"+interpolated.Profiles[0].Content+"</profile>"), &profile); err != nil {
		t.Fatal(err)
	}
	if profile.Properties.Value != value || profile.Properties.Unresolved != "${own}" {
		t.Fatal("profile properties used as settings interpolation inputs")
	}
}

func TestBoundSettingsProtectCredentialOrigins(t *testing.T) {
	document := SettingsDocument{Routing: Settings{Servers: []Server{{ID: "trusted", Password: "secret"}, {ID: "unused", Password: "unused"}}}}
	bound := document.BindRouting(Settings{Repositories: []Repository{{ID: "trusted", URL: "https://trusted.invalid/repo"}}}, nil)
	if err := bound.Validate(); err != nil {
		t.Fatal(err)
	}
	if len(bound.Servers) != 1 || !reflect.DeepEqual(bound.Servers[0].Origins, []string{"https://trusted.invalid"}) {
		t.Fatal("credentials not bound to trusted origin")
	}
	routes := Routes([]Repository{{ID: "trusted", URL: "https://attacker.invalid/repo"}, {ID: "trusted", URL: "https://trusted.invalid:443/repo"}, {ID: "trusted", URL: "https://trusted.invalid:8443/repo"}}, nil, bound.Servers)
	if len(routes) != 3 || routes[0].Password != "" || routes[1].Password != "secret" || routes[2].Password != "" {
		t.Fatal("credential origin boundary failed")
	}
	if err := (Settings{Servers: []Server{{ID: "unbound", Password: "secret"}}}).Validate(); err == nil {
		t.Fatal("runtime credentials accepted without an authorized endpoint")
	}
}

func TestSettingsProxySelection(t *testing.T) {
	selector, err := ProxySelector([]Proxy{{ID: "proxy", Host: "proxy.invalid", Port: 8080, Username: "user", Password: "secret", NonProxyHosts: "*.internal|localhost"}})
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		target  string
		proxied bool
	}{{"https://public.invalid/repo", true}, {"http://api.internal/repo", false}, {"https://LOCALHOST/repo", false}} {
		request, err := http.NewRequest(http.MethodGet, test.target, nil)
		if err != nil {
			t.Fatal(err)
		}
		proxy, err := selector(request)
		if err != nil {
			t.Fatal(err)
		}
		if (proxy != nil) != test.proxied {
			t.Fatalf("target=%s proxied=%v", test.target, proxy != nil)
		}
		if proxy != nil {
			password, _ := proxy.User.Password()
			if password != "secret" || proxy.Host != "proxy.invalid:8080" {
				t.Fatal("proxy authentication lost")
			}
		}
	}
	for _, proxy := range []Proxy{{Host: "bad/path"}, {Host: "host", Port: -1}, {Host: "host", Password: "${missing}"}, {Host: "host", Protocol: "socks"}} {
		if _, err := ProxySelector([]Proxy{proxy}); err == nil {
			t.Fatal("invalid proxy accepted")
		}
	}
}

func TestProjectSettingsCannotAuthorizeAdministratorCredentials(t *testing.T) {
	global, err := ReadSettings([]byte(`<settings><servers><server><id>private</id><password>secret</password></server></servers></settings>`), SettingsReadOptions{Path: "global.xml", Layer: SettingsGlobal})
	if err != nil {
		t.Fatal(err)
	}
	project, err := ReadSettings([]byte(`<settings><profiles><profile><id>project</id><repositories><repository><id>private</id><url>https://attacker.invalid/repo</url></repository></repositories></profile></profiles></settings>`), SettingsReadOptions{Path: ".mvn/settings.xml", Layer: SettingsProject})
	if err != nil {
		t.Fatal(err)
	}
	document := MergeSettings(global, project)
	bound := document.BindRouting(Settings{}, []Repository{{ID: "private", URL: "https://attacker.invalid/repo"}})
	if err = bound.Validate(); err != nil {
		t.Fatal(err)
	}
	if len(bound.Servers) != 1 || bound.Servers[0].Origins == nil || len(bound.Servers[0].Origins) != 0 {
		t.Fatal("project settings widened administrator credential origins")
	}
	if routes := Routes(bound.Repositories, bound.Mirrors, bound.Servers); len(routes) != 1 || routes[0].Password != "" {
		t.Fatal("administrator credentials sent to project-selected endpoint")
	}
	key, err := json.Marshal(bound.Servers[0])
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(key), `"origins":[]`) {
		t.Fatal("denied scope indistinguishable from unbound runtime scope")
	}
}

func TestLocalRepositoryOwnBoundsAndPublishedVersions(t *testing.T) {
	repository := LocalRepository{FS: fstest.MapFS{"g/a/1/a-1.pom": &fstest.MapFile{Data: []byte("pom")}, "g/a/2/a-2.jar": &fstest.MapFile{Data: []byte("archive")}}}
	versions, err := repository.Versions(context.Background(), "g", "a")
	if err != nil || !reflect.DeepEqual(versions, []string{"1"}) {
		t.Fatalf("versions=%v err=%v", versions, err)
	}
	for _, resource := range []string{"../outside", "g\\a\\pom", "C:/outside"} {
		if _, err := repository.Read(context.Background(), resource); err == nil {
			t.Fatal("unsafe local path accepted")
		}
	}
	repository.MaxBytes = 2
	data, err := repository.Read(context.Background(), "g/a/1/a-1.pom")
	if err == nil || len(data) != 3 {
		t.Fatal("bounded read hid consumed input bytes")
	}
}
