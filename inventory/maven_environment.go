package inventory

import (
	"fmt"
	"maps"
	"slices"
	"strings"
)

// FlagMavenEnvironment identifies the explicit target-environment JSON file.
const FlagMavenEnvironment = "maven-environment"

// MavenJDKFallback is the versioned production policy, not a literal JDK.
const MavenJDKFallback = "java>=7/v1"

// MavenEnvironment describes the target build environment, never the scan host.
// Empty fields mean unknown. Properties are explicit Maven user properties.
type MavenEnvironment struct {
	JVMBitness   int                `json:"jvm_bitness,omitempty"`
	LinuxRelease *MavenLinuxRelease `json:"linux_release,omitempty"`
	OS           MavenOS            `json:"os,omitempty"`
	JDK          string             `json:"jdk,omitempty"`
	JDKPolicy    string             `json:"jdk_policy,omitempty"`
	Profiles     []string           `json:"profiles,omitempty"`
	Properties   map[string]string  `json:"properties,omitempty"`
}

// Clone freezes mutable target facts, profiles and properties for one execution.
func (environment MavenEnvironment) Clone() MavenEnvironment {
	if environment.LinuxRelease != nil {
		release := *environment.LinuxRelease
		release.IDLike = slices.Clone(release.IDLike)
		if release.VersionID != nil {
			version := *release.VersionID
			release.VersionID = &version
		}
		environment.LinuxRelease = &release
	}
	environment.Profiles = slices.Clone(environment.Profiles)
	environment.Properties = maps.Clone(environment.Properties)
	return environment
}

// Equal compares effective configuration. Unknown and observed-absent release
// fields remain distinct; omitted and empty profile/property collections are alike.
// Profile order is retained because explicit activation/deactivation order can matter.
func (environment MavenEnvironment) Equal(other MavenEnvironment) bool {
	return environment.JVMBitness == other.JVMBitness && equalLinuxRelease(environment.LinuxRelease, other.LinuxRelease) && environment.OS == other.OS && environment.JDK == other.JDK && environment.JDKPolicy == other.JDKPolicy && slices.Equal(environment.Profiles, other.Profiles) && maps.Equal(environment.Properties, other.Properties)
}

// MavenOS holds explicit Java os.name/os.arch/os.version target facts.
// Empty fields remain unknown; OS families are derived from a known OS name.
type MavenOS struct {
	Name    string `json:"name,omitempty"`
	Arch    string `json:"arch,omitempty"`
	Version string `json:"version,omitempty"`
}

// MavenLinuxRelease records observed target release facts, independently of the
// scanner filesystem. Nil means unknown; a non-nil value with empty ID explicitly
// means no usable release. VersionID nil and IDLike nil mean unobserved fields;
// VersionAbsent marks an observed missing version; a pointer to "" is a
// present empty value. An empty non-nil IDLike slice means known absent likenesses.
type MavenLinuxRelease struct {
	ID            string   `json:"id"`
	VersionAbsent bool     `json:"version_absent,omitempty"`
	VersionID     *string  `json:"version_id,omitempty"`
	IDLike        []string `json:"id_like"`
}

const invalidMavenTargetFacts = "invalid Maven target facts"

// Validate rejects malformed explicit facts without guessing replacement values.
func (environment MavenEnvironment) Validate() error {
	if environment.JVMBitness != 0 && environment.JVMBitness != 32 && environment.JVMBitness != 64 {
		return fmt.Errorf("%s: jvm_bitness must be 32, 64 or omitted", invalidMavenTargetFacts)
	}
	release := environment.LinuxRelease
	if release == nil {
		return nil
	}
	if release.ID == "" {
		if release.VersionID != nil || release.VersionAbsent || len(release.IDLike) > 0 {
			return fmt.Errorf("%s: absent release has other fields", invalidMavenTargetFacts)
		}
		return nil
	}
	if release.VersionAbsent && release.VersionID != nil {
		return fmt.Errorf("%s: release version is both present and absent", invalidMavenTargetFacts)
	}
	if !releaseToken(release.ID) {
		return fmt.Errorf("%s: invalid release ID", invalidMavenTargetFacts)
	}
	for _, like := range release.IDLike {
		if !releaseToken(like) {
			return fmt.Errorf("%s: invalid release likeness", invalidMavenTargetFacts)
		}
	}
	if release.VersionID != nil && strings.ContainsAny(*release.VersionID, "\r\n\x00") {
		return fmt.Errorf("%s: invalid release version", invalidMavenTargetFacts)
	}
	return nil
}

func releaseToken(value string) bool {
	return value != "" && strings.IndexFunc(value, func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '_' || r == '-' || r == '.')
	}) < 0
}

func equalLinuxRelease(a, b *MavenLinuxRelease) bool {
	if a == nil || b == nil {
		return a == b
	}
	if a.ID != b.ID || a.VersionAbsent != b.VersionAbsent || (a.IDLike == nil) != (b.IDLike == nil) || !slices.Equal(a.IDLike, b.IDLike) {
		return false
	}
	if a.VersionID == nil || b.VersionID == nil {
		return a.VersionID == b.VersionID
	}
	return *a.VersionID == *b.VersionID
}
