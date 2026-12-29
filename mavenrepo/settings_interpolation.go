package mavenrepo

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"regexp"
	"strings"
)

const maxSettingsInterpolation = 64

var settingsExpression = regexp.MustCompile(`\$\{([^{}]+)\}`)

// Interpolate owns the settings document and substitutes explicit system/user
// properties. Profile properties are never interpolation inputs. Original input
// digests stay unchanged; the resolver fingerprints the effective configuration.
// Unknown expressions remain intact for validation or conditional resolution.
func (document SettingsDocument) Interpolate(properties map[string]string) (SettingsDocument, error) {
	document = document.Clone()
	expand := func(value string) string { return interpolateSettingsValue(value, properties) }
	document.RoutingSources = document.interpolatedOwnership(expand)
	document.LocalRepository = expand(document.LocalRepository)
	for i := range document.Routing.Repositories {
		repository := &document.Routing.Repositories[i]
		repository.ID, repository.URL = expand(repository.ID), expand(repository.URL)
		repository.Layout = expand(repository.Layout)
	}
	for i := range document.Routing.Mirrors {
		mirror := &document.Routing.Mirrors[i]
		mirror.ID, mirror.URL, mirror.MirrorOf = expand(mirror.ID), expand(mirror.URL), expand(mirror.MirrorOf)
		mirror.Layout, mirror.MirrorOfLayouts = expand(mirror.Layout), expand(mirror.MirrorOfLayouts)
	}
	for i := range document.Routing.Servers {
		server := &document.Routing.Servers[i]
		server.ID, server.Username, server.Password = expand(server.ID), expand(server.Username), expand(server.Password)
		for j := range server.Origins {
			server.Origins[j] = expand(server.Origins[j])
		}
	}
	for i := range document.Proxies {
		proxy := &document.Proxies[i]
		proxy.ID, proxy.Protocol, proxy.Host = expand(proxy.ID), expand(proxy.Protocol), expand(proxy.Host)
		proxy.Username, proxy.Password, proxy.NonProxyHosts = expand(proxy.Username), expand(proxy.Password), expand(proxy.NonProxyHosts)
	}
	for i := range document.ActiveProfiles {
		document.ActiveProfiles[i] = expand(document.ActiveProfiles[i])
	}
	for i := range document.Profiles {
		profile := &document.Profiles[i]
		profile.ID = expand(profile.ID)
		content, err := interpolateProfile(profile.Content, expand)
		if err != nil {
			return SettingsDocument{}, err
		}
		profile.Content = content
	}
	return document, nil
}

func interpolateSettingsValue(value string, properties map[string]string) string {
	seen := map[string]bool{}
	for i := 0; i < maxSettingsInterpolation && len(value) <= DefaultSettingsBytes && !seen[value]; i++ {
		seen[value] = true
		next := settingsExpression.ReplaceAllStringFunc(value, func(expression string) string {
			if replacement, exists := properties[expression[2:len(expression)-1]]; exists {
				return replacement
			}
			return expression
		})
		if next == value {
			break
		}
		value = next
	}
	return value
}

func interpolateProfile(content string, expand func(string) string) (string, error) {
	decoder := xml.NewDecoder(strings.NewReader(content))
	var output bytes.Buffer
	encoder := xml.NewEncoder(&output)
	for {
		token, err := decoder.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return "", fmt.Errorf(invalidSettingsXML)
		}
		if text, ok := token.(xml.CharData); ok {
			token = xml.CharData(expand(string(text)))
		}
		if err = encoder.EncodeToken(token); err != nil {
			return "", fmt.Errorf(invalidSettingsXML)
		}
		if output.Len() > DefaultSettingsBytes {
			return "", fmt.Errorf(settingsLimit)
		}
	}
	if err := encoder.Flush(); err != nil {
		return "", fmt.Errorf(invalidSettingsXML)
	}
	return output.String(), nil
}
