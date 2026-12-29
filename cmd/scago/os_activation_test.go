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

func TestCLIUnverifiedOSActivationPersistsConditionalGraphs(t *testing.T) {
	extension := `<build><extensions><extension><groupId>kr.motd.maven</groupId><artifactId>os-maven-plugin</artifactId><version>1.7.1</version></extension></extensions></build>`
	profiles := `<profiles><profile><id>present</id><activation><property><name>os.detected.bitness</name></property></activation><dependencies>` + dep("present", "1", "") + `</dependencies></profile><profile><id>absent</id><activation><property><name>!os.detected.bitness</name></property></activation><dependencies>` + dep("absent", "1", "") + `</dependencies></profile></profiles>`
	models := map[string]string{"/g/library/1/library-1.pom": pom("library", "1", `<packaging>pom</packaging>`+profiles), "/g/present/1/present-1.pom": pom("present", "1", ""), "/g/absent/1/absent-1.pom": pom("absent", "1", "")}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
		if body, exists := models[request.URL.Path]; exists {
			fmt.Fprint(w, body)
			return
		}
		http.NotFound(w, request)
	}))
	defer server.Close()
	for _, test := range []struct {
		name, extension, environment string
		graphs, components, exit     int
	}{
		{"unknown extension effect", extension, `{"jdk":"17"}`, 2, 3, exitPartial},
		{"explicit property", extension, `{"jdk":"17","properties":{"os.detected.bitness":"64"}}`, 1, 2, exitPartial},
		{"no extension", "", `{"jdk":"17"}`, 1, 2, exitComplete},
	} {
		t.Run(test.name, func(t *testing.T) {
			root := t.TempDir()
			for name, content := range map[string]string{"pom.xml": pom("app", "1", test.extension+`<dependencyManagement><dependencies>`+dep("library", "1", `<type>pom</type><scope>import</scope>`)+`</dependencies></dependencyManagement><dependencies>`+dep("library", "1", "")+`</dependencies>`), "environment.json": test.environment} {
				if err := os.WriteFile(filepath.Join(root, name), []byte(content), 0600); err != nil {
					t.Fatal(err)
				}
			}
			output := filepath.Join(root, "result.json")
			var stdout, stderr bytes.Buffer
			code := execute(context.Background(), []string{"-path", filepath.Join(root, "pom.xml"), "-repo", server.URL, "-maven-environment", filepath.Join(root, "environment.json"), "-format", inventory.FormatResultJSON, "-out", output}, &stdout, &stderr)
			if code != test.exit || stdout.Len() != 0 {
				t.Fatalf("CLI lost partial output: exit=%d stderr=%s", code, stderr.String())
			}
			data, err := os.ReadFile(output)
			if err != nil {
				t.Fatal(err)
			}
			var result inventory.Result
			if err := json.Unmarshal(data, &result); err != nil {
				t.Fatal(err)
			}
			if len(result.Document.Graphs) != test.graphs || len(result.Document.Components) != test.components || (result.Status == inventory.StatusPartial) != (code == exitPartial) {
				t.Fatalf("saved coverage/graphs differ: %+v", result)
			}
			members := map[string]map[string]bool{}
			for _, node := range result.Document.Nodes {
				if members[node.GraphID] == nil {
					members[node.GraphID] = map[string]bool{}
				}
				members[node.GraphID][node.ComponentID] = true
			}
			present, absent := false, false
			for _, graph := range result.Document.Graphs {
				p, a := false, false
				for _, component := range result.Document.Components {
					p = p || component.Name == "present" && members[graph.ID][component.ID]
					a = a || component.Name == "absent" && members[graph.ID][component.ID]
				}
				if p == a || test.graphs > 1 && graph.Scenario == "" {
					t.Fatalf("conditional branches were merged or lost: %+v", graph)
				}
				present, absent = present || p, absent || a
			}
			if test.graphs == 2 && (!present || !absent) {
				t.Fatal("possible property presence was discarded")
			}
			view, err := result.ForScope(inventory.Scope{DirectOnly: true})
			if err != nil || view.Status != result.Status {
				t.Fatalf("scope changed session coverage: %v %+v", err, view)
			}
		})
	}
}
