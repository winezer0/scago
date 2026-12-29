package inventory

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"
)

func TestIdentitySeparatesQualifiersContextsAndUnknownSources(t *testing.T) {
	tests := []struct {
		name                    string
		left, right             Component
		originLeft, originRight Origin
	}{
		{"maven classifier", Component{PURL: "pkg:maven/a/b@1?classifier=tests"}, Component{PURL: "pkg:maven/a/b@1"}, Origin{}, Origin{}},
		{"nuget framework", Component{PURL: "pkg:nuget/a@1", Context: map[string]string{"framework": "net8.0"}}, Component{PURL: "pkg:nuget/a@1", Context: map[string]string{"framework": "net9.0"}}, Origin{}, Origin{}},
		{"linux distro", Component{PURL: "pkg:deb/debian/a@1?arch=amd64&distro=bookworm"}, Component{PURL: "pkg:deb/debian/a@1?arch=amd64&distro=bullseye"}, Origin{}, Origin{}},
		{"unknown sources", Component{BOMRef: "node", Name: "unknown"}, Component{BOMRef: "node", Name: "unknown"}, Origin{AnalyzerID: "a"}, Origin{AnalyzerID: "b"}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if ComponentID(test.left, test.originLeft) == ComponentID(test.right, test.originRight) {
				t.Fatal("distinct identities were merged")
			}
		})
	}
	left := Component{PURL: "pkg:maven/a/b@1?type=pom&classifier=tests"}
	right := Component{PURL: "pkg:maven/a/b@1?classifier=tests&type=pom"}
	if ComponentID(left, Origin{}) != ComponentID(right, Origin{}) {
		t.Fatal("qualifier ordering changed identity")
	}
}

func TestGeneratedIdentityDigestsUse16HexCharacters(t *testing.T) {
	component := Component{PURL: "pkg:maven/example/library@1.0.0"}
	origin := Origin{Kind: OriginAnalyzer, AnalyzerID: "test"}
	componentID := ComponentID(component, origin)
	nodeID := Occurrence(component, origin, component.PURL, nil).ID
	ids := []string{
		componentID,
		nodeID,
		QueryID(component, "1.0.0"),
		DeclarationID(componentID, Declaration{NodeID: nodeID, Version: "1.0.0"}),
		decisionID(Decision{Kind: DecisionMediation, NodeID: nodeID}),
		Dependency(nodeID, "node:target").ID,
		identity(diagnosticPrefix, Diagnostic{Code: DiagnosticProfileActivationUnknown, Message: "unknown"}),
	}
	for _, id := range ids {
		_, digest, found := strings.Cut(id, ":")
		if !found || len(digest) != 16 {
			t.Fatalf("identity %q does not contain a 16-character digest", id)
		}
		if _, err := hex.DecodeString(digest); err != nil {
			t.Fatalf("identity %q has a non-hex digest: %v", id, err)
		}
	}
}

func TestNormalizeKeepsLegacyIDsAndWithOriginRebindsCompactIDs(t *testing.T) {
	legacyComponentID := componentPrefix + strings.Repeat("a", 32)
	legacyNodeID := nodePrefix + strings.Repeat("b", 32)
	document := Document{
		Components: []Component{{ID: legacyComponentID, PURL: "pkg:maven/example/library@1.0.0"}},
		Nodes:      []Node{{ID: legacyNodeID, ComponentID: legacyComponentID, OriginalRef: "library"}},
	}
	normalized := Normalize(document)
	if normalized.Components[0].ID != legacyComponentID || normalized.Nodes[0].ID != legacyNodeID {
		t.Fatal("normalize rewrote an existing identity")
	}

	rebound := WithOrigin(normalized, Origin{Kind: OriginAnalyzer, AnalyzerID: "test"})
	componentID, nodeID := rebound.Components[0].ID, rebound.Nodes[0].ID
	if componentID == legacyComponentID || nodeID == legacyNodeID || rebound.Nodes[0].ComponentID != componentID {
		t.Fatalf("origin binding did not rebind legacy references: %+v", rebound)
	}
	for _, id := range []string{componentID, nodeID} {
		_, digest, found := strings.Cut(id, ":")
		if !found || len(digest) != 16 {
			t.Fatalf("rebound identity %q does not contain a 16-character digest", id)
		}
	}
	if err := ValidateReferences(rebound); err != nil {
		t.Fatal(err)
	}
}

