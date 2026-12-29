package maven

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"io/fs"
	"path"

	"github.com/magiconair/properties"
	"github.com/winezer0/scago/inventory"
)

const (
	wrapperJar               = "wrapper/maven-wrapper.jar"
	takariWrapperGroup       = "io.takari"
	wrapperMetadataLimit     = 64 << 10
	wrapperArchiveEntryLimit = 4096
	wrapperMetadataAmbiguous = "mvn_wrapper_metadata_ambiguous"
)

// readWrapperJar inspects local bytes without loading classes or extracting the
// archive. A supplied JAR takes precedence over a future download declaration.
func (sources *projectSources) readWrapperJar(ctx context.Context, mvn string) (*wrapperInput, bool) {
	filename := path.Join(mvn, wrapperJar)
	data, err := readSnapshot(ctx, sources.fs, filename, sources.options.MaxBytes, sources.budget.metadata)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, false
	}
	if err != nil {
		return unknownWrapper(filename, sources.options.Origin), true
	}
	if err := sources.budget.metadata.retain(fileModelPrefix+filename, filename, int64(len(data))); err != nil {
		return unknownWrapper(filename, sources.options.Origin), true
	}
	digest := sha256.Sum256(data)
	ref := sourceReference(filename, hex.EncodeToString(digest[:]), sources.options.Origin)
	input := &wrapperInput{reference: ref}
	archive, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil || len(archive.File) > wrapperArchiveEntryLimit {
		return &wrapperInput{reference: ref, components: []inventory.Component{wrapperComponent(wrapperArtifact, "", ref)}}, true
	}
	for _, entry := range archive.File {
		if ctx.Err() != nil {
			return unknownWrapper(filename, sources.options.Origin), true
		}
		group := ""
		switch entry.Name {
		case "META-INF/maven/" + wrapperGroup + "/" + wrapperArtifact + "/pom.properties":
			group = wrapperGroup
		case "META-INF/maven/" + takariWrapperGroup + "/" + wrapperArtifact + "/pom.properties":
			group = takariWrapperGroup
		default:
			continue
		}
		metadata, err := wrapperMetadata(entry)
		if err != nil {
			input.issue = wrapperMetadataAmbiguous
			continue
		}
		loader := properties.Loader{Encoding: properties.ISO_8859_1, DisableExpansion: true}
		values, err := loader.LoadBytes(metadata)
		if err != nil {
			input.issue = wrapperMetadataAmbiguous
			continue
		}
		version, _ := values.Get(fieldVersion)
		actualGroup, _ := values.Get(fieldGroup)
		artifact, _ := values.Get(fieldArtifact)
		if actualGroup != group || artifact != wrapperArtifact || !wrapperVersionLiteral.MatchString(version) {
			input.issue = wrapperMetadataAmbiguous
			continue
		}
		evidence := ref
		evidence.NodeID = entry.Name
		component := wrapperComponent(wrapperArtifact, version, evidence)
		component.Namespace = group
		component.PURL = purl(Coordinate{GroupID: Field{Value: group}, ArtifactID: Field{Value: wrapperArtifact}}, version, nil)
		input.components = append(input.components, component)
	}
	if len(input.components) == 0 {
		input.components = []inventory.Component{wrapperComponent(wrapperArtifact, "", ref)}
	}
	if len(input.components) > 1 {
		input.issue = wrapperMetadataAmbiguous
	}
	return input, true
}

func wrapperMetadata(entry *zip.File) ([]byte, error) {
	if entry.UncompressedSize64 > wrapperMetadataLimit {
		return nil, ErrLimit
	}
	reader, err := entry.Open()
	if err != nil {
		return nil, err
	}
	data, readErr := io.ReadAll(io.LimitReader(reader, wrapperMetadataLimit+1))
	closeErr := reader.Close()
	if len(data) > wrapperMetadataLimit {
		return nil, ErrLimit
	}
	return data, errors.Join(readErr, closeErr)
}
