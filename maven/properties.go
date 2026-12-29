package maven

import (
	"encoding/xml"
	"maps"
	"reflect"
	"regexp"
	"strings"

	"github.com/winezer0/scago/inventory"
	"github.com/winezer0/scago/versionaudit/mavenversion"
)

const (
	maxPropertyDepth         = 64
	maxPropertySubstitutions = 1024
	maxPropertyBytes         = 1 << 20
	projectPrefix            = "project."
	pomPrefix                = "pom."
	moduleBaseDirectory      = "${basedir}"
	moduleProjectDirectory   = "${project.basedir}"
	modulePOMDirectory       = "${pom.basedir}"
	propertiesSection        = "properties/"
	profilesSection          = "profiles/"
	userPropertyPrefix       = "maven/properties/"
	fieldGroup               = "groupId"
	fieldArtifact            = "artifactId"
	fieldVersion             = "version"
	fieldType                = "type"
	fieldClassifier          = "classifier"
	fieldScope               = "scope"
	fieldOptional            = "optional"
	fieldSystemPath          = "systemPath"
	fieldExclusions          = "exclusions"
)

var propertyPattern = regexp.MustCompile(`\$\{[^{}]+\}`)

type modelProperty struct {
	value       string
	evidence    inventory.Reference
	support     []inventory.Reference
	conditional *mavenversion.ConditionalProperty[*modelProperty]
	evaluate    func() *modelProperty
}

type interpolation struct {
	evidence         []inventory.Reference
	visiting         map[string]bool
	remaining, bytes int
	observeOnly      bool
}

func propertyMap(element *Element, reference inventory.Reference) map[string]*modelProperty {
	result := map[string]*modelProperty{}
	if element == nil {
		return result
	}
	reader := xml.NewDecoder(strings.NewReader("<properties>" + element.Content + "</properties>"))
	if _, err := reader.Token(); err != nil {
		return result
	}
	for {
		token, err := reader.Token()
		if err != nil {
			return result
		}
		start, ok := token.(xml.StartElement)
		if !ok {
			continue
		}
		var field Field
		if field.UnmarshalXML(reader, start) != nil {
			continue
		}
		proof := reference
		proof.NodeID = strings.TrimSuffix(reference.NodeID, "/")
		if proof.NodeID != "" {
			proof.NodeID += "/"
		}
		proof.NodeID += propertiesSection + start.Name.Local
		result[start.Name.Local] = &modelProperty{value: text(field), evidence: proof}
	}
}

func (m *effectiveModel) expand(value string) string {
	resolved, _ := m.expandWithEvidence(value)
	return resolved
}

func (m *effectiveModel) expandWithEvidence(value string) (string, []inventory.Reference) {
	return m.interpolateValue(value, false)
}

func (m *effectiveModel) interpolateValue(value string, observe bool) (string, []inventory.Reference) {
	state := interpolation{visiting: map[string]bool{}, remaining: maxPropertySubstitutions, bytes: maxPropertyBytes, observeOnly: observe}
	resolved := m.interpolate(value, &state)
	return resolved, state.evidence
}

// observe preserves unresolved expressions instead of exploring conditions for
// informational descriptor diagnostics. It cannot invoke lifecycle evaluators.
func (m *effectiveModel) observe(value string) string {
	resolved, _ := m.interpolateValue(value, true)
	return resolved
}

// modulePath interprets basedir relative to the declaring POM, never the host
// process. Both ownership discovery and active reactor traversal use this rule.
func modulePath(model *effectiveModel, module Field) (string, bool) {
	value := model.expand(text(module))
	value = strings.NewReplacer(moduleBaseDirectory, ".", moduleProjectDirectory, ".", modulePOMDirectory, ".").Replace(value)
	if strings.Contains(value, "${") || strings.HasPrefix(value, "/") || strings.HasPrefix(value, "\\") {
		return "", false
	}
	return relativePOM(model.filename, value)
}

func (m *effectiveModel) interpolate(value string, state *interpolation) string {
	if len(value) > maxPropertyBytes {
		return value
	}
	return propertyPattern.ReplaceAllStringFunc(value, func(expression string) string {
		key := expression[2 : len(expression)-1]
		if state.visiting[key] || len(state.visiting) >= maxPropertyDepth || state.remaining <= 0 {
			return expression
		}
		property, known := m.properties[key].readForInterpolation(state.observeOnly)
		if !known {
			return expression
		}
		if property == nil {
			property, known = m.systemProperties[key].readForInterpolation(state.observeOnly)
		}
		if property == nil || !known {
			return expression
		}
		state.remaining--
		state.visiting[key] = true
		resolved := m.interpolate(property.value, state)
		delete(state.visiting, key)
		if len(resolved) > state.bytes {
			return expression
		}
		state.bytes -= len(resolved)
		if property.evidence != (inventory.Reference{}) {
			state.evidence = appendReferences(state.evidence, []inventory.Reference{property.evidence})
		}
		state.evidence = appendReferences(state.evidence, property.support)
		return resolved
	})
}

func (p *modelProperty) readForInterpolation(observeOnly bool) (*modelProperty, bool) {
	if !observeOnly {
		return p.read(), true
	}
	for p != nil {
		if p.evaluate != nil {
			return nil, false
		}
		if p.conditional == nil {
			return p, true
		}
		value, known := observeConditionalProperty(p.conditional)
		if !known {
			return nil, false
		}
		p = value
	}
	return nil, true
}

func observeConditionalProperty(gate *mavenversion.ConditionalProperty[*modelProperty]) (*modelProperty, bool) {
	for gate != nil {
		active, known := profileGateState(gate)
		if !known {
			return nil, false
		}
		if active {
			return gate.Value, true
		}
		if gate.Earlier == nil {
			return gate.Fallback, true
		}
		gate = gate.Earlier
	}
	return nil, true
}

