package mavenrepo

import (
	"encoding/xml"
	"fmt"
	"slices"
)

// NativeSettingsOptions supplies task-owned output paths and an unguessable
// credential namespace. Reuse is allowed only inside the same leased routing /
// authorization domain. XML contains secrets and must be stored privately.
type NativeSettingsOptions struct {
	Routing             Settings
	LocalRepository     string
	CredentialNamespace string
}

// NativeXML renders merged settings for a native Maven invocation. External
// profiles, proxy settings and activation are preserved for Maven to evaluate.
// Origin-restricted credentials use private endpoint IDs: a project/remote POM
// cannot acquire them by reusing an administrator's public server ID. Explicit
// runtime ID-scoped servers retain their caller-authorized native semantics.
// The document is not modified. The caller owns secret storage and cleanup.
func (document SettingsDocument) NativeXML(options NativeSettingsOptions) ([]byte, error) {
	if !validID(options.CredentialNamespace) {
		return nil, fmt.Errorf(invalidSettings)
	}
	if err := document.Validate(); err != nil {
		return nil, err
	}
	if err := validateServers(options.Routing.Servers, nil); err != nil {
		return nil, err
	}
	if _, err := ProxySelector(document.Proxies); err != nil {
		return nil, err
	}
	routing := document.BindRouting(options.Routing, nil)
	validation := routing.Clone()
	validation.Servers = nil
	if err := validation.Validate(); err != nil {
		return nil, err
	}
	// Profile repositories authorize potential server endpoints, but remain in
	// their profiles. They must not become unconditional managed repositories.
	routing.Servers = document.BindRouting(options.Routing, document.profileRepositories()).Servers
	projected, profiles, err := nativeCredentialSettings(document, routing, options.CredentialNamespace)
	if err != nil {
		return nil, err
	}
	return renderSettingsXML(projected, settingsXMLExtras{profiles: profiles, active: document.ActiveProfiles,
		proxies: document.Proxies, offline: document.Offline, local: options.LocalRepository, native: true, managed: options.CredentialNamespace + "-repositories"})
}

func (document SettingsDocument) profileRepositories() []Repository {
	var result []Repository
	for _, profile := range document.Profiles {
		result = append(result, settingsProfileRepositories(profile)...)
	}
	return result
}

func settingsProfileRepositories(profile SettingsProfile) []Repository {
	var wire struct {
		Repositories       []repositoryWire `xml:"repositories>repository"`
		PluginRepositories []repositoryWire `xml:"pluginRepositories>pluginRepository"`
	}
	if xml.Unmarshal([]byte("<profile>"+profile.Content+"</profile>"), &wire) != nil {
		return nil
	}
	var result []Repository
	for _, value := range append(wire.Repositories, wire.PluginRepositories...) {
		result = append(result, value.route())
	}
	return result
}

type settingsXMLExtras struct {
	profiles []SettingsProfile
	active   []string
	proxies  []Proxy
	offline  *bool
	local    string
	native   bool
	managed  string
}

type profileXML struct {
	Content string `xml:",innerxml"`
}

func renderSettingsXML(routing Settings, extras settingsXMLExtras) ([]byte, error) {
	var document struct {
		XMLName  xml.Name     `xml:"settings"`
		Offline  *bool        `xml:"offline,omitempty"`
		Local    string       `xml:"localRepository,omitempty"`
		Mirrors  []Mirror     `xml:"mirrors>mirror"`
		Servers  []Server     `xml:"servers>server"`
		Proxies  []Proxy      `xml:"proxies>proxy"`
		Profiles []profileXML `xml:"profiles>profile"`
		Active   []string     `xml:"activeProfiles>activeProfile"`
	}
	document.Active = slices.Clone(extras.active)
	managed := extras.managed
	if managed == "" {
		managed = managedProfile
	}
	if len(routing.Repositories) > 0 || len(extras.profiles) == 0 {
		profile, err := managedProfileXML(routing.Repositories, extras.native, managed)
		if err != nil {
			return nil, err
		}
		document.Profiles = append(document.Profiles, profile)
		document.Active = append(document.Active, managed)
	}
	for _, value := range extras.profiles {
		document.Profiles = append(document.Profiles, profileXML{Content: value.Content})
	}
	document.Mirrors, document.Servers = routing.Mirrors, routing.Servers
	document.Proxies, document.Offline, document.Local = extras.proxies, extras.offline, extras.local
	data, err := xml.Marshal(document)
	if err != nil {
		return nil, fmt.Errorf(invalidSettingsXML)
	}
	if err = validateSettingsXML(data); err != nil {
		return nil, err
	}
	return data, nil
}

func managedProfileXML(repositories []Repository, native bool, id string) (profileXML, error) {
	var value struct {
		XMLName      xml.Name         `xml:"profile"`
		ID           string           `xml:"id"`
		Repositories []repositoryWire `xml:"repositories>repository"`
		Plugins      []repositoryWire `xml:"pluginRepositories>pluginRepository"`
	}
	value.ID = id
	for _, repository := range repositories {
		wire := repositoryWire{ID: repository.ID, URL: repository.URL, Layout: repository.Layout}
		wire.Releases.Enabled, wire.Snapshots.Enabled = repository.Releases, repository.Snapshots
		value.Repositories = append(value.Repositories, wire)
		if native {
			value.Plugins = append(value.Plugins, wire)
		}
	}
	data, err := xml.Marshal(value)
	if err != nil {
		return profileXML{}, fmt.Errorf(invalidSettingsXML)
	}
	var profile profileXML
	if xml.Unmarshal(data, &profile) != nil {
		return profileXML{}, fmt.Errorf(invalidSettingsXML)
	}
	return profile, nil
}
