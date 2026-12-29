package maven

import (
	"context"
	"errors"
	"strings"
	"testing"
)

const directPOM = `<project xmlns="http://maven.apache.org/POM/4.0.0"><modelVersion>4.0.0</modelVersion><groupId>org.example</groupId><artifactId>application</artifactId><version>1.0.0</version><dependencies><dependency><groupId>org.example</groupId><artifactId>library</artifactId><version>2.0.0</version></dependency></dependencies></project>`

func TestParseRetainsRawModel(t *testing.T) {
	const input = `<project><modelVersion>4.0.0</modelVersion><artifactId>child</artifactId><version></version><parent><groupId>org.example</groupId><artifactId>parent</artifactId><version>1</version><relativePath/></parent><properties><dependency.version>2</dependency.version></properties><dependencies><dependency><groupId>org.example</groupId><artifactId>library</artifactId><version> ${dependency.version} </version><optional>false</optional><exclusions><exclusion><groupId>excluded</groupId><artifactId>*</artifactId></exclusion></exclusions></dependency></dependencies><dependencyManagement><dependencies><dependency><groupId>org.example</groupId><artifactId>managed</artifactId><version>3</version></dependency></dependencies></dependencyManagement><profiles><profile><id>conditional</id><activation><jdk>[17,)</jdk></activation></profile></profiles><modules><module>subproject</module></modules></project>`
	pom, err := Parse(context.Background(), []byte(input), Options{})
	if err != nil {
		t.Fatal(err)
	}
	if pom.GroupID.Present || !pom.Version.Present || pom.Version.Value != "" {
		t.Fatalf("field presence lost: %+v", pom.Coordinate)
	}
	if pom.Parent == nil || !pom.Parent.RelativePath.Present || pom.Parent.RelativePath.Value != "" {
		t.Fatalf("relativePath lost: %+v", pom.Parent)
	}
	if pom.Dependencies[0].Version.Value != " ${dependency.version} " || len(pom.Dependencies[0].Exclusions) != 1 {
		t.Fatalf("dependency changed: %+v", pom.Dependencies)
	}
	if len(pom.Managed) != 1 || len(pom.Modules) != 1 || len(pom.Profiles) != 1 || !strings.Contains(pom.Properties.Content, "dependency.version") {
		t.Fatalf("raw sections lost: %+v", pom)
	}
}

func TestParseBoundaries(t *testing.T) {
	tests := []struct {
		name, input string
		options     Options
		want        error
	}{
		{"namespace", directPOM, Options{}, nil},
		{"UTF8 BOM", "\xef\xbb\xbf" + directPOM, Options{}, nil},
		{"ASCII declaration", `<?xml version="1.0" encoding="US-ASCII"?>` + directPOM, Options{}, nil},
		{"invalid ASCII", `<?xml version="1.0" encoding="US-ASCII"?><project><artifactId>非ASCII</artifactId></project>`, Options{}, ErrInvalidPOM},
		{"empty", "", Options{}, ErrInvalidPOM},
		{"wrong root", "<dependencies/>", Options{}, ErrInvalidPOM},
		{"foreign namespace", `<project xmlns="urn:other"/>`, Options{}, ErrInvalidPOM},
		{"foreign child", `<project><x:version xmlns:x="urn:other">1</x:version></project>`, Options{}, ErrInvalidPOM},
		{"DTD", `<!DOCTYPE project [<!ENTITY external SYSTEM "file:///private">]><project/>`, Options{}, ErrInvalidPOM},
		{"malformed", "<project><version></project>", Options{}, ErrInvalidPOM},
		{"two roots", "<project/><project/>", Options{}, ErrInvalidPOM},
		{"trailing text", "<project/>unexpected", Options{}, ErrInvalidPOM},
		{"duplicate singleton", "<project><version>1</version><version>2</version></project>", Options{}, ErrInvalidPOM},
		{"nested scalar", "<project><version><value>1</value></version></project>", Options{}, ErrInvalidPOM},
		{"charset unsupported", `<?xml version="1.0" encoding="UTF-16"?><project/>`, Options{}, ErrInvalidPOM},
		{"byte budget", directPOM, Options{MaxBytes: 10}, ErrLimit},
		{"depth budget", "<project><dependencies><dependency/></dependencies></project>", Options{MaxDepth: 2}, ErrLimit},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := Parse(context.Background(), []byte(tc.input), tc.options)
			if !errors.Is(err, tc.want) {
				t.Fatalf("err=%v want=%v", err, tc.want)
			}
		})
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := Parse(ctx, []byte(directPOM), Options{}); !errors.Is(err, context.Canceled) {
		t.Fatalf("err=%v", err)
	}
}
