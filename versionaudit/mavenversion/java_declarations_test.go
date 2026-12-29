package mavenversion

import (
	"context"
	"github.com/winezer0/scago/inventory"
	"slices"
	"testing"
)

func TestJavaDeclarationsKeepAllSources(t *testing.T) {
	data := []byte(`<project><properties><java.version>17</java.version><compat>1.8</compat><maven.compiler.target>${compat}</maven.compiler.target></properties><dependencies><dependency><version>21</version></dependency></dependencies><build><plugins><plugin><artifactId>other-plugin</artifactId><configuration><target>99</target></configuration></plugin><plugin><artifactId>maven-compiler-plugin</artifactId><configuration><release>11</release><jdkToolchain><version>21</version></jdkToolchain></configuration></plugin></plugins></build><profiles><profile><id>legacy</id><properties><java.version>8</java.version></properties></profile></profiles></project>`)
	diagnostics, candidates := JavaDeclarations(data, "module/pom.xml")
	if len(diagnostics) != 5 {
		t.Fatalf("evidence=%+v", diagnostics)
	}
	for _, v := range []string{"17", "8", "11", "21"} {
		if !slices.Contains(candidates, v) {
			t.Fatalf("candidate %s missing: %v", v, candidates)
		}
	}
	if slices.Contains(candidates, "99") {
		t.Fatal("unrelated plugin target interpreted as Java")
	}
	if diagnostics[4].Profile != "legacy" || diagnostics[0].Evidence[0].Location.Path != "module/pom.xml" {
		t.Fatal("declaration provenance lost")
	}
}

func TestScenariosRejectComplementaryRangeCombination(t *testing.T) {
	targets, _ := Targets("", "")
	values, _, err := Explore(context.Background(), targets, inventory.MavenExplorationLimits{}, func(ctx context.Context) ([2]bool, error) {
		s := ScenarioFrom(ctx)
		return [2]bool{s.JDK("[11,)"), s.JDK("(,11)")}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(values) != 2 {
		t.Fatalf("impossible range hypotheses: %v", values)
	}
	for _, v := range values {
		if v[0] == v[1] {
			t.Fatalf("mutually exclusive ranges: %v", values)
		}
	}
}
