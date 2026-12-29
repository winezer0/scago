package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/winezer0/scago/inventory"
	"github.com/winezer0/scago/sbom"
)

func TestPublicTargetEnvironmentProjects(t *testing.T) {
	root := os.Getenv("SCAGO_PUBLIC_MAVEN_SOURCES")
	if root == "" {
		t.Skip("set SCAGO_PUBLIC_MAVEN_SOURCES to the pinned checkout directory")
	}
	projects := map[string]string{}
	for _, p := range publicSourceProjects() {
		projects[p.name] = p.commit
	}
	for _, p := range additionalPublicProjects() {
		projects[p.name] = p.commit
	}
	testPublicTargetEnvironments(t, root, projects, []string{"junit4", "commons-lang", "httpcore", "guava", "gson", "jackson-databind", "commons-collections", "netty-tcnative", "spring-cloud-openfeign"})
}

func testPublicTargetEnvironments(t *testing.T, root string, projects map[string]string, names []string) {
	t.Helper()
	repository := os.Getenv("SCAGO_PUBLIC_MAVEN_REPO")
	if repository == "" {
		repository = centralURL
	}
	for _, name := range names {
		t.Run(name, func(t *testing.T) {
			checkout := filepath.Join(root, name)
			git := func(args ...string) string {
				t.Helper()
				out, err := exec.Command("git", append([]string{"-C", checkout}, args...)...).CombinedOutput()
				if err != nil {
					t.Fatalf("source verification: %v %s", err, out)
				}
				return strings.TrimSpace(string(out))
			}
			if git("rev-parse", "HEAD") != projects[name] || git("status", "--porcelain=v1", "--untracked-files=all", "--ignored=matching") != "" {
				t.Fatal("source is not the pinned clean checkout")
			}
			var known inventory.Document
			for _, target := range []struct{ name, body string }{
				{"explicit", `{"jdk":"17","jvm_bitness":64,"os":{"name":"Linux","arch":"amd64"},"linux_release":{"id":"ubuntu","version_id":"22.04","id_like":["debian"]}}`},
				{"unknown", `{}`},
			} {
				t.Run(target.name, func(t *testing.T) {
					ctx, cancel := context.WithTimeout(context.Background(), 8*time.Minute)
					defer cancel()
					temp := publicTargetEvidence(t, checkout)
					environment, output := filepath.Join(temp, "environment.json"), filepath.Join(temp, "result.json")
					if err := os.WriteFile(environment, []byte(target.body), 0600); err != nil {
						t.Fatal(err)
					}
					var stdout, stderr bytes.Buffer
					args := []string{"-path", checkout, "-repo", repository, "-maven-environment", environment, "-format", "scago-json", "-out", output, "-timeout", "8m"}
					code := execute(ctx, args, &stdout, &stderr)
					record, err := json.MarshalIndent(map[string]any{"args": args, "exit_code": code, "stdout": stdout.String(), "stderr": stderr.String(), "commit": projects[name]}, "", "  ")
					if err != nil {
						t.Fatal(err)
					}
					if err := os.WriteFile(filepath.Join(temp, "execution.json"), record, 0600); err != nil {
						t.Fatal(err)
					}
					data, err := os.ReadFile(output)
					if err != nil {
						t.Fatalf("exit=%d stderr=%s read=%v", code, &stderr, err)
					}
					var result inventory.Result
					if err := json.Unmarshal(data, &result); err != nil {
						t.Fatal(err)
					}
					if code != exitComplete && code != exitPartial || stdout.Len() != 0 {
						t.Fatalf("exit=%d stderr=%s", code, &stderr)
					}
					if target.name == "explicit" && result.Status != inventory.StatusComplete {
						t.Fatalf("explicit target incomplete: %+v", result.AllDiagnostics())
					}
					gap := false
					for _, issue := range result.AllDiagnostics() {
						gap = gap || issue.Incomplete()
					}
					if (result.Status == inventory.StatusPartial) != gap {
						t.Fatalf("dishonest status=%s gaps=%v", result.Status, gap)
					}
					assertSourceGraphContexts(t, result.Document)
					assertPublicCompletionGraph(t, name, result)
					matching := inventory.ForMatching(result.Document)
					if target.name == "explicit" {
						known = matching
					} else {
						facts := result.Document.Resolution.Maven.Environment
						if facts.JVMBitness != 0 || facts.OS.Name != "" || facts.JDK != "" || facts.LinuxRelease != nil {
							t.Fatal("unknown target replaced with host facts")
						}
						assertUnknownTargetRetainsCandidates(t, known, result.Document)
					}
					encoded, err := sbom.MarshalCycloneDXResult(result)
					if err != nil {
						t.Fatal(err)
					}
					if err := os.WriteFile(filepath.Join(temp, "cyclonedx.json"), encoded, 0600); err != nil {
						t.Fatal(err)
					}
					parsed, err := sbom.Parse(encoded, sbom.FormatCycloneDXJSON, "", 0, 0)
					if err != nil {
						t.Fatal(err)
					}
					before, after := map[string]bool{}, map[string]bool{}
					for _, c := range matching.Components {
						before[c.PURL] = true
					}
					for _, c := range inventory.ForMatching(parsed.Document).Components {
						after[c.PURL] = true
					}
					if len(before) != len(after) {
						t.Fatalf("standard export candidate count changed: before=%d after=%d", len(before), len(after))
					}
					for purl := range before {
						if !after[purl] {
							t.Fatalf("standard export lost %s", purl)
						}
					}
					t.Logf("status=%s components=%d candidates=%d graphs=%d nodes=%d relations=%d", result.Status, len(result.Document.Components), len(matching.Components), len(result.Document.Graphs), len(result.Document.Nodes), len(result.Document.Relations))
				})
			}
			if git("status", "--porcelain=v1", "--untracked-files=all", "--ignored=matching") != "" {
				t.Fatal("analysis changed source checkout")
			}
		})
	}
}

