package maven

import (
	"reflect"
	"testing"

	"github.com/winezer0/scago/inventory"
)

func TestImportedManagementSharesInputsWithoutSharingMutableEvidence(t *testing.T) {
	base := inventory.Reference{NodeID: "base"}
	inner := inventory.Reference{NodeID: "inner"}
	outer := inventory.Reference{NodeID: "outer"}
	declaration := modelDependency{value: Dependency{Coordinate: Coordinate{Version: Field{Value: "2"}}}, management: []inventory.Reference{base}}
	entry := &managementEntry{imported: &managementEntry{imported: &managementEntry{declaration: &declaration}, evidence: []inventory.Reference{inner}}, evidence: []inventory.Reference{outer}}
	if entry.raw().Version.Value != "2" || (*managementEntry)(nil).raw().Version.Present {
		t.Fatal("raw management view changed")
	}
	for range 2 {
		value := entry.dependency()
		if !reflect.DeepEqual(value.management, []inventory.Reference{base, inner, outer}) {
			t.Fatalf("import provenance changed: %+v", value.management)
		}
		value.management[0].NodeID = "changed"
		value.value.Version.Value = "changed"
	}
	if declaration.management[0] != base || declaration.value.Version.Value != "2" || entry.evidence[0] != outer || entry.imported.evidence[0] != inner {
		t.Fatal("consumer mutated shared management inputs")
	}
}
