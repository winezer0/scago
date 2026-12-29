package maven

import (
	"github.com/winezer0/scago/inventory"
	"github.com/winezer0/scago/mavenrepo"
)

const (
	settingsEvidencePath           = "@maven-settings"
	diagnosticSettingsUnsupported  = "mvn_settings_unsupported"
	settingsUnsupportedMessage     = "Maven settings contains an unmodelled configuration section."
	diagnosticRepositoryUnresolved = "mvn_repository_unresolved"
	repositoryUnresolvedMessage    = "A declared Maven repository could not be resolved."
	contextSettingsSection         = "settings_section"
)

// External profiles reuse the exact native selector, conditional properties and
// default-suppression rules. The resulting model belongs to this hypothesis only.
func (r *resolution) externalSettings() *effectiveModel {
	if r.settingsModel != nil {
		return r.settingsModel
	}
	model := &effectiveModel{filename: settingsEvidencePath, reference: sourceReference(settingsEvidencePath, "", r.options.Origin), properties: map[string]*modelProperty{}, projectProperties: map[string]*modelProperty{}, profileSources: map[string]inventory.Reference{}}
	r.settingsModel = model
	model.repositoryEnabled = true
	if r.options.Settings == nil {
		return model
	}
	var profiles []Element
	for _, profile := range r.options.Settings.Profiles {
		profiles = append(profiles, Element{Content: profile.Content})
		model.profileSources[profile.ID] = profile.Source
	}
	r.applyProfiles(model, profiles)
	r.userProperties(model)
	// Settings interpolation uses caller system/user properties, never properties
	// declared inside a settings profile (Maven Settings Reference).
	repositories := *model
	repositories.properties = map[string]*modelProperty{}
	r.userProperties(&repositories)
	repositories.resolveRepositories(true)
	model.repositories, model.diagnostics = repositories.repositories, repositories.diagnostics
	for _, section := range r.options.Settings.Unsupported {
		issue := diagnostic(diagnosticSettingsUnsupported, settingsUnsupportedMessage, settingsEvidencePath)
		issue.Context = map[string]string{contextSettingsSection: section}
		model.diagnostics = append(model.diagnostics, issue)
	}
	return model
}

func (r *resolution) applySettingsProfiles(model *effectiveModel) {
	settings := r.externalSettings()
	for key, value := range settings.projectProperties {
		model.properties[key] = overlaySettingsProperty(value, model.properties[key])
		model.projectProperties[key] = model.properties[key]
	}
	model.repositories = mergeRepositories(settings.repositories, model.repositories)
	model.diagnostics = append(model.diagnostics, settings.diagnostics...)
}

// A lazy external property falls back to the consuming model property. Its
// conditional chain must not be mutated or reused with a different fallback.
func overlaySettingsProperty(value, fallback *modelProperty) *modelProperty {
	if value == nil {
		return fallback
	}
	if value.conditional == nil {
		return value
	}
	owned := *value
	gate := *value.conditional
	gate.Fallback = overlaySettingsProperty(gate.Fallback, fallback)
	owned.conditional = &gate
	return &owned
}

func (model *effectiveModel) addRepository(element Element, dominant bool) {
	if model.repositoryEnabled {
		model.repositoryDeclarations = append(model.repositoryDeclarations, repositoryDeclaration{element: element, dominant: dominant})
	}
}

type repositoryDeclaration struct {
	element  Element
	dominant bool
}

// Resolve before parent lookup for child-owned properties and again after
// inheritance. Only the final pass diagnoses unresolved inherited expressions.
func (model *effectiveModel) resolveRepositories(final bool) {
	var selected []mavenrepo.Repository
	for _, declaration := range model.repositoryDeclarations {
		repository, err := mavenrepo.ReadRepository(declaration.element.Content)
		repository.ID, repository.URL = model.expand(repository.ID), model.expand(repository.URL)
		repository.Layout = model.expand(repository.Layout)
		validation := (mavenrepo.Settings{Repositories: []mavenrepo.Repository{repository}}).Validate()
		if err != nil || validation != nil {
			if final {
				model.diagnostics = append(model.diagnostics, diagnostic(diagnosticRepositoryUnresolved, repositoryUnresolvedMessage, model.reference.Location.Path))
			}
			continue
		}
		if declaration.dominant {
			selected = mergeRepositories([]mavenrepo.Repository{repository}, selected)
		} else {
			selected = mergeRepositories(selected, []mavenrepo.Repository{repository})
		}
	}
	model.repositories = mergeRepositories(selected, model.repositories)
}
