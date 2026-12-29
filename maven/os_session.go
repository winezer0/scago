package maven

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/winezer0/scago/inventory"
)

const (
	diagnosticOSPropertyUnknown = "mvn_os_property_unknown"
	osPropertyUnknownMessage    = "Verified OS extension cannot determine dependency property %s from the explicit target facts; this dependency remains incomplete."
	osConfigurationPrefix       = "maven/os/"
	osModelVersionMessage       = "Maven validates dependency versions before afterProjectsRead; this unresolved version would reject the source model. Audit recovery retains the dependency without claiming complete coverage."
	diagnosticOSDetectionFailed = "mvn_os_detection_failed"
	osDetectionFailedMessage    = "Reviewed OS extension rejects the explicit target OS or architecture before repository-property injection. Audit recovery retains known dependencies; detected property presence remains unknown."
)

// osSession owns only the reviewed afterProjectsRead dictionary. Missing JVM
// bitness and Linux release facts stay unknown, rather than using host guesses.
type osSession struct {
	properties  map[string]*modelProperty
	evidence    []inventory.Reference
	release     *inventory.MavenLinuxRelease
	targetOS    string
	presence    propertyState
	diagnostics []inventory.Diagnostic
}

func (r *resolution) prepareOSSession(models []*effectiveModel, participants []sessionExtension) *osSession {
	s := &osSession{properties: map[string]*modelProperty{}}
	for _, participant := range participants {
		s.evidence = appendReferences(s.evidence, participant.diagnostic.Evidence)
	}
	os := r.options.Environment.OS
	name, arch := detectedOS(os.Name), detectedArch(os.Arch)
	s.targetOS = name
	if os.Name != "" && name == "" || os.Arch != "" && arch == "" {
		// This reviewed detector rejects unrecognized explicit target facts
		// before injection. An empty dictionary is not evidence of presence.
		issue := diagnostic(diagnosticOSDetectionFailed, osDetectionFailedMessage, r.options.Path)
		issue.Evidence = appendReferences(s.evidence, []inventory.Reference{r.osConfigurationReference("")})
		s.diagnostics = append(s.diagnostics, issue)
		return s
	}
	s.presence = propertyPresent
	if name == osLinux {
		s.release = r.options.Environment.LinuxRelease
	}
	if bitness := r.options.Environment.JVMBitness; bitness != 0 {
		s.properties[osDetectedBitness] = &modelProperty{value: strconv.Itoa(bitness), evidence: r.osConfigurationReference(osDetectedBitness), support: s.evidence}
	}
	s.addReleaseProperties(r)
	values := map[string]string{osDetectedName: name, osDetectedArch: arch}
	for key, value := range values {
		if value == "" {
			continue
		}
		ref := r.osConfigurationReference(key)
		s.properties[key] = &modelProperty{value: value, evidence: ref, support: s.evidence}
	}
	if name != "" && arch != "" {
		ref := r.osConfigurationReference("")
		classifier := &modelProperty{value: name + "-" + arch, evidence: ref, support: s.evidence}
		s.properties[osDetectedClassifier] = &modelProperty{evaluate: func() *modelProperty {
			value := *classifier
			if name == osLinux {
				likes, evidence := r.osClassifierLikes(models)
				suffix, known := s.classifierLike(likes)
				if !known {
					return nil
				}
				value.value += suffix
				value.support = appendReferences(value.support, evidence)
			}
			return &value
		}}
	}
	return s
}

func (r *resolution) osConfigurationReference(name string) inventory.Reference {
	ref := sourceReference(inventory.FlagMavenEnvironment, r.options.Origin.ConfigFingerprint, r.options.Origin)
	ref.Kind = inventory.EvidenceConfiguration
	ref.NodeID = strings.TrimSuffix(osConfigurationPrefix+strings.TrimPrefix(name, osDetectedPrefix), "/")
	return ref
}

// activationProperty describes only this reviewed repository-session effect.
// Successful detection supplies name/arch/bitness/classifier. A failed detector
// cannot establish their presence; Linux release also depends on target files.
func (s *osSession) activationProperty(name string) propertyFact {
	if property := s.properties[name].read(); property != nil {
		return propertyFact{state: propertyKnown, value: property.value}
	}
	switch name {
	case osDetectedName, osDetectedArch, osDetectedBitness, osDetectedClassifier:
		return propertyFact{state: s.presence}
	case osDetectedRelease, osDetectedReleaseVersion:
		if s.presence == propertyPresent && s.targetOS == osLinux && s.release != nil {
			return s.releaseProperty(name)
		}
		if s.presence == propertyUnknown || s.targetOS == "" || s.targetOS == osLinux {
			return propertyFact{state: propertyUnknown}
		}
	default:
		if strings.HasPrefix(name, osDetectedReleaseLikePrefix) && s.presence == propertyPresent && s.targetOS == osLinux && s.release != nil {
			return s.releaseProperty(name)
		}
		if strings.HasPrefix(name, osDetectedReleaseLikePrefix) && (s.presence == propertyUnknown || s.targetOS == "" || s.targetOS == osLinux) {
			return propertyFact{state: propertyUnknown}
		}
	}
	return propertyFact{state: propertyAbsent}
}

