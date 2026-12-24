package inventory

import (
	"maps"
	"slices"
)

// FlagMavenEnvironment identifies the explicit target-environment JSON file.
const FlagMavenEnvironment = "maven-environment"

// MavenJDKFallback is the versioned production policy, not a literal JDK.
const MavenJDKFallback = "java>=7/v1"

// MavenEnvironment describes the target build environment, never the scan host.
// Empty fields mean unknown. Properties are explicit Maven user properties.
type MavenEnvironment struct {
	OS         MavenOS           `json:"os,omitempty"`
	JDK        string            `json:"jdk,omitempty"`
	JDKPolicy  string            `json:"jdk_policy,omitempty"`
	Profiles   []string          `json:"profiles,omitempty"`
	Properties map[string]string `json:"properties,omitempty"`
}

// Clone freezes mutable profile and property collections for one execution.
func (environment MavenEnvironment) Clone() MavenEnvironment {
	environment.Profiles = slices.Clone(environment.Profiles)
	environment.Properties = maps.Clone(environment.Properties)
	return environment
}

// Equal compares effective configuration, treating omitted and empty collections alike.
// Profile order is retained because explicit activation/deactivation order can matter.
func (environment MavenEnvironment) Equal(other MavenEnvironment) bool {
	return environment.OS == other.OS && environment.JDK == other.JDK && environment.JDKPolicy == other.JDKPolicy && slices.Equal(environment.Profiles, other.Profiles) && maps.Equal(environment.Properties, other.Properties)
}

// MavenOS holds explicit Java os.name/os.arch/os.version target facts.
// Empty fields remain unknown; OS families are derived from a known OS name.
type MavenOS struct {
	Name    string `json:"name,omitempty"`
	Arch    string `json:"arch,omitempty"`
	Version string `json:"version,omitempty"`
}
