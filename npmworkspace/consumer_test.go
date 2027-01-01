package npmworkspace_test

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/winezer0/scago/inventory"
	"github.com/winezer0/scago/npmworkspace"
)

func TestExternalConsumerPersistsCompleteAndPartialResults(t *testing.T) {
	fixture := filepath.Join("..", "testdata", "npm_projects", "lock-graph")
	manifest, err := os.ReadFile(filepath.Join(fixture, "package.json"))
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, status                     string
		good, bad                        bool
		matching, declarations, projects int
	}{
		{"normal", inventory.StatusComplete, true, false, 11, 3, 1},
		{"bad_lock", inventory.StatusPartial, false, true, 0, 10, 2},
		{"mixed_projects", inventory.StatusPartial, true, true, 11, 13, 3},
	} {
		t.Run(tc.name, func(t *testing.T) {
			directory := t.TempDir()
			if tc.good {
				copyConsumerFixture(t, fixture, filepath.Join(directory, "good"))
			}
			if tc.bad {
				bad := filepath.Join(directory, "bad")
				if err := os.Mkdir(bad, 0700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(bad, "package.json"), manifest, 0600); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(bad, "package-lock.json"), []byte("!"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			result, scanErr := npmworkspace.Analyze(context.Background(), directory, npmworkspace.Options{})
			// Persistence is independent of the scan outcome. Returning immediately
			// on scanErr here would discard the very facts this consumer needs.
			data, err := json.Marshal(result)
			if err != nil {
				t.Fatal(err)
			}
			filename := filepath.Join(t.TempDir(), "result.json")
			if err := os.WriteFile(filename, data, 0600); err != nil {
				t.Fatal(err)
			}
			data, err = os.ReadFile(filename)
			if err != nil {
				t.Fatal(err)
			}
			var restored inventory.Result
			if err := json.Unmarshal(data, &restored); err != nil || restored.Validate() != nil {
				t.Fatal("saved result cannot be consumed", err)
			}
			again, err := json.Marshal(restored)
			if err != nil || string(again) != string(data) {
				t.Fatal("persistence changed the full result", err)
			}
			if (scanErr != nil) != tc.bad || restored.Status != tc.status || len(inventory.ForMatching(restored.Document).Components) != tc.matching || len(restored.Document.Declarations) != tc.declarations || len(restored.Document.Analysis.Projects) != tc.projects {
				t.Fatalf("status=%s matching=%d declarations=%d projects=%d scanError=%v", restored.Status, len(inventory.ForMatching(restored.Document).Components), len(restored.Document.Declarations), len(restored.Document.Analysis.Projects), scanErr)
			}
			if tc.bad {
				var syntax *json.SyntaxError
				if !errors.As(scanErr, &syntax) {
					t.Fatal("scan error lost its original identity", scanErr)
				}
				assertConsumerFailureAndDeclarations(t, restored)
			}
			bound, err := restored.WithOrigin(inventory.Origin{Kind: inventory.OriginAnalyzer, AnalyzerID: "external-consumer", InputFingerprint: "saved"})
			if err != nil {
				t.Fatal(err)
			}
			for mask := 0; mask < 8; mask++ {
				view, err := bound.ForScope(inventory.Scope{ExcludeDev: mask&1 != 0, DirectOnly: mask&2 != 0, ExcludeTools: mask&4 != 0})
				if err != nil || view.Validate() != nil || tc.bad && view.Status != inventory.StatusPartial {
					t.Fatal("consumer scope hid the failure or lost references", mask, err)
				}
			}
		})
	}
}

func assertConsumerFailureAndDeclarations(t *testing.T, result inventory.Result) {
	t.Helper()
	found := false
	for _, project := range result.Document.Analysis.Projects {
		found = found || project.Entry == "bad/package-lock.json" && project.Status == inventory.StatusFailed
	}
	if !found {
		t.Fatal("persisted partial result concealed the failed lock")
	}
	found = false
	for _, d := range result.AllDiagnostics() {
		found = found || d.Code == inventory.DiagnosticExecutionFailed && strings.Contains(d.Message, "bad/package-lock.json")
	}
	if !found {
		t.Fatal("persisted result lost the lock execution diagnostic")
	}
	declarations := 0
	for _, d := range result.Document.Declarations {
		for _, e := range d.Evidence {
			if e.Location != nil && e.Location.Path == "bad/package.json" {
				declarations++
				if d.NodeID == "" || d.Version == "" || d.Disposition != inventory.DeclarationNotPropagated {
					t.Fatal("retained declaration lost its original expression or owner", d)
				}
				break
			}
		}
	}
	if declarations != 10 {
		t.Fatal("consumer lost declarations beside the failed lock", declarations)
	}
	for _, node := range result.Document.Nodes {
		if node.Context[inventory.ContextEntry] == "bad/package.json" && !node.Project {
			t.Fatal("declaration retention became an installed dependency")
		}
	}
}

func copyConsumerFixture(t *testing.T, source, target string) {
	t.Helper()
	root, err := os.OpenRoot(source)
	if err != nil {
		t.Fatal(err)
	}
	copyErr := os.CopyFS(target, root.FS())
	if err := errors.Join(copyErr, root.Close()); err != nil {
		t.Fatal(err)
	}
}
