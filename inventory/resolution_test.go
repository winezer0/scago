package inventory

import (
	"bytes"
	"encoding/json"
	"errors"
	"reflect"
	"testing"
)

func TestLinkedResolutionSurvivesOriginMergeAndJSON(t *testing.T) {
	component := Component{Name: "library", PURL: "pkg:maven/fixture/library", Declarations: []Declaration{{ID: "d", NodeID: "n", Version: "[1,3)"}}}
	component.ID = ComponentID(component, Origin{})
	document := Document{Components: []Component{component}, Nodes: []Node{{ID: "n", OriginalRef: "native", ComponentID: component.ID}}, Decisions: []Decision{{Kind: DecisionMediation, NodeID: "n", DeclarationIDs: []string{"d"}, Original: "[1,3)", Effective: "2"}}}
	results := Results{}
	for _, analyzer := range []string{"first", "second"} {
		results[analyzer] = Result{Origin: Origin{Kind: OriginAnalyzer, AnalyzerID: analyzer}, Document: document}
	}
	merged := Merge(results)
	data, err := Marshal(merged)
	if err != nil {
		t.Fatal(err)
	}
	got, err := Unmarshal(data)
	if err != nil {
		t.Fatal(err)
	}
	resolved := DeclarationResolutions(got)
	if len(resolved) != 2 || len(got.Components[0].Declarations) != 2 {
		t.Fatalf("lost independent decisions: %+v", got)
	}
	for _, value := range resolved {
		if value.Version != "2" || value.Conflict || len(value.DecisionIDs) != 1 {
			t.Fatalf("resolution=%+v", value)
		}
	}
}

func TestResolutionRejectsAmbiguousOrUnlinkedEvidence(t *testing.T) {
	for _, tc := range []struct {
		name               string
		decisions          []Decision
		count              int
		conflict, excluded bool
	}{
		{"unlinked", []Decision{{Kind: DecisionMediation, Original: "[1,3)", Effective: "2"}}, 0, false, false},
		{"other module", []Decision{{Kind: DecisionMediation, NodeID: "other", DeclarationIDs: []string{"d"}, Original: "[1,3)", Effective: "2"}}, 1, true, false},
		{"conflicting", []Decision{{Kind: DecisionMediation, NodeID: "n", DeclarationIDs: []string{"d"}, Original: "[1,3)", Effective: "2"}, {Kind: DecisionOverride, NodeID: "n", DeclarationIDs: []string{"d"}, Original: "[1,3)", Effective: "3"}}, 1, true, false},
		{"excluded", []Decision{{Kind: DecisionExclusion, NodeID: "n", DeclarationIDs: []string{"d"}, Original: "[1,3)"}}, 1, false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			doc := Normalize(Document{Components: []Component{{PURL: "pkg:maven/fixture/library", Declarations: []Declaration{{ID: "d", NodeID: "n", Version: "[1,3)"}}}}, Decisions: tc.decisions})
			got := DeclarationResolutions(doc)
			if len(got) != tc.count || got["d"].Conflict != tc.conflict || got["d"].Excluded != tc.excluded {
				t.Fatalf("resolutions=%+v", got)
			}
		})
	}
}

func TestResolutionDoesNotChooseDuplicateDeclarationIDs(t *testing.T) {
	declaration := Declaration{ID: "duplicate", NodeID: "n", Version: "1"}
	document := Document{Components: []Component{{ID: "library", Declarations: []Declaration{declaration}}}, Declarations: []Declaration{declaration}, Decisions: []Decision{{Kind: DecisionMediation, NodeID: "n", DeclarationIDs: []string{"duplicate"}, Original: "1", Effective: "2"}}}
	if resolution := DeclarationResolutions(document)["duplicate"]; !resolution.Conflict {
		t.Fatal("ambiguous declaration ID was treated as reliable evidence")
	}
}

func packageResolutionDocument() Document {
	return Document{
		Components: []Component{{ID: "component", PURL: "pkg:maven/g/current@2", Version: "2", Declarations: []Declaration{{
			ID: "d", NodeID: "n", Version: "${requested}", SubjectPURL: "pkg:maven/g/old@1",
		}}}},
		Nodes: []Node{{ID: "n", OriginalRef: "native", ComponentID: "component"}},
		// Deliberately reverse the path: normalization and origin binding sort IDs,
		// so list order cannot encode transformation order.
		Decisions: []Decision{
			{ID: "second", Kind: DecisionReplacement, ValueKind: DecisionValuePackage, NodeID: "n", DeclarationIDs: []string{"d"}, Original: "pkg:maven/g/middle@1", Effective: "pkg:maven/g/current@2"},
			{ID: "first", Kind: DecisionReplacement, ValueKind: DecisionValuePackage, NodeID: "n", DeclarationIDs: []string{"d"}, Original: "pkg:maven/g/old@1", Effective: "pkg:maven/g/middle@1"},
			{ID: "version", Kind: DecisionMediation, ValueKind: DecisionValueVersion, NodeID: "n", DeclarationIDs: []string{"d"}, Original: "${requested}", Effective: "2"},
		},
	}
}

