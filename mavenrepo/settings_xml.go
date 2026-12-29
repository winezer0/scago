package mavenrepo

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/xml"
	"fmt"
	"io"
	"strings"

	"github.com/winezer0/scago/inventory"
)

type settingsWire struct {
	XMLName            xml.Name         `xml:"settings"`
	Offline            *bool            `xml:"offline"`
	Local              string           `xml:"localRepository"`
	Mirrors            []Mirror         `xml:"mirrors>mirror"`
	Servers            []serverWire     `xml:"servers>server"`
	Proxies            []Proxy          `xml:"proxies>proxy"`
	Active             []string         `xml:"activeProfiles>activeProfile"`
	Profiles           []profileWire    `xml:"profiles>profile"`
	Repositories       []repositoryWire `xml:"repositories>repository"`
	PluginRepositories []repositoryWire `xml:"pluginRepositories>pluginRepository"`
	Interactive        string           `xml:"interactiveMode"`
	UsePluginRegistry  string           `xml:"usePluginRegistry"`
	PluginGroups       []string         `xml:"pluginGroups>pluginGroup"`
	Other              []settingsExtra  `xml:",any"`
}

type profileWire struct {
	ID      string `xml:"id"`
	Content string `xml:",innerxml"`
}

type serverWire struct {
	Server
	Aliases              []string        `xml:"aliases>alias"`
	FilePermissions      string          `xml:"filePermissions"`
	DirectoryPermissions string          `xml:"directoryPermissions"`
	Other                []settingsExtra `xml:",any"`
}

type settingsExtra struct {
	XMLName xml.Name
	Content string `xml:",innerxml"`
}

const settingsUnsupportedTransport = "settings_transport_unmodelled"
const settingsUnsupportedRoot = "settings_section_unmodelled"

type repositoryWire struct {
	ID       string `xml:"id"`
	URL      string `xml:"url"`
	Layout   string `xml:"layout,omitempty"`
	Releases struct {
		Enabled *bool `xml:"enabled"`
	} `xml:"releases"`
	Snapshots struct {
		Enabled *bool `xml:"enabled"`
	} `xml:"snapshots"`
}

func (repository repositoryWire) route() Repository {
	return Repository{ID: strings.TrimSpace(repository.ID), URL: strings.TrimSpace(repository.URL), Layout: strings.TrimSpace(repository.Layout), Releases: repository.Releases.Enabled, Snapshots: repository.Snapshots.Enabled}
}

// UnmarshalXML applies Maven settings defaults only to absent mirror fields.
// Explicit empty layout patterns retain their native match-all meaning.
func (mirror *Mirror) UnmarshalXML(decoder *xml.Decoder, start xml.StartElement) error {
	type wire Mirror
	value := wire{Layout: LayoutDefault, MirrorOfLayouts: defaultMirrorLayouts}
	if err := decoder.DecodeElement(&value, &start); err != nil {
		return err
	}
	value.ID, value.URL = strings.TrimSpace(value.ID), strings.TrimSpace(value.URL)
	value.Layout, value.MirrorOf = strings.TrimSpace(value.Layout), strings.TrimSpace(value.MirrorOf)
	value.MirrorOfLayouts = strings.TrimSpace(value.MirrorOfLayouts)
	*mirror = Mirror(value)
	return nil
}

// ReadSettings parses a complete bounded settings document. Errors are sanitized:
// raw XML and credential-controlled element names are never included. Source
// digests refer to the original bytes; profile positions remain unknown.
func ReadSettings(data []byte, options SettingsReadOptions) (SettingsDocument, error) {
	if options.MaxBytes == 0 {
		options.MaxBytes = DefaultSettingsBytes
	}
	if options.MaxBytes < 0 || len(data) > options.MaxBytes {
		return SettingsDocument{}, fmt.Errorf(settingsLimit)
	}
	if options.Layer != SettingsGlobal && options.Layer != SettingsUser && options.Layer != SettingsProject {
		return SettingsDocument{}, fmt.Errorf(invalidSettingsXML)
	}
	digest := sha256.Sum256(data)
	data = bytes.TrimPrefix(data, []byte{0xef, 0xbb, 0xbf})
	if err := validateSettingsXML(data); err != nil {
		return SettingsDocument{}, err
	}
	var wire settingsWire
	if xml.Unmarshal(data, &wire) != nil {
		return SettingsDocument{}, fmt.Errorf(invalidSettingsXML)
	}
	source := inventory.MavenConfigurationSource{Kind: options.Layer, Path: options.Path, SHA256: hex.EncodeToString(digest[:])}
	document := SettingsDocument{Offline: wire.Offline, LocalRepository: strings.TrimSpace(wire.Local), ActiveProfiles: wire.Active, Proxies: wire.Proxies, Sources: []inventory.MavenConfigurationSource{source}, Routing: Settings{Mirrors: wire.Mirrors}}
	for _, server := range wire.Servers {
		if len(server.Other) > 0 {
			document.Unsupported = mergeStrings(document.Unsupported, []string{settingsUnsupportedTransport})
			// Custom authentication/transport is not equivalent to HTTP Basic.
			// Preserve the coverage gap and do not send partial credentials.
			server.Username, server.Password = "", ""
		}
		document.Routing.Servers = append(document.Routing.Servers, server.Server)
		for _, alias := range server.Aliases {
			value := server.Server
			value.ID = strings.TrimSpace(alias)
			document.Routing.Servers = append(document.Routing.Servers, value)
		}
	}
	for _, profile := range wire.Profiles {
		if strings.TrimSpace(profile.ID) == "" {
			return SettingsDocument{}, fmt.Errorf(invalidSettingsXML)
		}
		if err := validateSettingsProfile(profile.Content); err != nil {
			return SettingsDocument{}, err
		}
		document.Profiles = append(document.Profiles, SettingsProfile{ID: strings.TrimSpace(profile.ID), Content: profile.Content, Source: inventory.Reference{Kind: inventory.EvidenceConfiguration, InputSnapshot: source.SHA256, Location: &inventory.Location{Path: options.Path, Snapshot: source.SHA256, LineBase: -1, ColumnBase: -1}}})
	}
	if len(wire.Repositories) > 0 || len(wire.PluginRepositories) > 0 {
		return SettingsDocument{}, fmt.Errorf(invalidSettingsXML)
	}
	if len(wire.Other) > 0 {
		document.Unsupported = mergeStrings(document.Unsupported, []string{settingsUnsupportedRoot})
	}
	return document, nil
}

