package main

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/winezer0/scago/inventory"
)

type publicCommandCase struct {
	name, graalVersion string
	project            publicSourceProject
	profiles           []string
}

// Reuse immutable dependency inputs. Both modes satisfy the same explicit POM
// expectations; this is not a whole-result comparator or a second resolver.
func publicCommandCases() []publicCommandCase {
	var cases []publicCommandCase
	for _, project := range publicCommandProjects() {
		cases = append(cases, publicCommandCase{name: project.name, project: project})
	}
	for _, project := range additionalPublicProjects() {
		if project.name == "spring-cloud-openfeign" {
			cases = append(cases, publicCommandCase{name: project.name, project: publicSourceProject{
				name: project.name, commit: project.commit, version: "4.1.2", components: project.components,
				modules: []string{"spring-cloud-openfeign", "spring-cloud-openfeign-dependencies", "spring-cloud-openfeign-core", "spring-cloud-starter-openfeign", "spring-cloud-openfeign-docs"},
			}})
		}
	}
	text := publicSourceProject{name: "commons-text", commit: publicCompletionProjects()["commons-text"], version: "1.12.0", components: -1, modules: []string{"commons-text"}}
	for _, test := range []struct {
		name, version string
		profiles      []string
	}{
		{"auto-profile", "22.3.5", nil},
		{"enabled-profile", "22.3.5", []string{"java-11-up"}},
		{"disabled-profile", "22.0.0.2", []string{"!java-11-up"}},
	} {
		cases = append(cases, publicCommandCase{name: text.name + "/" + test.name, project: text, profiles: test.profiles, graalVersion: test.version})
	}
	return cases
}

func writePublicCommandEnvironment(t *testing.T, directory, name string, environment inventory.MavenEnvironment) string {
	t.Helper()
	data, err := json.Marshal(environment)
	if err != nil {
		t.Fatal(err)
	}
	filename := filepath.Join(directory, name)
	if err := os.WriteFile(filename, data, 0600); err != nil {
		t.Fatal(err)
	}
	return filename
}

