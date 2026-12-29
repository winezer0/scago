package maven

import (
	"bytes"
	"context"
	"encoding/xml"
	"io"
	"strings"
)

// snapshotPOMVersion preserves OpenSCA's tested selection: unclassified POM,
// greatest updated value, first entry on ties, then legacy timestamp/buildNumber.
// Invalid candidates are ignored; they do not terminate repository fallback.
func snapshotPOMVersion(ctx context.Context, data []byte, artifact Artifact, maxDepth int) (string, error) {
	if !mutableSnapshot(artifact.Version) {
		return "", invalidMetadata()
	}
	if err := validateMetadataXML(ctx, data, maxDepth); err != nil {
		return "", err
	}
	var metadata struct {
		XMLName  xml.Name `xml:"metadata"`
		Group    string   `xml:"groupId"`
		Name     string   `xml:"artifactId"`
		Version  string   `xml:"version"`
		Versions []struct {
			Extension  string `xml:"extension"`
			Classifier string `xml:"classifier"`
			Value      string `xml:"value"`
			Updated    string `xml:"updated"`
		} `xml:"versioning>snapshotVersions>snapshotVersion"`
		Timestamp   string `xml:"versioning>snapshot>timestamp"`
		BuildNumber string `xml:"versioning>snapshot>buildNumber"`
	}
	if err := decoder(data).Decode(&metadata); err != nil {
		return "", invalidMetadata()
	}
	if (strings.TrimSpace(metadata.Group) != "" && strings.TrimSpace(metadata.Group) != artifact.Group) ||
		(strings.TrimSpace(metadata.Name) != "" && strings.TrimSpace(metadata.Name) != artifact.Name) ||
		(strings.TrimSpace(metadata.Version) != "" && strings.TrimSpace(metadata.Version) != artifact.Version) {
		return "", invalidMetadata()
	}
	var selected, updated string
	for _, item := range metadata.Versions {
		value := strings.TrimSpace(item.Value)
		if strings.TrimSpace(item.Extension) != pomExtension || strings.TrimSpace(item.Classifier) != "" || !validSnapshotCandidate(value, artifact.Version) {
			continue
		}
		if selected == "" || strings.TrimSpace(item.Updated) > updated {
			selected, updated = value, strings.TrimSpace(item.Updated)
		}
	}
	if selected != "" {
		return selected, nil
	}
	legacy := artifact.Version[:len(artifact.Version)-len(snapshotSuffix)] + "-" + strings.TrimSpace(metadata.Timestamp) + "-" + strings.TrimSpace(metadata.BuildNumber)
	if validSnapshotCandidate(legacy, artifact.Version) {
		return legacy, nil
	}
	return "", invalidMetadata()
}

func validateMetadataXML(ctx context.Context, data []byte, maxDepth int) error {
	data = bytes.TrimPrefix(data, []byte{0xef, 0xbb, 0xbf})
	reader := decoder(data)
	depth, roots, elements := 0, 0, 0
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		token, err := reader.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return invalidMetadata()
		}
		switch token := token.(type) {
		case xml.StartElement:
			if depth == 0 {
				roots++
				if token.Name.Local != "metadata" || roots != 1 {
					return invalidMetadata()
				}
			}
			depth++
			elements++
			if depth > maxDepth || elements > maxElements {
				return invalidMetadata()
			}
		case xml.EndElement:
			depth--
		case xml.Directive:
			return invalidMetadata()
		case xml.CharData:
			if depth == 0 && strings.TrimSpace(string(token)) != "" {
				return invalidMetadata()
			}
		}
	}
	if roots != 1 {
		return invalidMetadata()
	}
	return nil
}
