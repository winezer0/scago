package maven

import (
	"errors"
	"regexp"
	"strings"
	"time"

	"github.com/winezer0/scago/inventory"
	"github.com/winezer0/scago/versionaudit"
)

const (
	snapshotSuffix          = "-SNAPSHOT"
	snapshotTimestampLayout = "20060102.150405"
	pomExtension            = "pom"
	metadataFilename        = "maven-metadata.xml"
)

var timestampedSnapshot = regexp.MustCompile(`^(.+)-([0-9]{8}\.[0-9]{6})-([0-9]+)$`)

var errUnresolvedDescriptor = errors.New("Maven descriptor identity requires an effective model")

// Artifact identifies a requested Maven descriptor. Type/classifier identify the
// variant (resolved graph types are artifact extensions); all variants share the
// unclassified GAV POM. The original model type stays in declaration evidence.
type Artifact struct {
	Group, Name, Version string
	Type, Classifier     string
}

func (artifact Artifact) normalized() Artifact {
	artifact.Group, artifact.Name, artifact.Version = strings.TrimSpace(artifact.Group), strings.TrimSpace(artifact.Name), strings.TrimSpace(artifact.Version)
	artifact.Type, artifact.Classifier = strings.TrimSpace(artifact.Type), strings.TrimSpace(artifact.Classifier)
	return artifact
}

func (artifact Artifact) valid() bool {
	for _, value := range append(strings.Split(artifact.Group, "."), artifact.Name, artifact.Version) {
		if value == "" || value == "." || value == ".." || strings.ContainsAny(value, "/\\:$?#%\x00\r\n\t ") {
			return false
		}
	}
	return versionaudit.IsConcreteVersion(Ecosystem, artifact.Version)
}

func mutableSnapshot(version string) bool {
	return strings.HasSuffix(strings.ToUpper(version), snapshotSuffix)
}

// baseVersion follows OpenSCA's pinned-timestamp directory rule.
func baseVersion(version string) string {
	parts := timestampedSnapshot.FindStringSubmatch(version)
	if len(parts) == 0 {
		return version
	}
	if _, err := time.Parse(snapshotTimestampLayout, parts[2]); err != nil {
		return version
	}
	return parts[1] + snapshotSuffix
}

func (artifact Artifact) gav() string {
	return artifact.Group + ":" + artifact.Name + ":" + artifact.Version
}
func (artifact Artifact) directory() string {
	return strings.ReplaceAll(artifact.Group, ".", "/") + "/" + artifact.Name + "/" + baseVersion(artifact.Version)
}
func (artifact Artifact) pomPath(version string) string {
	return artifact.directory() + "/" + artifact.Name + "-" + version + "." + pomExtension
}

func validSnapshotCandidate(version, base string) bool {
	return mutableSnapshot(base) && !strings.ContainsAny(version, `/\:$?#%`) &&
		version != base && baseVersion(version) == base[:len(base)-len(snapshotSuffix)]+snapshotSuffix
}

func descriptorIdentity(pom POM) Artifact {
	group, version := text(pom.GroupID), text(pom.Version)
	if pom.Parent != nil {
		if group == "" {
			group = text(pom.Parent.GroupID)
		}
		if version == "" {
			version = text(pom.Parent.Version)
		}
	}
	return Artifact{Group: group, Name: text(pom.ArtifactID), Version: version}
}

func validateDescriptor(pom POM, artifact Artifact) error {
	identity := descriptorIdentity(pom)
	if strings.Contains(identity.Group+identity.Name+identity.Version, "${") {
		return errUnresolvedDescriptor
	}
	if identity.Group != artifact.Group || identity.Name != artifact.Name ||
		(identity.Version != artifact.Version && identity.Version != baseVersion(artifact.Version)) {
		return invalidMetadata()
	}
	return nil
}

func invalidMetadata() error { return inventory.ErrInvalidMetadata }
