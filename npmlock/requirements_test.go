package npmlock_test

import (
	"fmt"
	"testing"

	"github.com/winezer0/scago/inventory"
)

func TestRequirementVerificationReasons(t *testing.T) {
	for _, tc := range []struct{ name, expression, selected, reason string }{
		{"exact", "1.2.3", "1.2.3", ""},
		{"caret", "^1.2.0", "1.9.0", ""},
		{"tilde", "~1.2.0", "1.2.9", ""},
		{"partial", "1.2", "1.2.9", ""},
		{"wildcard", "1.x", "1.9.0", ""},
		{"or", "^1 || ^3", "3.1.0", ""},
		{"hyphen", "1.2.0 - 2.3.0", "2.3.0", ""},
		{"comparators", ">=1.2.0 <2", "1.9.0", ""},
		{"zero-caret", "^0.2.1", "0.2.9", ""},
		{"prerelease-explicit", ">=1.2.3-beta.1 <2", "1.2.3-beta.2", ""},
		{"exact-mismatch", "1.2.3", "2.0.0", "version_mismatch"},
		{"zero-caret-mismatch", "^0.2.1", "0.3.0", "version_mismatch"},
		{"prerelease-excluded", "^1.2.0", "1.3.0-beta.1", "version_mismatch"},
		{"tag", "latest", "2.0.0", "constraint_unsupported"},
		{"workspace", "workspace:^", "2.0.0", "constraint_unsupported"},
		{"git", "git+https://example.invalid/a.git#v2", "2.0.0", "constraint_unsupported"},
		{"invalid-range", "^not-a-version", "2.0.0", "constraint_unsupported"},
		{"unknown-identity", "*", "file:unknown", "version_unverified"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := roundTrip(t, resolve(t, lockFS(fmt.Sprintf(`"dependencies":{"a":%q}`, tc.expression), fmt.Sprintf(`,"node_modules/a":{"version":%q}`, tc.selected))))
			var gaps []inventory.Diagnostic
			for _, d := range r.AllDiagnostics() {
				if d.Code == "npm_lock_requirement_unverified" {
					gaps = append(gaps, d)
				}
			}
			if tc.reason == "" {
				if r.Status != inventory.StatusComplete || len(gaps) != 0 {
					t.Fatalf("valid requirement rejected: %s %+v", r.Status, gaps)
				}
				return
			}
			if r.Status != inventory.StatusPartial || len(gaps) != 1 || gaps[0].Context["npm_requirement_check"] != tc.reason || gaps[0].Context["npm_requirement"] != tc.expression {
				t.Fatalf("reason=%q status=%s gaps=%+v", tc.reason, r.Status, gaps)
			}
			if tc.reason != "version_unverified" && gaps[0].Context["npm_selected_version"] != tc.selected {
				t.Fatal("selected lock version missing from diagnostic")
			}
			if len(inventory.ForMatching(r.Document).Components) != 1 && tc.reason != "version_unverified" {
				t.Fatal("unverified declaration lost a concrete candidate")
			}
		})
	}
}

func TestOverridesDoNotProveRequirementSatisfaction(t *testing.T) {
	r := roundTrip(t, resolve(t, lockFS(`"dependencies":{"a":"*"},"overrides":{"b":"2.0.0"}`, `,"node_modules/a":{"version":"1.0.0","dependencies":{"b":"^1"}},"node_modules/b":{"version":"2.0.0"}`)))
	if r.Status != inventory.StatusPartial || len(r.Document.Decisions) != 1 || r.Document.Decisions[0].Effective != "" {
		t.Fatal("override was treated as verified installation evidence")
	}
	found := false
	for _, d := range r.AllDiagnostics() {
		found = found || d.Context["npm_requirement_check"] == "version_mismatch" && d.Context["npm_selected_version"] == "2.0.0"
	}
	if !found {
		t.Fatal("override hid the original version mismatch")
	}
	view, err := r.ForScope(inventory.Scope{DirectOnly: true})
	if err != nil || view.Status != inventory.StatusComplete || len(named(view, "b")) != 0 {
		t.Fatal("requirement diagnostic did not follow its incoming declaration", err)
	}
}

func TestRequirementFixtureProductionDirectScope(t *testing.T) {
	for _, version := range []int{2, 3} {
		t.Run(fmt.Sprint(version), func(t *testing.T) {
			r := roundTrip(t, resolve(t, projectFixture(t, "requirement-checks", version)))
			reasons := map[string]int{}
			for _, d := range r.AllDiagnostics() {
				if reason := d.Context["npm_requirement_check"]; reason != "" {
					reasons[reason]++
				}
			}
			if reasons["version_mismatch"] != 2 || reasons["constraint_unsupported"] != 1 {
				t.Fatal("mismatch and unsupported constraints were conflated", reasons)
			}
			production, err := r.ForScope(inventory.Scope{ExcludeDev: true})
			if err != nil || production.Status != inventory.StatusPartial {
				t.Fatal("production transitive gaps were hidden", err)
			}
			direct, err := production.ForScope(inventory.Scope{ExcludeDev: true, DirectOnly: true})
			if err != nil || direct.Status != inventory.StatusComplete || len(inventory.ForMatching(direct.Document).Components) != 1 {
				t.Fatal("out-of-scope requirement gaps retained", err)
			}
			roundTrip(t, direct)
		})
	}
}

func TestRequirementAliasAndLinkReasons(t *testing.T) {
	for _, tc := range []struct{ name, root, records, reason string }{
		{"alias-identity", `"dependencies":{"alias":"npm:real@^2"}`, `,"node_modules/alias":{"name":"different","version":"2.0.0"}`, "identity_mismatch"},
		{"local-target", `"dependencies":{"ws":"file:packages/other"}`, `,"node_modules/ws":{"link":true,"resolved":"packages/ws"},"packages/ws":{"name":"ws","version":"1.0.0"}`, "link_target_unverified"},
		{"local-unsafe", `"dependencies":{"ws":"file:../outside"}`, `,"node_modules/ws":{"link":true,"resolved":"packages/ws"},"packages/ws":{"name":"ws","version":"1.0.0"}`, "link_target_unverified"},
		{"archive-unknown", `"dependencies":{"a":"https://example.invalid/a.tgz"}`, `,"node_modules/a":{"version":"https://example.invalid/a.tgz"}`, "version_unverified"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := roundTrip(t, resolve(t, lockFS(tc.root, tc.records)))
			found := false
			for _, d := range r.AllDiagnostics() {
				found = found || d.Context["npm_requirement_check"] == tc.reason
			}
			if r.Status != inventory.StatusPartial || !found {
				t.Fatalf("reason=%s status=%s diagnostics=%+v", tc.reason, r.Status, r.AllDiagnostics())
			}
		})
	}
}
