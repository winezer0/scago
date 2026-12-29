package main

import (
	"bytes"
	"context"
	"encoding/json"
	"github.com/winezer0/scago/inventory"
	"github.com/winezer0/scago/sbom"
	"os"
	"path/filepath"
	"testing"
)

func TestCLIExplicitFactsAndToolScopeSurviveFormats(t *testing.T) {
	root := t.TempDir()
	files := map[string]string{
		"pom.xml":                               simplePOM,
		".mvn/wrapper/maven-wrapper.properties": "wrapperVersion=3.3.2\ndistributionType=only-script",
		"environment.json":                      `{"jdk":"17","jvm_bitness":32,"os":{"name":"Linux","arch":"amd64"},"linux_release":{"id":"ubuntu","version_id":"22.04","id_like":["debian"]}}`,
	}
	for name, body := range files {
		filename := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(filename), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filename, []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	for _, test := range []struct {
		format         string
		exclude        bool
		wantExit, want int
	}{
		{"scago-json", false, exitComplete, 1}, {"scago-json", true, exitEmpty, 0},
		{sbom.FormatCycloneDXJSON, false, exitComplete, 1}, {sbom.FormatCycloneDXJSON, true, exitEmpty, 0},
	} {
		t.Run(test.format+map[bool]string{true: "/exclude", false: "/full"}[test.exclude], func(t *testing.T) {
			output := filepath.Join(t.TempDir(), "result.json")
			args := []string{"-path", root, "-format", test.format, "-out", output, "-maven-environment", filepath.Join(root, "environment.json"), "-repo", missingRepository(t)}
			if test.exclude {
				args = append(args, "-exclude-tools")
			}
			var stdout, stderr bytes.Buffer
			if code := execute(context.Background(), args, &stdout, &stderr); code != test.wantExit || stdout.Len() != 0 {
				t.Fatalf("exit=%d stderr=%s", code, &stderr)
			}
			data, err := os.ReadFile(output)
			if err != nil {
				t.Fatal(err)
			}
			var document inventory.Document
			if test.format == "scago-json" {
				var result inventory.Result
				if err := json.Unmarshal(data, &result); err != nil {
					t.Fatal(err)
				}
				document = result.Document
				target := document.Resolution.Maven.Environment
				if result.SchemaVersion != inventory.SchemaVersion || target.JVMBitness != 32 || target.LinuxRelease == nil || target.LinuxRelease.ID != "ubuntu" || (test.exclude && (result.Scope == nil || !result.Scope.ExcludeTools)) {
					t.Fatalf("saved facts/scope=%+v", result)
				}
			} else {
				parsed, err := sbom.Parse(data, sbom.FormatCycloneDXJSON, "", 0, 0)
				if err != nil && err != sbom.ErrEmpty && err != sbom.ErrNoScannableComponent {
					t.Fatal(err)
				}
				document = parsed.Document
			}
			if len(inventory.ForMatching(document).Components) != test.want {
				t.Fatal("format lost audit candidates or explicit scope")
			}
		})
	}
}
