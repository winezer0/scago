package mavenlaunch

import (
	"os"
	"path/filepath"
	"testing"
)

func toolFixture(t *testing.T, directory, name string) string {
	t.Helper()
	filename := filepath.Join(directory, binDirectory, executableName(name))
	if err := os.MkdirAll(filepath.Dir(filename), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filename, nil, 0700); err != nil {
		t.Fatal(err)
	}
	return filename
}

func TestFindMavenPriorityAndFallback(t *testing.T) {
	explicit, preferred, legacy, pathHome := t.TempDir(), t.TempDir(), t.TempDir(), t.TempDir()
	for _, home := range []string{explicit, preferred, legacy, pathHome} {
		toolFixture(t, home, mavenName)
	}
	for _, test := range []struct {
		name, home, first, second, path, want string
	}{
		{"explicit wins", explicit, preferred, legacy, filepath.Join(pathHome, binDirectory), explicit},
		{"environment home", "", preferred, legacy, filepath.Join(pathHome, binDirectory), preferred},
		{"legacy home", "", "", legacy, filepath.Join(pathHome, binDirectory), legacy},
		{"PATH", "", "", "", filepath.Join(pathHome, binDirectory), pathHome},
		{"invalid environment falls through", "", filepath.Join(preferred, "missing"), legacy, "", legacy},
		{"invalid explicit never falls back", filepath.Join(explicit, "missing"), preferred, legacy, filepath.Join(pathHome, binDirectory), ""},
		{"relative explicit rejected", "relative", preferred, legacy, "", ""},
		{"relative PATH rejected", "", "", "", ".", ""},
		{"absent", "", "", "", "", ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			actual, err := FindMaven(test.home, map[string]string{MavenHomeVariable: test.first, LegacyHomeVariable: test.second, pathVariable: test.path})
			if test.want == "" {
				if err == nil {
					t.Fatal("invalid or absent tool accepted")
				}
				return
			}
			if err != nil || actual != filepath.Join(test.want, binDirectory, executableName(mavenName)) {
				t.Fatalf("launcher=%q error=%v", actual, err)
			}
		})
	}
}

func TestExplicitJavaHome(t *testing.T) {
	home := t.TempDir()
	java := toolFixture(t, home, javaName)
	resolvedHome, err := filepath.EvalSymlinks(home)
	if err != nil {
		t.Fatal(err)
	}
	shim := toolFixture(t, t.TempDir(), "shim")
	for _, test := range []struct {
		name, executable, want string
		invalid                bool
	}{
		{"Maven chooses", "", "", false},
		{"explicit JDK", java, resolvedHome, false},
		{"relative", "java", "", true},
		{"missing", java + ".missing", "", true},
		{"arbitrary shim", shim, "", true},
	} {
		t.Run(test.name, func(t *testing.T) {
			actual, err := JavaHome(test.executable)
			if (err != nil) != test.invalid || actual != test.want {
				t.Fatalf("home=%q error=%v", actual, err)
			}
		})
	}
}
