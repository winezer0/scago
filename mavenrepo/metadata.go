package mavenrepo

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
)

// MaxMetadataBytes bounds a single uncompressed metadata response.
const MaxMetadataBytes = 16 << 20
const invalidMetadata = "invalid Maven version metadata"

// MetadataOptions supplies expected coordinates and an optional XML charset reader.
// RequireVersions distinguishes legacy scanner catalogs requiring a versions element.
type MetadataOptions struct {
	Group           string
	Artifact        string
	RequireVersions bool
	CharsetReader   func(string, io.Reader) (io.Reader, error)
}

// ReadMetadata checks the complete bounded XML document, including optional identity.
// Valid empty metadata returns an empty list and no error; it is not a missing route.
func ReadMetadata(reader io.Reader, options MetadataOptions) ([]string, error) {
	data, err := io.ReadAll(io.LimitReader(reader, MaxMetadataBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > MaxMetadataBytes {
		return nil, fmt.Errorf(invalidMetadata)
	}
	var document struct {
		XMLName    xml.Name `xml:"metadata"`
		Group      string   `xml:"groupId"`
		Artifact   string   `xml:"artifactId"`
		Versioning *struct {
			Versions *struct {
				Values []string `xml:"version"`
			} `xml:"versions"`
		} `xml:"versioning"`
	}
	decoder := xml.NewDecoder(bytes.NewReader(data))
	decoder.CharsetReader = options.CharsetReader
	if decoder.Decode(&document) != nil {
		return nil, fmt.Errorf(invalidMetadata)
	}
	for {
		token, err := decoder.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf(invalidMetadata)
		}
		switch token := token.(type) {
		case xml.CharData:
			if len(bytes.TrimSpace(token)) != 0 {
				return nil, fmt.Errorf(invalidMetadata)
			}
		case xml.Comment, xml.ProcInst:
		default:
			return nil, fmt.Errorf(invalidMetadata)
		}
	}
	if options.Group != "" && document.Group != "" && options.Group != document.Group || options.Artifact != "" && document.Artifact != "" && options.Artifact != document.Artifact {
		return nil, fmt.Errorf(invalidMetadata)
	}
	if document.Versioning == nil || document.Versioning.Versions == nil {
		if options.RequireVersions {
			return nil, fmt.Errorf(invalidMetadata)
		}
		return []string{}, nil
	}
	return document.Versioning.Versions.Values, nil
}
