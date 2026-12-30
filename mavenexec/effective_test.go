package mavenexec

import (
	"context"
	"os"
	"strings"
	"testing"
)

func TestEffectiveReactorCoverageContract(t *testing.T) {
	for _, test := range []struct {
		name, input       string
		valid, unfiltered bool
	}{
		{"single", `<project><groupId>g</groupId><artifactId>a</artifactId><version>1</version></project>`, true, true},
		{"namespace", `<?xml version="1.0"?><projects><project xmlns="http://maven.apache.org/POM/4.0.0"><groupId>g</groupId><artifactId>a</artifactId><version>1</version></project></projects>`, true, true},
		{"duplicate", `<projects><project><groupId>g</groupId><artifactId>a</artifactId><version>1</version></project><project><groupId>g</groupId><artifactId>a</artifactId><version>1</version></project></projects>`, false, false},
		{"missing", `<project><artifactId>a</artifactId></project>`, false, false},
		{"empty", `<projects/>`, false, false},
		{"wrong root", `<settings/>`, false, false},
		{"two roots", `<project/><project/>`, false, false},
		{"directive", `<!DOCTYPE projects><projects/>`, false, false},
		{"deep", `<projects>` + strings.Repeat("<x>", 70) + strings.Repeat("</x>", 70) + `</projects>`, false, false},
		{"malformed", `<projects>`, false, false},
		{"trailing", `<projects/>text`, false, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			models, err := readEffectiveProjects(context.Background(), []byte(test.input))
			if (err == nil) != test.valid {
				t.Fatalf("models=%+v error=%v", models, err)
			}
			if test.valid && models[0].unfiltered() != test.unfiltered {
				t.Fatal("filter contract")
			}
		})
	}
	for _, configuration := range []string{`<scope>test</scope>`, `<skip>true</skip>`, `<includes><include>g:a</include></includes>`, `<excludes>g:a</excludes>`, `<verbose>true</verbose>`, `<appendOutput>true</appendOutput>`, `<unknown><nested/></unknown>`} {
		if unfilteredTreeConfiguration(configuration) {
			t.Fatalf("unverified configuration accepted: %s", configuration)
		}
	}
	if !unfilteredTreeConfiguration(`<skip>false</skip><outputType>json</outputType>`) {
		t.Fatal("safe configuration rejected")
	}
}

func TestNativeEffectivePOMOracle(t *testing.T) {
	filename := os.Getenv("SCAGO_MAVEN_EFFECTIVE_POM_ORACLE")
	if filename == "" {
		t.Skip("explicit effective reactor oracle is not configured")
	}
	data, err := os.ReadFile(filename)
	if err != nil {
		t.Fatal(err)
	}
	models, err := readEffectiveProjects(context.Background(), data)
	if err != nil || len(models) != 3 {
		t.Fatalf("effective reactor models=%d error=%v", len(models), err)
	}
	for _, model := range models {
		if !model.unfiltered() {
			t.Fatalf("native filtering: %s", model.key())
		}
	}
}