func (p *modelProperty) read() *modelProperty {
	for p != nil {
		switch {
		case p.conditional != nil:
			p = p.conditional.Read()
		case p.evaluate != nil:
			p = p.evaluate()
		default:
			return p
		}
	}
	return nil
}

func (m *effectiveModel) builtinProperties(parent Artifact) {
	values := map[string]string{"groupId": m.artifact.Group, "artifactId": m.artifact.Name, "version": m.artifact.Version,
		"parent.groupId": parent.Group, "parent.artifactId": parent.Name, "parent.version": parent.Version}
	for key, value := range values {
		reference := m.reference
		reference.NodeID = strings.ReplaceAll(key, ".", "/")
		m.properties[projectPrefix+key] = &modelProperty{value: value, evidence: reference}
		m.properties[pomPrefix+key] = m.properties[projectPrefix+key]
	}
}

func (m *effectiveModel) expandDependency(declaration modelDependency) modelDependency {
	return m.expandDependencyFields(declaration, true)
}

func (m *effectiveModel) expandDependencyFields(declaration modelDependency, includeVersion bool) modelDependency {
	mode := dependencyAllFields
	if !includeVersion {
		mode = dependencyManagementFields
	}
	return m.interpolateDependency(declaration, mode, false)
}

type dependencyInterpolation uint8

const (
	dependencyAllFields dependencyInterpolation = iota
	dependencyIdentityFields
	dependencyManagementFields
)

func identityField(key string) bool {
	return key == fieldGroup || key == fieldArtifact || key == fieldType || key == fieldClassifier
}

func (m *effectiveModel) interpolateDependency(declaration modelDependency, mode dependencyInterpolation, observe bool) modelDependency {
	dep := declaration
	for _, field := range []struct {
		key   string
		value *Field
	}{
		{fieldGroup, &dep.value.GroupID}, {fieldArtifact, &dep.value.ArtifactID}, {fieldVersion, &dep.value.Version},
		{fieldType, &dep.value.Type}, {fieldClassifier, &dep.value.Classifier}, {fieldScope, &dep.value.Scope},
		{fieldOptional, &dep.value.Optional}, {fieldSystemPath, &dep.value.SystemPath},
	} {
		if field.key == fieldVersion && (mode != dependencyAllFields || dep.managedVersion != nil) || mode == dependencyIdentityFields && !identityField(field.key) {
			continue
		}
		resolved, evidence := m.interpolateValue(text(*field.value), observe || mode == dependencyManagementFields && identityField(field.key))
		field.value.Value = resolved
		dep = dep.addPropertyEvidence(field.key, evidence)
	}
	if mode == dependencyIdentityFields {
		return dep
	}
	dep.value.Exclusions = append([]Coordinate(nil), declaration.value.Exclusions...)
	for i := range dep.value.Exclusions {
		for _, value := range []*Field{&dep.value.Exclusions[i].GroupID, &dep.value.Exclusions[i].ArtifactID} {
			resolved, evidence := m.interpolateValue(text(*value), observe)
			value.Value = resolved
			dep = dep.addPropertyEvidence(fieldExclusions, evidence)
		}
	}
	return dep
}

func appendReferences(existing, incoming []inventory.Reference) []inventory.Reference {
	if len(existing)+len(incoming) == 0 {
		return nil
	}
	result := make([]inventory.Reference, len(existing), len(existing)+len(incoming))
	copy(result, existing)
	return appendReferenceValues(result, incoming)
}

// appendReferenceValues extends an exclusively owned construction buffer.
// It never changes an existing element or the referenced source locations.
func appendReferenceValues(result, incoming []inventory.Reference) []inventory.Reference {
	for _, reference := range incoming {
		found := false
		for _, previous := range result {
			if sameReference(previous, reference) {
				found = true
				break
			}
		}
		if !found {
			result = append(result, reference)
		}
	}
	return result
}

// Reference's scalar fields are comparable. Keep the existing value-based
// location equality without boxing two complete references for every comparison.
func sameReference(left, right inventory.Reference) bool {
	if left == right {
		return true
	}
	leftLocation, rightLocation := left.Location, right.Location
	left.Location, right.Location = nil, nil
	return left == right && reflect.DeepEqual(leftLocation, rightLocation)
}

func (dep modelDependency) replacePropertyEvidence(field string, evidence []inventory.Reference) modelDependency {
	dep.propertyEvidence = maps.Clone(dep.propertyEvidence)
	if dep.propertyEvidence == nil {
		dep.propertyEvidence = map[string][]inventory.Reference{}
	}
	dep.propertyEvidence[field] = append([]inventory.Reference(nil), evidence...)
	return dep
}

func (dep modelDependency) addPropertyEvidence(field string, evidence []inventory.Reference) modelDependency {
	if len(evidence) == 0 {
		return dep
	}
	return dep.replacePropertyEvidence(field, appendReferences(dep.propertyEvidence[field], evidence))
}

func (dep modelDependency) dependencyEvidence() []inventory.Reference {
	fields := [...]string{fieldGroup, fieldArtifact, fieldVersion, fieldType, fieldClassifier, fieldScope, fieldOptional, fieldSystemPath, fieldExclusions}
	capacity := 1 + len(dep.typeEvidence)
	for _, field := range fields {
		capacity += len(dep.propertyEvidence[field])
	}
	evidence := make([]inventory.Reference, 1, capacity)
	evidence[0] = dep.reference
	evidence = appendReferenceValues(evidence, dep.typeEvidence)
	for _, field := range fields {
		evidence = appendReferenceValues(evidence, dep.propertyEvidence[field])
	}
	return evidence
}
