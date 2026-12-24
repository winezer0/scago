package inventory

import (
	"bytes"
	"encoding/json"
)

// Environment groups task-local source-analysis inputs by ecosystem. Unsupported
// ecosystems are rejected instead of silently accepting ineffective parameters.
type Environment struct {
	Maven MavenEnvironment `json:"maven,omitempty"`
}

// Clone freezes the environment snapshot for queues, schedules and retries.
func (e Environment) Clone() Environment { e.Maven = e.Maven.Clone(); return e }

// Equal compares the effective target snapshot, including versioned policy.
func (e Environment) Equal(other Environment) bool { return e.Maven.Equal(other.Maven) }

// UnmarshalJSON rejects misspelled or unsupported ecosystem inputs.
func (e *Environment) UnmarshalJSON(data []byte) error {
	type plain Environment
	var value plain
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&value); err != nil {
		return err
	}
	*e = Environment(value)
	return nil
}
