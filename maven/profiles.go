package maven

import (
	"encoding/xml"
	"strings"

	"github.com/winezer0/scago/inventory"
	"github.com/winezer0/scago/mavenrepo"
	"github.com/winezer0/scago/versionaudit/mavenversion"
)

type propertyState uint8

const (
	propertyUnknown propertyState = iota
	propertyAbsent
	propertyPresent
	propertyKnown
	environmentPropertyPrefix = "env."
)

// propertyFact distinguishes unknown presence from a known property whose
// value is unknown. A reviewed participant can guarantee bitness exists without
// knowing its value; negating that presence must not create another target.
type propertyFact struct {
	state propertyState
	value string
}

func (fact propertyFact) matches(name, value string) (bool, bool) {
	if fact.state == propertyUnknown {
		return true, false
	}
	if strings.HasPrefix(name, "!") {
		return fact.state == propertyAbsent, true
	}
	if fact.state == propertyAbsent {
		return strings.HasPrefix(value, "!"), true
	}
	if value == "" {
		return true, true
	}
	if fact.state != propertyKnown {
		return true, false
	}
	return (fact.value == strings.TrimPrefix(value, "!")) != strings.HasPrefix(value, "!"), true
}

func (r *resolution) activationProperty(owner *effectiveModel, name string) propertyFact {
	if value, exists := r.options.Environment.Properties[name]; exists {
		return propertyFact{state: propertyKnown, value: value}
	}
	if strings.HasPrefix(name, environmentPropertyPrefix) {
		return propertyFact{state: propertyUnknown}
	}
	if owner.filename == "" {
		// An unmodelled project/core extension may supply or replace detected
		// facts. Neither presence nor absence is proved by a missing user value.
		if r.unknownSessionEffects && strings.HasPrefix(name, osDetectedPrefix) {
			return propertyFact{state: propertyUnknown}
		}
		if r.osSession != nil {
			return r.osSession.activationProperty(name)
		}
	}
	return propertyFact{state: propertyAbsent}
}

type profileActivation struct {
	ActiveByDefault bool   `xml:"activeByDefault"`
	JDK             string `xml:"jdk"`
	OS              struct {
		Name    string `xml:"name"`
		Family  string `xml:"family"`
		Arch    string `xml:"arch"`
		Version string `xml:"version"`
	} `xml:"os"`
	Property struct {
		Name  string `xml:"name"`
		Value string `xml:"value"`
	} `xml:"property"`
	File struct {
		Exists  string `xml:"exists"`
		Missing string `xml:"missing"`
	} `xml:"file"`
}

type modelProfile struct {
	POM
	ID             string            `xml:"id"`
	Activation     profileActivation `xml:"activation"`
	extensions     []modelExtension
	extensionError error
}

