package mavenexec

import (
	"fmt"
	"testing"

	"github.com/winezer0/scago/inventory"
)

// OpenFeign's direct commons-io:test wins over the older compile transitive
// version. The verbose loser path must not promote the selected test dependency.
func TestNativeSelectedScopeConstrainsDetailedPaths(t *testing.T) {
	for _, test := range []struct{ name, scope, detailedVersion string }{
		{"test winner with older compile path", "test", "0"},
		{"test winner with duplicate compile path", "test", "1"},
		{"runtime winner", "runtime", "0"},
		{"provided winner", "provided", "0"},
		{"system winner", "system", "0"},
	} {
		t.Run(test.name, func(t *testing.T) {
			shared := func(version, scope string) string {
				return fmt.Sprintf(`{"groupId":"test","artifactId":"shared","version":%q,"type":"jar","scope":%q,"optional":"false"}`, version, scope)
			}
			parent := func(children string) string {
				return `{"groupId":"test","artifactId":"parent","version":"1","type":"jar","scope":"compile","optional":"false","children":` + children + `}`
			}
			selected := parsePairedTree(t, `[`+parent(`[]`)+`,`+shared("1", test.scope)+`]`, "selected")
			detailed := parsePairedTree(t, `[`+parent(`[`+shared(test.detailedVersion, "compile")+`]`)+`,`+shared("1", test.scope)+`]`, "paths")
			result, err := inventory.NewResult(reconcileNativeTrees(selected, detailed), inventory.Execution{Status: inventory.StatusComplete})
			if err != nil || result.Status != inventory.StatusComplete {
				t.Fatalf("selected scope not reconciled: status=%s error=%v diagnostics=%+v", result.Status, err, result.AllDiagnostics())
			}
			restored, _ := persistAuditResult(t, result)
			assertAuditCandidates(t, inventory.ForMatching(restored.Document), []string{"parent", "shared"})
			for _, component := range restored.Document.Components {
				if component.Name != "shared" {
					continue
				}
				if component.Version != "1" {
					t.Fatal("loser version survived")
				}
				for _, declaration := range component.Declarations {
					if declaration.EffectiveScope != test.scope || len(declaration.Evidence) < 2 {
						t.Fatalf("selected scope or paired evidence lost: %+v", declaration)
					}
				}
			}
			for _, direct := range []bool{false, true} {
				view, err := restored.ForScope(inventory.Scope{ExcludeDev: true, DirectOnly: direct})
				if err != nil {
					t.Fatal(err)
				}
				want := []string{"parent", "shared"}
				if test.scope == "test" {
					want = []string{"parent"}
				}
				assertAuditCandidates(t, inventory.ForMatching(view.Document), want)
				assertAuditExport(t, view, want)
			}
		})
	}
}

func TestNativeAmbiguousPathScopeRemainsPartial(t *testing.T) {
	children := `[{"groupId":"test","artifactId":"shared","version":"1","type":"jar","scope":"compile","optional":"false"},{"groupId":"test","artifactId":"shared","version":"1","type":"jar","scope":"provided","optional":"false"}]`
	selected := parsePairedTree(t, children, "selected")
	detailed := parsePairedTree(t, `[{"groupId":"test","artifactId":"shared","version":"1","type":"jar","scope":"runtime","optional":"false"}]`, "paths")
	result, err := inventory.NewResult(reconcileNativeTrees(selected, detailed), inventory.Execution{Status: inventory.StatusComplete})
	if err != nil || result.Status != inventory.StatusPartial {
		t.Fatal("ambiguous selected scopes were silently reconciled", err)
	}
	assertAuditCandidates(t, inventory.ForMatching(result.Document), []string{"shared"})
}
