package npminstalled_test

import (
	"errors"
	"io/fs"
	"testing"
	"testing/fstest"

	"github.com/winezer0/scago/inventory"
	"github.com/winezer0/scago/npminstalled"
)

func TestSpecialInstallationInputsAreRejectedBeforeOpen(t *testing.T) {
	for _, tc := range []struct {
		name, input string
		mode        fs.FileMode
		matching    int
	}{
		{"manifest_fifo", "node_modules/a/package.json", fs.ModeNamedPipe, 1},
		{"manifest_socket", "node_modules/a/package.json", fs.ModeSocket, 1},
		{"manifest_device", "node_modules/a/package.json", fs.ModeDevice, 1},
		{"manifest_character_device", "node_modules/a/package.json", fs.ModeDevice | fs.ModeCharDevice, 1},
		{"manifest_directory", "node_modules/a/package.json", fs.ModeDir, 1},
		{"root_manifest_fifo", "package.json", fs.ModeNamedPipe, 2},
		{"installation_table_fifo", "node_modules", fs.ModeNamedPipe, 0},
		{"installation_table_regular_file", "node_modules", 0, 0},
		{"nested_table_fifo", "node_modules/a/node_modules", fs.ModeNamedPipe, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			source := files(map[string]string{
				"package.json":                `{"name":"app","dependencies":{"a":"*","b":"*"}}`,
				"node_modules/a/package.json": `{"name":"a","version":"1.0.0"}`,
				"node_modules/b/package.json": `{"name":"b","version":"2.0.0"}`,
			})
			if source.MapFS[tc.input] == nil {
				source.MapFS[tc.input] = &fstest.MapFile{}
			}
			source.MapFS[tc.input].Mode = tc.mode
			guard := &typeGuardFS{ReadLinkFS: source, forbidden: tc.input}
			r := resolve(t, guard, npminstalled.Options{})
			if guard.opens != 0 || r.Status != inventory.StatusPartial || len(inventory.ForMatching(r.Document).Components) != tc.matching {
				t.Fatal("special input was opened or known facts lost", guard.opens, r.Status, r.AllDiagnostics())
			}
		})
	}
	// Link validation must also verify the type of the resolved final target.
	source := files(map[string]string{
		"package.json":                `{"name":"app","dependencies":{"a":"*","b":"*"}}`,
		"node_modules/b/package.json": `{"name":"b","version":"2.0.0"}`,
		"special.json":                `{"name":"a","version":"1.0.0"}`,
	})
	source.MapFS["special.json"].Mode = fs.ModeNamedPipe
	source.link("node_modules/a/package.json", "../../special.json")
	guard := &typeGuardFS{ReadLinkFS: source, forbidden: "special.json"}
	r := resolve(t, guard, npminstalled.Options{})
	if guard.opens != 0 || r.Status != inventory.StatusPartial || len(named(r, "b")) != 1 || len(named(r, "a")) != 0 {
		t.Fatal("linked special file was opened or unrelated facts lost", guard.opens, r.Status)
	}
}

// Keep the regression safe even before the type check exists: an unsafe Open
// fails immediately instead of blocking a test on a pipe or reading a device.
type typeGuardFS struct {
	fs.ReadLinkFS
	forbidden string
	opens     int
}

func (s *typeGuardFS) Open(name string) (fs.File, error) {
	if name == s.forbidden {
		s.opens++
		return nil, errors.New("test blocked unsafe special-file open")
	}
	return s.ReadLinkFS.Open(name)
}
