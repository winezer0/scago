package maven

import (
	"reflect"
	"testing"

	"github.com/winezer0/scago/inventory"
)

func TestDependencyEvidencePreservesFieldOrderAndOwnership(t *testing.T) {
	root := inventory.Reference{Kind: inventory.EvidenceManifest, NodeID: "dependency", Location: &inventory.Location{Path: "pom.xml"}}
	shared := inventory.Reference{Kind: inventory.EvidenceManifest, NodeID: "shared", Location: &inventory.Location{Path: "parent/pom.xml"}}
	equal := shared
	equal.Location = &inventory.Location{Path: "parent/pom.xml"}
	group := inventory.Reference{NodeID: "group"}
	version := inventory.Reference{NodeID: "version"}
	exclusion := inventory.Reference{NodeID: "exclusion"}
	dep := modelDependency{reference: root, typeEvidence: []inventory.Reference{shared}, propertyEvidence: map[string][]inventory.Reference{
		fieldGroup: {group, equal}, fieldVersion: {version, group}, fieldExclusions: {exclusion, version},
	}}
	evidence := dep.dependencyEvidence()
	want := []inventory.Reference{root, shared, group, version, exclusion}
	if !reflect.DeepEqual(evidence, want) {
		t.Fatalf("field evidence order or value equality lost: %+v", evidence)
	}
	evidence[0].NodeID, evidence[1].NodeID = "changed", "changed"
	if dep.reference.NodeID != "dependency" || dep.typeEvidence[0].NodeID != "shared" || dep.propertyEvidence[fieldGroup][0].NodeID != "group" {
		t.Fatal("returned evidence container aliases model input")
	}
	cloned := appendReferences(dep.typeEvidence, nil)
	cloned[0].NodeID = "changed"
	if dep.typeEvidence[0].NodeID != "shared" || appendReferences(nil, nil) != nil {
		t.Fatal("append ownership or empty semantics changed")
	}
}

func BenchmarkMavenDependencyEvidence(b *testing.B) {
	for _, test := range []struct {
		name   string
		fields map[string][]inventory.Reference
	}{
		{"literal", nil},
		{"version_property", map[string][]inventory.Reference{fieldVersion: {{NodeID: "version"}}}},
		{"repeated_properties", map[string][]inventory.Reference{fieldGroup: {{NodeID: "shared"}}, fieldArtifact: {{NodeID: "shared"}}, fieldVersion: {{NodeID: "shared"}}, fieldType: {{NodeID: "shared"}}, fieldClassifier: {{NodeID: "shared"}}}},
	} {
		b.Run(test.name, func(b *testing.B) {
			dep := modelDependency{reference: inventory.Reference{NodeID: "dependency"}, propertyEvidence: test.fields}
			b.ReportAllocs()
			for b.Loop() {
				if len(dep.dependencyEvidence()) == 0 {
					b.Fatal("missing dependency evidence")
				}
			}
		})
	}
}
