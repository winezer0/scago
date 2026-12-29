package maven

import "github.com/winezer0/scago/inventory"

const (
	typeBundle                 = "bundle"
	typeEJB                    = "ejb"
	typeMavenPlugin            = "maven-plugin"
	typePOM                    = "pom"
	typeWar                    = "war"
	typeEar                    = "ear"
	typeRar                    = "rar"
	contextDeclaredType        = "maven_declared_type"
	contextDeclaredClassifier  = "maven_declared_classifier"
	contextArtifactExtension   = "maven_artifact_extension"
	contextPackaging           = "maven_packaging"
	diagnosticUnknownPackaging = "mvn_packaging_unknown"
	unknownPackagingMessage    = "Maven project packaging has no supported lifecycle/artifact handler; dependencies are retained with incomplete coverage."
)

// Model management keys use the declared type; resolver conflict identities use
// the artifact extension and classifier. Convert only after management injection.
type artifactType struct {
	extension, classifier string
	evidence              []inventory.Reference
}

func builtinArtifactType(name string) artifactType {
	switch name {
	case "", typeJar, typeEJB, typeMavenPlugin:
		return artifactType{extension: typeJar}
	case typeTestJar:
		return artifactType{extension: typeJar, classifier: classifierTests}
	case typeJavaSource:
		return artifactType{extension: typeJar, classifier: classifierSources}
	case typeJavadoc:
		return artifactType{extension: typeJar, classifier: classifierJavadoc}
	case typeEJBClient:
		return artifactType{extension: typeJar, classifier: classifierClient}
	default:
		return artifactType{extension: name}
	}
}

func (m *moduleContext) artifactDependency(dep Dependency) (Dependency, []inventory.Reference) {
	typeName := text(dep.Type)
	handler, exists := m.artifactTypes[typeName]
	if !exists {
		handler = builtinArtifactType(typeName)
	}
	dep = artifactDefaults(dep)
	dep.Type.Value = handler.extension
	if text(dep.Classifier) == "" {
		dep.Classifier.Value = handler.classifier
	}
	return dep, handler.evidence
}

func (m *moduleContext) supportedPackaging() bool {
	switch m.model.packaging {
	case "", typeJar, typePOM, typeWar, typeEar, typeRar, typeEJB, typeMavenPlugin:
		return true
	default:
		_, exists := m.artifactTypes[m.model.packaging]
		return exists
	}
}

func (m *moduleContext) artifactManagement() map[string]modelDependency {
	result := map[string]modelDependency{}
	m.managementOrder = nil
	m.conditionalManagement = false
	for _, key := range m.model.managementOrder {
		dep := m.model.management[key].dependency()
		dep.value, dep.typeEvidence = m.artifactDependency(dep.value)
		variant := managementStorageKey(dep.value, dep.managedKey != nil, len(m.managementOrder))
		if previous, exists := result[variant]; exists {
			result[variant] = mergeArtifactManagement(previous, dep)
			continue
		}
		result[variant] = dep
		m.managementOrder = append(m.managementOrder, variant)
		m.conditionalManagement = m.conditionalManagement || dep.managedKey != nil
	}
	return result
}

func mergeArtifactManagement(previous, dep modelDependency) modelDependency {
	previous = previous.resolveManagedVersion()
	dep = dep.resolveManagedVersion()
	merged := mergeDependency(previous, dep, false)
	additional := dep.reference
	// Resolver aliases select the first nonempty version/scope and union
	// exclusions, while model injection still uses the declared type.
	if text(previous.value.Version) == "" && text(dep.value.Version) != "" {
		merged.reference = dep.reference
		additional = previous.reference
	}
	merged.management = append(append([]inventory.Reference(nil), previous.management...), additional)
	return merged
}

func dependencyTypeContext(dep modelDependency) map[string]string {
	if dep.rawType == "" && dep.rawClassifier == "" {
		return nil
	}
	return map[string]string{contextDeclaredType: dep.rawType, contextDeclaredClassifier: dep.rawClassifier, contextArtifactExtension: text(dep.value.Type)}
}
