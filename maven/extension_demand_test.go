package maven

import (
	"testing"

	"github.com/winezer0/scago/inventory"
)

func TestConditionalExtensionDemandFollowsModelRole(t *testing.T) {
	for _, role := range []string{"descriptor", "bom", "project", "parent", "non-inherited"} {
		t.Run(role, func(t *testing.T) {
			inherited := ""
			if role == "non-inherited" {
				inherited = `<inherited>false</inherited>`
			}
			profile := `<profiles><profile><id>tool</id><activation><file><exists>${basedir}/tool.txt</exists></file></activation><build><plugins><plugin><groupId>fixture</groupId><artifactId>unmodelled</artifactId><version>1</version><extensions>true</extensions>` + inherited + `</plugin></plugins></build></profile></profiles>`
			body := fixtureDependencies(fixtureDependency("leaf", "1", ""))
			models := map[string]string{"leaf:1": ""}
			graphs, status := 1, inventory.StatusComplete
			switch role {
			case "descriptor":
				models["leaf:1"] = profile
			case "bom":
				body += fixtureManagement(fixtureDependency("bom", "1", `<type>pom</type><scope>import</scope>`))
				models["bom:1"] = profile
			case "project":
				body += profile
				graphs, status = 2, inventory.StatusPartial
			case "parent", "non-inherited":
				body += `<parent><groupId>fixture</groupId><artifactId>parent</artifactId><version>1</version><relativePath/></parent>`
				models["parent:1"] = profile
				if role == "parent" {
					graphs, status = 2, inventory.StatusPartial
				}
			}
			result := resolveComplex(t, map[string]string{"pom.xml": fixtureProject("app", "1", body)}, remoteModels(models), inventory.MavenEnvironment{JDK: "17"})
			if result.Status != status || len(result.Document.Graphs) != graphs {
				t.Fatalf("extension role lost: status=%s graphs=%d diagnostics=%+v", result.Status, len(result.Document.Graphs), result.AllDiagnostics())
			}
		})
	}
}

func TestDescriptorExtensionDeferralRetainsConditionalManagement(t *testing.T) {
	profile := `<profiles><profile><id>tool</id><activation><file><exists>${basedir}/tool.txt</exists></file></activation><build><plugins><plugin><groupId>fixture</groupId><artifactId>unmodelled</artifactId><version>1</version><extensions>true</extensions></plugin></plugins></build>` + fixtureManagement(fixtureDependency("leaf", "2", "")) + `</profile></profiles>`
	root := fixtureProject("app", "1", fixtureDependencies(fixtureDependency("library", "1", "")))
	models := remoteModels(map[string]string{"library:1": profile + fixtureManagement(fixtureDependency("leaf", "1", "")) + fixtureDependencies(fixtureDependency("leaf", "", "")), "leaf:1": "", "leaf:2": ""})
	result := resolveComplex(t, map[string]string{"pom.xml": root}, models, inventory.MavenEnvironment{JDK: "17"})
	if result.Status != inventory.StatusComplete || len(result.Document.Graphs) != 2 || len(resolvedVersions(result.Document, "leaf")) != 2 {
		t.Fatalf("descriptor management lost with extension: status=%s graphs=%d versions=%v diagnostics=%+v", result.Status, len(result.Document.Graphs), resolvedVersions(result.Document, "leaf"), result.AllDiagnostics())
	}
}

func TestDefaultExtensionSuppressionRemainsConditional(t *testing.T) {
	profile := `<profiles><profile><id>tool</id><activation><activeByDefault>true</activeByDefault></activation><build><plugins><plugin><groupId>fixture</groupId><artifactId>unmodelled</artifactId><version>1</version><extensions>true</extensions></plugin></plugins></build></profile><profile><id>ci</id><activation><property><name>env.CI</name></property></activation><build/></profile></profiles>`
	result := resolveComplex(t, map[string]string{"pom.xml": fixtureProject("app", "1", profile+fixtureDependencies(fixtureDependency("leaf", "1", "")))}, remoteModels(map[string]string{"leaf:1": ""}), inventory.MavenEnvironment{JDK: "17"})
	if result.Status != inventory.StatusPartial || len(result.Document.Graphs) != 2 || len(resolvedVersions(result.Document, "leaf")) != 1 {
		t.Fatalf("default extension suppressed incorrectly: status=%s graphs=%d diagnostics=%+v", result.Status, len(result.Document.Graphs), result.AllDiagnostics())
	}
}

func TestDescriptorExtensionDiagnosticsDoNotExploreProperties(t *testing.T) {
	profile := `<properties><tool.version>1</tool.version></properties><profiles><profile><id>tool</id><activation><file><exists>${basedir}/tool.txt</exists></file></activation><properties><tool.version>2</tool.version></properties></profile></profiles><build><plugins><plugin><groupId>fixture</groupId><artifactId>unmodelled</artifactId><version>${tool.version}</version><extensions>true</extensions></plugin></plugins></build>`
	for _, project := range []bool{false, true} {
		t.Run(map[bool]string{false: "descriptor diagnostic", true: "project capability"}[project], func(t *testing.T) {
			body := fixtureDependencies(fixtureDependency("leaf", "1", ""))
			models := map[string]string{"leaf:1": ""}
			graphs, status := 1, inventory.StatusComplete
			if project {
				body += profile
				graphs, status = 2, inventory.StatusPartial
			} else {
				models["leaf:1"] = profile
			}
			result := resolveComplex(t, map[string]string{"pom.xml": fixtureProject("app", "1", body)}, remoteModels(models), inventory.MavenEnvironment{JDK: "17"})
			if result.Status != status || len(result.Document.Graphs) != graphs {
				t.Fatalf("diagnostic/capability boundary lost: status=%s graphs=%d diagnostics=%+v", result.Status, len(result.Document.Graphs), result.AllDiagnostics())
			}
		})
	}
}
