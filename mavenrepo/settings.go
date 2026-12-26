package mavenrepo

import (
	"encoding/xml"
	"fmt"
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
	servers := map[string]bool{}
	for _, server := range settings.Servers {
		if !ids[server.ID] || servers[server.ID] || strings.ContainsAny(server.Username+server.Password, "\x00\r\n") || strings.Contains(server.Username+server.Password, "${") {
			return fmt.Errorf(invalidSettings)
		}
		if strings.HasPrefix(strings.TrimSpace(server.Password), "{") {
			return fmt.Errorf(invalidSettings)
		}
		servers[server.ID] = true
	}
	return nil
}

func validateEndpoint(id, address string, ids map[string]bool) error {
	if strings.TrimSpace(id) == "" || id != strings.TrimSpace(id) || strings.ContainsAny(id, " ,!*$\r\n\t") || ids[id] {
		return fmt.Errorf(invalidSettings)
	}
	if err := ValidateURL(address); err != nil {
		return err
	}
	ids[id] = true
	return nil
}

// XML renders settings for native Maven scanners/builds without shell arguments.
// Returned bytes contain credentials; callers own private temporary storage/cleanup.
func (settings Settings) XML() ([]byte, error) {
	if err := settings.Validate(); err != nil {
		return nil, err
	}
	type policy struct {
		Enabled *bool `xml:"enabled,omitempty"`
	}
	type repository struct {
		ID        string `xml:"id"`
		URL       string `xml:"url"`
		Releases  policy `xml:"releases"`
		Snapshots policy `xml:"snapshots"`
	}
	var document struct {
		XMLName  xml.Name `xml:"settings"`
		Mirrors  []Mirror `xml:"mirrors>mirror"`
		Servers  []Server `xml:"servers>server"`
		Profiles []struct {
			ID           string       `xml:"id"`
			Repositories []repository `xml:"repositories>repository"`
		} `xml:"profiles>profile"`
		Active []string `xml:"activeProfiles>activeProfile"`
	}
	profile := struct {
		ID           string       `xml:"id"`
		Repositories []repository `xml:"repositories>repository"`
	}{ID: managedProfile}
	for _, value := range settings.Repositories {
		profile.Repositories = append(profile.Repositories, repository{value.ID, value.URL, policy{value.Releases}, policy{value.Snapshots}})
	}
	document.Mirrors, document.Servers = settings.Mirrors, settings.Servers
	document.Profiles = append(document.Profiles, profile)
	document.Active = []string{managedProfile}
	return xml.Marshal(document)
}
