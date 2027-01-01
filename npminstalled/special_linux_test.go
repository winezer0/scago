//go:build linux

package npminstalled_test

import (
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/winezer0/scago/inventory"
	"github.com/winezer0/scago/npminstalled"
)

func TestNativeFIFORejectedBeforeOpen(t *testing.T) {
	for _, tc := range []struct {
		name, input string
		known       int
	}{
		{"manifest", "node_modules/bad/package.json", 1},
		{"nested_table", "node_modules/bad/node_modules", 2},
		{"root_manifest", "package.json", 2},
		{"root_table", "node_modules", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			if err := os.WriteFile(filepath.Join(dir, "package.json"), []byte(`{"name":"app","dependencies":{"bad":"*","good":"*"}}`), 0600); err != nil {
				t.Fatal(err)
			}
			if tc.name != "root_table" {
				for _, name := range []string{"bad", "good"} {
					parent := filepath.Join(dir, "node_modules", name)
					if err := os.MkdirAll(parent, 0700); err != nil {
						t.Fatal(err)
					}
					if err := os.WriteFile(filepath.Join(parent, "package.json"), []byte(`{"name":"`+name+`","version":"1.0.0"}`), 0600); err != nil {
						t.Fatal(err)
					}
				}
			}
			filename := filepath.Join(dir, tc.input)
			if tc.name == "manifest" || tc.name == "root_manifest" {
				if err := os.Remove(filename); err != nil {
					t.Fatal(err)
				}
			}
			if err := syscall.Mkfifo(filename, 0600); err != nil {
				t.Fatal(err)
			}
			root, err := os.OpenRoot(dir)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() {
				if err := root.Close(); err != nil {
					t.Error(err)
				}
			})
			guard := &typeGuardFS{ReadLinkFS: root.FS().(fs.ReadLinkFS), forbidden: tc.input}
			r := resolve(t, guard, npminstalled.Options{})
			if guard.opens != 0 || r.Status != inventory.StatusPartial || len(inventory.ForMatching(r.Document).Components) != tc.known {
				t.Fatal("native FIFO reached Open or changed unrelated facts", guard.opens, r.Status)
			}
		})
	}
}
