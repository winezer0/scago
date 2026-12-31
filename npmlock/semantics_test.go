package npmlock_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/winezer0/scago/inventory"
	"github.com/winezer0/scago/npmlock"
)

func lockFS(root, records string) fstest.MapFS {
	return fstest.MapFS{"package-lock.json": {Data: []byte(fmt.Sprintf(`{"lockfileVersion":3,"packages":{"":{%s}%s}}`, root, records))}}
}

func TestManifestFailuresPreserveLockFacts(t *testing.T) {
	for _, raw := range []string{`{`, ` null `, `{"dependencies":{"other":"^1"}}`, `{"name":"other"}`} {
		t.Run(raw, func(t *testing.T) {
			files := lockFS(`"name":"app","dependencies":{"a":"^1"}`, `,"node_modules/a":{"version":"1.0.0"}`)
			files["package.json"] = &fstest.MapFile{Data: []byte(raw)}
			r, _ := npmlock.Resolve(context.Background(), files, npmlock.Options{Path: "package-lock.json"})
			if err := r.Validate(); err != nil {
				t.Fatal(err)
			}
			if len(named(r, "a")) != 1 || r.Status != inventory.StatusPartial {
				t.Fatalf("%+v", r)
			}
		})
	}
}

func TestOptionalPrecedenceRetainsDeclarationsAndPeer(t *testing.T) {
	files := lockFS(`"dependencies":{"a":"^2"},"devDependencies":{"a":"^3"},"optionalDependencies":{"a":"^1"},"peerDependencies":{"a":"^4"}`,
		`,"node_modules/a":{"version":"1.0.0"}`)
	r := resolve(t, files)
	if r.Status != inventory.StatusPartial {
		t.Fatal("incompatible peer was silently overridden")
	}
	versions := map[string]bool{}
	for _, d := range r.Document.Declarations {
		if d.Reason == inventory.ReasonNPMOptionalPrecedence {
			versions[d.Version] = true
		}
	}
	if !versions["^2"] || !versions["^3"] || len(r.Document.Relations) != 1 || len(r.Document.Relations[0].DeclarationIDs) != 2 {
		t.Fatalf("%+v", r.Document)
	}
}

func TestAliasAndSourceIdentity(t *testing.T) {
	for _, tc := range []struct {
		name, declaration, record, wantName string
		complete                            bool
	}{
		{"derived", "npm:real@^2", `"version":"2.1.0"`, "real", true},
		{"scoped", "npm:@scope/real@^2", `"version":"2.1.0"`, "real", true},
		{"conflict", "npm:real@^2", `"name":"different","version":"2.1.0"`, "different", false},
		{"archive", "https://example.invalid/a.tgz", `"name":"alias","version":"2.1.0"`, "alias", true},
		{"unknown-source-version", "https://example.invalid/a.tgz", `"version":"https://example.invalid/a.tgz"`, "alias", false},
		{"tag", "latest", `"version":"2.1.0"`, "alias", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			files := lockFS(fmt.Sprintf(`"dependencies":{"alias":%q}`, tc.declaration), `,"node_modules/alias":{`+tc.record+`}`)
			r := resolve(t, files)
			if len(named(r, tc.wantName)) != 1 || (r.Status == inventory.StatusComplete) != tc.complete {
				t.Fatalf("%+v", r)
			}
		})
	}
}

func TestDevelopmentGapsAreScopeAttributed(t *testing.T) {
	for _, record := range []string{"", `,"node_modules/a":{"version":"2.0.0"}`, `,"node_modules/a":{"version":"file:unknown"}`} {
		r := resolve(t, lockFS(`"devDependencies":{"a":"^1"}`, record))
		if r.Status != inventory.StatusPartial {
			t.Fatal(r.Status)
		}
		view, err := r.ForScope(inventory.Scope{ExcludeDev: true})
		if err != nil || view.Status != inventory.StatusComplete || len(named(view, "a")) != 0 {
			t.Fatalf("%v %+v", err, view)
		}
	}
}

func TestUnknownProjectDoesNotInventMatchIdentity(t *testing.T) {
	r := resolve(t, lockFS("", ""))
	if r.Status != inventory.StatusComplete || r.Document.ProjectComponents[0].PURL != "" {
		t.Fatal(r)
	}
}

func TestLimitsRetainFacts(t *testing.T) {
	files := lockFS(`"dependencies":{"a":"*","b":"*"}`, `,"node_modules/a":{"version":"1.0.0"},"node_modules/b":{"version":"1.0.0"}`)
	r, err := npmlock.Resolve(context.Background(), files, npmlock.Options{Path: "package-lock.json", MaxRelations: 1})
	if !errors.Is(err, npmlock.ErrLimit) || r.Status != inventory.StatusPartial || len(named(r, "a")) != 1 {
		t.Fatalf("%v %+v", err, r)
	}
	if err = r.Validate(); err != nil {
		t.Fatal(err)
	}
	files["package.json"] = &fstest.MapFile{Data: []byte(`{"name":"app"}`)}
	r, err = npmlock.Resolve(context.Background(), files, npmlock.Options{Path: "package-lock.json", MaxBytes: len(files["package-lock.json"].Data)})
	if !errors.Is(err, npmlock.ErrLimit) || len(named(r, "a")) != 1 || r.Status != inventory.StatusPartial {
		t.Fatalf("%v %+v", err, r)
	}
}

func TestJSONAndRecordBoundaries(t *testing.T) {
	for _, record := range []string{`,"../outside":{"version":"1.0.0"}`, `,".":{}`, `,"node_modules/a":42`} {
		r := resolve(t, lockFS(`"dependencies":{"good":"*"}`, record+`,"node_modules/good":{"version":"1.0.0"}`))
		if r.Status != inventory.StatusPartial || len(named(r, "good")) != 1 {
			t.Fatal(r)
		}
	}
	files := lockFS("", "")
	var value map[string]any
	if err := json.Unmarshal(files["package-lock.json"].Data, &value); err != nil {
		t.Fatal(err)
	}
	value["nested"] = json.RawMessage(strings.Repeat("[", 70) + "0" + strings.Repeat("]", 70))
	data, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	files["package-lock.json"] = &fstest.MapFile{Data: data}
	_, err = npmlock.Resolve(context.Background(), files, npmlock.Options{Path: "package-lock.json"})
	if !errors.Is(err, npmlock.ErrLimit) {
		t.Fatal(err)
	}
}
