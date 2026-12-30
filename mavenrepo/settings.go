package mavenrepo

import (
	"fmt"
	"net/url"
	"strings"
)

const managedProfile = "tanspec-managed-repositories"
const invalidSettings = "invalid Maven repository settings"

// Settings describes administrator-owned routing, separate from project declarations.
// Servers contain secrets; consumers must expose separate redacted summaries.
type Settings struct {
	Repositories []Repository `json:"repositories"`
	Mirrors      []Mirror     `json:"mirrors"`
	Servers      []Server     `json:"servers"`
}

// Validate rejects ambiguous IDs, invalid endpoints and unsupported encrypted values.
func (settings Settings) Validate() error {
	ids := map[string]bool{}
	for _, repository := range settings.Repositories {
		if err := validateEndpoint(repository.ID, repository.URL, ids); err != nil {
			return err
		}
	}
	for _, mirror := range settings.Mirrors {
		if strings.TrimSpace(mirror.MirrorOf) == "" {
			return fmt.Errorf(invalidSettings)
		}
		if err := validateEndpoint(mirror.ID, mirror.URL, ids); err != nil {
			return err
		}
	}
	return validateServers(settings.Servers, ids)
}

// A nil endpoint set validates unbound settings syntax. Runtime Settings always
// supplies its authorized endpoints so unused server IDs cannot enter routing.
func validateServers(values []Server, ids map[string]bool) error {
	servers := map[string]bool{}
	for _, server := range values {
		if !validID(server.ID) || ids != nil && !ids[server.ID] || servers[server.ID] || strings.ContainsAny(server.Username+server.Password, "\x00\r\n") || strings.Contains(server.Username+server.Password, "${") {
			return fmt.Errorf(invalidSettings)
		}
		if strings.HasPrefix(strings.TrimSpace(server.Password), "{") {
			return fmt.Errorf(invalidSettings)
		}
		for _, origin := range server.Origins {
			parsed, err := url.Parse(origin)
			if err != nil || ValidateURL(origin) != nil || parsed.Path != "" && parsed.Path != "/" || parsed.RawPath != "" {
				return fmt.Errorf(invalidSettings)
			}
		}
		servers[server.ID] = true
	}
	return nil
}

func validateEndpoint(id, address string, ids map[string]bool) error {
	if !validID(id) || ids[id] {
		return fmt.Errorf(invalidSettings)
	}
	if err := ValidateURL(address); err != nil {
		return err
	}
	ids[id] = true
	return nil
}

func validID(id string) bool {
	return strings.TrimSpace(id) != "" && id == strings.TrimSpace(id) && !strings.ContainsAny(id, " ,!*$\r\n\t")
}

// XML renders settings for native Maven scanners/builds without shell arguments.
// Returned bytes contain credentials; callers own private temporary storage/cleanup.
func (settings Settings) XML() ([]byte, error) {
	if err := settings.Validate(); err != nil {
		return nil, err
	}
	return renderSettingsXML(settings, settingsXMLExtras{})
}
