package maven

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/winezer0/scago/inventory"
)

func TestScanDirectDeclarationsAreNotResolvedVersions(t *testing.T) {
	result, err := Scan(context.Background(), []byte(directPOM), Options{})
	if err != nil {
		t.Fatal(err)
	}
	if result.Status != inventory.StatusPartial || len(result.Document.Components) != 1 || len(result.Document.Nodes) != 2 || len(result.Document.Relations) != 1 {
		t.Fatalf("unexpected result: %+v", result)
	}
	component := result.Document.Components[0]
	if component.Version != "" || component.PURL != "pkg:maven/org.example/library" || component.DeclaredVersion != "2.0.0" || component.VersionSource != inventory.VersionSourceDeclaredExact {
		t.Fatalf("declaration became actual: %+v", component)
	}
	if len(component.Declarations) != 1 || component.Declarations[0].NodeID == "" || component.Declarations[0].Optional != nil {
		t.Fatalf("declaration evidence lost: %+v", component.Declarations)
	}
	if component.Evidence[0].Location.Path != DefaultPath || component.Evidence[0].Location.Line != nil || component.Evidence[0].Location.LineBase != -1 {
		t.Fatalf("guessed source coordinate: %+v", component.Evidence)
	}
	data, err := inventory.Marshal(result.Document)
	if err != nil {
		t.Fatal(err)
	}
	readBack, err := inventory.Unmarshal(data)
	if err != nil {
		t.Fatal(err)
	}
	if len(readBack.Relations) != 1 || readBack.Components[0].Declarations[0].Version != "2.0.0" {
		t.Fatal("roundtrip lost facts")
	}
	if err := inventory.ValidateReferences(readBack); err != nil {
		t.Fatal(err)
	}
}

func TestScanEmptyAndUnsupportedModels(t *testing.T) {
	for _, tc := range []struct {
		name, suffix string
		status       string
	}{
		{"no dependencies", "", inventory.StatusComplete},
		{"properties", "<properties><value>1</value></properties>", inventory.StatusPartial},
		{"profile", "<profiles><profile><id>conditional</id></profile></profiles>", inventory.StatusPartial},
		{"parent", "<parent><groupId>g</groupId><artifactId>parent</artifactId><version>1</version></parent>", inventory.StatusPartial},
		{"unknown model behavior", "<build><extensions/></build>", inventory.StatusPartial},
	} {
		t.Run(tc.name, func(t *testing.T) {
			input := `<project><modelVersion>4.0.0</modelVersion><groupId>g</groupId><artifactId>a</artifactId><version>1</version>` + tc.suffix + `</project>`
			result, err := Scan(context.Background(), []byte(input), Options{})
			if err != nil || result.Status != tc.status || len(result.Document.Components) != 0 {
				t.Fatalf("%+v %v", result, err)
			}
		})
	}
}

func TestScanPreservesUnresolvedAndRepeatedDeclarations(t *testing.T) {
	input := strings.Replace(directPOM, "2.0.0", "${unknown}", 1)
	input = strings.Replace(input, "</dependencies>", `<dependency><groupId>org.example</groupId><artifactId>library</artifactId><version>3.0.0</version><scope>test</scope><optional>true</optional></dependency><dependency><groupId>org.example</groupId><artifactId>library</artifactId><version>4.0.0</version></dependency></dependencies>`, 1)
	result, err := Scan(context.Background(), []byte(input), Options{Path: "module/pom.xml"})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Document.Components) != 1 || len(result.Document.Nodes) != 4 || len(result.Document.Components[0].Declarations) != 3 {
		t.Fatalf("instances collapsed: %+v", result.Document)
	}
	if result.Document.Components[0].DeclaredVersion != "" || result.Document.Components[0].VersionSource != "" {
		t.Fatal("conflicting declarations presented as a single version")
	}
	if err := inventory.ValidateReferences(result.Document); err != nil {
		t.Fatal(err)
	}
	if result.Document.Components[0].Declarations[0].Evidence[0].Location.Path != "module/pom.xml" {
		t.Fatal("source path lost")
	}
}

func TestScanRejectsInvalidPathsAndCanceledInput(t *testing.T) {
	for _, path := range []string{"../pom.xml", "/pom.xml", "C:\\source\\pom.xml", "."} {
		if _, err := Scan(context.Background(), []byte(directPOM), Options{Path: path}); err == nil {
			t.Fatalf("accepted %s", path)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := Scan(ctx, []byte(directPOM), Options{}); !errors.Is(err, context.Canceled) {
		t.Fatalf("err=%v", err)
	}
	if _, err := Scan(context.Background(), []byte(`<project/>`), Options{}); !errors.Is(err, ErrInvalidPOM) {
		t.Fatalf("err=%v", err)
	}
}
