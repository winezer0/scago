package inventory

import (
	"crypto/sha256"
	"encoding/hex"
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
	Policy                   string                 `json:"policy"`
	Fingerprint              string                 `json:"fingerprint"`
	Environment              Environment            `json:"environment"`
	PropertyNames            []string               `json:"property_names,omitempty"`
	Repositories             []ResolutionRepository `json:"repositories,omitempty"`
	SourcePath               string                 `json:"source_path"`
	Workspace                bool                   `json:"workspace"`
	AllowProjectRepositories bool                   `json:"allow_project_repositories"`
	Offline                  bool                   `json:"offline"`
	HasLocalSource           bool                   `json:"has_local_source"`
	HasRemoteSource          bool                   `json:"has_remote_source"`
	HasVersionCatalog        bool                   `json:"has_version_catalog"`
	Limits                   Limits                 `json:"limits"`
	MaxModels                int                    `json:"max_models"`
	MaxModelDepth            int                    `json:"max_model_depth"`
	MaxGraphDepth            int                    `json:"max_graph_depth"`
	MaxSourceBytes           int                    `json:"max_source_bytes"`
	MaxSourceDepth           int                    `json:"max_source_depth"`
	MaxMetadataBytes         int                    `json:"max_metadata_bytes"`
	MaxMetadataDepth         int                    `json:"max_metadata_depth"`
	AttemptTimeoutNanos      int64                  `json:"attempt_timeout_nanos"`
}

// ResolutionRepository is a credential-free repository or mirror definition.
type ResolutionRepository struct {
	ID        string `json:"id"`
	URL       string `json:"url"`
	MirrorOf  string `json:"mirror_of,omitempty"`
	Blocked   bool   `json:"blocked,omitempty"`
	Releases  *bool  `json:"releases,omitempty"`
	Snapshots *bool  `json:"snapshots,omitempty"`
}

func (context *ResolutionContext) validate() error {
	if context == nil {
		return nil
	}
	fingerprint, err := hex.DecodeString(context.Fingerprint)
	if err != nil || len(fingerprint) != sha256.Size || strings.TrimSpace(context.Policy) == "" {
		return fmt.Errorf(invalidResolutionContextIdentity)
	}
	if err := context.Environment.Maven.Validate(); err != nil {
		return err
	}
	if len(context.Environment.Maven.Properties) != 0 {
		return fmt.Errorf(resolutionContextPropertyValues)
	}
	return nil
}

func ownResolutionContext(context *ResolutionContext) *ResolutionContext {
	if context == nil {
		return nil
	}
	owned := *context
	owned.Environment = context.Environment.Clone()
	owned.PropertyNames = slices.Clone(context.PropertyNames)
	owned.Repositories = slices.Clone(context.Repositories)
	for i := range owned.Repositories {
		repository := &owned.Repositories[i]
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
