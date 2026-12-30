package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"

	"github.com/winezer0/scago/inventory"
	"github.com/winezer0/scago/sbom"
)

type auditIdentity struct {
	purl, ecosystem, namespace, name, version string
}

// Share this audit chain with public targets and the daily conditional fixture.
// It checks transport and projection invariants, not another Maven resolver.
func assertPublicAuditViews(t *testing.T, result inventory.Result, directory string) {
	t.Helper()
	original := auditResultBytes(t, result)
	all := auditIdentities(inventory.ForMatching(result.Document))
	for _, tools := range []bool{false, true} {
		for _, test := range []struct {
			name  string
			scope inventory.Scope
		}{
			{"all", inventory.Scope{}},
			{"production", inventory.Scope{ExcludeDev: true}},
			{"direct", inventory.Scope{DirectOnly: true}},
			{"direct-production", inventory.Scope{ExcludeDev: true, DirectOnly: true}},
		} {
			name, scope := test.name, test.scope
			scope.ExcludeTools = tools
			if tools {
				name += "-without-tools"
			}
			t.Run(name, func(t *testing.T) {
				assertPublicAuditView(t, result, scope, filepath.Join(directory, "audit-"+name))
				view, err := result.ForScope(scope)
				if err != nil {
					t.Fatal(err)
				}
				for candidate := range auditIdentities(inventory.ForMatching(view.Document)) {
					if !all[candidate] {
						t.Fatalf("projection invented candidate %+v", candidate)
					}
				}
			})
		}
	}
	if !bytes.Equal(original, auditResultBytes(t, result)) {
		t.Fatal("audit views mutated the full result")
	}
}

func assertPublicAuditView(t *testing.T, result inventory.Result, scope inventory.Scope, prefix string) {
	t.Helper()
	view, err := result.ForScope(scope)
	if err != nil {
		t.Fatal(err)
	}
	encoded := auditResultBytes(t, view)
	if err := os.WriteFile(prefix+".json", encoded, 0600); err != nil {
		t.Fatal(err)
	}
	saved, err := os.ReadFile(prefix + ".json")
	if err != nil {
		t.Fatal(err)
	}
	var restored inventory.Result
	if err := json.Unmarshal(saved, &restored); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(encoded, auditResultBytes(t, restored)) {
		t.Fatal("saved audit view changed graph, conditions, evidence or coverage")
	}
	repeated, err := restored.ForScope(scope)
	if err != nil || !bytes.Equal(encoded, auditResultBytes(t, repeated)) {
		t.Fatal("repeated scope projection changed its result", err)
	}
	assertPublicAuditExport(t, restored, prefix)
	t.Logf("status=%s candidates=%d graphs=%d nodes=%d relations=%d", view.Status, len(inventory.ForMatching(view.Document).Components), len(view.Document.Graphs), len(view.Document.Nodes), len(view.Document.Relations))
}

func assertPublicAuditExport(t *testing.T, result inventory.Result, prefix string) {
	t.Helper()
	matching := inventory.ForMatching(result.Document)
	if err := inventory.ValidateReferences(matching); err != nil {
		t.Fatal("invalid matching graph", err)
	}
	matchingJSON, err := inventory.Marshal(matching)
	if err != nil {
		t.Fatal(err)
	}
	matchingBack, err := inventory.Unmarshal(matchingJSON)
	if err != nil || !reflect.DeepEqual(auditIdentities(matching), auditIdentities(inventory.ForMatching(matchingBack))) {
		t.Fatal("matching projection readback changed candidates", err)
	}
	encoded, err := sbom.MarshalCycloneDXResult(result)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(prefix+"-cyclonedx.json", encoded, 0600); err != nil {
		t.Fatal(err)
	}
	if filepath.Base(prefix) == "audit-all" {
		// Preserve the established public evidence filename for the full view.
		if err := os.WriteFile(filepath.Join(filepath.Dir(prefix), "cyclonedx.json"), encoded, 0600); err != nil {
			t.Fatal(err)
		}
	}
	before := auditIdentities(matching)
	parsed, err := sbom.Parse(encoded, sbom.FormatCycloneDXJSON, "", 0, 0)
	// An empty audit scope is valid even though the SBOM import contract reports
	// that it has no matching work. The parsed graph and coverage still survive.
	empty := len(before) == 0 && (errors.Is(err, sbom.ErrEmpty) || errors.Is(err, sbom.ErrNoScannableComponent))
	if err != nil && !empty {
		t.Fatal(err)
	}
	after := auditIdentities(inventory.ForMatching(parsed.Document))
	if !reflect.DeepEqual(before, after) {
		t.Fatalf("standard export changed matching identities: before=%v after=%v", before, after)
	}
	incomplete := slices.ContainsFunc(parsed.Document.Diagnostics, func(d inventory.Diagnostic) bool { return d.Incomplete() })
	if incomplete != (result.Status == inventory.StatusPartial) {
		t.Fatal("standard export changed producer coverage")
	}
}

func auditResultBytes(t *testing.T, result inventory.Result) []byte {
	t.Helper()
	if err := result.Validate(); err != nil {
		t.Fatal(err)
	}
	encoded, err := json.Marshal(result)
	if err != nil {
		t.Fatal(err)
	}
	return encoded
}

func auditIdentities(document inventory.Document) map[auditIdentity]bool {
	identities := map[auditIdentity]bool{}
	for _, component := range document.Components {
		identities[auditIdentity{component.PURL, component.Ecosystem, component.Namespace, component.Name, component.Version}] = true
	}
	return identities
}
