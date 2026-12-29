package maven

import (
	"github.com/winezer0/scago/inventory"
	"strings"
)

const (
	scopeCompile          = "compile"
	scopeRuntime          = "runtime"
	scopeProvided         = "provided"
	scopeTest             = "test"
	scopeSystem           = "system"
	scopeImport           = "import"
	typeJar               = "jar"
	typeTestJar           = "test-jar"
	typeJavaSource        = "java-source"
	typeJavadoc           = "javadoc"
	typeEJBClient         = "ejb-client"
	classifierTests       = "tests"
	classifierSources     = "sources"
	classifierJavadoc     = "javadoc"
	classifierClient      = "client"
	reasonExcluded        = "excluded_by_path"
	reasonScope           = "non_transitive_scope"
	reasonDependencyCycle = "dependency_cycle"
)

func artifactDefaults(dependency Dependency) Dependency {
	if text(dependency.Type) == "" {
		dependency.Type.Value = typeJar
	}
	if text(dependency.Classifier) != "" {
		return dependency
	}
	switch text(dependency.Type) {
	case typeTestJar:
		dependency.Classifier.Value = classifierTests
	case typeJavaSource:
		dependency.Classifier.Value = classifierSources
	case typeJavadoc:
		dependency.Classifier.Value = classifierJavadoc
	case typeEJBClient:
		dependency.Classifier.Value = classifierClient
	}
	return dependency
}

func dependencyKey(dependency Dependency) string {
	dependency = artifactDefaults(dependency)
	return strings.Join([]string{text(dependency.GroupID), text(dependency.ArtifactID), text(dependency.Type), text(dependency.Classifier)}, ":")
}

func dependencyArtifact(dependency Dependency) Artifact {
	dependency = artifactDefaults(dependency)
	return Artifact{Group: text(dependency.GroupID), Name: text(dependency.ArtifactID), Version: text(dependency.Version), Type: text(dependency.Type), Classifier: text(dependency.Classifier)}
}

func effectiveScope(declared string) string {
	if declared == "" {
		return scopeCompile
	}
	return declared
}

func deriveScope(parent, declared string) string {
	if parent == scopeSystem {
		return ""
	}
	switch parent {
	case scopeRuntime, scopeProvided, scopeTest:
		return parent
	}
	return effectiveScope(declared)
}

func scopeRank(scope string) int {
	switch scope {
	case scopeCompile:
		return 4
	case scopeRuntime:
		return 3
	case scopeProvided:
		return 2
	case scopeTest:
		return 1
	case scopeSystem:
		return 1
	}
	return 0
}

func transitiveReason(dep Dependency) string {
	if text(dep.Optional) == "true" {
		return inventory.ReasonExternalOptional
	}
	switch text(dep.Scope) {
	case scopeProvided, scopeTest, scopeSystem, scopeImport:
		return reasonScope
	}
	return ""
}

func excluded(exclusions []Coordinate, artifact Artifact) bool {
	for _, exclusion := range exclusions {
		group, name := text(exclusion.GroupID), text(exclusion.ArtifactID)
		if (group == "*" || group == artifact.Group) && (name == "*" || name == artifact.Name) {
			return true
		}
	}
	return false
}
