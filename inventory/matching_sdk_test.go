package inventory_test

import (
	"encoding/json"
	"testing"

	"github.com/winezer0/scago/inventory"
)

func TestNativeSDKConsumedRootMatching(t *testing.T) {
	for _, analyzer := range []string{"murphy", "opensca"} {
		t.Run(analyzer, func(t *testing.T) {
			c := inventory.Component{PURL: "pkg:maven/fixture/common@1", Version: "1", Name: "common", Ecosystem: "Maven"}
			c.ID = inventory.ComponentID(c, inventory.Origin{})
			doc := inventory.Document{ProjectComponents: []inventory.Component{c}, Nodes: []inventory.Node{
				{ID: "source", ComponentID: c.ID, Project: true}, {ID: "consumed", ComponentID: c.ID},
			}, Relations: []inventory.Relation{inventory.Dependency("source", "consumed")}}
			doc = inventory.WithOrigin(doc, inventory.Origin{Kind: inventory.OriginAnalyzer, AnalyzerID: analyzer, RunID: "sdk"})
			result, err := inventory.NewResult(doc, inventory.Execution{})
			if err != nil {
				t.Fatal(err)
			}
			encoded, err := json.Marshal(result)
			if err != nil {
				t.Fatal(err)
			}
			var back inventory.Result
			if err := json.Unmarshal(encoded, &back); err != nil {
				t.Fatal(err)
			}
			view, err := back.ForScope(inventory.Scope{DirectOnly: true})
			if err != nil {
				t.Fatal(err)
			}
			matching := inventory.ForMatching(view.Document)
			if view.Status != inventory.StatusPartial || len(matching.Components) != 1 || matching.Components[0].PURL != c.PURL {
				t.Fatalf("coverage or candidate lost: status=%s candidates=%+v", view.Status, matching.Components)
			}
			if err := inventory.ValidateReferences(matching); err != nil {
				t.Fatal(err)
			}
			if view.Document.Resolution != nil {
				t.Fatal("fabricated Maven context")
			}
		})
	}
}
