package mavenrepo

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"strings"
)

// Rewrite only routing IDs. Properties, activation, transport policy and unknown
// repository children remain in the native profile rather than being projected
// through the static reader's smaller Repository DTO.
func rewriteProfileRepositories(content string, rename func(Repository) string) (string, error) {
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
		if start, ok := token.(xml.StartElement); ok && (start.Name.Local == "repository" || start.Name.Local == "pluginRepository") {
			if err := writeNativeRepository(decoder, encoder, start, rename); err != nil {
				return "", err
			}
			continue
		}
		if err := encoder.EncodeToken(token); err != nil {
			return "", fmt.Errorf(invalidSettingsXML)
		}
	}
	if encoder.Flush() != nil {
		return "", fmt.Errorf(invalidSettingsXML)
	}
	return output.String(), nil
}

func writeNativeRepository(decoder *xml.Decoder, encoder *xml.Encoder, start xml.StartElement, rename func(Repository) string) error {
	var raw profileXML
	if decoder.DecodeElement(&raw, &start) != nil {
		return fmt.Errorf(invalidSettingsXML)
	}
	repository, err := ReadRepository(raw.Content)
	if err != nil {
		return err
	}
	if err = encoder.EncodeToken(start); err != nil {
		return fmt.Errorf(invalidSettingsXML)
	}
	inner := xml.NewDecoder(strings.NewReader(raw.Content))
	depth := 0
	for {
		token, err := inner.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return fmt.Errorf(invalidSettingsXML)
		}
		if item, ok := token.(xml.StartElement); ok && depth == 0 && item.Name.Local == "id" {
			if inner.Skip() != nil || encoder.EncodeElement(rename(repository), item) != nil {
				return fmt.Errorf(invalidSettingsXML)
			}
			continue
		}
		switch token.(type) {
		case xml.StartElement:
			depth++
		case xml.EndElement:
			depth--
		}
		if encoder.EncodeToken(token) != nil {
			return fmt.Errorf(invalidSettingsXML)
		}
	}
	if encoder.EncodeToken(start.End()) != nil {
		return fmt.Errorf(invalidSettingsXML)
	}
	return nil
}
