package main

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/winezer0/scago/inventory"
)

func TestCLIWorkspacePersistenceAndExitCodes(t *testing.T) {
	for _, test := range []struct {
		name     string
		files    map[string]string
		exit     int
		status   string
		projects int
	}{
		{"no POM", map[string]string{}, exitEmpty, inventory.StatusComplete, 0},
		{"nested entries", map[string]string{"a/pom.xml": simplePOM, "b/pom.xml": simplePOM}, exitEmpty, inventory.StatusComplete, 2},
		{"mixed validity", map[string]string{"bad/pom.xml": "<project>", "good/pom.xml": simplePOM}, exitPartial, inventory.StatusPartial, 2},
		{"all invalid", map[string]string{"pom.xml": "<project>"}, exitFailure, inventory.StatusFailed, 1},
		{"missing repository model", map[string]string{"pom.xml": dependencyPOM}, exitPartial, inventory.StatusPartial, 1},
	} {
		t.Run(test.name, func(t *testing.T) {
			root := t.TempDir()
			for name, data := range test.files {
				file := filepath.Join(root, filepath.FromSlash(name))
				if err := os.MkdirAll(filepath.Dir(file), 0700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(file, []byte(data), 0600); err != nil {
					t.Fatal(err)
				}
			}
			output := filepath.Join(t.TempDir(), "workspace.json")
			var stdout, stderr bytes.Buffer
			args := []string{"-path", root, "-out", output, "-format", inventory.FormatResultJSON, "-repo", missingRepository(t)}
			code := execute(context.Background(), args, &stdout, &stderr)
			data, err := os.ReadFile(output)
			if err != nil {
				t.Fatalf("exit=%d stderr=%s read=%v", code, &stderr, err)
			}
			var result inventory.Result
			if err := json.Unmarshal(data, &result); err != nil {
				t.Fatal(err)
			}
			if code != test.exit || result.Status != test.status || len(result.Document.Analysis.Projects) != test.projects || stdout.Len() != 0 {
				t.Fatalf("exit=%d status=%s analysis=%+v stderr=%s", code, result.Status, result.Document.Analysis, &stderr)
			}
			if code := execute(context.Background(), args, &stdout, &stderr); code != exitFailure {
				t.Fatal("existing output overwritten")
			}
			// The default inventory format must retain the same discovery boundary.
			stdout.Reset()
			stderr.Reset()
			code = execute(context.Background(), []string{"-path", root, "-repo", missingRepository(t)}, &stdout, &stderr)
			doc, err := inventory.Unmarshal(stdout.Bytes())
			if err != nil || code != test.exit || doc.Analysis == nil || len(doc.Analysis.Projects) != test.projects {
				t.Fatalf("inventory boundary lost: code=%d err=%v", code, err)
			}
		})
	}
}

func TestCLIPathSelectsDirectoryDiscoveryOrExplicitPOM(t *testing.T) {
	root := t.TempDir()
	file := filepath.Join(root, "pom.xml")
	if err := os.WriteFile(file, []byte(simplePOM), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(root, "independent"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "independent", "pom.xml"), []byte(simplePOM), 0600); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	if code := execute(context.Background(), []string{"-path", root}, &stdout, &stderr); code != exitEmpty {
		t.Fatalf("directory exit=%d stderr=%s", code, &stderr)
	}
	doc, err := inventory.Unmarshal(stdout.Bytes())
	if err != nil || doc.Analysis == nil || len(doc.Analysis.Projects) != 2 || len(doc.Nodes) != 2 {
		t.Fatalf("directory missed independent entry: %+v %v", doc.Analysis, err)
	}
	stdout.Reset()
	stderr.Reset()
	if code := execute(context.Background(), []string{"-path", file}, &stdout, &stderr); code != exitEmpty {
		t.Fatalf("default exit=%d stderr=%s", code, &stderr)
	}
	doc, err = inventory.Unmarshal(stdout.Bytes())
	if err != nil || doc.Analysis != nil || len(doc.Nodes) != 1 {
		t.Fatalf("single-entry contract changed: %+v %v", doc.Analysis, err)
	}
}

func TestCLIInactivePOMSelectionPersistsWithoutCoverageFailure(t *testing.T) {
	root := t.TempDir()
	const inactive = `<project><groupId>fixture</groupId><artifactId>root</artifactId><version>1</version><profiles><profile><id>off</id><modules><module>broken</module><module>missing</module></modules></profile></profiles></project>`
	if err := os.Mkdir(filepath.Join(root, "broken"), 0700); err != nil {
		t.Fatal(err)
	}
	for name, data := range map[string]string{"pom.xml": inactive, "broken/pom.xml": "<project>"} {
		if err := os.WriteFile(filepath.Join(root, filepath.FromSlash(name)), []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	for _, format := range []string{inventory.FormatJSON, inventory.FormatResultJSON} {
		t.Run(format, func(t *testing.T) {
			output := filepath.Join(t.TempDir(), "result.json")
			var stdout, stderr bytes.Buffer
			code := execute(context.Background(), []string{"-path", root, "-format", format, "-out", output, "-repo", missingRepository(t)}, &stdout, &stderr)
			if code != exitEmpty {
				t.Fatalf("exit=%d stderr=%s", code, &stderr)
			}
			data, err := os.ReadFile(output)
			if err != nil {
				t.Fatal(err)
			}
			var wire struct {
				SchemaVersion string `json:"schema_version"`
				Document      struct {
					SchemaVersion string `json:"schema_version"`
				} `json:"document"`
			}
			if err := json.Unmarshal(data, &wire); err != nil {
				t.Fatal(err)
			}
			if wire.SchemaVersion != "1.6" || (format == inventory.FormatResultJSON && wire.Document.SchemaVersion != "1.6") {
				t.Fatalf("unexpected CLI schema: %+v", wire)
			}
			var doc inventory.Document
			if format == inventory.FormatResultJSON {
				var result inventory.Result
				if err := json.Unmarshal(data, &result); err != nil {
					t.Fatal(err)
				}
				if result.Status != inventory.StatusComplete {
					t.Fatalf("status=%s", result.Status)
				}
				doc = result.Document
			} else {
				doc, err = inventory.Unmarshal(data)
				if err != nil {
					t.Fatal(err)
				}
			}
			if doc.Analysis == nil || !doc.Analysis.Projects[0].SelectionComplete || len(doc.Analysis.Inputs) != 3 || len(doc.Diagnostics) != 2 {
				t.Fatalf("selection facts lost on readback: %+v", doc)
			}
			for _, input := range doc.Analysis.Inputs {
				if input.Path == "pom.xml" {
					continue
				}
				if input.Role != inventory.InputUnselected || len(input.Selections) != 1 || input.Selections[0].State != inventory.SelectionInactive || input.Selections[0].Reason != "profile_not_activated" || len(input.Selections[0].Conditions) == 0 {
					t.Fatalf("inactive input lost: %+v", input)
				}
			}
			for _, issue := range doc.Diagnostics {
				if issue.Severity != inventory.DiagnosticSeverityInfo || issue.Incomplete() || len(issue.Evidence) == 0 {
					t.Fatalf("inactive input became coverage failure: %+v", issue)
				}
			}
		})
	}
}