func TestPackageResolutionSurvivesOriginMergeAndJSON(t *testing.T) {
	results := Results{}
	for _, engine := range []string{"first", "second"} {
		results[engine] = Result{Origin: Origin{Kind: OriginAnalyzer, AnalyzerID: engine}, Document: packageResolutionDocument()}
	}
	merged := Merge(results)
	data, err := Marshal(merged)
	if err != nil {
		t.Fatal(err)
	}
	read, err := Unmarshal(data)
	if err != nil {
		t.Fatal(err)
	}
	resolutions := DeclarationResolutions(read)
	if len(resolutions) != 2 || !reflect.DeepEqual(resolutions, DeclarationResolutions(merged)) {
		t.Fatalf("independent resolution evidence lost: %+v", resolutions)
	}
	for _, value := range resolutions {
		if value.Conflict || value.Version != "2" || value.PURL != "pkg:maven/g/current@2" || value.ComponentID == "" || value.NodeID == "" || len(value.DecisionIDs) != 3 {
			t.Fatalf("resolution=%+v", value)
		}
	}
}

func TestPackageResolutionRejectsUnprovenOutcomes(t *testing.T) {
	for _, test := range []struct {
		name   string
		change func(*Document)
	}{
		{"missing anchor", func(d *Document) { d.Components[0].Declarations[0].SubjectPURL = "" }},
		{"wrong anchor", func(d *Document) { d.Components[0].Declarations[0].SubjectPURL = "pkg:maven/g/unrelated@1" }},
		{"disconnected step", func(d *Document) { d.Decisions[0].Original = "pkg:maven/g/unrelated@1" }},
		{"cycle", func(d *Document) { d.Decisions[0].Effective = "pkg:maven/g/old@1" }},
		{"self cycle", func(d *Document) { d.Decisions[1].Effective = d.Decisions[1].Original }},
		{"fork", func(d *Document) { d.Decisions[0].Original = d.Decisions[1].Original }},
		{"wrong destination", func(d *Document) { d.Decisions[0].Effective = "pkg:maven/g/unrelated@2" }},
		{"missing node", func(d *Document) { d.Nodes = nil }},
		{"wrong occurrence", func(d *Document) { d.Decisions[0].NodeID = "other" }},
		{"duplicate node", func(d *Document) { d.Nodes = append(d.Nodes, d.Nodes[0]) }},
		{"missing component", func(d *Document) { d.Nodes[0].ComponentID = "missing" }},
		{"other component", func(d *Document) {
			d.Components = append(d.Components, Component{ID: "other", PURL: "pkg:maven/g/current@2", Version: "2"})
			d.Nodes[0].ComponentID = "other"
		}},
		{"duplicate component", func(d *Document) { d.ProjectComponents = append(d.ProjectComponents, d.Components[0]) }},
		{"version disagreement", func(d *Document) { d.Decisions[2].Effective = "3" }},
		{"component version disagreement", func(d *Document) { d.Components[0].Version = "3" }},
		{"excluded and selected", func(d *Document) { d.Decisions[2].Kind, d.Decisions[2].Effective = DecisionExclusion, "" }},
		{"invalid package", func(d *Document) { d.Decisions[0].Effective = "g:current:2" }},
		{"unknown value kind", func(d *Document) { d.Decisions[0].ValueKind = "unsupported" }},
	} {
		t.Run(test.name, func(t *testing.T) {
			document := packageResolutionDocument()
			test.change(&document)
			value := DeclarationResolutions(document)["d"]
			if !value.Conflict || value.Version != "" || value.PURL != "" || value.ComponentID != "" || value.NodeID != "" || len(value.DecisionIDs) != 3 {
				t.Fatalf("unproven outcome exposed: %+v", value)
			}
		})
	}
}

func TestPackageResolutionWithoutVersionDecision(t *testing.T) {
	for _, test := range []struct {
		name   string
		change func(*Document)
	}{
		{"package path", func(d *Document) {}},
		{"PURL version", func(d *Document) { d.Components[0].Version = "" }},
		{"source project component", func(d *Document) { d.ProjectComponents, d.Components = d.Components, nil }},
		{"identical step evidence", func(d *Document) { d.Decisions = append(d.Decisions, d.Decisions[0]) }},
	} {
		t.Run(test.name, func(t *testing.T) {
			document := packageResolutionDocument()
			document.Decisions = document.Decisions[:2]
			test.change(&document)
			value := DeclarationResolutions(document)["d"]
			if value.Conflict || value.Version != "2" || value.PURL != "pkg:maven/g/current@2" {
				t.Fatalf("package result=%+v", value)
			}
		})
	}
}

