package mavenrepo

import (
	"context"
	"encoding/json"
	"encoding/xml"
	"errors"
	"io"
	"reflect"
	"strings"
	"testing"
)

func TestMirrorLayoutSelectionFromSettings(t *testing.T) {
	document, err := ReadSettings([]byte(`<settings><mirrors>
<mirror><id>legacy-only</id><url>https://legacy.invalid</url><mirrorOf>central</mirrorOf><mirrorOfLayouts>legacy</mirrorOfLayouts></mirror>
<mirror><id>default-only</id><url>https://default.invalid</url><mirrorOf>*</mirrorOf><mirrorOfLayouts>default</mirrorOfLayouts></mirror>
</mirrors></settings>`), SettingsReadOptions{Layer: SettingsUser})
	if err != nil {
		t.Fatal(err)
	}
	routes := Routes([]Repository{{ID: "central", URL: "https://origin.invalid"}}, document.Routing.Mirrors, nil)
	if len(routes) != 1 || routes[0].Repository.ID != "default-only" {
		t.Fatalf("layout-ineligible exact mirror suppressed eligible wildcard mirror: %#v", routes)
	}
}

func TestMirrorLayoutPatternsMatchNativeResolver(t *testing.T) {
	for _, test := range []struct {
		pattern                   string
		defaultMatch, legacyMatch bool
	}{
		{"", true, true}, {"*", true, true}, {"legacy", false, true},
		{"*,!default", false, true}, {"!default,*", false, true},
		{"default,!default", true, false}, {"*, !default", true, true},
		{" default", false, false},
	} {
		t.Run(test.pattern, func(t *testing.T) {
			for _, layout := range []struct {
				value string
				want  bool
			}{{"", test.defaultMatch}, {LayoutDefault, test.defaultMatch}, {"legacy", test.legacyMatch}} {
				mirrors := []Mirror{{ID: "selected", MirrorOf: "central", MirrorOfLayouts: test.pattern}}
				if got := SelectMirror(mirrors, Repository{ID: "central", Layout: layout.value}); (got == 0) != layout.want {
					t.Fatalf("layout=%q selected=%d want-match=%v", layout.value, got, layout.want)
				}
			}
		})
	}
	for _, test := range []struct {
		pattern string
		want    bool
	}{
		{"central,!central", true}, {"!central,central", false}, {"*, !central", true}, {" central", false},
	} {
		if MirrorMatches(test.pattern, Repository{ID: "central"}) != test.want {
			t.Fatalf("ID pattern %q diverged from native token ordering", test.pattern)
		}
	}
}

func TestMirrorXMLDefaultsAndSDKPersistence(t *testing.T) {
	for _, test := range []struct{ name, fields, layout, pattern string }{
		{"absent", "", LayoutDefault, "default,legacy"},
		{"empty", "<layout/><mirrorOfLayouts/>", "", ""},
		{"explicit", "<layout>default</layout><mirrorOfLayouts>*,!default</mirrorOfLayouts>", LayoutDefault, "*,!default"},
		{"trim XML scalar", "<layout> default </layout><mirrorOfLayouts> *, !default </mirrorOfLayouts>", LayoutDefault, "*, !default"},
	} {
		t.Run(test.name, func(t *testing.T) {
			document, err := ReadSettings([]byte(`<settings><mirrors><mirror><id>mirror</id><url>https://mirror.invalid</url><mirrorOf>*</mirrorOf>`+test.fields+`</mirror></mirrors></settings>`), SettingsReadOptions{Layer: SettingsUser})
			if err != nil {
				t.Fatal(err)
			}
			mirror := document.Routing.Mirrors[0]
			if mirror.Layout != test.layout || mirror.MirrorOfLayouts != test.pattern {
				t.Fatalf("defaults changed: %#v", mirror)
			}
			data, err := json.Marshal(document)
			if err != nil {
				t.Fatal(err)
			}
			var restored SettingsDocument
			if err = json.Unmarshal(data, &restored); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(restored.Routing.Mirrors, document.Routing.Mirrors) {
				t.Fatal("SDK JSON lost layout rules")
			}
			data, err = restored.Routing.XML()
			if err != nil {
				t.Fatal(err)
			}
			var native struct {
				Mirrors []Mirror `xml:"mirrors>mirror"`
			}
			if err = xml.Unmarshal(data, &native); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(native.Mirrors, document.Routing.Mirrors) {
				t.Fatalf("native settings XML lost layout rules: %s", data)
			}
		})
	}
}

