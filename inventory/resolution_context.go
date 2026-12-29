package inventory

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
)

const (
	invalidResolutionContextIdentity = "invalid resolution context identity"
	resolutionContextPropertyValues  = "resolution context must not publish property values"
)

// ResolutionContext records effective, reproducible resolver inputs. Property
// values and repository credentials are represented only by Fingerprint.
// Independently merged results retain their contexts in Results, not here.
type ResolutionContext struct {
	Policy      string `json:"policy"`
	Fingerprint string `json:"fingerprint"`
	SourcePath  string `json:"source_path"`
	Limits      Limits `json:"limits"`
	// Maven is absent when the producer did not report Maven resolver inputs.
	Maven *MavenResolutionContext `json:"maven,omitempty"`
}

// MavenResolutionContext records Maven-specific inputs without imposing them
// on other ecosystems or native-engine adapters. Unknown inputs remain absent.
type MavenResolutionContext struct {
	Mode                     string                     `json:"mode,omitempty"`
	Configuration            *MavenConfigurationContext `json:"configuration,omitempty"`
	Command                  *MavenCommandContext       `json:"command,omitempty"`
	Exploration              MavenExplorationLimits     `json:"exploration"`
	MetadataLimits           MavenMetadataLimits        `json:"metadata_limits"`
	Environment              MavenEnvironment           `json:"environment"`
	PropertyNames            []string                   `json:"property_names,omitempty"`
	Repositories             []ResolutionRepository     `json:"repositories,omitempty"`
	Workspace                bool                       `json:"workspace"`
	AllowProjectRepositories bool                       `json:"allow_project_repositories"`
	Offline                  bool                       `json:"offline"`
	HasLocalSource           bool                       `json:"has_local_source"`
	HasRemoteSource          bool                       `json:"has_remote_source"`
	HasVersionCatalog        bool                       `json:"has_version_catalog"`
	MaxModels                int                        `json:"max_models"`
	MaxModelDepth            int                        `json:"max_model_depth"`
	MaxGraphDepth            int                        `json:"max_graph_depth"`
	MaxSourceBytes           int                        `json:"max_source_bytes"`
	MaxSourceDepth           int                        `json:"max_source_depth"`
	MaxMetadataBytes         int                        `json:"max_metadata_bytes"`
	MaxMetadataDepth         int                        `json:"max_metadata_depth"`
	AttemptTimeoutNanos      int64                      `json:"attempt_timeout_nanos"`
}

// ResolutionRepository is a credential-free repository or mirror definition.
type ResolutionRepository struct {
	ID              string `json:"id"`
	URL             string `json:"url"`
	Layout          string `json:"layout,omitempty"`
	MirrorOf        string `json:"mirror_of,omitempty"`
	MirrorOfLayouts string `json:"mirror_of_layouts,omitempty"`
	Blocked         bool   `json:"blocked,omitempty"`
	Releases        *bool  `json:"releases,omitempty"`
	Snapshots       *bool  `json:"snapshots,omitempty"`
}

// UnmarshalJSON rejects unsupported context layouts instead of silently losing
// resolver inputs. This includes the earlier unpublished flat 1.3 draft.
// The receiver is assigned only after the complete context has been validated.
func (context *ResolutionContext) UnmarshalJSON(data []byte) error {
	type wire ResolutionContext
	var decoded wire
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&decoded); err != nil {
		return fmt.Errorf("%w: %v", ErrInvalidResult, err)
	}
	value := ResolutionContext(decoded)
	if err := value.validate(); err != nil {
		return err
	}
	*context = value
	return nil
}

func (context *ResolutionContext) validate() error {
	if context == nil {
		return nil
	}
	fingerprint, err := hex.DecodeString(context.Fingerprint)
	if err != nil || len(fingerprint) != sha256.Size || strings.TrimSpace(context.Policy) == "" {
		return fmt.Errorf(invalidResolutionContextIdentity)
	}
	if context.Maven == nil {
		return nil
	}
	if err := context.Maven.validateExecution(); err != nil {
		return err
	}
	if context.Maven.Mode != MavenModeCommand {
		if err := context.Maven.Exploration.Validate(); err != nil {
			return err
		}
		if err := context.Maven.MetadataLimits.Validate(); err != nil {
			return err
		}
	}
	if err := context.Maven.Environment.Validate(); err != nil {
		return err
	}
	if len(context.Maven.Environment.Properties) != 0 {
		return fmt.Errorf(resolutionContextPropertyValues)
	}
	return nil
}

func ownResolutionContext(context *ResolutionContext) *ResolutionContext {
	if context == nil {
		return nil
	}
	owned := *context
	if context.Maven == nil {
		return &owned
	}
	maven := *context.Maven
	owned.Maven = &maven
	if context.Maven.Configuration != nil {
		configuration := *context.Maven.Configuration
		configuration.Sources = slices.Clone(configuration.Sources)
		owned.Maven.Configuration = &configuration
	}
	if context.Maven.Command != nil {
		command := *context.Maven.Command
		owned.Maven.Command = &command
	}
	owned.Maven.Environment = context.Maven.Environment.Clone()
	owned.Maven.PropertyNames = slices.Clone(context.Maven.PropertyNames)
	owned.Maven.Repositories = slices.Clone(context.Maven.Repositories)
	for i := range owned.Maven.Repositories {
		repository := &owned.Maven.Repositories[i]
		if repository.Releases != nil {
			value := *repository.Releases
			repository.Releases = &value
		}
		if repository.Snapshots != nil {
			value := *repository.Snapshots
			repository.Snapshots = &value
		}
	}
	return &owned
}
