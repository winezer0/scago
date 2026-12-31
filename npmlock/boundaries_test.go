package npmlock_test

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"testing/fstest"

	"github.com/winezer0/scago/inventory"
	"github.com/winezer0/scago/npmlock"
)

func TestInputBoundaries(t *testing.T) {
	for _, tc := range []struct {
		name, raw string
		options   npmlock.Options
	}{
		{"v1-null", `{"lockfileVersion":1,"dependencies":null}`, npmlock.Options{}},
		{"v4", `{"lockfileVersion":4}`, npmlock.Options{}},
		{"malformed", `{`, npmlock.Options{}},
		{"duplicate", `{"lockfileVersion":2,"lockfileVersion":3,"packages":{"":{}}}`, npmlock.Options{}},
		{"null-root", `{"lockfileVersion":3,"packages":{"":null}}`, npmlock.Options{}},
		{"null-map", `{"lockfileVersion":3,"packages":null}`, npmlock.Options{}},
		{"trailing", `{"lockfileVersion":3,"packages":{"":{}}} {}`, npmlock.Options{}},
		{"bytes", `{"lockfileVersion":3,"packages":{"":{}}}`, npmlock.Options{MaxBytes: 8}},
		{"packages", `{"lockfileVersion":3,"packages":{"":{},"node_modules/a":{"version":"1.0.0"}}}`, npmlock.Options{MaxPackages: 1}},
		{"unsafe-entry", `{}`, npmlock.Options{Path: "../outside.json"}},
		{"negative-limit", `{}`, npmlock.Options{MaxBytes: -1}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if tc.options.Path == "" {
				tc.options.Path = "package-lock.json"
			}
			r, err := npmlock.Resolve(context.Background(), fstest.MapFS{"package-lock.json": {Data: []byte(tc.raw)}}, tc.options)
			if err == nil || r.Status != inventory.StatusFailed {
				t.Fatalf("err=%v result=%+v", err, r)
			}
			if err := r.Validate(); err != nil {
				t.Fatal(err)
			}
		})
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	r, err := npmlock.Resolve(ctx, fixture(t, 3), npmlock.Options{Path: "package-lock.json"})
	if !errors.Is(err, context.Canceled) || r.Status != inventory.StatusFailed {
		t.Fatalf("%v %+v", err, r)
	}
	_, err = npmlock.Resolve(context.Background(), nil, npmlock.Options{Path: "package-lock.json"})
	if err == nil {
		t.Fatal("nil source accepted")
	}
}

func TestMissingDependenciesAndLinks(t *testing.T) {
	for _, tc := range []struct {
		name, extra, packages string
		complete              bool
	}{
		{"required", `"dependencies":{"a":"^1"}`, ``, false},
		{"peer", `"peerDependencies":{"a":"^1"}`, ``, false},
		{"optional", `"optionalDependencies":{"a":"^1"}`, ``, true},
		{"optional-peer", `"peerDependencies":{"a":"^1"},"peerDependenciesMeta":{"a":{"optional":true}}`, ``, true},
		{"invalid-link", `"dependencies":{"a":"*"}`, `,"node_modules/a":{"link":true,"resolved":"../../escape"}`, false},
		{"cycle-link", `"dependencies":{"a":"*"}`, `,"node_modules/a":{"link":true,"resolved":"node_modules/b"},"node_modules/b":{"link":true,"resolved":"node_modules/a"}`, false},
		{"null-record", `"dependencies":{"a":"*"}`, `,"node_modules/a":null`, false},
		{"unknown-version", `"dependencies":{"a":"*"}`, `,"node_modules/a":{"version":"https://example.invalid/a.tgz"}`, false},
		{"unreachable", `"name":"app"`, `,"node_modules/a":{"version":"1.0.0"}`, false},
		{"mismatch", `"dependencies":{"a":"^2"}`, `,"node_modules/a":{"version":"1.0.0"}`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := resolve(t, fstest.MapFS{"package-lock.json": {Data: []byte(fmt.Sprintf(`{"lockfileVersion":3,"packages":{"":{%s}%s}}`, tc.extra, tc.packages))}})
			if (r.Status == inventory.StatusComplete) != tc.complete {
				t.Fatalf("%s %+v", r.Status, r.AllDiagnostics())
			}
			if tc.packages == "" && len(r.Document.Declarations) == 0 {
				t.Fatal("missing declaration dropped")
			}
		})
	}
}
