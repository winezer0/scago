package maven

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/xml"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"strings"

	"github.com/winezer0/scago/inventory"
)

const (
	extensionBuildKind         = "build"
	extensionPluginKind        = "plugin"
	extensionCoreKind          = "core"
	coreNamespace              = "http://maven.apache.org/EXTENSIONS/1.0.0"
	coreNamespace11            = "http://maven.apache.org/EXTENSIONS/1.1.0"
	extensionDescriptorMessage = "Dependency descriptor build extensions are not executed by Maven's artifact descriptor reader; no consumer graph impact."
)

// Extension declarations stay separate from model errors: their impact depends
// on whether the model is built as a project, read as a dependency, or imported
// solely for dependencyManagement. No extension code or JAR is executed.
type modelExtension struct {
	Coordinate
	kind, profile      string
	enabled, inherited Field
	managed            bool
	customDependencies bool
	reference          inventory.Reference
}

func modelExtensions(elements []Element) ([]modelExtension, error) {
	var result []modelExtension
	for _, element := range elements {
		if element.XMLName.Local != "build" {
			continue
		}
		var build struct {
			Extensions []Coordinate      `xml:"extensions>extension"`
			Plugins    []extensionPlugin `xml:"plugins>plugin"`
			Managed    []extensionPlugin `xml:"pluginManagement>plugins>plugin"`
		}
		if err := xml.Unmarshal([]byte("<build>"+element.Content+"</build>"), &build); err != nil {
			return nil, err
		}
		for i, coordinate := range build.Extensions {
			result = append(result, modelExtension{Coordinate: coordinate, kind: extensionBuildKind, enabled: Field{Present: true, Value: "true"}, reference: inventory.Reference{NodeID: fmt.Sprintf("build/extensions/extension/%d", i)}})
		}
		for i, plugin := range append(build.Plugins, build.Managed...) {
			if text(plugin.GroupID) == "" {
				plugin.GroupID = Field{Present: true, Value: "org.apache.maven.plugins"}
			}
			managed := i >= len(build.Plugins)
			nodeID := fmt.Sprintf("build/plugins/plugin/%d/extensions", i)
			if managed {
				nodeID = fmt.Sprintf("build/pluginManagement/plugins/plugin/%d/extensions", i-len(build.Plugins))
			}
			result = append(result, modelExtension{Coordinate: plugin.Coordinate, kind: extensionPluginKind, enabled: plugin.Extensions, inherited: plugin.Inherited, managed: managed, customDependencies: len(plugin.Dependencies) > 0, reference: inventory.Reference{NodeID: nodeID}})
		}
	}
	return result, nil
}

type extensionPlugin struct {
	Coordinate
	Extensions   Field        `xml:"extensions"`
	Inherited    Field        `xml:"inherited"`
	Dependencies []Dependency `xml:"dependencies>dependency"`
}

func (r *resolution) checkExtensions(m *effectiveModel, elements []Element, profile string) {
	extensions, err := modelExtensions(elements)
	m.extensions = append(m.extensions, r.extensionDeclarations(m, extensions, err, profile)...)
}

func (r *resolution) extensionDeclarations(m *effectiveModel, extensions []modelExtension, err error, profile string) []modelExtension {
	if err != nil {
		issue := diagnostic(diagnosticInvalidModel, invalidModelMessage, m.reference.Location.Path)
		issue.Profile, issue.Evidence = profile, []inventory.Reference{m.reference}
		m.diagnostics = append(m.diagnostics, issue)
		return nil
	}
	result := make([]modelExtension, 0, len(extensions))
	for _, extension := range extensions {
		nodeID := extension.reference.NodeID
		if profile != "" {
			nodeID = "profiles/" + profile + "/" + nodeID
		}
		extension.reference, extension.profile = m.reference, profile
		extension.reference.NodeID = nodeID
		result = append(result, extension)
	}
	return result
}

// Merge plugin flags/version together with coordinates. A child can disable an
// inherited extension; pluginManagement alone never activates a plugin.
func (m *effectiveModel) inheritExtensions(parent []modelExtension) {
	var result []modelExtension
	positions := map[string]int{}
	appendDeclaration := func(extension modelExtension, inherited bool) {
		if inherited && strings.EqualFold(m.expand(text(extension.inherited)), "false") {
			return
		}
		key := extension.kind + ":" + m.expand(text(extension.GroupID)) + ":" + m.expand(text(extension.ArtifactID))
		if extension.managed {
			key = "managed:" + key
		}
		if index, ok := positions[key]; ok {
			prior := &result[index]
			prior.customDependencies = prior.customDependencies || extension.customDependencies
			if !prior.Version.Present {
				prior.Version = extension.Version
			}
			if !prior.enabled.Present {
				prior.enabled, prior.reference, prior.profile = extension.enabled, extension.reference, extension.profile
			}
			if !prior.inherited.Present {
				prior.inherited = extension.inherited
			}
			return
		}
		positions[key] = len(result)
		result = append(result, extension)
	}
	for _, extension := range m.extensions {
		appendDeclaration(extension, false)
	}
	for _, extension := range parent {
		appendDeclaration(extension, true)
	}
	m.extensions = result
}

func extensionActive(extension modelExtension) bool {
	return !extension.managed && (strings.EqualFold(text(extension.enabled), "true") || strings.Contains(text(extension.enabled), "${"))
}