func assertPublicCommandStaticTarget(t *testing.T, test publicCommandCase, source string, native inventory.Result, directory string) {
	t.Helper()
	command := native.Document.Resolution.Maven.Command
	if command.JavaVersion == "" || command.OS.Name == "" || command.OS.Arch == "" || command.OS.Version == "" {
		t.Fatal("native target facts missing; cannot assert the same static environment")
	}
	environment := writePublicCommandEnvironment(t, directory, "static-environment.json", inventory.MavenEnvironment{JDK: command.JavaVersion, OS: command.OS, Profiles: test.profiles})
	output := filepath.Join(directory, "static-result.json")
	arguments := []string{"-path", source, "-out", output, "-format", inventory.FormatResultJSON, "-maven-environment", environment, "-allow-project-repositories", "-timeout", "8m"}
	if settings := os.Getenv("SCAGO_PUBLIC_MAVEN_COMMAND_SETTINGS"); settings != "" {
		arguments = append(arguments, "-maven-settings", settings)
	}
	if repository := os.Getenv("SCAGO_MAVEN_COMMAND_ORACLE_REPOSITORY"); repository != "" {
		arguments = append(arguments, "-maven-local-repository", repository)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Minute)
	defer cancel()
	var stdout, stderr bytes.Buffer
	code := execute(ctx, arguments, &stdout, &stderr)
	if err := os.WriteFile(filepath.Join(directory, "static-stderr.log"), stderr.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(output)
	if err != nil {
		t.Fatalf("static exit=%d stderr=%s read=%v", code, &stderr, err)
	}
	var result inventory.Result
	if err := json.Unmarshal(data, &result); err != nil {
		t.Fatal(err)
	}
	if code != exitComplete || result.Status != inventory.StatusComplete || stdout.Len() != 0 || result.Document.Resolution.Maven.Mode != inventory.MavenModeStatic {
		t.Fatalf("static target exit=%d status=%s diagnostics=%+v evidence=%s", code, result.Status, result.AllDiagnostics(), directory)
	}
	assertPublicCommandCase(t, test, result)
	assertSourceGraphContexts(t, result.Document)
	auditDirectory := filepath.Join(directory, "static-audit")
	if err := os.Mkdir(auditDirectory, 0700); err != nil {
		t.Fatal(err)
	}
	assertPublicAuditViews(t, result, auditDirectory)
	t.Logf("same static target JDK=%s OS=%+v profiles=%v candidates=%d graphs=%d evidence=%s", command.JavaVersion, command.OS, test.profiles, len(inventory.ForMatching(result.Document).Components), len(result.Document.Graphs), output)
}

func assertPublicCommandCase(t *testing.T, test publicCommandCase, result inventory.Result) {
	t.Helper()
	document := inventory.ForMatching(result.Document)
	if test.project.name == "commons-text" {
		assertCommonsTextCommandProfile(t, result, test.graalVersion)
		return
	}
	if test.project.name != "spring-cloud-openfeign" {
		assertPublicNativeIdentities(t, document, test.project.name)
		if test.project.name == "httpcore" {
			module := "httpcore5-testing/pom.xml"
			requirePublicOccurrenceEdge(t, document, sourceNode(t, document, module, "httpcore5-h2", "5.2.4"), sourceNode(t, document, module, "httpcore5", "5.2.4"))
		}
		return
	}
	for _, purl := range []string{
		"pkg:maven/io.github.openfeign/feign-core@13.2.1",
		"pkg:maven/org.springframework.boot/spring-boot@3.2.6",
		"pkg:maven/io.netty/netty-resolver-dns-native-macos@4.1.110.Final?classifier=osx-x86_64",
		"pkg:maven/io.netty/netty-transport-native-epoll@4.1.110.Final?classifier=linux-x86_64",
	} {
		if !slices.ContainsFunc(document.Components, func(component inventory.Component) bool { return component.PURL == purl }) {
			t.Fatalf("BOM-selected or classifier-qualified dependency missing: %s", purl)
		}
	}
	module := "spring-cloud-starter-openfeign/pom.xml"
	core := sourceNode(t, document, module, "spring-cloud-openfeign-core", "4.1.2")
	autoconfigure := sourceNode(t, document, module, "spring-boot-autoconfigure", "3.2.6")
	boot := sourceNode(t, document, module, "spring-boot", "3.2.6")
	requirePublicOccurrenceEdge(t, document, core, autoconfigure)
	requirePublicOccurrenceEdge(t, document, autoconfigure, boot)
	starter := sourceNode(t, document, module, "spring-boot-starter", "3.2.6")
	requirePublicOccurrenceEdge(t, document, starter, boot)
	if core.Project || core.Directness != inventory.DirectnessDirect || boot.Directness != inventory.DirectnessTransitive {
		t.Fatal("mixed direct/transitive dependency roles changed")
	}
	assertOpenFeignCommandScopes(t, result)
}

func assertOpenFeignCommandScopes(t *testing.T, result inventory.Result) {
	t.Helper()
	module := "spring-cloud-openfeign-core/pom.xml"
	document := result.Document
	selected := sourceNode(t, document, module, "commons-io", "2.16.1")
	if selected.Directness != inventory.DirectnessDirect {
		t.Fatal("direct test dependency lost its selected occurrence")
	}
	requirePublicOccurrenceEdge(t, document, sourceNode(t, document, module, "commons-fileupload", "1.5"), selected)
	production, err := result.ForScope(inventory.Scope{ExcludeDev: true})
	if err != nil {
		t.Fatal(err)
	}
	for _, node := range production.Document.Nodes {
		if node.Context[inventory.ContextModule] == module && node.ComponentID == selected.ComponentID {
			t.Fatal("direct test commons-io was promoted by a compile loser path")
		}
	}
	// Another module consumes the published core without its test dependencies.
	// Its older compile commons-io remains eligible; no global identity filtering.
	sourceNode(t, production.Document, "spring-cloud-starter-openfeign/pom.xml", "commons-io", "2.11.0")
}

func assertCommonsTextCommandProfile(t *testing.T, result inventory.Result, version string) {
	t.Helper()
	document := result.Document
	js := sourceNode(t, document, "pom.xml", "js", version)
	regex := sourceNode(t, document, "pom.xml", "regex", version)
	requirePublicOccurrenceEdge(t, document, js, regex)
	for _, component := range document.Components {
		if component.Namespace == "org.graalvm.js" && component.Version != version {
			t.Fatalf("inactive GraalVM version survived selected profile: %+v", component)
		}
	}
	view, err := result.ForScope(inventory.Scope{ExcludeDev: true, ExcludeTools: true})
	if err != nil {
		t.Fatal(err)
	}
	production := inventory.ForMatching(view.Document)
	if len(production.Components) != 1 || production.Components[0].PURL != "pkg:maven/org.apache.commons/commons-lang3@3.14.0" {
		t.Fatal("profile-dependent test components leaked into production scope")
	}
}
