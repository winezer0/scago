package maven

import (
	"context"
	"fmt"
	"io"
	"testing"
	"testing/fstest"

	"github.com/winezer0/scago/inventory"
	"github.com/winezer0/scago/mavenrepo"
)

func TestSessionEffectsCoverEarlierModules(t *testing.T) {
	options, err := prepareResolution(ResolveOptions{Environment: inventory.MavenEnvironment{JDK: "17"}})
	if err != nil {
		t.Fatal(err)
	}
	r := newResolution(context.Background(), newProjectSources(fstest.MapFS{}, options), options)
	var capability reviewedExtension
	for _, reviewed := range reviewedExtensions() {
		if reviewed.effect == extensionSessionInterpolation {
			capability = reviewed
		}
	}
	if capability.artifact.Name == "" {
		t.Fatal("session capability missing")
	}
	r.options.Repository.Fetch = func(context.Context, mavenrepo.Route, string) (io.ReadCloser, error) {
		t.Fatal("accepted proof was fetched again")
		return nil, nil
	}
	r.sources.extensionArtifacts = map[string]extensionProof{capability.proofKey(options.Repository.Settings): {evidence: []inventory.Reference{sourceReference(capability.artifact.gav(), capability.pomSHA, options.Origin), sourceReference(capability.artifact.gav()+jarExtension, capability.jarSHA, options.Origin)}}}
	first := &effectiveModel{artifact: Artifact{Group: "fixture", Name: "earlier", Version: "1"}, filename: "earlier/pom.xml", reference: sourceReference("earlier/pom.xml", "earlier", options.Origin)}
	later := &effectiveModel{artifact: Artifact{Group: "fixture", Name: "later", Version: "1"}, filename: "later/pom.xml", reference: sourceReference("later/pom.xml", "later", options.Origin)}
	later.extensions = []modelExtension{{Coordinate: artifactCoordinate(capability.artifact), kind: extensionBuildKind, enabled: Field{Present: true, Value: "true"}, reference: later.reference}}
	session := r.prepareSession([]*effectiveModel{first, later})
	if !session.selectionComplete || len(session.diagnostics) != 1 || len(session.modules) != 2 || r.osSession == nil {
		t.Fatal("session effects were not prepared before graphs")
	}
	for _, module := range session.modules {
		graph := r.mediate(module)
		if !graph.selectionComplete || len(graph.root.diagnostics) != 0 {
			t.Fatal("build-only session effect degraded module selection")
		}
	}
}

func TestMediationDoesNotRetryExtensionPreparation(t *testing.T) {
	requests := 0
	options, err := prepareResolution(ResolveOptions{Repository: Repository{Settings: mavenrepo.Settings{Repositories: []mavenrepo.Repository{{ID: "explicit", URL: "https://repo.example.invalid"}}}, Fetch: func(context.Context, mavenrepo.Route, string) (io.ReadCloser, error) {
		requests++
		return nil, fmt.Errorf("unavailable")
	}}})
	if err != nil {
		t.Fatal(err)
	}
	r := newResolution(context.Background(), newProjectSources(fstest.MapFS{}, options), options)
	model := &effectiveModel{artifact: Artifact{Group: "fixture", Name: "app", Version: "1"}, filename: "pom.xml", reference: sourceReference("pom.xml", "source", options.Origin)}
	model.extensions = []modelExtension{{Coordinate: artifactCoordinate(reviewedExtensions()[0].artifact), kind: extensionBuildKind, enabled: Field{Present: true, Value: "true"}, reference: model.reference}}
	session := r.prepareSession([]*effectiveModel{model})
	preparedRequests := requests
	if preparedRequests == 0 {
		t.Fatal("extension preparation did not verify its inputs")
	}
	for i := 0; i < 2; i++ {
		r.mediate(session.modules[0])
	}
	if requests != preparedRequests {
		t.Fatal("mediation repeated session preparation")
	}
}
