package maven

import (
	"strings"
)

// addReleaseProperties publishes only observed target facts. The detector always
// includes the release ID among its likenesses, even when ID_LIKE is absent.
func (s *osSession) addReleaseProperties(r *resolution) {
	release := s.release
	if release == nil || release.ID == "" {
		return
	}
	values := map[string]string{osDetectedRelease: release.ID, osDetectedReleaseLikePrefix + release.ID: "true"}
	if release.VersionID != nil {
		values[osDetectedReleaseVersion] = *release.VersionID
	}
	for _, like := range release.IDLike {
		values[osDetectedReleaseLikePrefix+like] = "true"
	}
	for key, value := range values {
		s.properties[key] = &modelProperty{value: value, evidence: r.osConfigurationReference(key), support: s.evidence}
	}
}

func (s *osSession) releaseProperty(name string) propertyFact {
	if s.release.ID == "" {
		return propertyFact{state: propertyAbsent}
	}
	if name == osDetectedReleaseVersion && s.release.VersionID == nil && !s.release.VersionAbsent {
		return propertyFact{state: propertyUnknown}
	}
	if strings.HasPrefix(name, osDetectedReleaseLikePrefix) && s.release.IDLike == nil {
		return propertyFact{state: propertyUnknown}
	}
	return propertyFact{state: propertyAbsent}
}

// classifierLike preserves the plugin's requested order: an earlier unobserved
// likeness cannot be skipped in favor of a later known match.
func (s *osSession) classifierLike(requested string) (string, bool) {
	for _, candidate := range strings.Split(requested, ",") {
		candidate = strings.TrimSpace(candidate)
		if candidate == "" {
			continue
		}
		property := osDetectedReleaseLikePrefix + candidate
		if s.properties[property].read() != nil {
			return "-" + candidate, true
		}
		if s.release == nil || s.release.ID != "" && s.release.IDLike == nil {
			return "", false
		}
	}
	return "", true
}
