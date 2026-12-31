package npmlock_test

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/winezer0/scago/inventory"
	"github.com/winezer0/scago/npmlock"
)

func TestRelationLimitPreservesInstallationRoles(t *testing.T) {
	for _, version := range []int{2, 3} {
		for _, tc := range []struct {
			name, root, packages     string
			candidates, declarations int
		}{
			{"three-direct", `"dependencies":{"a":"*","b":"*","c":"*"}`, `,"node_modules/a":{"version":"1.0.0"},"node_modules/b":{"version":"1.0.0"},"node_modules/c":{"version":"1.0.0"}`, 3, 3},
			{"workspace", `"dependencies":{"a":"*","ws":"file:packages/ws"}`, `,"node_modules/a":{"version":"1.0.0"},"node_modules/ws":{"link":true,"resolved":"packages/ws"},"packages/ws":{"name":"ws","version":"1.0.0"}`, 2, 2},
			{"orphan-queue", "", `,"node_modules/a":{"version":"1.0.0","dependencies":{"b":"*","c":"*"}},"node_modules/b":{"version":"1.0.0"},"node_modules/c":{"version":"1.0.0"}`, 3, 2},
		} {
			t.Run(fmt.Sprintf("%d/%s", version, tc.name), func(t *testing.T) {
				files := lockVersion(t, lockFS(tc.root, tc.packages), version)
				r, err := npmlock.Resolve(context.Background(), files, npmlock.Options{Path: "package-lock.json", MaxRelations: 1})
				if !errors.Is(err, npmlock.ErrLimit) || r.Status != inventory.StatusPartial {
					t.Fatalf("status=%s err=%v", r.Status, err)
				}
				r = roundTrip(t, r)
				if len(inventory.ForMatching(r.Document).Components) != tc.candidates || len(r.Document.Relations) != 1 {
					t.Fatalf("matching=%d relations=%d", len(inventory.ForMatching(r.Document).Components), len(r.Document.Relations))
				}
				count := len(r.Document.Declarations)
				for _, values := range [][]inventory.Component{r.Document.Components, r.Document.ProjectComponents} {
					for _, c := range values {
						count += len(c.Declarations)
					}
				}
				if count != tc.declarations {
					t.Fatalf("declarations=%d", count)
				}
			})
		}
	}
}

func TestOptionalMissingProjectionAndExactBudget(t *testing.T) {
	for _, kind := range []string{"optionalDependencies", "peerDependencies"} {
		meta := fmt.Sprintf(`"%s":{"missing":"*"}`, kind)
		if kind == "peerDependencies" {
			meta += `,"peerDependenciesMeta":{"missing":{"optional":true}}`
		}
		r := resolve(t, lockFS(`"dependencies":{"a":"*"}`, `,"node_modules/a":{"version":"1.0.0",`+meta+`}`))
		if r.Status != inventory.StatusComplete || len(r.AllDiagnostics()) != 1 {
			t.Fatal("optional absence changed coverage")
		}
		view, err := r.ForScope(inventory.Scope{DirectOnly: true})
		if err != nil || len(view.AllDiagnostics()) != 0 || len(view.Document.Declarations) != 0 {
			t.Fatal("optional diagnostic escaped its declaration", err)
		}
	}
	files := lockFS(`"dependencies":{"a":"*"}`, `,"node_modules/a":{"version":"1.0.0"}`)
	r, err := npmlock.Resolve(context.Background(), files, npmlock.Options{Path: "package-lock.json", MaxRelations: 1})
	if err != nil || r.Status != inventory.StatusComplete || len(r.Document.Relations) != 1 {
		t.Fatal("exact budget rejected", err)
	}
}
