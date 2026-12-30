package inventory

import (
	"encoding/hex"
	"fmt"
)

const (
	MavenModeStatic                 = "static"
	MavenModeCommand                = "command"
	MavenSettingsGlobal             = "global"
	MavenSettingsUser               = "user"
	MavenSettingsProject            = "project"
	invalidMavenMode                = "%w: invalid Maven resolution mode"
	invalidMavenConfigurationSource = "%w: invalid Maven configuration source"
	missingMavenCommandContext      = "%w: missing Maven command context"
	unexpectedMavenCommandContext   = "%w: command context in static resolution"
)

// MavenConfigurationSource identifies accepted settings bytes without publishing
// their content or credentials. Discovered distinguishes opted-in host discovery.
type MavenConfigurationSource struct {
	Kind       string `json:"kind"`
	Path       string `json:"path"`
	SHA256     string `json:"sha256"`
	Discovered bool   `json:"discovered,omitempty"`
}

// MavenConfigurationContext records configuration provenance, never credentials.
type MavenConfigurationContext struct {
	DiscoverHost    bool                       `json:"discover_host"`
	LocalRepository string                     `json:"local_repository,omitempty"`
	Sources         []MavenConfigurationSource `json:"sources,omitempty"`
}

// MavenCommandContext describes an actual command observation. It is separate
// from the static target environment; unknown command/JVM facts stay absent.
type MavenCommandContext struct {
	TimeoutNanos int64   `json:"timeout_nanos,omitempty"`
	MaxTreeBytes int64   `json:"max_tree_bytes,omitempty"`
	MaxTreeDepth int     `json:"max_tree_depth,omitempty"`
	Executable   string  `json:"executable"` // Selected standard Maven launcher, not the Java binary or platform shell.
	Plugin       string  `json:"plugin"`
	MavenVersion string  `json:"maven_version,omitempty"`
	JavaVersion  string  `json:"java_version,omitempty"`
	OS           MavenOS `json:"os,omitempty"`
	ExitCode     int     `json:"exit_code"`
}

func validConfigurationSource(source MavenConfigurationSource) bool {
	data, err := hex.DecodeString(source.SHA256)
	return err == nil && len(data) == 32 && source.Path != "" && (source.Kind == MavenSettingsGlobal || source.Kind == MavenSettingsUser || source.Kind == MavenSettingsProject)
}

func (context MavenResolutionContext) validateExecution() error {
	if context.Mode != "" && context.Mode != MavenModeStatic && context.Mode != MavenModeCommand {
		return fmt.Errorf(invalidMavenMode, ErrInvalidResult)
	}
	if context.Configuration != nil {
		for _, source := range context.Configuration.Sources {
			if !validConfigurationSource(source) {
				return fmt.Errorf(invalidMavenConfigurationSource, ErrInvalidResult)
			}
		}
	}
	if context.Mode == MavenModeCommand {
		if context.Command == nil || context.Command.Executable == "" || context.Command.Plugin == "" {
			return fmt.Errorf(missingMavenCommandContext, ErrInvalidResult)
		}
		if context.Command.TimeoutNanos < 0 || context.Command.MaxTreeBytes < 0 || context.Command.MaxTreeDepth < 0 {
			return fmt.Errorf(invalidMavenMode, ErrInvalidResult)
		}
	} else if context.Command != nil {
		return fmt.Errorf(unexpectedMavenCommandContext, ErrInvalidResult)
	}
	return nil
}
