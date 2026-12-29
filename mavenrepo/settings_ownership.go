package mavenrepo

const (
	settingsRepositoryRoute = "repository"
	settingsMirrorRoute     = "mirror"
)

type settingsRouteKey struct{ kind, id string }

// Ownership follows the winning declaration, including after interpolation.
// Sources alone cannot identify a mirror's layer after multiple merges.
func (document SettingsDocument) projectRoute(kind, id string) bool {
	return document.routingLayer(settingsRouteKey{kind, id}) == SettingsProject
}

func (document SettingsDocument) routingLayer(key settingsRouteKey) string {
	if layer, exists := document.RoutingSources[key.identifier()]; exists {
		return layer
	}
	if len(document.Sources) == 1 {
		return document.Sources[0].Kind
	}
	// A mixed snapshot without per-route provenance cannot authorize a project
	// endpoint for administrator credentials. Explicit SDK routing is unaffected.
	for _, source := range document.Sources {
		if source.Kind == SettingsProject {
			return SettingsProject
		}
	}
	return ""
}

func (key settingsRouteKey) identifier() string { return key.kind + ":" + key.id }

func mergeRoutingOwnership(base, dominant SettingsDocument) map[string]string {
	result := map[string]string{}
	for _, document := range []SettingsDocument{dominant, base} {
		for _, key := range document.routingKeys() {
			if _, exists := result[key.identifier()]; !exists {
				result[key.identifier()] = document.routingLayer(key)
			}
		}
	}
	return result
}

func (document SettingsDocument) routingKeys() []settingsRouteKey {
	var keys []settingsRouteKey
	for _, repository := range document.Routing.Repositories {
		keys = append(keys, settingsRouteKey{settingsRepositoryRoute, repository.ID})
	}
	for _, mirror := range document.Routing.Mirrors {
		keys = append(keys, settingsRouteKey{settingsMirrorRoute, mirror.ID})
	}
	return keys
}

func (document SettingsDocument) interpolatedOwnership(expand func(string) string) map[string]string {
	result := map[string]string{}
	for _, key := range document.routingKeys() {
		expanded := settingsRouteKey{key.kind, expand(key.id)}
		result[expanded.identifier()] = document.routingLayer(key)
	}
	return result
}
