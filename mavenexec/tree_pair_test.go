package mavenexec

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/winezer0/scago/inventory"
)

// Maven places globally promoted compile nodes below the first test path and
// omits the duplicate runtime path from its selected display tree.
const collapsedCommandChildren = `[
{"groupId":"test","artifactId":"dev-parent","version":"1","type":"jar","scope":"test","optional":"false","children":[{"groupId":"test","artifactId":"shared","version":"1","type":"jar","scope":"compile","optional":"false","children":[{"groupId":"test","artifactId":"leaf","version":"1","type":"jar","scope":"compile","optional":"false"}]}]},
{"groupId":"test","artifactId":"runtime-parent","version":"1","type":"jar","scope":"compile","optional":"false"}
]`

const repeatedRuntimePath = `"scope":"compile","optional":"false","children":[{"groupId":"test","artifactId":"shared","version":"1","type":"jar","scope":"compile","optional":"false"}]}`

func detailedCommandChildren() string {
	return strings.Replace(collapsedCommandChildren, `"artifactId":"runtime-parent","version":"1","type":"jar","scope":"compile","optional":"false"}`, `"artifactId":"runtime-parent","version":"1","type":"jar",`+repeatedRuntimePath, 1)
}

func TestDualTreeAuditCandidatesAndFailureRecovery(t *testing.T) {
	for _, test := range []struct {
		name                     string
		paths                    string
		missing, failed, partial bool
	}{
		{name: "duplicate runtime path", paths: detailedCommandChildren()},
		{name: "conflict loser", paths: strings.Replace(detailedCommandChildren(), `"artifactId":"shared","version":"1"`, `"artifactId":"shared","version":"2"`, 1), partial: true},
		{name: "missing paths", missing: true, partial: true},
		{name: "failed paths", failed: true, partial: true},
		{name: "malformed paths", paths: `[`, partial: true},
		{name: "unrestored paths", paths: collapsedCommandChildren, partial: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			sources, options, runner := nativeFixture(t)
			runner.children, runner.pathChildren = collapsedCommandChildren, test.paths
			runner.missingPaths, runner.failPaths = test.missing, test.failed
			result, err := Resolve(context.Background(), sources, options)
			if err != nil {
				t.Fatal(err)
			}
			if (result.Status == inventory.StatusPartial) != test.partial {
				t.Fatalf("status=%s diagnostics=%+v", result.Status, result.AllDiagnostics())
			}
			restored, _ := persistAuditResult(t, result)
			for _, view := range []struct {
				scope inventory.Scope
				names []string
			}{
				{inventory.Scope{}, []string{"dev-parent", "runtime-parent", "shared", "leaf"}},
				{inventory.Scope{ExcludeDev: true}, []string{"runtime-parent", "shared", "leaf"}},
				{inventory.Scope{DirectOnly: true}, []string{"dev-parent", "runtime-parent"}},
				{inventory.Scope{DirectOnly: true, ExcludeDev: true}, []string{"runtime-parent"}},
			} {
				projected, scopeErr := restored.ForScope(view.scope)
				if scopeErr != nil {
					t.Fatal(scopeErr)
				}
				assertAuditCandidates(t, inventory.ForMatching(projected.Document), view.names)
				assertAuditExport(t, projected, view.names)
			}
		})
	}
}