func (r *resolution) applyProfiles(m *effectiveModel, elements []Element) {
	m.profileSelections = map[string]profileSelection{}
	profiles := make([]modelProfile, 0, len(elements))
	for _, element := range elements {
		var profile modelProfile
		if err := xml.Unmarshal([]byte("<profile>"+element.Content+"</profile>"), &profile); err != nil {
			m.diagnostics = append(m.diagnostics, diagnostic(diagnosticInvalidModel, invalidModelMessage, m.reference.Location.Path))
			continue
		}
		profile.extensions, profile.extensionError = modelExtensions(profile.Additional)
		profiles = append(profiles, profile)
	}
	explicit, disabled := map[string]bool{}, map[string]bool{}
	for _, selection := range r.options.Environment.Profiles {
		for _, id := range strings.Split(selection, ",") {
			id = strings.TrimSpace(id)
			if strings.HasPrefix(id, "!") || strings.HasPrefix(id, "-") {
				disabled[id[1:]], explicit[id[1:]] = true, false
			} else if !disabled[id] {
				explicit[id] = true
			}
		}
	}
	scenario := mavenversion.ScenarioFrom(r.ctx)
	graphDefault := false
	for _, profile := range profiles {
		graphDefault = graphDefault || !disabled[profile.ID] && profile.Activation.ActiveByDefault && m.profileDirectEffects(profile)
	}
	type selected struct {
		profile    modelProfile
		conditions []mavenversion.ActivationCondition
		lazy       bool
	}
	var active, defaults []selected
	var suppressors [][]mavenversion.ActivationCondition
	var suppressorIDs []string
	for _, profile := range profiles {
		if disabled[profile.ID] {
			m.profileSelections[profile.ID] = profileSelection{reason: reasonProfileDisabled}
			continue
		}
		if explicit[profile.ID] {
			active = append(active, selected{profile: profile})
			suppressors = append(suppressors, []mavenversion.ActivationCondition{})
			suppressorIDs = append(suppressorIDs, profile.ID)
			continue
		}
		conditions, possible, hasActivation := r.activation(m, profile.Activation)
		m.profileSelections[profile.ID] = profileSelection{reason: reasonProfileConditionFalse}
		if hasActivation && possible {
			suppressors = append(suppressors, conditions)
			suppressorIDs = append(suppressorIDs, profile.ID)
		}
		if !possible || !hasActivation {
			if !hasActivation {
				m.profileSelections[profile.ID] = profileSelection{reason: reasonProfileNotActivated}
			}
			if profile.Activation.ActiveByDefault {
				defaults = append(defaults, selected{profile: profile, lazy: true})
			}
			continue
		}
		lazy := !graphDefault && (profile.Properties != nil || len(profile.Managed) > 0 || profileExtensionEffects(profile)) && !m.profileDirectEffects(profile)
		match, certain := scenario.EvaluateActivation(conditions...)
		if !certain && !lazy && (graphDefault || m.profileRelevant(profile)) {
			match = scenario.Activate(conditions...)
		}
		if !certain && !m.profileRelevant(profile) && !graphDefault {
			issue := diagnostic(inventory.DiagnosticProfileActivationUnknown, "Graph-neutral Maven profile activation is unknown.", m.reference.Location.Path)
			issue.Profile, issue.Category, issue.CoverageImpact = profile.ID, inventory.DiagnosticPolicy, inventory.CoverageNone
			m.diagnostics = append(m.diagnostics, issue)
		}
		if match {
			active = append(active, selected{profile: profile, conditions: conditions, lazy: lazy && !certain})
		} else if profile.Activation.ActiveByDefault {
			defaults = append(defaults, selected{profile: profile, lazy: true})
		}
	}
	for _, selection := range append(defaults, active...) {
		profile := selection.profile
		isDefault := profile.Activation.ActiveByDefault && selection.lazy && len(selection.conditions) == 0 && !explicit[profile.ID]
		if isDefault && m.profileDirectEffects(profile) {
			if suppressor, suppressed := firstActiveProfile(scenario, suppressors, suppressorIDs); suppressed {
				m.profileSelections[profile.ID] = profileSelection{reason: reasonProfileDefaultSuppressed, suppressor: suppressor}
				continue
			}
		}
		m.profileSelections[profile.ID] = profileSelection{}
		var gate *mavenversion.ConditionalProperty[bool]
		if selection.lazy {
			gate = &mavenversion.ConditionalProperty[bool]{Scenario: scenario, Conditions: selection.conditions, Value: true}
			if isDefault {
				gate.Unless = suppressors
			}
		}
		propertyReference := m.reference
		propertyReference.NodeID = profilesSection + profile.ID
		for key, value := range propertyMap(profile.Properties, propertyReference) {
			if selection.lazy {
				wrapper := *value
				wrapper.conditional = &mavenversion.ConditionalProperty[*modelProperty]{Scenario: scenario, Conditions: selection.conditions, Value: value, Fallback: m.properties[key]}
				if isDefault {
					wrapper.conditional.Unless = suppressors
				}
				m.properties[key] = &wrapper
			} else {
				m.properties[key] = value
			}
			m.projectProperties[key] = m.properties[key]
		}
		m.dependencies = append(declarations(profile.Dependencies, m.reference, "profiles/"+profile.ID+"/dependencies"), m.dependencies...)
		r.profileExtensions(m, profile, gate)
		managementReady := true
		if selection.lazy && len(profile.Managed) > 0 {
			managementReady = m.managementProfileReady(profile, gate)
		}
		if managementReady {
			m.managed = append(declarations(profile.Managed, m.reference, "profiles/"+profile.ID+"/dependencyManagement/dependencies"), m.managed...)
		}
		m.modules = append(m.modules, profile.Modules...)
		for _, element := range profile.Repositories {
			var repository mavenrepo.Repository
			if xml.Unmarshal([]byte("<repository>"+element.Content+"</repository>"), &repository) == nil && repository.ID != "" && mavenrepo.ValidateURL(repository.URL) == nil {
				m.repositories = mergeRepositories([]mavenrepo.Repository{repository}, m.repositories)
			}
		}
	}
}

