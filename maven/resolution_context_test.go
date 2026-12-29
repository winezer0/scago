package maven

import (
	"context"
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/winezer0/scago/inventory"
	"github.com/winezer0/scago/mavenrepo"
)

func TestResolutionContextSurvivesPersistenceWithoutSecrets(t *testing.T) {
	files := fstest.MapFS{"pom.xml": {Data: []byte(fixtureProject("app", "1", ""))}}
	for _, workspace := range []bool{false, true} {
		t.Run(map[bool]string{false: "entry", true: "workspace"}[workspace], func(t *testing.T) {
			options := ResolveOptions{Workspace: workspace, Environment: inventory.MavenEnvironment{JDK: "17", OS: inventory.MavenOS{Name: "Linux", Arch: "amd64"}, Profiles: []string{"chosen"}, Properties: map[string]string{"token": "private-property-value"}},
				Repository: Repository{Settings: mavenrepo.Settings{Repositories: []mavenrepo.Repository{{ID: "explicit", URL: "https://repo.example.invalid"}}, Servers: []mavenrepo.Server{{ID: "explicit", Username: "private-user", Password: "private-password"}}}}}
			result, err := Resolve(context.Background(), files, options)
			if err != nil {
				t.Fatal(err)
			}
			configuration := result.Document.Resolution
			if configuration == nil || configuration.Maven == nil || configuration.Fingerprint == "" || result.Origin.ConfigFingerprint != configuration.Fingerprint || configuration.Maven.Environment.OS.Name != "Linux" || !reflect.DeepEqual(configuration.Maven.PropertyNames, []string{"token"}) {
				t.Fatal("effective configuration was not published")
			}
			data, err := json.Marshal(result)
			if err != nil {
				t.Fatal(err)
			}
			for _, secret := range []string{"private-property-value", "private-user", "private-password"} {
				if strings.Contains(string(data), secret) {
					t.Fatal("context exposed a configuration secret")
				}
			}
			var read inventory.Result
			if err := json.Unmarshal(data, &read); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(configuration, read.Document.Resolution) {
				t.Fatal("configuration changed on persistence")
			}
			view, err := result.ForScope(inventory.Scope{DirectOnly: true})
			if err != nil {
				t.Fatal(err)
			}
			view.Document.Resolution.Maven.Environment.Profiles[0] = "changed"
			view.Document.Resolution.Maven.PropertyNames[0] = "changed"
			view.Document.Resolution.Maven.Repositories[0].ID = "changed"
			if result.Document.Resolution.Maven.Environment.Profiles[0] != "chosen" || result.Document.Resolution.Maven.PropertyNames[0] != "token" || result.Document.Resolution.Maven.Repositories[0].ID != "explicit" {
				t.Fatal("projection shared mutable configuration")
			}
		})
	}
}

func TestConfigurationFingerprintTracksEffectiveInputs(t *testing.T) {
	baseline, err := prepareResolution(ResolveOptions{})
	if err != nil {
		t.Fatal(err)
	}
	defaults, err := prepareResolution(ResolveOptions{Options: Options{Path: DefaultPath, MaxBytes: DefaultMaxBytes, MaxDepth: DefaultMaxDepth}, MaxModels: defaultModelLimit, MaxModelDepth: defaultModelDepth, MaxGraphDepth: defaultGraphDepth, Environment: inventory.MavenEnvironment{JDKPolicy: inventory.MavenJDKFallback}})
	if err != nil || defaults.Origin.ConfigFingerprint != baseline.Origin.ConfigFingerprint {
		t.Fatal("equivalent defaults have different fingerprints")
	}
	seen := map[string]string{baseline.Origin.ConfigFingerprint: "baseline"}
	for _, tc := range []struct {
		name   string
		change func(*ResolveOptions)
	}{
		{"target OS", func(o *ResolveOptions) { o.Environment.OS.Name = "Windows" }},
		{"target JDK", func(o *ResolveOptions) { o.Environment.JDK = "21" }},
		{"profile", func(o *ResolveOptions) { o.Environment.Profiles = []string{"chosen"} }},
		{"property", func(o *ResolveOptions) { o.Environment.Properties = map[string]string{"x": "secret"} }},
		{"repository", func(o *ResolveOptions) {
			o.Repository.Settings.Repositories = []mavenrepo.Repository{{ID: "r", URL: "https://repo.example.invalid"}}
		}},
		{"repository layout", func(o *ResolveOptions) {
			o.Repository.Settings.Repositories = []mavenrepo.Repository{{ID: "r", URL: "https://repo.example.invalid", Layout: "legacy"}}
		}},
		{"mirror", func(o *ResolveOptions) {
			o.Repository.Settings.Mirrors = []mavenrepo.Mirror{{ID: "m", URL: "https://mirror.example.invalid", MirrorOf: "*"}}
		}},
		{"mirror layout", func(o *ResolveOptions) {
			o.Repository.Settings.Mirrors = []mavenrepo.Mirror{{ID: "m", URL: "https://mirror.example.invalid", MirrorOf: "*", Layout: "legacy"}}
		}},
		{"mirror layout selection", func(o *ResolveOptions) {
			o.Repository.Settings.Mirrors = []mavenrepo.Mirror{{ID: "m", URL: "https://mirror.example.invalid", MirrorOf: "*", MirrorOfLayouts: "*,!default"}}
		}},
		{"offline", func(o *ResolveOptions) { o.Repository.Offline = true }},
		{"limit", func(o *ResolveOptions) { o.MaxGraphDepth = 7 }},
		{"attempt limit", func(o *ResolveOptions) { o.Exploration.MaxAttempts = 512 }},
		{"completed limit", func(o *ResolveOptions) { o.Exploration.MaxCompleted = 64 }},
		{"read byte limit", func(o *ResolveOptions) { o.MetadataLimits.MaxReadBytes = 4096 }},
		{"retained byte limit", func(o *ResolveOptions) { o.MetadataLimits.MaxRetainedBytes = 2048 }},
		{"workspace", func(o *ResolveOptions) { o.Workspace = true }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var options ResolveOptions
			tc.change(&options)
			changed, err := prepareResolution(options)
			if err != nil {
				t.Fatal(err)
			}
			if previous, exists := seen[changed.Origin.ConfigFingerprint]; exists {
				t.Fatalf("changed analysis context shares fingerprint with %s", previous)
			}
			seen[changed.Origin.ConfigFingerprint] = tc.name
		})
	}
	options, err := prepareResolution(ResolveOptions{Options: Options{Origin: inventory.Origin{ConfigFingerprint: "host-execution"}}})
	if err != nil || options.Origin.ConfigFingerprint != "host-execution" || options.resolutionContext.Fingerprint == "host-execution" {
		t.Fatal("host execution binding overwrote effective context identity")
	}
}

func TestTargetContextDistinguishesIdenticalDependencyResults(t *testing.T) {
	files := fstest.MapFS{"pom.xml": {Data: []byte(fixtureProject("app", "1", ""))}}
	var fingerprints []string
	for _, target := range []string{"Linux", "Windows"} {
		result, err := Resolve(context.Background(), files, ResolveOptions{Environment: inventory.MavenEnvironment{JDK: "17", OS: inventory.MavenOS{Name: target}}})
		if err != nil {
			t.Fatal(err)
		}
		if result.Document.Resolution.Maven.Environment.OS.Name != target {
			t.Fatal("target context missing")
		}
		fingerprints = append(fingerprints, result.Origin.ConfigFingerprint)
	}
	if fingerprints[0] == fingerprints[1] {
		t.Fatal("different explicit targets cannot be distinguished")
	}
}