func TestDualTreeConflictMediationDiscardsLoserChildren(t *testing.T) {
	selected := parsePairedTree(t, collapsedCommandChildren, "selected")
	paths := detailedCommandChildren()
	index := strings.LastIndex(paths, `"artifactId":"shared","version":"1"`)
	paths = paths[:index] + strings.Replace(paths[index:], `"artifactId":"shared","version":"1","type":"jar","scope":"compile","optional":"false"`, `"artifactId":"shared","version":"2","type":"jar","scope":"compile","optional":"false","children":[{"groupId":"test","artifactId":"loser-leaf","version":"1","type":"jar","scope":"compile","optional":"false"}]`, 1)
	merged := reconcileNativeTrees(selected, parsePairedTree(t, paths, "paths"))
	result, err := inventory.NewResult(merged, inventory.Execution{Status: inventory.StatusComplete})
	if err != nil || result.Status != inventory.StatusComplete || len(result.Document.Decisions) != 1 {
		t.Fatalf("result=%+v error=%v", result, err)
	}
	assertAuditCandidates(t, inventory.ForMatching(result.Document), []string{"dev-parent", "runtime-parent", "shared", "leaf"})
	decision := result.Document.Decisions[0]
	if decision.Kind != inventory.DecisionMediation || decision.Original != "pkg:maven/test/shared@2" || decision.Effective != "pkg:maven/test/shared@1" || len(decision.Evidence) < 2 {
		t.Fatalf("mediation=%+v", decision)
	}
	resolutions := inventory.DeclarationResolutions(result.Document)
	if resolved := resolutions[decision.DeclarationIDs[0]]; resolved.Conflict || resolved.PURL != decision.Effective {
		t.Fatalf("invalid declaration resolution=%+v", resolved)
	}
	view, err := result.ForScope(inventory.Scope{ExcludeDev: true})
	if err != nil {
		t.Fatal(err)
	}
	assertAuditCandidates(t, view.Document, []string{"runtime-parent", "shared", "leaf"})
	if len(view.Document.Relations) != 3 {
		t.Fatalf("runtime paths=%+v", view.Document.Relations)
	}
}

func TestCommandConflictMediationSurvivesModuleAggregation(t *testing.T) {
	sources, options, runner := nativeFixture(t)
	runner.children = collapsedCommandChildren
	paths := detailedCommandChildren()
	index := strings.LastIndex(paths, `"artifactId":"shared","version":"1"`)
	runner.pathChildren = paths[:index] + strings.Replace(paths[index:], `"version":"1"`, `"version":"2"`, 1)
	result, err := Resolve(context.Background(), sources, options)
	if err != nil || result.Status != inventory.StatusComplete || len(result.Document.Decisions) != 2 {
		t.Fatalf("status=%s decisions=%d error=%v", result.Status, len(result.Document.Decisions), err)
	}
	restored, _ := persistAuditResult(t, result)
	for _, resolution := range inventory.DeclarationResolutions(restored.Document) {
		if resolution.Conflict || resolution.PURL != "pkg:maven/test/shared@1" {
			t.Fatalf("aggregation lost mediation=%+v", resolution)
		}
	}
	view, err := restored.ForScope(inventory.Scope{ExcludeDev: true})
	if err != nil {
		t.Fatal(err)
	}
	assertAuditCandidates(t, inventory.ForMatching(view.Document), []string{"runtime-parent", "shared", "leaf"})
	assertAuditExport(t, view, []string{"runtime-parent", "shared", "leaf"})
}

func TestDualTreeLimitsKeepConfirmedCandidates(t *testing.T) {
	for _, limit := range []string{"bytes", "nodes", "relations"} {
		t.Run(limit, func(t *testing.T) {
			sources, options, runner := nativeFixture(t)
			runner.children, runner.pathChildren = collapsedCommandChildren, detailedCommandChildren()
			switch limit {
			case "bytes":
				selected := fmt.Sprintf(`{"groupId":"test","artifactId":%q,"version":"1","type":"pom","children":%s}`, "root", collapsedCommandChildren)
				options.MaxTreeBytes = int64(len(selected) + 1)
			case "nodes":
				options.Resolve.Limits.Nodes = 5
			case "relations":
				options.Resolve.Limits.Edges = 4
			}
			result, err := Resolve(context.Background(), sources, options)
			if err != nil || result.Status != inventory.StatusPartial {
				t.Fatalf("limited result status=%s error=%v", result.Status, err)
			}
			if !slices.ContainsFunc(result.AllDiagnostics(), func(d inventory.Diagnostic) bool { return d.Code == treeLimited }) {
				t.Fatalf("missing resource reason: %+v", result.AllDiagnostics())
			}
			view, err := result.ForScope(inventory.Scope{ExcludeDev: true})
			if err != nil {
				t.Fatal(err)
			}
			assertAuditCandidates(t, inventory.ForMatching(view.Document), []string{"runtime-parent", "shared", "leaf"})
		})
	}
}

