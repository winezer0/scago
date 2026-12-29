package inventory

import "fmt"

const (
	DefaultMavenMaxAttempts             = 128
	DefaultMavenMaxCompleted            = 16
	invalidMavenExplorationLimits       = "Maven exploration limits must be positive after applying defaults"
	DefaultMavenReadBytes         int64 = 1 << 30
	DefaultMavenRetainedBytes     int64 = 512 << 20
	invalidMavenMetadataLimits          = "Maven metadata limits must be positive after applying defaults"
)

// MavenExplorationLimits bounds one independent exploration, including module
// ownership probes. Completed scenarios can contain multiple module graphs.
// Zero selects the default; negative values are invalid. A limit never proves
// exploration exhaustive: pending hypotheses must remain explicit coverage gaps.
type MavenExplorationLimits struct {
	MaxAttempts  int `json:"max_attempts"`
	MaxCompleted int `json:"max_completed"`
}

// Defaults replaces zero values without changing explicit or invalid values.
func (limits MavenExplorationLimits) Defaults() MavenExplorationLimits {
	if limits.MaxAttempts == 0 {
		limits.MaxAttempts = DefaultMavenMaxAttempts
	}
	if limits.MaxCompleted == 0 {
		limits.MaxCompleted = DefaultMavenMaxCompleted
	}
	return limits
}

// Validate requires effective positive limits. Call Defaults for SDK inputs;
// persisted contexts must already carry the effective values.
func (limits MavenExplorationLimits) Validate() error {
	if limits.MaxAttempts <= 0 || limits.MaxCompleted <= 0 {
		return fmt.Errorf(invalidMavenExplorationLimits)
	}
	return nil
}

// MavenMetadataLimits applies to one Resolve call, across entries and scenarios.
// Read bytes count bytes delivered to SDK readers, including failed reads and
// retries. A single probe byte may cross MaxReadBytes to distinguish EOF exactly
// at the boundary. Callback inputs count bytes returned to the SDK, not hidden
// callback I/O. Retained bytes are accepted input sizes represented in task-local
// metadata stores; they are not Go heap usage. Cache hits are not charged again.
// Zero selects bounded defaults; negative values are invalid.
type MavenMetadataLimits struct {
	MaxReadBytes     int64 `json:"max_read_bytes"`
	MaxRetainedBytes int64 `json:"max_retained_bytes"`
}

// Defaults resolves zero fields without altering explicit or invalid values.
func (limits MavenMetadataLimits) Defaults() MavenMetadataLimits {
	if limits.MaxReadBytes == 0 {
		limits.MaxReadBytes = DefaultMavenReadBytes
	}
	if limits.MaxRetainedBytes == 0 {
		limits.MaxRetainedBytes = DefaultMavenRetainedBytes
	}
	return limits
}

// Validate requires effective positive limits, including in persisted contexts.
func (limits MavenMetadataLimits) Validate() error {
	if limits.MaxReadBytes <= 0 || limits.MaxRetainedBytes <= 0 {
		return fmt.Errorf(invalidMavenMetadataLimits)
	}
	return nil
}
