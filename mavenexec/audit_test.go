package mavenexec

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/winezer0/scago/inventory"
	"github.com/winezer0/scago/sbom"
)

const auditCommandChildren = `[
{"groupId":"test","artifactId":"runtime-parent","version":"1","type":"jar","scope":"compile","optional":"false","children":[{"groupId":"test","artifactId":"shared","version":"1","type":"jar","scope":"compile","optional":"false","children":[{"groupId":"test","artifactId":"leaf","version":"1","type":"jar","scope":"compile","optional":"false"}]}]},
{"groupId":"test","artifactId":"dev-parent","version":"1","type":"jar","scope":"test","optional":"false","children":[{"groupId":"test","artifactId":"shared","version":"1","type":"jar","scope":"test","optional":"false","children":[{"groupId":"test","artifactId":"leaf","version":"1","type":"jar","scope":"test","optional":"false"}]}]},
{"groupId":"test","artifactId":"optional-parent","version":"1","type":"jar","scope":"compile","optional":"true","children":[{"groupId":"test","artifactId":"shared","version":"1","type":"jar","scope":"compile","optional":"false"}]}
]`

// The native tree is the only source here: persistence and export must not need
// source declarations or a second parser to retain known audit candidates.
func TestCommandAuditPersistenceScopeAndExport(t *testing.T) {
	for _, state := range []string{"complete", "failed goal", "missing module", "filtered tree"} {
		t.Run(state, func(t *testing.T) {
			sources, options, runner := nativeFixture(t)
			runner.children = auditCommandChildren
			runner.fail, runner.missing, runner.filtered = state == "failed goal", state == "missing module", state == "filtered tree"
			result, err := Resolve(context.Background(), sources, options)
			if err != nil {
				t.Fatal(err)
			}
			wantStatus := inventory.StatusComplete
			if state != "complete" {
				wantStatus = inventory.StatusPartial
			}
			if result.Status != wantStatus {
				t.Fatalf("status=%s want=%s diagnostics=%+v", result.Status, wantStatus, result.AllDiagnostics())
			}
			restored, original := persistAuditResult(t, result)
			for _, test := range []struct {
				name  string
				scope inventory.Scope
				names []string
			}{
				{"all", inventory.Scope{}, []string{"dev-parent", "leaf", "optional-parent", "runtime-parent", "shared"}},
				{"runtime", inventory.Scope{ExcludeDev: true}, []string{"leaf", "optional-parent", "runtime-parent", "shared"}},
				{"direct", inventory.Scope{DirectOnly: true}, []string{"dev-parent", "optional-parent", "runtime-parent"}},
				{"direct runtime", inventory.Scope{DirectOnly: true, ExcludeDev: true}, []string{"optional-parent", "runtime-parent"}},
			} {
				t.Run(test.name, func(t *testing.T) {
					view, scopeErr := restored.ForScope(test.scope)
					if scopeErr != nil {
						t.Fatal(scopeErr)
					}
					assertAuditCandidates(t, inventory.ForMatching(view.Document), test.names)
					assertAuditExport(t, view, test.names)
				})
			}
			after, err := json.Marshal(restored)
			if err != nil || !bytes.Equal(after, original) {
				t.Fatal("scope or export mutated the complete persisted result", err)
			}
		})
	}
}

func persistAuditResult(t *testing.T, result inventory.Result) (inventory.Result, []byte) {
	t.Helper()
	encoded, err := json.Marshal(result)
	if err != nil {
		t.Fatal(err)
	}
	filename := filepath.Join(t.TempDir(), "result.json")
	if err = os.WriteFile(filename, encoded, 0600); err != nil {
		t.Fatal(err)
	}
	read, err := os.ReadFile(filename)
	if err != nil {
		t.Fatal(err)
	}
	var restored inventory.Result
	if err = json.Unmarshal(read, &restored); err != nil {
		t.Fatal(err)
	}
	if err = restored.Validate(); err != nil {
		t.Fatal(err)
	}
	roundtrip, err := json.Marshal(restored)
	if err != nil || !bytes.Equal(roundtrip, encoded) {
		t.Fatal("persistence changed native graph, context or coverage", err)
	}
	return restored, read
}

func assertAuditCandidates(t *testing.T, document inventory.Document, names []string) {
	t.Helper()
	var got, want []string
	for _, component := range document.Components {
		got = append(got, component.PURL)
	}
	for _, name := range names {
		want = append(want, "pkg:maven/test/"+name+"@1")
	}
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Fatalf("audit candidates=%v want=%v", got, want)
	}
}

func assertAuditExport(t *testing.T, result inventory.Result, names []string) {
	t.Helper()
	encoded, err := sbom.MarshalCycloneDXResult(result)
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := sbom.Parse(encoded, sbom.FormatCycloneDXJSON, "", 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	assertAuditCandidates(t, inventory.ForMatching(parsed.Document), names)
	incomplete := slices.ContainsFunc(parsed.Document.Diagnostics, func(issue inventory.Diagnostic) bool { return issue.Incomplete() })
	if incomplete != (result.Status == inventory.StatusPartial) {
		t.Fatal("CycloneDX hid producer partial coverage or invented a failure")
	}
}