func TestDualTreeReconciliationBoundaries(t *testing.T) {
	for _, test := range []struct {
		name   string
		change func(*inventory.Document)
	}{
		{"graph ownership", func(d *inventory.Document) {
			d.Graphs[0].Module = "other/pom.xml"
			d.Graphs[0].ID = inventory.GraphID(d.Graphs[0])
		}},
		{"project identity", func(d *inventory.Document) {
			d.ProjectComponents[0].Version = "2"
			d.ProjectComponents[0].PURL = "pkg:maven/test/root@2"
			d.ProjectComponents[0].ID = "other"
		}},
		{"limited paths", func(d *inventory.Document) {
			d.Diagnostics = append(d.Diagnostics, treeDiagnostic(treeLimited, treeLimitedText, "pom.xml"))
		}},
		{"unselected variant", func(d *inventory.Document) {
			for i := range d.Components {
				if d.Components[i].Name == "runtime-parent" {
					d.Components[i].PURL = "pkg:maven/test/runtime-parent@1?classifier=other"
				}
			}
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			selected := parsePairedTree(t, collapsedCommandChildren, "selected")
			detailed := parsePairedTree(t, detailedCommandChildren(), "paths")
			test.change(&detailed)
			before, _ := json.Marshal(selected)
			merged := reconcileNativeTrees(selected, detailed)
			after, _ := json.Marshal(selected)
			if !bytes.Equal(before, after) || !slices.ContainsFunc(merged.Diagnostics, func(d inventory.Diagnostic) bool { return d.Code == nativePathsCode }) {
				t.Fatal("unverified detailed tree mutated or replaced authoritative selection")
			}
			result, err := inventory.NewResult(merged, inventory.Execution{Status: inventory.StatusComplete})
			if err != nil || result.Status != inventory.StatusPartial {
				t.Fatal("unverified tree claimed complete", err)
			}
			view, err := result.ForScope(inventory.Scope{ExcludeDev: true})
			if err != nil {
				t.Fatal(err)
			}
			assertAuditCandidates(t, view.Document, []string{"runtime-parent", "shared", "leaf"})
		})
	}
}

func TestNativeVersionSelectionsPreservePhysicalVariants(t *testing.T) {
	for _, test := range []struct{ name, observed, want string }{
		{"same variant conflict", "pkg:maven/test/shared@2", "selected"},
		{"classifier differs", "pkg:maven/test/shared@2?classifier=tests", ""},
		{"extension differs", "pkg:maven/test/shared@2?type=zip", ""},
		{"namespace differs", "pkg:maven/other/shared@2", ""},
		{"invalid identity", ":", ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			selected := inventory.Document{Components: []inventory.Component{{ID: "selected", PURL: "pkg:maven/test/shared@1"}}}
			detailed := inventory.Document{Components: []inventory.Component{{ID: "observed", PURL: test.observed}}}
			if got := nativeVersionSelections(selected, detailed)["observed"]; got != test.want {
				t.Fatalf("selection=%q want=%q", got, test.want)
			}
			selected.Components = append(selected.Components, inventory.Component{ID: "ambiguous", PURL: "pkg:maven/test/shared@3"})
			if got := nativeVersionSelections(selected, detailed)["observed"]; got != "" {
				t.Fatalf("ambiguous selected versions silently resolved to %q", got)
			}
		})
	}
}

func parsePairedTree(t *testing.T, children, evidence string) inventory.Document {
	t.Helper()
	data := `{"groupId":"test","artifactId":"root","version":"1","type":"pom","children":` + children + `}`
	document, err := readDependencyTrees(context.Background(), strings.NewReader(data), treeOptions{Origin: inventory.Origin{Kind: inventory.OriginAnalyzer, AnalyzerID: "scago"}, Entry: "pom.xml", Module: "pom.xml", EvidencePath: evidence, EvidenceSHA256: nativeDigest([]byte(data))})
	if err != nil {
		t.Fatal(err)
	}
	return inventory.Normalize(document)
}

func TestNativeReconciliationChecksConsumedProjectIdentities(t *testing.T) {
	selected := parsePairedTree(t, `[]`, "selected")
	detailed := parsePairedTree(t, `[{"groupId":"test","artifactId":"root","version":"1","type":"pom","scope":"compile","optional":"false"}]`, "paths")
	result, err := inventory.NewResult(reconcileNativeTrees(selected, detailed), inventory.Execution{Status: inventory.StatusComplete})
	if err != nil || result.Status != inventory.StatusPartial {
		t.Fatal("an unselected same-root dependency was accepted as a proven candidate", err)
	}
	if len(inventory.ForMatching(result.Document).Components) != 0 {
		t.Fatal("unverified paths invented a dependency candidate from a project root")
	}
}
