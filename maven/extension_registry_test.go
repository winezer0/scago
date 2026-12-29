package maven

import (
	"context"
	"encoding/hex"
	"fmt"
	"io"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/winezer0/scago/inventory"
	"github.com/winezer0/scago/mavenrepo"
)

func TestReviewedRegistryBoundaries(t *testing.T) {
	seen := map[string]bool{}
	for _, capability := range reviewedExtensions() {
		t.Run(capability.artifact.gav(), func(t *testing.T) {
			if seen[capability.artifact.gav()] || capability.descriptor == "" || capability.message == "" {
				t.Fatal("duplicate or incomplete review")
			}
			seen[capability.artifact.gav()] = true
			for _, digest := range []string{capability.pomSHA, capability.jarSHA} {
				if decoded, err := hex.DecodeString(digest); err != nil || len(decoded) != 32 {
					t.Fatalf("invalid review digest %q", digest)
				}
			}
			for _, state := range []string{"build", "plugin", "version", "disabled", "core", "classpath"} {
				extension := modelExtension{Coordinate: artifactCoordinate(capability.artifact), kind: extensionBuildKind}
				switch state {
				case "plugin":
					extension.kind, extension.enabled = extensionPluginKind, Field{Value: "true", Present: true}
				case "version":
					extension.Version.Value += "-unreviewed"
				case "disabled":
					extension.kind, extension.enabled = extensionPluginKind, Field{Value: "false", Present: true}
				case "core":
					extension.kind = extensionCoreKind
				case "classpath":
					extension.customDependencies = true
				}
				got, supported := extensionCapability(extension)
				if supported != (state == "build" || state == "plugin") || supported && got != capability {
					t.Fatalf("state=%s supported=%v review=%+v", state, supported, got)
				}
			}
		})
	}
}

// The shared byte verifier has its own failure/route/credential tests. Seed its
// accepted task-local proofs here to exercise effective inheritance, activation
// and graph projection independently of a network or large published binaries.
func TestReviewedExtensionsAfterEffectiveModelMerging(t *testing.T) {
	for _, capability := range reviewedExtensions() {
		for _, source := range []string{"direct", "inherited", "managed", "profile", "inactive", "override", "missingProof"} {
			t.Run(capability.artifact.gav()+"/"+source, func(t *testing.T) {
				coordinate := fmt.Sprintf(`<groupId>%s</groupId><artifactId>%s</artifactId><version>%s</version>`, capability.artifact.Group, capability.artifact.Name, capability.artifact.Version)
				plugin := `<plugin>` + coordinate + `<extensions>true</extensions></plugin>`
				build := `<build><plugins>` + plugin + `</plugins></build>`
				parent, child := "", build
				switch source {
				case "inherited":
					parent, child = build, ""
				case "managed":
					parent = `<build><pluginManagement><plugins>` + plugin + `</plugins></pluginManagement></build>`
					child = `<build><plugins><plugin><groupId>` + capability.artifact.Group + `</groupId><artifactId>` + capability.artifact.Name + `</artifactId></plugin></plugins></build>`
				case "profile", "inactive":
					child = `<profiles><profile><id>selected</id>` + build + `</profile></profiles>`
				case "override":
					parent = strings.Replace(build, `</plugin>`, `<dependencies><dependency><groupId>fixture</groupId><artifactId>override</artifactId><version>1</version></dependency></dependencies></plugin>`, 1)
				}
				child = parentDeclaration("parent", "parent.xml") + child
				files := fstest.MapFS{"pom.xml": &fstest.MapFile{Data: []byte(fixtureProject("app", "1", child))}, "parent.xml": &fstest.MapFile{Data: []byte(fixtureProject("parent", "1", parent))}}
				options, err := prepareResolution(ResolveOptions{})
				if err != nil {
					t.Fatal(err)
				}
				options.Repository.Fetch = func(context.Context, mavenrepo.Route, string) (io.ReadCloser, error) {
					t.Error("effective model reused neither its accepted proof nor its inactive boundary")
					return nil, fmt.Errorf("unexpected acquisition")
				}
				if source == "profile" {
					options.Environment.Profiles = []string{"selected"}
				}
				r := newResolution(context.Background(), newProjectSources(files, options), options)
				if source != "missingProof" {
					r.sources.extensionArtifacts = map[string]extensionProof{capability.proofKey(options.Repository.Settings): {evidence: []inventory.Reference{sourceReference(capability.artifact.gav(), capability.pomSHA, options.Origin), sourceReference(capability.artifact.gav()+jarExtension, capability.jarSHA, options.Origin)}}}
					r.sources.extensionArtifacts[capability.proofKey(options.Repository.Settings)].evidence[1].NodeID = capability.descriptor
				}
				model, err := r.fileModel("pom.xml")
				if err != nil {
					t.Fatal(err)
				}
				session := r.prepareSession([]*effectiveModel{model})
				module := session.modules[0]
				graph := r.buildGraph(module, graphSelection{})
				issues := append(graph.root.diagnostics, session.diagnostics...)
				if source == "inactive" {
					if len(issues) != 0 || !graph.selectionComplete {
						t.Fatalf("inactive extension affected graph: %+v", issues)
					}
					return
				}
				if len(issues) != 1 {
					t.Fatalf("extension evidence missing: %+v", issues)
				}
				issue := issues[0]
				unknown := source == "override" || source == "missingProof"
				incomplete := unknown
				if issue.Incomplete() != incomplete || graph.selectionComplete == incomplete {
					t.Fatalf("dishonest extension coverage: %+v", issue)
				}
				if unknown {
					if issue.Code != diagnosticUnsupportedExtension || len(issue.Evidence) != 1 {
						t.Fatalf("review escaped verification/classpath boundary: %+v", issue)
					}
					return
				}
				if issue.Message != capability.message || len(issue.Evidence) != 3 || issue.Evidence[2].NodeID != capability.descriptor || (issue.Profile == "selected") != (source == "profile") {
					t.Fatalf("review provenance or activation lost: %+v", issue)
				}
				_, bundle := module.artifactTypes[typeBundle]
				if bundle != (capability.effect == extensionBundleHandler) {
					t.Fatalf("non-handler extension changed bundle semantics: %+v", module.artifactTypes)
				}
			})
		}
	}
}
