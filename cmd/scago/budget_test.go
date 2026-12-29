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
			stdout.Reset()
			stderr.Reset()
			code = execute(context.Background(), []string{"-path", root, "-repo", server.URL, "-" + test.flag, "-1"}, &stdout, &stderr)
			if code != exitFailure || stdout.Len() != 0 {
				t.Fatal("negative budget was accepted")
			}
		})
	}
}