// Read conditional project properties only when the dependency dictionary is
// consumed. Build-only configuration must not create speculative branches.
func (r *resolution) osClassifierLikes(models []*effectiveModel) (string, []inventory.Reference) {
	if len(models) == 0 {
		return r.options.Environment.Properties[osClassifierWithLikes], nil
	}
	model := *models[0]
	model.properties = cloneProperties(model.properties)
	// DetectExtension.getClassifierWithLikes overlays current project properties
	// on user properties, unlike ordinary Maven dependency interpolation.
	if project := model.projectProperties[osClassifierWithLikes].read(); project != nil {
		model.properties[osClassifierWithLikes] = project
	}
	likes, evidence := model.expandWithEvidence("${" + osClassifierWithLikes + "}")
	if likes == "${"+osClassifierWithLikes+"}" {
		return "", nil
	}
	return likes, evidence
}

// transformModel copies the selected effective view. Ordinary interpolation is
// frozen first; the participant's dictionary then rewrites only its actual
// Dependency fields. Profiles, modules, project coordinates, scope, type and
// optional are never re-evaluated with late properties.
func (s *osSession) transformModel(model *effectiveModel) *effectiveModel {
	if s.presence != propertyPresent {
		return model
	}
	result := *model
	result.sessionPrepared = true
	result.diagnostics = append([]inventory.Diagnostic(nil), model.diagnostics...)
	result.dependencies = make([]modelDependency, 0, len(model.dependencies))
	for _, dep := range model.dependencies {
		dep = model.expandDependency(dep)
		// Maven model management injection precedes lifecycle participants. A
		// new key produced by late interpolation must not backfill a declaration
		// which did not match management during model building.
		dep = model.injectManagement(dep)
		if strings.Contains(text(dep.value.Version), "${") {
			issue := diagnostic(diagnosticInvalidModel, osModelVersionMessage, model.reference.Location.Path)
			issue.Evidence = appendReferences(dep.dependencyEvidence(), s.evidence)
			result.diagnostics = append(result.diagnostics, issue)
		}
		result.dependencies = append(result.dependencies, s.transformDependency(dep))
	}
	result.management = map[string]*managementEntry{}
	result.managementOrder = nil
	for _, key := range model.managementOrder {
		dep := s.transformDependency(model.management[key].dependency())
		variant := managementStorageKey(dep.value, dep.managedKey != nil, len(result.managementOrder))
		if _, exists := result.management[variant]; !exists {
			result.management[variant] = &managementEntry{declaration: &dep}
			result.managementOrder = append(result.managementOrder, variant)
		}
	}
	return &result
}

func (s *osSession) transformDependency(dep modelDependency) modelDependency {
	if dep.managedKey != nil {
		pending := *dep.managedKey
		pending.session = s
		dep.managedKey = &pending
	}
	dep.value.Exclusions = append([]Coordinate(nil), dep.value.Exclusions...)
	dictionary := effectiveModel{properties: s.properties}
	for _, field := range dependencyOSFields(&dep.value) {
		if dep.managedKey != nil && identityField(field.key) {
			continue
		}
		if field.key == fieldVersion && dep.managedVersion != nil {
			pending := *dep.managedVersion
			pending.session = s
			dep.managedVersion = &pending
			continue
		}
		s.transformField(&dep, field, &dictionary)
	}
	return dep
}

// transformField keeps late interpolation and its evidence identical for eager
// declarations and managed versions consumed after the session was prepared.
func (s *osSession) transformField(dep *modelDependency, field dependencyOSField, dictionary *effectiveModel) {
	value, evidence := dictionary.expandWithEvidence(text(*field.value))
	field.value.Value = value
	if len(evidence) > 0 {
		*dep = dep.addPropertyEvidence(field.key, appendReferences(evidence, s.evidence))
	}
}

type dependencyOSField struct {
	key   string
	value *Field
}

func dependencyOSFields(dep *Dependency) []dependencyOSField {
	fields := []dependencyOSField{
		{fieldGroup, &dep.GroupID}, {fieldArtifact, &dep.ArtifactID},
		{fieldVersion, &dep.Version}, {fieldClassifier, &dep.Classifier},
		{fieldSystemPath, &dep.SystemPath},
	}
	for i := range dep.Exclusions {
		fields = append(fields, dependencyOSField{fieldExclusions, &dep.Exclusions[i].GroupID}, dependencyOSField{fieldExclusions, &dep.Exclusions[i].ArtifactID})
	}
	return fields
}

// dependencyDiagnostics runs after eligibility and management, so an unused BOM
// property or omitted optional/test edge cannot degrade an unrelated graph.
func (s *osSession) dependencyDiagnostics(dep modelDependency) []inventory.Diagnostic {
	var issues []inventory.Diagnostic
	fields := dependencyOSFields(&dep.value)
	fields = append(fields, dependencyOSField{fieldType, &dep.value.Type}, dependencyOSField{fieldScope, &dep.value.Scope}, dependencyOSField{fieldOptional, &dep.value.Optional})
	for _, field := range fields {
		for _, expression := range propertyPattern.FindAllString(text(*field.value), -1) {
			if !strings.HasPrefix(expression, "${"+osDetectedPrefix) {
				continue
			}
			issue := diagnostic(diagnosticOSPropertyUnknown, fmt.Sprintf(osPropertyUnknownMessage, expression), dep.reference.Location.Path)
			issue.Evidence = appendReferences(dep.dependencyEvidence(), s.evidence)
			issues = append(issues, issue)
		}
	}
	return inventory.NormalizeDiagnostics(issues)
}
