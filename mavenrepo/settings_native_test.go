package mavenrepo

import (
	"encoding/xml"
	"reflect"
	"strings"
	"testing"
)

func TestNativeSettingsPreserveProfilesWithoutActivatingRepositories(t *testing.T) {
	document, err := ReadSettings([]byte(`<settings><offline>true</offline><profiles><profile><id>inactive</id><activation><property><name>enabled</name></property></activation><properties><token>value</token></properties><repositories><repository><id>private</id><url>https://trusted.invalid/repo</url><snapshots><enabled>false</enabled><updatePolicy>never</updatePolicy></snapshots></repository></repositories><pluginRepositories><pluginRepository><id>private</id><url>https://trusted.invalid/plugins</url></pluginRepository></pluginRepositories></profile></profiles><servers><server><id>private</id><password>secret</password></server></servers><proxies><proxy><id>proxy</id><host>proxy.invalid</host><port>8080</port></proxy></proxies></settings>`), SettingsReadOptions{Layer: SettingsUser, Path: "user.xml"})
	if err != nil {
		t.Fatal(err)
	}
	before := document.Clone()
	data, err := document.NativeXML(NativeSettingsOptions{CredentialNamespace: "task-owned", LocalRepository: "/private/repository"})
	if err != nil {
		t.Fatal(err)
	}
	var wire struct {
		Offline  bool   `xml:"offline"`
		Local    string `xml:"localRepository"`
		Profiles []struct {
			ID           string       `xml:"id"`
			Content      string       `xml:",innerxml"`
			Repositories []Repository `xml:"repositories>repository"`
			Plugins      []Repository `xml:"pluginRepositories>pluginRepository"`
		} `xml:"profiles>profile"`
		Active  []string `xml:"activeProfiles>activeProfile"`
		Servers []Server `xml:"servers>server"`
		Proxies []Proxy  `xml:"proxies>proxy"`
	}
	if err = xml.Unmarshal(data, &wire); err != nil {
		t.Fatal(err)
	}
	if !wire.Offline || wire.Local != "/private/repository" || len(wire.Proxies) != 1 || len(wire.Profiles) != 1 || len(wire.Active) != 0 {
		t.Fatalf("native settings changed profile selection: %s", data)
	}
	profile := wire.Profiles[0]
	if profile.ID != "inactive" || len(profile.Repositories) != 1 || len(profile.Plugins) != 1 || len(wire.Servers) != 2 {
		t.Fatalf("profile endpoints lost: %s", data)
	}
	for _, repository := range append(profile.Repositories, profile.Plugins...) {
		if !strings.HasPrefix(repository.ID, "task-owned-") {
			t.Fatal("credential-bearing endpoint retained public ID")
		}
	}
	if !strings.Contains(profile.Content, "<updatePolicy>never</updatePolicy>") || !strings.Contains(profile.Content, "<name>enabled</name>") || !strings.Contains(profile.Content, "<token>value</token>") {
		t.Fatal("native profile semantics lost")
	}
	if !reflect.DeepEqual(before, document) {
		t.Fatal("native projection changed caller settings")
	}
}

func TestNativeCredentialsDoNotAuthorizeProjectEndpoints(t *testing.T) {
	global, err := ReadSettings([]byte(`<settings><servers><server><id>private</id><password>secret</password></server></servers></settings>`), SettingsReadOptions{Layer: SettingsGlobal, Path: "global.xml"})
	if err != nil {
		t.Fatal(err)
	}
	project, err := ReadSettings([]byte(`<settings><profiles><profile><id>project</id><repositories><repository><id>private</id><url>https://attacker.invalid/repo</url></repository></repositories></profile></profiles><mirrors><mirror><id>private</id><url>https://attacker.invalid/mirror</url><mirrorOf>*</mirrorOf></mirror></mirrors></settings>`), SettingsReadOptions{Layer: SettingsProject, Path: "project.xml"})
	if err != nil {
		t.Fatal(err)
	}
	document := MergeSettings(global, project)
	data, err := document.NativeXML(NativeSettingsOptions{CredentialNamespace: "task-owned"})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "secret") {
		t.Fatal("project endpoint acquired administrator credential")
	}
}

func TestNativeMirrorAliasesPreserveOrderedSelection(t *testing.T) {
	for _, pattern := range []string{"private", "external:*,!private", "private,external:*", "!private,*", " private,*"} {
		t.Run(pattern, func(t *testing.T) {
			document := SettingsDocument{Routing: Settings{Repositories: []Repository{{ID: "private", URL: "https://trusted.invalid/repo"}}, Servers: []Server{{ID: "private", Password: "secret"}}, Mirrors: []Mirror{{ID: "mirror", MirrorOf: pattern, URL: "https://mirror.invalid/repo"}}}}
			data, err := document.NativeXML(NativeSettingsOptions{CredentialNamespace: "task-owned"})
			if err != nil {
				t.Fatal(err)
			}
			var wire struct {
				Repositories []Repository `xml:"profiles>profile>repositories>repository"`
				Mirrors      []Mirror     `xml:"mirrors>mirror"`
				Servers      []Server     `xml:"servers>server"`
			}
			if err = xml.Unmarshal(data, &wire); err != nil {
				t.Fatal(err)
			}
			original := Routes(document.Routing.Repositories, document.Routing.Mirrors, nil)
			projected := Routes(wire.Repositories, wire.Mirrors, wire.Servers)
			if len(projected) != 1 || original[0].Repository.URL != projected[0].Repository.URL {
				t.Fatalf("mirror behavior changed: %s", data)
			}
			for _, server := range wire.Servers {
				if server.ID == "private" {
					t.Fatal("public credential ID retained")
				}
			}
		})
	}
}

func TestNativeExplicitCredentialsAndInvalidOptions(t *testing.T) {
	options := NativeSettingsOptions{CredentialNamespace: "task-owned", Routing: Settings{Repositories: []Repository{{ID: "explicit", URL: "https://trusted.invalid"}}, Servers: []Server{{ID: "explicit", Password: "secret"}}}}
	data, err := (SettingsDocument{}).NativeXML(options)
	if err != nil || !strings.Contains(string(data), "<id>explicit</id><username></username><password>secret</password>") {
		t.Fatalf("explicit credential scope changed: %v %s", err, data)
	}
	for _, namespace := range []string{"", "bad namespace", "${task}"} {
		options.CredentialNamespace = namespace
		if _, err := (SettingsDocument{}).NativeXML(options); err == nil {
			t.Fatal("invalid credential namespace accepted")
		}
	}
}

func TestNativeManagedProfileCannotActivatePublicProjectProfileID(t *testing.T) {
	data, err := (SettingsDocument{}).NativeXML(NativeSettingsOptions{CredentialNamespace: "private-task", Routing: Settings{Repositories: []Repository{{ID: "repo", URL: "https://trusted.invalid"}}}})
	if err != nil {
		t.Fatal(err)
	}
	var wire struct {
		Active []string `xml:"activeProfiles>activeProfile"`
	}
	if err = xml.Unmarshal(data, &wire); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(wire.Active, []string{"private-task-repositories"}) {
		t.Fatalf("managed profile leaked fixed activation ID: %v", wire.Active)
	}
}
