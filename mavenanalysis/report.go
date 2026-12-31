package mavenanalysis

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io/fs"
	"slices"

	"github.com/winezer0/scago/inventory"
)

// Validate checks envelope version, independent attempt contracts, mode choice
// and the selected result (including scope projection and selection diagnostic).
func (report Report) Validate() error {
	invalid := func() error { return fmt.Errorf("invalid Maven analysis report") }
	if report.SchemaVersion != ReportSchema || report.RequestedMode != Static && report.RequestedMode != Native && report.RequestedMode != Auto {
		return invalid()
	}
	if report.SelectedMode != Static && report.SelectedMode != Native || len(report.Attempts) == 0 || len(report.Attempts) > 2 {
		return invalid()
	}
	if report.RequestedMode != Auto && report.SelectedMode != report.RequestedMode || report.Reason == "" {
		return invalid()
	}
	if report.SelectedMode == Native && !report.AllowExecution {
		return invalid()
	}
	for _, source := range report.ProjectConfiguration {
		if !fs.ValidPath(source.Path) || source.Applied && source.SHA256 == "" {
			return invalid()
		}
		if source.SHA256 != "" && !validDigest(source.SHA256) {
			return invalid()
		}
	}
	if !slices.Contains([]string{"static_requested", "execution_not_permitted", "project_repositories_not_permitted", "static_target_or_limits_requested", "tools_unavailable", "native_failed_without_graph", "native_result_retained"}, report.Reason) {
		return invalid()
	}
	for i, attempt := range report.Attempts {
		if attempt.Mode != Static && attempt.Mode != Native || attempt.Reason == "" || attempt.Result == nil || attempt.Result.Validate() != nil {
			return invalid()
		}
		if i == 1 && (report.RequestedMode != Auto || report.Attempts[0].Mode != Native || attempt.Mode != Static || report.Reason != "native_failed_without_graph") {
			return invalid()
		}
		resolution := attempt.Result.Document.Resolution
		if resolution == nil || resolution.Maven == nil {
			return invalid()
		}
		expectedMode := inventory.MavenModeStatic
		if attempt.Mode == Native {
			expectedMode = inventory.MavenModeCommand
			if attempt.Reason != "native_executed" || attempt.Resources == nil {
				return invalid()
			}
		}
		if resolution.Maven.Mode != expectedMode {
			return invalid()
		}
		if resources := attempt.Resources; resources != nil {
			if attempt.Mode != Native || resources.CopiedBytes < 0 || resources.CopiedFiles < 0 || resources.DurationNanos < 0 || resources.SourceMode != "borrowed" && resources.SourceMode != "private_copy" || resources.RepositoryMode != "temporary" && resources.RepositoryMode != "persistent" {
				return invalid()
			}
			if resources.SourceChanged && !resources.SourceVerified {
				return invalid()
			}
			if resources.RepositoryMode == "persistent" && !validDigest(resources.RepositoryNamespace) {
				return invalid()
			}
			for name, digest := range resources.ConfigurationDigests {
				if !fs.ValidPath(name) || !validDigest(digest) {
					return invalid()
				}
			}
		}
	}
	if len(report.Attempts) == 2 && !fallbackEligible(*report.Attempts[0].Result, *report.Attempts[0].Resources) {
		return invalid()
	}
	last := report.Attempts[len(report.Attempts)-1]
	if last.Mode != report.SelectedMode || report.Result.Validate() != nil {
		return invalid()
	}
	expected := *last.Result
	var err error
	if report.Result.Scope != nil {
		expected, err = expected.ForScope(*report.Result.Scope)
		if err != nil {
			return invalid()
		}
	}
	expected, err = withSelection(expected, report)
	if err != nil {
		return invalid()
	}
	a, _ := json.Marshal(expected)
	b, _ := json.Marshal(report.Result)
	if !bytes.Equal(a, b) {
		return invalid()
	}
	return nil
}

func validDigest(value string) bool {
	if len(value) != 64 {
		return false
	}
	_, err := hex.DecodeString(value)
	return err == nil
}

func (report Report) MarshalJSON() ([]byte, error) {
	if err := report.Validate(); err != nil {
		return nil, err
	}
	type wire Report
	return json.Marshal(wire(report))
}

func (report *Report) UnmarshalJSON(data []byte) error {
	type wire Report
	var value wire
	if err := json.Unmarshal(data, &value); err != nil {
		return err
	}
	if err := Report(value).Validate(); err != nil {
		return err
	}
	*report = Report(value)
	return nil
}