func TestMergePreservesConflictEvidenceAndOwnsItsSlices(t *testing.T) {
	optional := true
	first := Document{Components: []Component{{Name: "a", PURL: "pkg:npm/a", DeclaredVersion: "^1", Declarations: []Declaration{{Version: "^1", Optional: &optional}}}}}
	second := Document{Components: []Component{{Name: "a", PURL: "pkg:npm/a", DeclaredVersion: "^2"}}}
	before, _ := json.Marshal(first)
	results := Results{"b": {Origin: Origin{Kind: OriginAnalyzer, AnalyzerID: "b", RunID: "run-b"}, Document: second}, "a": {Origin: Origin{Kind: OriginAnalyzer, AnalyzerID: "a", RunID: "run-a"}, Document: first}}
	merged := Merge(results)
	if len(merged.Components) != 1 || len(merged.Components[0].Declarations) != 2 || len(merged.Components[0].Evidence) != 2 || len(merged.Nodes) != 2 {
		t.Fatalf("lost evidence: %+v", merged)
	}
	if !reflect.DeepEqual(merged.Components[0].SourceEngines, []string{"a", "b"}) {
		t.Fatal(merged.Components[0].SourceEngines)
	}
	if err := ValidateReferences(merged); err != nil {
		t.Fatal(err)
	}
	after, _ := json.Marshal(first)
	if !bytes.Equal(before, after) {
		t.Fatal("merge changed original declaration slices")
	}
	encoded, err := Marshal(merged)
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := Unmarshal(encoded)
	if err != nil {
		t.Fatal(err)
	}
	reencoded, err := Marshal(decoded)
	if err != nil || !bytes.Equal(encoded, reencoded) {
		t.Fatalf("internal round trip changed evidence: %v", err)
	}
	other := Merge(Results{"a": results["a"], "b": results["b"]})
	otherJSON, _ := Marshal(other)
	if !bytes.Equal(encoded, otherJSON) {
		t.Fatal("merge depends on map iteration order")
	}
}

func TestUnknownSchemaAndDanglingOccurrence(t *testing.T) {
	if _, err := Unmarshal([]byte(`{"schema_version":"99"}`)); !errors.Is(err, ErrSchema) {
		t.Fatal(err)
	}
	if err := ValidateReferences(Document{Nodes: []Node{{ID: "node", ComponentID: "missing"}}}); err == nil {
		t.Fatal("dangling component reference accepted")
	}
}

func TestNormalizationPreservesUnmappedLegacyPackageEdges(t *testing.T) {
	edge := Edge{From: "pkg:npm/a@1", To: "unknown-bom-reference", Relationship: RelationshipDependsOn}
	document := Normalize(Document{Components: []Component{{PURL: "pkg:npm/a@1"}}, Edges: []Edge{edge}})
	if len(document.Edges) != 1 || document.Edges[0] != edge {
		t.Fatal("unmapped package evidence was discarded")
	}
}

func TestMergeKeepsAnonymousRootsWithIdenticalNativeReferences(t *testing.T) {
	first := Result{Origin: Origin{Kind: OriginAnalyzer, AnalyzerID: "first"}, Document: Document{ProjectComponents: []Component{{Name: "workspace", BOMRef: "root"}}}}
	second := Result{Origin: Origin{Kind: OriginAnalyzer, AnalyzerID: "second"}, Document: first.Document}
	merged := Merge(Results{"first": first, "second": second})
	if len(merged.ProjectComponents) != 2 || len(merged.Nodes) != 2 {
		t.Fatalf("anonymous source roots collapsed: %+v", merged)
	}
	data, err := Marshal(merged)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Unmarshal(data); err != nil {
		t.Fatal(err)
	}
}

func TestNormalizePreservesResolutionAndCoordinates(t *testing.T) {
	line, column := 0, 3
	document := Normalize(Document{Origin: Origin{AnalyzerID: "a"}, Components: []Component{{PURL: "pkg:golang/example.test/a@1", Evidence: []Reference{{Location: &Location{Path: "go.mod", Line: &line, Column: &column, LineBase: 0, ColumnBase: 0, ColumnUnit: "utf8_byte", EndExclusive: true}}}}}, Decisions: []Decision{{Kind: "replace", Original: "example.test/old", Effective: "example.test/a"}}})
	data, err := Marshal(document)
	if err != nil {
		t.Fatal(err)
	}
	got, err := Unmarshal(data)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Decisions) != 1 || got.Components[0].Evidence[0].Location.Line == nil || *got.Components[0].Evidence[0].Location.Line != 0 {
		t.Fatal("lost zero-based evidence")
	}
}

func TestResolutionDecisionsPreserveConflictingNativeEvidence(t *testing.T) {
	for _, kind := range []string{DecisionOverride, DecisionReplacement, DecisionMediation} {
		t.Run(kind, func(t *testing.T) {
			left := Decision{Kind: kind, Original: "^1", Effective: "2.0.0", Context: map[string]string{"module": "packages/app"}, Native: json.RawMessage(`{"condition":"linux"}`)}
			right := left
			right.Native = json.RawMessage(`{"condition":"windows"}`)
			document := Normalize(Document{Decisions: []Decision{left, right}})
			if document.Decisions[0].ID == document.Decisions[1].ID {
				t.Fatal("different native applicability received the same decision identity")
			}
			data, err := Marshal(document)
			if err != nil {
				t.Fatal(err)
			}
			got, err := Unmarshal(data)
			if err != nil || !reflect.DeepEqual(got.Decisions, document.Decisions) {
				t.Fatalf("resolution evidence changed: %+v %v", got.Decisions, err)
			}
		})
	}
}
