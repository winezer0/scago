package npmgraph

import (
	"context"
	"fmt"
	"testing"
)

func TestLongLinkChainUsesCanonicalTarget(t *testing.T) {
	b := newBuilder(context.Background(), Options{})
	b.entries["packages/final"] = &entry{key: "packages/final", canonical: "packages/final", valid: true}
	for i := 9999; i >= 0; i-- {
		key := fmt.Sprintf("node_modules/link-%05d", i)
		target := "packages/final"
		if i < 9999 {
			target = fmt.Sprintf("node_modules/link-%05d", i+1)
		}
		b.entries[key] = &entry{key: key, canonical: key, valid: true, meta: metadata{Link: true, Resolved: target}}
	}
	if err := b.resolveLinks(); err != nil {
		t.Fatal(err)
	}
	for key, e := range b.entries {
		if !e.valid || e.canonical != "packages/final" {
			t.Fatal(key, e)
		}
	}
}
