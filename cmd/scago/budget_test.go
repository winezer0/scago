package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/winezer0/scago/inventory"
)

func TestRemoteCLIBudgetsPersistPartialKnownComponents(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/g/left/1/left-1.pom":
			fmt.Fprint(w, pom("left", "1", `<dependencies>`+dep("leaf", "1", "")+`</dependencies>`))
		case "/g/right/1/right-1.pom":
			fmt.Fprint(w, pom("right", "1", ""))
		case "/g/leaf/1/leaf-1.pom":
			fmt.Fprint(w, pom("leaf", "1", ""))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	for _, test := range []struct{ flag, limit string }{{flagMaxModels, "1"}, {flagMaxModelDepth, "1"}, {flagMaxGraphDepth, "1"}, {flagMaxNodes, "2"}, {flagMaxComponents, "2"}, {flagMaxEdges, "1"}} {
		t.Run(test.flag, func(t *testing.T) {
			root := t.TempDir()
			body := `<dependencies>` + dep("left", "1", "") + dep("right", "1", "") + `</dependencies>`
			if test.flag == flagMaxModelDepth {
				body += `<dependencyManagement><dependencies>` + dep("bom", "1", `<type>pom</type><scope>import</scope>`) + `</dependencies></dependencyManagement>`
			}
			if err := os.WriteFile(filepath.Join(root, "pom.xml"), []byte(pom("app", "1", body)), 0600); err != nil {
				t.Fatal(err)
			}
			output := filepath.Join(t.TempDir(), "partial.json")
			var stdout, stderr bytes.Buffer
			code := execute(context.Background(), []string{"-path", root, "-repo", server.URL, "-format", inventory.FormatResultJSON, "-out", output, "-" + test.flag, test.limit}, &stdout, &stderr)
			if code != exitPartial || stdout.Len() != 0 {
				t.Fatalf("exit=%d stderr=%s", code, &stderr)
			}
			data, err := os.ReadFile(output)
			if err != nil {
				t.Fatal(err)
			}
			var saved inventory.Result
			if err := json.Unmarshal(data, &saved); err != nil {
				t.Fatal(err)
			}
			known, gap := false, false
			for _, c := range saved.Document.Components {
				known = known || c.Name == "left" && c.Version == "1"
			}
			for _, d := range saved.AllDiagnostics() {
				gap = gap || d.Code == "mvn_resolution_limit" && d.CoverageImpact == inventory.CoverageIncomplete
			}
			if saved.Status != inventory.StatusPartial || !known || !gap {
				t.Fatalf("saved status/evidence: status=%s known=%v gap=%v", saved.Status, known, gap)
			}
			assertPublicAuditViews(t, saved, t.TempDir())
			stdout.Reset()
			stderr.Reset()
			code = execute(context.Background(), []string{"-path", root, "-repo", server.URL, "-" + test.flag, "-1"}, &stdout, &stderr)
			if code != exitFailure || stdout.Len() != 0 {
				t.Fatal("negative budget was accepted")
			}
		})
	}
}

func TestRemoteCLIExplorationLimitsPersistCoverage(t *testing.T) {
	root := t.TempDir()
	body := `<dependencies>` + dep("base", "1", "") + `</dependencies><profiles><profile><id>ci</id><activation><property><name>env.CI</name></property></activation><dependencies>` + dep("ci", "1", "") + `</dependencies></profile></profiles>`
	if err := os.WriteFile(filepath.Join(root, "pom.xml"), []byte(pom("app", "1", body)), 0600); err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/g/ci/1/ci-1.pom" {
			fmt.Fprint(w, pom("ci", "1", ""))
			return
		}
		fmt.Fprint(w, pom("base", "1", ""))
	}))
	defer server.Close()
	for _, test := range []struct {
		limit       string
		code, count int
	}{{"1", exitPartial, 1}, {"2", exitComplete, 2}} {
		t.Run(test.limit, func(t *testing.T) {
			result, code, stderr := runRemoteCLI(t, root, server.URL, "-"+flagMaxScenarioAttempts, "16", "-"+flagMaxCompletedScenarios, test.limit)
			if code != test.code || len(result.Document.Components) != test.count {
				t.Fatalf("exit=%d stderr=%s components=%d", code, stderr, len(result.Document.Components))
			}
			limits := result.Document.Resolution.Maven.Exploration
			if fmt.Sprint(limits.MaxCompleted) != test.limit || limits.MaxAttempts != 16 {
				t.Fatalf("persisted limits=%+v", limits)
			}
			assertPublicAuditViews(t, result, t.TempDir())
		})
	}
	for _, name := range []string{flagMaxScenarioAttempts, flagMaxCompletedScenarios} {
		_, code, _ := runRemoteCLI(t, root, server.URL, "-"+name, "-1")
		if code != exitFailure {
			t.Fatal("negative exploration limit accepted")
		}
	}
}

func TestRemoteCLIMetadataLimitsPreserveKnownVersion(t *testing.T) {
	root := t.TempDir()
	input := pom("app", "1", `<dependencies>`+dep("library", "1", "")+`</dependencies>`)
	if err := os.WriteFile(filepath.Join(root, "pom.xml"), []byte(input), 0600); err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, pom("library", "1", "")) }))
	defer server.Close()
	for _, test := range []struct{ flag, diagnostic string }{{flagMaxReadBytes, "mvn_metadata_read_limit"}, {flagMaxRetainedMetadataBytes, "mvn_metadata_retention_limit"}} {
		t.Run(test.flag, func(t *testing.T) {
			result, code, stderr := runRemoteCLI(t, root, server.URL, "-"+test.flag, fmt.Sprint(len(input)))
			if code != exitPartial || result.Status != inventory.StatusPartial || len(result.Document.Components) != 1 || result.Document.Components[0].Version != "1" {
				t.Fatalf("exit=%d stderr=%s result=%+v", code, stderr, result)
			}
			found := false
			for _, issue := range result.AllDiagnostics() {
				found = found || issue.Code == test.diagnostic && issue.CoverageImpact == inventory.CoverageIncomplete
			}
			if !found {
				t.Fatal("resource truncation reason missing from saved result")
			}
			assertPublicAuditViews(t, result, t.TempDir())
			limits := result.Document.Resolution.Maven.MetadataLimits
			if test.flag == flagMaxReadBytes && limits.MaxReadBytes != int64(len(input)) || test.flag == flagMaxRetainedMetadataBytes && limits.MaxRetainedBytes != int64(len(input)) {
				t.Fatal("effective metadata limits not persisted")
			}
			_, code, _ = runRemoteCLI(t, root, server.URL, "-"+test.flag, "-1")
			if code != exitFailure {
				t.Fatal("negative metadata limit accepted")
			}
		})
	}
}
