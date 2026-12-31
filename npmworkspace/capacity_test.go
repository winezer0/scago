package npmworkspace

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/winezer0/scago/inventory"
	"github.com/winezer0/scago/npmlock"
)

func TestAggregateCapacityPreservesOtherProjects(t *testing.T) {
	known, err := npmlock.Resolve(context.Background(), snapshotOf(map[string]string{lockName: independentLock}), npmlock.Options{Path: lockName})
	if err != nil {
		t.Fatal(err)
	}
	// A valid per-project result may individually occupy the entire shared
	// capacity. Admission must not let it erase an already accepted project or
	// turn the final result into an invalid oversized document.
	large := inventory.Document{Source: inventory.SourceGenerated, Origin: inventory.Origin{Kind: inventory.OriginAnalyzer, AnalyzerID: analyzer}}
	for i := 0; i < inventory.DefaultMaxComponents; i++ {
		large.Components = append(large.Components, inventory.Component{Name: fmt.Sprintf("package-%d", i), Version: "1.0.0", Ecosystem: "npm", PURL: fmt.Sprintf("pkg:npm/package-%d@1.0.0", i)})
	}
	full, err := inventory.NewResult(large, inventory.Execution{Status: inventory.StatusComplete})
	if err != nil {
		t.Fatal(err)
	}
	s := &scan{inputs: map[string]*inventory.AnalysisInput{lockName: {Path: lockName}, "other/package-lock.json": {Path: "other/package-lock.json"}}, files: &snapshot{data: map[string][]byte{}}, results: inventory.Results{}, analysis: inventory.Analysis{Mode: inventory.AnalysisWorkspace, Root: ".", DiscoveryComplete: true}}
	s.addProject(lockName, known, nil)
	s.addProject("other/package-lock.json", full, nil)
	r, err := s.publish()
	if !errors.Is(err, ErrLimit) || r.Status != inventory.StatusPartial || len(inventory.ForMatching(r.Document).Components) != 1 || len(r.Document.Relations) != 1 {
		t.Fatalf("%s %v: known facts lost", r.Status, err)
	}
	if len(r.Document.Analysis.Inputs) != 2 || len(r.Document.Analysis.Projects) != 2 {
		t.Fatal("rejected input lost")
	}
	if r.Document.Analysis.Projects[0].Entry != "other/package-lock.json" || r.Document.Analysis.Projects[0].Status != inventory.StatusFailed {
		t.Fatalf("failure hidden: %+v", r.Document.Analysis.Projects)
	}
	if err := r.Validate(); err != nil {
		t.Fatal(err)
	}
}