func TestLayoutChangesRouteIdentityAndStaticCapability(t *testing.T) {
	repositories := []Repository{{ID: "same", URL: "https://repo.invalid", Layout: "legacy"}, {ID: "same", URL: "https://repo.invalid"}}
	if routes := Routes(repositories, nil, nil); len(routes) != 2 {
		t.Fatal("different layouts shared a route")
	}
	for _, test := range []struct {
		name      string
		mirror    Mirror
		wantError bool
	}{
		{"preserve", Mirror{ID: "m", MirrorOf: "*"}, true},
		{"convert", Mirror{ID: "m", MirrorOf: "*", Layout: LayoutDefault}, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			routes := Routes(repositories[:1], []Mirror{test.mirror}, nil)
			err := routes[0].Repository.ValidateLayout()
			if errors.Is(err, ErrUnsupportedLayout) != test.wantError {
				t.Fatalf("err=%v", err)
			}
		})
	}
}

func TestCatalogNeverFetchesUnsupportedLayout(t *testing.T) {
	calls := 0
	catalog := Catalog{Settings: Settings{Repositories: []Repository{{ID: "legacy", URL: "https://legacy.invalid", Layout: "legacy"}, {ID: "default", URL: "https://default.invalid"}}}, Fetch: func(_ context.Context, route Route, _ string) (io.ReadCloser, error) {
		calls++
		if route.Repository.ID != "default" {
			t.Fatal("unsupported layout reached custom fetch")
		}
		return io.NopCloser(strings.NewReader(`<metadata><groupId>g</groupId><artifactId>a</artifactId><versioning><versions><version>2</version></versions></versioning></metadata>`)), nil
	}}
	versions, err := catalog.Versions(context.Background(), "g", "a")
	if err != nil || calls != 1 || !reflect.DeepEqual(versions, []string{"2"}) {
		t.Fatalf("versions=%v calls=%d err=%v", versions, calls, err)
	}
	_, err = HTTPFetcher(nil)(context.Background(), Route{Repository: catalog.Settings.Repositories[0]}, "g/a/a.pom")
	if !errors.Is(err, ErrUnsupportedLayout) {
		t.Fatalf("direct HTTP fetch lost typed layout failure: %v", err)
	}
}

func TestRepositoryLayoutInterpolationAndXML(t *testing.T) {
	repository, err := ReadRepository(`<id>r</id><url>https://repo.invalid</url><layout>legacy</layout>`)
	if err != nil || repository.Layout != "legacy" {
		t.Fatalf("repository=%#v err=%v", repository, err)
	}
	document := SettingsDocument{Routing: Settings{Repositories: []Repository{{ID: "r", URL: "https://repo.invalid", Layout: "${layout}"}}, Mirrors: []Mirror{{ID: "m", URL: "https://mirror.invalid", MirrorOf: "*", Layout: "${layout}", MirrorOfLayouts: "${patterns}"}}}}
	expanded, err := document.Interpolate(map[string]string{"layout": LayoutDefault, "patterns": "*,!legacy"})
	if err != nil {
		t.Fatal(err)
	}
	if expanded.Routing.Repositories[0].Layout != LayoutDefault || expanded.Routing.Mirrors[0].Layout != LayoutDefault || expanded.Routing.Mirrors[0].MirrorOfLayouts != "*,!legacy" || document.Routing.Repositories[0].Layout != "${layout}" {
		t.Fatal("layout interpolation lost ownership or rules")
	}
	data, err := expanded.Routing.XML()
	if err != nil {
		t.Fatal(err)
	}
	var native struct {
		Profiles []struct {
			Repositories []Repository `xml:"repositories>repository"`
		} `xml:"profiles>profile"`
	}
	if err = xml.Unmarshal(data, &native); err != nil {
		t.Fatal(err)
	}
	if native.Profiles[0].Repositories[0].Layout != LayoutDefault {
		t.Fatal("repository XML dropped layout")
	}
}
