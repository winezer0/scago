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
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/winezer0/scago/inventory"
	"github.com/winezer0/scago/sbom"
)

// Exercise effective dependency sets through the CLI and saved Result, including
// default suppression and simultaneous activation. The scan host is not a target.
func TestCLIProfileActivationAuditMatrix(t *testing.T) {
	t.Setenv("SCAGO_PROFILE_TARGET", "enabled")
	profile := func(id, activation, body string) string {
		return "<profile><id>" + id + "</id>" + activation + body + "</profile>"
	}
	dependencies := func(name string) string {
		return "<dependencies>" + dep(name, "1", "") + "</dependencies>"
	}
	manual := profile("manual", "", dependencies("manual"))
	profiles := "<profiles>" +
		profile("fallback", "<activation><activeByDefault>true</activeByDefault></activation>", dependencies("fallback")) +
		profile("linux", "<activation><os><family>linux</family></os></activation>", "<properties><leaf.version>2</leaf.version></properties>"+dependencies("native")) +
		profile("environment", "<activation><property><name>env.SCAGO_PROFILE_TARGET</name><value>enabled</value></property></activation>", dependencies("feature")) +
		profile("modern", "<activation><jdk>[21,)</jdk></activation>", dependencies("modern")) +
		manual + "</profiles>"
	base := "<properties><leaf.version>1</leaf.version></properties><dependencies>" + dep("base", "1", "") + dep("leaf", "${leaf.version}", "") + "</dependencies>"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
		parts := strings.Split(strings.Trim(request.URL.Path, "/"), "/")
		if len(parts) != 4 || parts[0] != "g" {
			http.NotFound(w, request)
			return
		}
		switch parts[1] {
		case "base", "leaf", "fallback", "native", "feature", "manual", "modern":
			fmt.Fprint(w, pom(parts[1], parts[2], ""))
		default:
			http.NotFound(w, request)
		}
	}))
	defer server.Close()
	for _, test := range []struct {
		name, profiles, environment string
		graphs                      []string
	}{
		{"no profiles", "", `{"jdk":"17"}`, []string{"base@1,leaf@1"}},
		{"all inactive", "<profiles>" + manual + "</profiles>", `{"jdk":"17"}`, []string{"base@1,leaf@1"}},
		{"default", profiles, `{"jdk":"17","os":{"name":"Windows"},"properties":{"env.SCAGO_PROFILE_TARGET":"disabled"}}`, []string{"base@1,fallback@1,leaf@1"}},
		{"OS activation", profiles, `{"jdk":"17","os":{"name":"Linux"},"properties":{"env.SCAGO_PROFILE_TARGET":"disabled"}}`, []string{"base@1,leaf@2,native@1"}},
		{"environment activation", profiles, `{"jdk":"17","os":{"name":"Windows"},"properties":{"env.SCAGO_PROFILE_TARGET":"enabled"}}`, []string{"base@1,feature@1,leaf@1"}},
		{"simultaneous activation", profiles, `{"jdk":"17","os":{"name":"Linux"},"properties":{"env.SCAGO_PROFILE_TARGET":"enabled"}}`, []string{"base@1,feature@1,leaf@2,native@1"}},
		{"explicit activation", profiles, `{"jdk":"17","os":{"name":"Windows"},"profiles":["manual"],"properties":{"env.SCAGO_PROFILE_TARGET":"disabled"}}`, []string{"base@1,leaf@1,manual@1"}},
		{"explicit deactivation", profiles, `{"jdk":"17","os":{"name":"Linux"},"profiles":["!fallback","!linux","!environment","!modern","!manual"],"properties":{"env.SCAGO_PROFILE_TARGET":"enabled"}}`, []string{"base@1,leaf@1"}},
		{"JDK activation", profiles, `{"jdk":"21","os":{"name":"Windows"},"properties":{"env.SCAGO_PROFILE_TARGET":"disabled"}}`, []string{"base@1,leaf@1,modern@1"}},
		{"unknown environment", profiles, `{"jdk":"17","os":{"name":"Windows"}}`, []string{"base@1,fallback@1,leaf@1", "base@1,feature@1,leaf@1"}},
		{"unknown OS", profiles, `{"jdk":"17","properties":{"env.SCAGO_PROFILE_TARGET":"disabled"}}`, []string{"base@1,fallback@1,leaf@1", "base@1,leaf@2,native@1"}},
		{"unknown JDK", profiles, `{"os":{"name":"Windows"},"properties":{"env.SCAGO_PROFILE_TARGET":"disabled"}}`, []string{"base@1,fallback@1,leaf@1", "base@1,leaf@1,modern@1"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			root := t.TempDir()
			for name, content := range map[string]string{"pom.xml": pom("app", "1", base+test.profiles), "environment.json": test.environment} {
				if err := os.WriteFile(filepath.Join(root, name), []byte(content), 0600); err != nil {
					t.Fatal(err)
				}
			}
			output := filepath.Join(root, "result.json")
			var stdout, stderr bytes.Buffer
			args := []string{"-path", root, "-repo", server.URL, "-maven-environment", filepath.Join(root, "environment.json"), "-format", "scago-json", "-out", output}
			if code := execute(context.Background(), args, &stdout, &stderr); code != exitComplete || stdout.Len() != 0 {
				t.Fatalf("exit=%d stdout=%s stderr=%s", code, &stdout, &stderr)
			}
			data, err := os.ReadFile(output)
			if err != nil {
				t.Fatal(err)
			}
			var result inventory.Result
			if err := json.Unmarshal(data, &result); err != nil {
				t.Fatal(err)
			}
			if result.Status != inventory.StatusComplete || len(result.Document.Graphs) != len(test.graphs) {
				t.Fatalf("coverage=%s graphs=%d diagnostics=%+v", result.Status, len(result.Document.Graphs), result.AllDiagnostics())
			}
			identities := map[string]string{}
			var candidates []string
			for _, component := range result.Document.Components {
				identity := component.Name + "@" + component.Version
				identities[component.ID] = identity
				candidates = append(candidates, identity)
			}
			var graphs []string
			for _, graph := range result.Document.Graphs {
				var packages []string
				for _, node := range result.Document.Nodes {
					if node.GraphID == graph.ID && !node.Project {
						packages = append(packages, identities[node.ComponentID])
					}
				}
				sort.Strings(packages)
				graphs = append(graphs, strings.Join(packages, ","))
			}
			want := append([]string(nil), test.graphs...)
			sort.Strings(graphs)
			sort.Strings(want)
			if !reflect.DeepEqual(graphs, want) {
				t.Fatalf("conditional dependency sets=%v want=%v", graphs, want)
			}
			assertAuditCandidates(t, inventory.ForMatching(result.Document), candidates)
			encoded, err := sbom.MarshalCycloneDXResult(result)
			if err != nil {
				t.Fatal(err)
			}
			parsed, err := sbom.Parse(encoded, sbom.FormatCycloneDXJSON, "", 0, 0)
			if err != nil {
				t.Fatal(err)
			}
			assertAuditCandidates(t, inventory.ForMatching(parsed.Document), candidates)
		})
	}
}