func (m *effectiveModel) activeExtensions() []modelExtension {
	return m.extensionView(false)
}

func (m *effectiveModel) extensionView(observeOnly bool) []modelExtension {
	var result []modelExtension
	expand := m.expand
	if observeOnly {
		expand = m.observe
	}
	pluginKey := func(extension modelExtension) string {
		return expand(text(extension.GroupID)) + ":" + expand(text(extension.ArtifactID))
	}
	management := map[string]modelExtension{}
	for _, extension := range m.extensions {
		if extension.managed {
			management[pluginKey(extension)] = extension
		}
	}
	for _, extension := range m.extensions {
		if managed, ok := management[pluginKey(extension)]; ok {
			extension = injectExtensionManagement(extension, managed)
		}
		extension.enabled.Value = expand(text(extension.enabled))
		if !extensionActive(extension) {
			continue
		}
		extension.GroupID.Value, extension.ArtifactID.Value, extension.Version.Value = expand(text(extension.GroupID)), expand(text(extension.ArtifactID)), expand(text(extension.Version))
		result = append(result, extension)
	}
	return result
}

func injectExtensionManagement(extension, managed modelExtension) modelExtension {
	if extension.kind != extensionPluginKind || extension.managed {
		return extension
	}
	extension.customDependencies = extension.customDependencies || managed.customDependencies
	if !extension.Version.Present {
		extension.Version = managed.Version
	}
	if !extension.enabled.Present {
		extension.enabled, extension.reference, extension.profile = managed.enabled, managed.reference, managed.profile
	}
	return extension
}

func (m *effectiveModel) extensionDiagnostics(project bool) []inventory.Diagnostic {
	var result []inventory.Diagnostic
	for _, extension := range m.extensionView(!project) {
		result = append(result, extensionDiagnostic(extension, dependencyArtifact(Dependency{Coordinate: extension.Coordinate}).gav(), project))
	}
	return result
}

func extensionDiagnostic(extension modelExtension, coordinate string, project bool) inventory.Diagnostic {
	message := unsupportedExtensionMessage
	if !project {
		message = extensionDescriptorMessage
	}
	issue := diagnostic(diagnosticUnsupportedExtension, fmt.Sprintf("%s Extension (%s): %s.", message, extension.kind, coordinate), extension.reference.Location.Path)
	issue.Profile, issue.Evidence = extension.profile, []inventory.Reference{extension.reference}
	if !project {
		issue.Category, issue.CoverageImpact = inventory.DiagnosticPolicy, inventory.CoverageNone
	}
	return issue
}

// Search only within the supplied source snapshot. The nearest .mvn directory
// defines the invocation root; neither host ancestors nor ~/.m2 are inspected.
// Read once before scenario exploration so all modules use the same bytes.
func (sources *projectSources) readCoreExtensions(ctx context.Context) {
	mvn, err := sources.mavenDirectory(ctx)
	if mvn == "" {
		return
	}
	filename := path.Join(mvn, "extensions.xml")
	if err != nil {
		sources.coreExtensionError(filename, nil)
		return
	}
	data, err := readSnapshot(ctx, sources.fs, filename, sources.options.MaxBytes, sources.budget.metadata)
	if errors.Is(err, fs.ErrNotExist) {
		return
	}
	if err != nil {
		if metadataFailure(err) {
			sources.coreExtensions = append(sources.coreExtensions, sources.budget.metadata.issues...)
			return
		}
		sources.coreExtensionError(filename, nil)
		return
	}
	depth := sources.options.MaxDepth
	if depth <= 0 {
		depth = DefaultMaxDepth
	}
	xmlData := bytes.TrimPrefix(data, []byte{0xef, 0xbb, 0xbf})
	if validateXMLDocument(ctx, xmlData, depth, "extensions", coreNamespace, coreNamespace11) != nil {
		sources.coreExtensionError(filename, data)
		return
	}
	var document struct {
		Extensions []Coordinate `xml:"extension"`
	}
	if decoder(xmlData).Decode(&document) != nil {
		sources.coreExtensionError(filename, data)
		return
	}
	if err := sources.budget.metadata.retain(fileModelPrefix+filename, filename, int64(len(data))); err != nil {
		sources.coreExtensions = append(sources.coreExtensions, sources.budget.metadata.issues...)
		return
	}
	digest := sha256.Sum256(data)
	for i, coordinate := range document.Extensions {
		reference := sourceReference(filename, hex.EncodeToString(digest[:]), sources.options.Origin)
		reference.NodeID = fmt.Sprintf("extensions/extension/%d", i)
		extension := modelExtension{Coordinate: coordinate, kind: extensionCoreKind, reference: reference}
		gav := strings.Join([]string{text(coordinate.GroupID), text(coordinate.ArtifactID), text(coordinate.Version)}, ":")
		sources.coreExtensions = append(sources.coreExtensions, extensionDiagnostic(extension, gav, true))
	}
}

func (sources *projectSources) coreExtensionError(filename string, data []byte) {
	issue := diagnostic(diagnosticInvalidModel, "Maven core extensions could not be read or validated; custom model behavior is unknown.", filename)
	snapshot := ""
	if data != nil {
		digest := sha256.Sum256(data)
		snapshot = hex.EncodeToString(digest[:])
	}
	issue.Evidence = []inventory.Reference{sourceReference(filename, snapshot, sources.options.Origin)}
	sources.coreExtensions = append(sources.coreExtensions, issue)
}