func assertUnknownTargetRetainsCandidates(t *testing.T, known, unknown inventory.Document) {
	t.Helper()
	for _, candidate := range known.Components {
		found := false
		for _, possible := range unknown.Components {
			if possible.PURL == candidate.PURL || !inventory.IdentityComplete(possible) && possible.Name == candidate.Name && possible.Namespace == candidate.Namespace && (possible.Version == "" || possible.Version == candidate.Version) {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("unknown target lost explicit candidate %s", candidate.PURL)
		}
	}
}

// Evidence is opt-in, outside the source tree, and never overwrites an earlier run.
func publicTargetEvidence(t *testing.T, sources string) string {
	t.Helper()
	root := os.Getenv("SCAGO_PUBLIC_MAVEN_EVIDENCE")
	if root == "" {
		return t.TempDir()
	}
	directory, err := createPublicEvidence(root, sources, strings.ReplaceAll(t.Name(), "/", "_"))
	if err != nil {
		t.Fatal(err)
	}
	return directory
}

func createPublicEvidence(root, sources, name string) (string, error) {
	root, err := filepath.Abs(root)
	if err != nil {
		return "", err
	}
	sources, err = filepath.Abs(sources)
	if err != nil {
		return "", err
	}
	relative, err := filepath.Rel(sources, root)
	if err != nil {
		return "", err
	}
	if relative == "." || relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("evidence directory must be outside source checkouts")
	}
	if err := os.MkdirAll(root, 0700); err != nil {
		return "", err
	}
	directory := filepath.Join(root, name)
	if err := os.Mkdir(directory, 0700); err != nil {
		return "", err
	}
	return directory, nil
}

func TestPublicEvidencePreservesEarlierRunsAndSource(t *testing.T) {
	root := t.TempDir()
	sources := filepath.Join(root, "sources")
	for _, test := range []struct {
		name, path string
		fail       bool
	}{
		{"source root", sources, true},
		{"source child", filepath.Join(sources, "output"), true},
		{"external", filepath.Join(root, "evidence"), false},
		{"existing run", filepath.Join(root, "evidence"), true},
	} {
		t.Run(test.name, func(t *testing.T) {
			_, err := createPublicEvidence(test.path, sources, "run")
			if (err != nil) != test.fail {
				t.Fatalf("directory error: %v", err)
			}
		})
	}
	if _, err := os.Stat(sources); !os.IsNotExist(err) {
		t.Fatal("evidence touched sources", err)
	}
}
