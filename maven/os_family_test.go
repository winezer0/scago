package maven

import (
	"testing"

	"github.com/winezer0/scago/inventory"
)

// Reduced from the Linux family profiles encountered through OpenFeign's
// dependency descriptors. Maven falls back to os.name substring matching for
// non-special families; an explicit name must not invent an opposite branch.
func TestNamedOSFamilySelectsOneProfileWithoutLosingUnknownTargets(t *testing.T) {
	for _, test := range []struct {
		name, family, os   string
		graphs, components int
	}{
		{"linux", "linux", "Linux", 1, 1},
		{"negated linux", "!linux", "Linux", 1, 0},
		{"other named family", "solaris", "Linux", 1, 0},
		{"negated other family", "!solaris", "Linux", 1, 1},
		{"name unknown", "linux", "", 2, 1},
	} {
		t.Run(test.name, func(t *testing.T) {
			root := fixtureProject("app", "1", `<profiles><profile><id>platform</id><activation><os><family>`+test.family+`</family></os></activation>`+fixtureDependencies(fixtureDependency("selected", "1", ""))+`</profile></profiles>`)
			result := resolveComplex(t, map[string]string{"pom.xml": root}, remoteModels(map[string]string{"selected:1": ""}), inventory.MavenEnvironment{JDK: "17", OS: inventory.MavenOS{Name: test.os}})
			if result.Status != inventory.StatusComplete || len(result.Document.Graphs) != test.graphs || len(result.Document.Components) != test.components {
				t.Fatalf("named family profile coverage: status=%s graphs=%d components=%d issues=%+v", result.Status, len(result.Document.Graphs), len(result.Document.Components), result.AllDiagnostics())
			}
		})
	}
}