func firstActiveProfile(scenario *mavenversion.Scenario, conditions [][]mavenversion.ActivationCondition, ids []string) (string, bool) {
	for i, group := range conditions {
		if scenario.Activate(group...) {
			return ids[i], true
		}
	}
	return "", false
}

func (m *effectiveModel) profileRelevant(profile modelProfile) bool {
	return m.profileDirectEffects(profile) || profile.Properties != nil || len(profile.Managed) > 0 || profileExtensionEffects(profile)
}
func (m *effectiveModel) profileDirectEffects(profile modelProfile) bool {
	return len(profile.Dependencies)+len(profile.Repositories) > 0 || !deferManagement(profile.Managed) || m.filename != "" && len(profile.Modules) > 0 || profile.extensionError != nil
}

// profileGateState observes activation and local default suppression without
// requesting exploration. Consumers alone decide when the effect is needed.
func profileGateState[T any](gate *mavenversion.ConditionalProperty[T]) (bool, bool) {
	possible, certain := gate.Scenario.EvaluateActivation(gate.Conditions...)
	if !possible {
		return false, true
	}
	for _, group := range gate.Unless {
		if active, known := gate.Scenario.EvaluateActivation(group...); active {
			if known {
				return false, true
			}
			certain = false
		}
	}
	return possible, certain
}

func (r *resolution) activation(owner *effectiveModel, activation profileActivation) ([]mavenversion.ActivationCondition, bool, bool) {
	var conditions []mavenversion.ActivationCondition
	if activation.JDK != "" {
		conditions = append(conditions, mavenversion.JDKActivation(activation.JDK))
	}
	for _, field := range []struct{ name, value string }{{mavenversion.OSName, activation.OS.Name}, {mavenversion.OSFamily, activation.OS.Family}, {mavenversion.OSArch, activation.OS.Arch}, {mavenversion.OSVersion, activation.OS.Version}} {
		if field.value != "" {
			conditions = append(conditions, mavenversion.OSActivation(field.name, field.value))
		}
	}
	hasActivation := len(conditions) > 0 || activation.Property.Name != "" || activation.File.Exists != "" || activation.File.Missing != ""
	if name := activation.Property.Name; name != "" {
		plain := strings.TrimPrefix(name, "!")
		matched, known := r.activationProperty(owner, plain).matches(name, activation.Property.Value)
		if !known {
			conditions = append(conditions, mavenversion.PropertyActivation(name, activation.Property.Value))
		} else if !matched {
			return conditions, false, hasActivation
		}
	}
	if activation.File.Exists != "" {
		conditions = append(conditions, mavenversion.FileActivation(owner.reference.Location.Path, activation.File.Exists, false))
	}
	if activation.File.Missing != "" {
		conditions = append(conditions, mavenversion.FileActivation(owner.reference.Location.Path, activation.File.Missing, true))
	}
	return conditions, true, hasActivation
}