func validateSettingsProfile(content string) error {
	decoder := xml.NewDecoder(strings.NewReader(content))
	depth := 0
	for {
		token, err := decoder.Token()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return fmt.Errorf(invalidSettingsXML)
		}
		switch element := token.(type) {
		case xml.StartElement:
			if depth == 0 && !settingsProfileSection(element.Name.Local) {
				return fmt.Errorf(invalidSettingsXML)
			}
			depth++
		case xml.EndElement:
			depth--
		}
	}
}

func settingsProfileSection(name string) bool {
	switch name {
	case "id", "activation", "properties", "repositories", "pluginRepositories":
		return true
	default:
		return false
	}
}

// ReadRepository reads repository expressions and release/SNAPSHOT policy.
// Expression evaluation and URL authorization remain resolver responsibilities.
func ReadRepository(content string) (Repository, error) {
	var wire repositoryWire
	if xml.Unmarshal([]byte("<repository>"+content+"</repository>"), &wire) != nil {
		return Repository{}, fmt.Errorf(invalidSettingsXML)
	}
	return wire.route(), nil
}

func validateSettingsXML(data []byte) error {
	decoder := xml.NewDecoder(bytes.NewReader(data))
	depth, elements, roots := 0, 0, 0
	var seen []map[string]bool
	var names []string
	for {
		token, err := decoder.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return fmt.Errorf(invalidSettingsXML)
		}
		switch t := token.(type) {
		case xml.StartElement:
			depth++
			elements++
			if depth > 64 || elements > 100000 {
				return fmt.Errorf(settingsLimit)
			}
			if !validSettingsNamespace(t.Name.Space) {
				return fmt.Errorf(invalidSettingsXML)
			}
			if depth == 1 {
				roots++
			}
			if depth == 1 && (roots != 1 || t.Name.Local != "settings") {
				return fmt.Errorf(invalidSettingsXML)
			}
			if err := recordSettingsChild(names, seen, t.Name.Local); err != nil {
				return err
			}
			seen = append(seen, map[string]bool{})
			names = append(names, t.Name.Local)
		case xml.EndElement:
			depth--
			seen = seen[:len(seen)-1]
			names = names[:len(names)-1]
		case xml.Directive:
			return fmt.Errorf(invalidSettingsXML)
		case xml.CharData:
			if depth == 0 && len(bytes.TrimSpace(t)) > 0 {
				return fmt.Errorf(invalidSettingsXML)
			}
		}
	}
	if depth != 0 || roots != 1 {
		return fmt.Errorf(invalidSettingsXML)
	}
	return nil
}

func recordSettingsChild(names []string, seen []map[string]bool, child string) error {
	if len(seen) == 0 || settingsListElement(names[len(names)-1], child) {
		return nil
	}
	parent := seen[len(seen)-1]
	if parent[child] {
		return fmt.Errorf(invalidSettingsXML)
	}
	parent[child] = true
	return nil
}

func settingsListElement(parent, child string) bool {
	return parent == "mirrors" && child == "mirror" || parent == "servers" && child == "server" || parent == "proxies" && child == "proxy" || parent == "profiles" && child == "profile" || parent == "activeProfiles" && child == "activeProfile" || parent == "repositories" && child == "repository" || parent == "pluginRepositories" && child == "pluginRepository" || parent == "aliases" && child == "alias" || parent == "repositoryOrigins" && child == "repositoryOrigin" || parent == "pluginGroups" && child == "pluginGroup"
}

func validSettingsNamespace(namespace string) bool {
	if namespace == "" {
		return true
	}
	switch strings.TrimPrefix(namespace, settingsNamespacePrefix) {
	case "1.0.0", "1.1.0", "1.2.0", "1.3.0":
		return strings.HasPrefix(namespace, settingsNamespacePrefix)
	default:
		return false
	}
}
