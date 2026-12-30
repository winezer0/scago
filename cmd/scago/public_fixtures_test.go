package main

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

type publicFixtureManifest struct {
	SchemaVersion int                    `json:"schema_version"`
	Purpose       string                 `json:"purpose"`
	Projects      []publicFixtureProject `json:"projects"`
}

type publicFixtureProject struct {
	Name   string            `json:"name"`
	Origin string            `json:"origin"`
	Commit string            `json:"commit"`
	Files  map[string]string `json:"files"`
}

// The public repository is the explicit opt-in. Dependency inputs live in the
// module; an optional source override still accepts existing clean checkouts.
func publicMavenSources(t *testing.T, override string) string {
	t.Helper()
	if root := os.Getenv(override); root != "" {
		return root
	}
	if os.Getenv("SCAGO_PUBLIC_MAVEN_REPO") == "" {
		t.Skip("set SCAGO_PUBLIC_MAVEN_REPO to run the project-contained public Maven cases")
	}
	return publicFixtureRoot(t)
}

func publicFixtureRoot(t *testing.T) string {
	t.Helper()
	root, err := filepath.Abs(filepath.Join("..", "..", "testdata", "maven_projects"))
	if err != nil {
		t.Fatal(err)
	}
	return root
}

// verifyPublicProject returns a read-only check to defer until analysis ends.
// Fixture manifests replace checkout metadata, not the semantic assertions.
func verifyPublicProject(t *testing.T, root, name, commit string) func() {
	t.Helper()
	_, err := os.Stat(filepath.Join(root, "manifest.json"))
	if os.IsNotExist(err) {
		return verifyPublicCheckout(t, filepath.Join(root, name), commit)
	}
	if err != nil {
		t.Fatal(err)
	}
	before, err := readPublicFixture(root, name, commit)
	if err != nil {
		t.Fatal(err)
	}
	return func() {
		t.Helper()
		after, err := readPublicFixture(root, name, commit)
		if err != nil || !reflect.DeepEqual(before, after) {
			t.Fatalf("analysis changed project-contained dependency inputs: %v", err)
		}
	}
}

func verifyPublicCheckout(t *testing.T, directory, commit string) func() {
	t.Helper()
	git := func(args ...string) string {
		t.Helper()
		command := exec.CommandContext(t.Context(), "git", append([]string{"--no-optional-locks", "-C", directory}, args...)...)
		output, err := command.CombinedOutput()
		if err != nil {
			t.Fatalf("public checkout verification: %v %s", err, output)
		}
		return strings.TrimSpace(string(output))
	}
	check := func() {
		t.Helper()
		if git("rev-parse", "HEAD") != commit || git("status", "--porcelain=v1", "--untracked-files=all", "--ignored=matching") != "" {
			t.Fatal("public source override must be the pinned clean checkout")
		}
	}
	check()
	return check
}

func readPublicFixture(root, name, commit string) (map[string]string, error) {
	data, err := os.ReadFile(filepath.Join(root, "manifest.json"))
	if err != nil {
		return nil, err
	}
	var manifest publicFixtureManifest
	if err := json.Unmarshal(data, &manifest); err != nil {
		return nil, err
	}
	if manifest.SchemaVersion != 1 {
		return nil, fmt.Errorf("unsupported dependency fixture manifest: %d", manifest.SchemaVersion)
	}
	for _, project := range manifest.Projects {
		if project.Name == name {
			return verifyPublicFixtureFiles(root, project, commit)
		}
	}
	return nil, fmt.Errorf("dependency fixture project is not recorded: %s", name)
}

func verifyPublicFixtureFiles(root string, project publicFixtureProject, commit string) (map[string]string, error) {
	if !fs.ValidPath(project.Name) || strings.Contains(project.Name, "/") || project.Commit != commit || project.Origin == "" || len(project.Files) == 0 {
		return nil, fmt.Errorf("invalid dependency fixture provenance: %s", project.Name)
	}
	actual, err := publicFixtureFiles(filepath.Join(root, project.Name))
	if err != nil {
		return nil, err
	}
	if len(actual) != len(project.Files) {
		return nil, fmt.Errorf("dependency fixture file count changed: %s", project.Name)
	}
	for name, digest := range project.Files {
		if actual[name] != digest {
			return nil, fmt.Errorf("dependency fixture checksum changed: %s/%s", project.Name, name)
		}
	}
	return actual, nil
}

func publicFixtureFiles(root string) (map[string]string, error) {
	files := map[string]string{}
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return nil
		}
		if !entry.Type().IsRegular() {
			return fmt.Errorf("dependency fixture is not a regular file: %s", path)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		name, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		files[filepath.ToSlash(name)] = fmt.Sprintf("%x", sha256.Sum256(data))
		return nil
	})
	return files, err
}

func TestPublicDependencyFixtures(t *testing.T) {
	root := publicFixtureRoot(t)
	projects := map[string]string{}
	for _, project := range publicSourceProjects() {
		projects[project.name] = project.commit
	}
	for _, project := range additionalPublicProjects() {
		projects[project.name] = project.commit
	}
	for name, commit := range publicCompletionProjects() {
		projects[name] = commit
	}
	for name, commit := range projects {
		t.Run(name, func(t *testing.T) {
			defer verifyPublicProject(t, root, name, commit)()
		})
	}
}

func TestPublicDependencyFixtureRelocationAndIntegrity(t *testing.T) {
	const name = "junit4"
	commit := publicSourceProjects()[0].commit
	for _, test := range []struct {
		name string
		edit func(*testing.T, string)
		fail bool
	}{
		{"relocated without Git", func(*testing.T, string) {}, false},
		{"changed POM", func(t *testing.T, root string) {
			if err := os.WriteFile(filepath.Join(root, name, "pom.xml"), []byte("changed"), 0600); err != nil {
				t.Fatal(err)
			}
		}, true},
		{"missing POM", func(t *testing.T, root string) {
			if err := os.Remove(filepath.Join(root, name, "pom.xml")); err != nil {
				t.Fatal(err)
			}
		}, true},
		{"extra source file", func(t *testing.T, root string) {
			if err := os.WriteFile(filepath.Join(root, name, "Extra.java"), []byte("class Extra {}"), 0600); err != nil {
				t.Fatal(err)
			}
		}, true},
	} {
		t.Run(test.name, func(t *testing.T) {
			root := filepath.Join(t.TempDir(), "moved dependency inputs")
			if err := os.CopyFS(root, os.DirFS(publicFixtureRoot(t))); err != nil {
				t.Fatal(err)
			}
			test.edit(t, root)
			_, err := readPublicFixture(root, name, commit)
			if (err != nil) != test.fail {
				t.Fatalf("fixture validation error=%v, want failure=%v", err, test.fail)
			}
		})
	}
}