func TestDecisionValueKindsAndIdentity(t *testing.T) {
	legacy := Decision{Kind: DecisionReplacement, Original: "1", Effective: "2"}
	explicit := legacy
	explicit.ValueKind = DecisionValueVersion
	if decisionID(legacy) != decisionID(explicit) {
		t.Fatal("omitted and explicit version semantics have different identities")
	}
	normalized := Normalize(Document{Decisions: []Decision{legacy, explicit}})
	if len(normalized.Decisions) != 1 || normalized.Decisions[0].ValueKind != DecisionValueVersion {
		t.Fatal("equivalent implicit and explicit version decisions did not normalize together")
	}
	component := explicit
	component.ValueKind = DecisionValuePackage
	if decisionID(explicit) == decisionID(component) {
		t.Fatal("decision identities ignore value semantics")
	}
	for _, test := range []struct {
		name     string
		decision Decision
		valid    bool
	}{
		{"legacy version", legacy, true},
		{"explicit version", explicit, true},
		{"raw coordinate is not a package URL", component, false},
		{"unknown kind", Decision{ValueKind: "future"}, false},
		{"package", Decision{ValueKind: DecisionValuePackage, Original: "pkg:npm/old@1", Effective: "pkg:npm/new@2"}, true},
		{"invalid original", Decision{ValueKind: DecisionValuePackage, Original: "old", Effective: "pkg:npm/new@2"}, false},
		{"package exclusion", Decision{Kind: DecisionExclusion, ValueKind: DecisionValuePackage, Original: "pkg:npm/old@1"}, true},
		{"invalid excluded target", Decision{Kind: DecisionExclusion, ValueKind: DecisionValuePackage, Original: "pkg:npm/old@1", Effective: "invalid"}, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			_, err := Marshal(Document{Decisions: []Decision{test.decision}})
			if (err == nil) != test.valid {
				t.Fatalf("valid=%v error=%v", test.valid, err)
			}
		})
	}
}

func TestPackageExclusionResolution(t *testing.T) {
	document := packageResolutionDocument()
	document.Decisions = []Decision{{ID: "excluded", Kind: DecisionExclusion, ValueKind: DecisionValuePackage,
		NodeID: "n", DeclarationIDs: []string{"d"}, Original: "pkg:maven/g/old@1"}}
	value := DeclarationResolutions(document)["d"]
	if value.Conflict || !value.Excluded || value.Version != "" || value.PURL != "" {
		t.Fatalf("exclusion=%+v", value)
	}
}

func TestStandaloneVersionResolutionDoesNotClaimOwner(t *testing.T) {
	document := packageResolutionDocument()
	declaration := document.Components[0].Declarations[0]
	document.Components[0].Declarations = nil
	document.Declarations = []Declaration{declaration}
	document.Decisions = document.Decisions[2:]
	// This is the owner project's version, unrelated to the dependency decision.
	document.Components[0].PURL, document.Components[0].Version = "pkg:maven/g/owner@9", "9"
	value := DeclarationResolutions(document)["d"]
	if value.Conflict || value.Version != "2" || value.PURL != "" || value.ComponentID != "" || value.NodeID != "" {
		t.Fatalf("standalone version evidence claimed its owner: %+v", value)
	}
}

func TestDecisionSchemaRejectsLegacyWireContract(t *testing.T) {
	document := packageResolutionDocument()
	data, err := Marshal(document)
	if err != nil {
		t.Fatal(err)
	}
	legacy := bytes.ReplaceAll(data, []byte(`"schema_version":"`+SchemaVersion+`"`), []byte(`"schema_version":"1.0"`))
	if _, err := Unmarshal(legacy); !errors.Is(err, ErrSchema) {
		t.Fatalf("legacy document silently accepted typed semantics: %v", err)
	}
	result, err := (Result{Document: document}).Normalize()
	if err != nil {
		t.Fatal(err)
	}
	data, err = json.Marshal(result)
	if err != nil {
		t.Fatal(err)
	}
	legacy = bytes.ReplaceAll(data, []byte(`"schema_version":"`+SchemaVersion+`"`), []byte(`"schema_version":"1.0"`))
	var read Result
	if err := json.Unmarshal(legacy, &read); !errors.Is(err, ErrSchema) {
		t.Fatalf("legacy result silently accepted typed semantics: %v", err)
	}
}
