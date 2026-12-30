package mavenexec

import (
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/winezer0/scago/maven"
)

const (
	effectiveProjects        = "projects"
	effectiveProject         = "project"
	effectiveInvalid         = "invalid Maven effective reactor output"
	dependencyPluginArtifact = "maven-dependency-plugin"
	mavenPluginGroup         = "org.apache.maven.plugins"
	maximumEffectiveBytes    = 64 << 20
)

type effectiveProjectModel struct {
	Group   string `xml:"groupId"`
	Name    string `xml:"artifactId"`
	Version string `xml:"version"`
	Build   struct {
		Plugins []struct {
			Group         string `xml:"groupId"`
			Name          string `xml:"artifactId"`
			Configuration struct {
				Content string `xml:",innerxml"`
			} `xml:"configuration"`
			Executions []struct {
				ID            string `xml:"id"`
				Configuration struct {
					Content string `xml:",innerxml"`
				} `xml:"configuration"`
			} `xml:"executions>execution"`
		} `xml:"plugins>plugin"`
	} `xml:"build"`
}

func (model effectiveProjectModel) key() string {
	return model.Group + "\x00" + model.Name + "\x00" + model.Version
}

// The aggregator help goal reports the selected reactor, independently of tree
// output. This verifies skipped/missing modules without reconstructing activation.
// Validate XML depth before unmarshalling; project plugin configuration is untrusted.
func readEffectiveProjects(ctx context.Context, input []byte) ([]effectiveProjectModel, error) {
	if len(input) > maximumEffectiveBytes {
		return nil, fmt.Errorf(effectiveInvalid)
	}
	decoder := xml.NewDecoder(bytes.NewReader(input))
	depth, roots := 0, 0
	var root string
	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		token, err := decoder.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf(effectiveInvalid)
		}
		switch value := token.(type) {
		case xml.StartElement:
			if depth == 0 {
				roots++
				root = value.Name.Local
			}
			depth++
			if depth > maven.DefaultMaxDepth {
				return nil, fmt.Errorf(effectiveInvalid)
			}
		case xml.EndElement:
			depth--
		case xml.Directive:
			return nil, fmt.Errorf(effectiveInvalid)
		case xml.CharData:
			if depth == 0 && strings.TrimSpace(string(value)) != "" {
				return nil, fmt.Errorf(effectiveInvalid)
			}
		}
	}
	if roots != 1 || depth != 0 {
		return nil, fmt.Errorf(effectiveInvalid)
	}
	return decodeEffectiveProjects(input, root)
}

func decodeEffectiveProjects(input []byte, root string) ([]effectiveProjectModel, error) {
	var models []effectiveProjectModel
	switch root {
	case effectiveProject:
		var model effectiveProjectModel
		if xml.Unmarshal(input, &model) != nil {
			return nil, fmt.Errorf(effectiveInvalid)
		}
		models = append(models, model)
	case effectiveProjects:
		var wire struct {
			Projects []effectiveProjectModel `xml:"project"`
		}
		if xml.Unmarshal(input, &wire) != nil {
			return nil, fmt.Errorf(effectiveInvalid)
		}
		models = wire.Projects
	default:
		return nil, fmt.Errorf(effectiveInvalid)
	}
	if len(models) == 0 {
		return nil, fmt.Errorf(effectiveInvalid)
	}
	seen := map[string]bool{}
	for _, model := range models {
		if model.Group == "" || model.Name == "" || model.Version == "" || seen[model.key()] {
			return nil, fmt.Errorf(effectiveInvalid)
		}
		seen[model.key()] = true
	}
	return models, nil
}

func (model effectiveProjectModel) unfiltered() bool {
	for _, plugin := range model.Build.Plugins {
		if plugin.Name != dependencyPluginArtifact || plugin.Group != "" && plugin.Group != mavenPluginGroup {
			continue
		}
		if !unfilteredTreeConfiguration(plugin.Configuration.Content) {
			return false
		}
		for _, execution := range plugin.Executions {
			if execution.ID == "default-cli" && !unfilteredTreeConfiguration(execution.Configuration.Content) {
				return false
			}
		}
	}
	return true
}

func unfilteredTreeConfiguration(content string) bool {
	decoder := xml.NewDecoder(strings.NewReader(content))
	for {
		token, err := decoder.Token()
		if errors.Is(err, io.EOF) {
			return true
		}
		if err != nil {
			return false
		}
		if start, ok := token.(xml.StartElement); ok {
			var value maven.Field
			if decoder.DecodeElement(&value, &start) != nil {
				return false
			}
			if !unfilteredTreeValue(start.Name.Local, strings.TrimSpace(value.Value)) {
				return false
			}
		}
	}
}

func unfilteredTreeValue(name, value string) bool {
	switch name {
	case "includes", "excludes", "scope":
		return value == ""
	case "skip":
		return value == "false" || value == ""
	case "verbose", "appendOutput":
		return value == "false" || value == ""
	}
	return true
}
