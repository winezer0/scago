package maven

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/winezer0/scago/inventory"
	"github.com/winezer0/scago/mavenrepo"
)

func capabilityFixture(t *testing.T) (*resolution, reviewedExtension, map[string][]byte) {
	t.Helper()
	artifact := Artifact{Group: "fixture", Name: "extension", Version: "1"}
	pom := []byte(fixtureProject("extension", "1", ""))
	jar := []byte("reviewed extension artifact fixture")
	hash := func(data []byte) string { digest := sha256.Sum256(data); return hex.EncodeToString(digest[:]) }
	capability := reviewedExtension{artifact: artifact, pomSHA: hash(pom), jarSHA: hash(jar), descriptor: capabilityElement}
	files := map[string][]byte{artifact.pomPath("1"): pom, artifact.directory() + "/extension-1.jar": jar}
	options := ResolveOptions{MaxModels: 100, Repository: Repository{Settings: mavenrepo.Settings{Repositories: []mavenrepo.Repository{{ID: "first", URL: "https://first.invalid"}, {ID: "second", URL: "https://second.invalid"}}}}}
	sources := newProjectSources(fstest.MapFS{}, options)
	return newResolution(context.Background(), sources, options), capability, files
}

type capabilityReader struct {
	io.Reader
	cleanup bool
}

func (r capabilityReader) Close() error {
	if r.cleanup {
		return errors.New("fixture cleanup failure")
	}
	return nil
}

func TestReviewedExtensionRequiresActualBytesAndRecovers(t *testing.T) {
	for _, tc := range []string{"valid", "badPOM", "badJAR", "fallback", "cleanup", "offline", "budget", "cancelled", "oversized"} {
		t.Run(tc, func(t *testing.T) {
			r, capability, files := capabilityFixture(t)
			reads := map[string]int{}
			total := 0
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			r.ctx = ctx
			r.options.Repository.Fetch = func(_ context.Context, route mavenrepo.Route, resource string) (io.ReadCloser, error) {
				reads[resource]++
				total++
				body := files[resource]
				if tc == "badPOM" && strings.HasSuffix(resource, ".pom") || tc == "badJAR" && strings.HasSuffix(resource, ".jar") || tc == "fallback" && route.Repository.ID == "first" {
					body = []byte("different bytes")
				}
				if tc == "cancelled" {
					cancel()
				}
				return capabilityReader{Reader: strings.NewReader(string(body)), cleanup: tc == "cleanup"}, nil
			}
			if tc == "offline" {
				r.options.Repository.Offline = true
			}
			if tc == "budget" {
				r.sources.budget.options.MaxModels = 0
			}
			if tc == "oversized" {
				r.options.Repository.MaxBytes = 1
			}
			proof := r.verifyExtension(capability, nil)
			want := tc == "valid" || tc == "fallback" || tc == "cleanup"
			if (len(proof.evidence) == 2) != want {
				t.Fatalf("verified=%v want=%v proof=%+v reads=%v", len(proof.evidence) > 0, want, proof, reads)
			}
			if want {
				if proof.evidence[0].InputSnapshot != capability.pomSHA || proof.evidence[1].InputSnapshot != capability.jarSHA || proof.evidence[1].NodeID != capabilityElement {
					t.Fatal("verification provenance lost")
				}
				before := total
				again := r.verifyExtension(capability, nil)
				if len(again.evidence) != 2 || total != before {
					t.Fatal("accepted task proof was not reused")
				}
				if tc == "cleanup" && (len(proof.diagnostics) == 0 || proof.diagnostics[0].Incomplete()) {
					t.Fatal("complete bytes cleanup changed coverage")
				}
			} else if len(r.sources.extensionArtifacts) != 0 {
				t.Fatal("failed verification was cached")
			}
		})
	}
}

func TestReviewedExtensionFailureAndCredentialIsolation(t *testing.T) {
	r, capability, files := capabilityFixture(t)
	bad := true
	reads := 0
	r.options.Repository.Fetch = func(_ context.Context, _ mavenrepo.Route, resource string) (io.ReadCloser, error) {
		reads++
		body := files[resource]
		if bad && strings.HasSuffix(resource, ".jar") {
			body = []byte("rejected artifact")
		}
		return io.NopCloser(strings.NewReader(string(body))), nil
	}
	if len(r.verifyExtension(capability, nil).evidence) != 0 {
		t.Fatal("unreviewed bytes accepted")
	}
	bad = false
	if len(r.verifyExtension(capability, nil).evidence) != 2 {
		t.Fatal("later accepted source did not recover")
	}
	before := reads
	r.verifyExtension(capability, nil)
	if reads != before {
		t.Fatal("accepted proof refetched")
	}
	r.options.Repository.Settings.Servers = []mavenrepo.Server{{ID: "first", Username: "different task credential"}}
	if len(r.verifyExtension(capability, nil).evidence) != 2 || reads == before {
		t.Fatal("changed credential reused verification")
	}
}

func TestReviewedCapabilityIsNotCoordinateOnly(t *testing.T) {
	base := modelExtension{Coordinate: artifactCoordinate(Artifact{Group: bundlePluginGroup, Name: bundlePluginName, Version: bundlePluginVersion}), kind: extensionPluginKind, enabled: Field{Value: "true"}}
	for _, tc := range []string{"reviewed", "unknownVersion", "coreLoading", "customClasspath", "unknownFlag"} {
		t.Run(tc, func(t *testing.T) {
			extension := base
			switch tc {
			case "unknownVersion":
				extension.Version.Value = "5.1.10"
			case "coreLoading":
				extension.kind = extensionCoreKind
			case "customClasspath":
				extension.customDependencies = true
			case "unknownFlag":
				extension.enabled.Value = "${missing}"
			}
			_, supported := extensionCapability(extension)
			if supported != (tc == "reviewed") {
				t.Fatalf("capability supported=%v", supported)
			}
		})
	}
}

func TestPluginClasspathOverridesRemainUnknownAfterModelMerging(t *testing.T) {
	coordinate := `<groupId>org.apache.felix</groupId><artifactId>maven-bundle-plugin</artifactId><version>5.1.8</version>`
	dependencies := `<dependencies><dependency><groupId>fixture</groupId><artifactId>override</artifactId><version>1</version></dependency></dependencies>`
	plugin := `<plugin>` + coordinate + `<extensions>true</extensions>` + dependencies + `</plugin>`
	childPlugin := `<build><plugins><plugin>` + coordinate + `</plugin></plugins></build>`
	for _, tc := range []struct{ name, parent, child string }{
		{"direct", "", `<build><plugins>` + plugin + `</plugins></build>`},
		{"inherited", `<build><plugins>` + plugin + `</plugins></build>`, childPlugin},
		{"managed", `<build><pluginManagement><plugins>` + plugin + `</plugins></pluginManagement></build>`, childPlugin},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := `<parent><groupId>fixture</groupId><artifactId>parent</artifactId><version>1</version><relativePath/></parent>` + tc.child
			result := resolveComplex(t, map[string]string{"pom.xml": fixtureProject("app", "1", root)}, remoteModels(map[string]string{"parent:1": tc.parent}), inventory.MavenEnvironment{JDK: "17"})
			if result.Status != inventory.StatusPartial || len(extensionIssues(result)) != 1 {
				t.Fatalf("classpath override lost after merging: %+v", result.AllDiagnostics())
			}
		})
	}
}
