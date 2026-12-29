package inventory

import (
	"fmt"
	"io/fs"
	"slices"
)

const (
	AnalysisWorkspace       = "workspace"
	InputEntry              = "entry"
	InputModule             = "module"
	InputUnselected         = "unselected"
	InputInvalid            = "invalid"
	InputExcluded           = "excluded"
	SelectionActive         = "active"
	SelectionConditional    = "conditional"
	SelectionInactive       = "inactive"
	SelectionUnexplored     = "unexplored"
	invalidAnalysisBoundary = "%w: invalid analysis boundary"
	invalidAnalysisInput    = "%w: invalid or duplicate analysis input"
	unknownAnalysisRole     = "%w: unknown analysis input role"
	missingAnalysisOwner    = "%w: analysis owner was not discovered"
	invalidAnalysisEntry    = "%w: invalid project entry"
	invalidAnalysisStatus   = "%w: invalid project status"
	invalidAnalysisModule   = "%w: invalid, duplicate or unselected project module"
	missingAnalysisProject  = "%w: analysis entry has no project status"
	invalidInputSelection   = "%w: invalid or duplicate input selection"
)

// Analysis records the discovered boundary of one analyzer execution. Project
// statuses describe full resolution, even when dependency facts are projected.
// Paths are relative to Root inside the caller's source snapshot, using slashes.
type Analysis struct {
	Mode              string            `json:"mode"`
	Root              string            `json:"root"`
	DiscoveryComplete bool              `json:"discovery_complete"`
	Inputs            []AnalysisInput   `json:"inputs,omitempty"`
	Projects          []ProjectAnalysis `json:"projects,omitempty"`
}

// AnalysisInput distinguishes discovery from activation. Owners are declaring
// manifest paths, not proof of reactor membership or permission for local lookup.
type AnalysisInput struct {
	Path       string           `json:"path"`
	Role       string           `json:"role"`
	Reason     string           `json:"reason"`
	Snapshot   string           `json:"snapshot,omitempty"`
	Owners     []string         `json:"owners,omitempty"`
	Selections []InputSelection `json:"selections,omitempty"`
}

// InputSelection describes inclusion under one independent entry, not whether
// parsing succeeded. Conditions are completed target hypotheses: they witness
// inclusion for active/conditional and exclusion for inactive. Unexplored means
// no inclusion witness was completed and exclusion has not been established.
type InputSelection struct {
	Entry      string   `json:"entry"`
	State      string   `json:"state"`
	Reason     string   `json:"reason"`
	Conditions []string `json:"conditions,omitempty"`
}

// ProjectAnalysis identifies one independent entry and its selected modules.
// Detailed facts and diagnostics remain authoritative in the containing Document.
type ProjectAnalysis struct {
	Entry             string   `json:"entry"`
	Status            string   `json:"status"`
	Modules           []string `json:"modules,omitempty"`
	DiagnosticCodes   []string `json:"diagnostic_codes,omitempty"`
	SelectionComplete bool     `json:"selection_complete"`
}

func ownAnalysis(value *Analysis) *Analysis {
	if value == nil {
		return nil
	}
	result := *value
	result.Inputs = slices.Clone(value.Inputs)
	for i := range result.Inputs {
		result.Inputs[i].Owners = slices.Clone(result.Inputs[i].Owners)
		result.Inputs[i].Selections = slices.Clone(result.Inputs[i].Selections)
		for j := range result.Inputs[i].Selections {
			result.Inputs[i].Selections[j].Conditions = slices.Clone(result.Inputs[i].Selections[j].Conditions)
		}
	}
	result.Projects = slices.Clone(value.Projects)
	for i := range result.Projects {
		result.Projects[i].Modules = slices.Clone(result.Projects[i].Modules)
		result.Projects[i].DiagnosticCodes = slices.Clone(result.Projects[i].DiagnosticCodes)
	}
	return &result
}

func (value *Analysis) incomplete(scope *Scope) bool {
	if value == nil {
		return false
	}
	if !value.DiscoveryComplete {
		return true
	}
	for _, input := range value.Inputs {
		if slices.ContainsFunc(input.Selections, func(selection InputSelection) bool { return selection.State == SelectionUnexplored }) {
			return true
		}
	}
	for _, project := range value.Projects {
		if project.Status == StatusFailed || scope == nil && project.Status != StatusComplete {
			return true
		}
	}
	return false
}

func (value *Analysis) validate() error {
	if value == nil {
		return nil
	}
	if value.Mode != AnalysisWorkspace || !fs.ValidPath(value.Root) {
		return fmt.Errorf(invalidAnalysisBoundary, ErrInvalidResult)
	}
	inputs := map[string]AnalysisInput{}
	for _, input := range value.Inputs {
		if !fs.ValidPath(input.Path) || input.Reason == "" || inputs[input.Path].Path != "" {
			return fmt.Errorf(invalidAnalysisInput, ErrInvalidResult)
		}
		switch input.Role {
		case InputEntry, InputModule, InputUnselected, InputInvalid, InputExcluded:
		default:
			return fmt.Errorf(unknownAnalysisRole, ErrInvalidResult)
		}
		inputs[input.Path] = input
	}
	for _, input := range value.Inputs {
		for _, owner := range input.Owners {
			if inputs[owner].Path == "" {
				return fmt.Errorf(missingAnalysisOwner, ErrInvalidResult)
			}
		}
	}
	seen := map[string]bool{}
	selectionComplete := map[string]bool{}
	for _, project := range value.Projects {
		if seen[project.Entry] || inputs[project.Entry].Role != InputEntry {
			return fmt.Errorf(invalidAnalysisEntry, ErrInvalidResult)
		}
		seen[project.Entry] = true
		selectionComplete[project.Entry] = project.SelectionComplete
		if project.Status != StatusComplete && project.Status != StatusPartial && project.Status != StatusFailed {
			return fmt.Errorf(invalidAnalysisStatus, ErrInvalidResult)
		}
		modules := map[string]bool{}
		for _, module := range project.Modules {
			role := inputs[module].Role
			if modules[module] || role != InputEntry && role != InputModule && role != InputInvalid {
				return fmt.Errorf(invalidAnalysisModule, ErrInvalidResult)
			}
			modules[module] = true
		}
	}
	for _, input := range value.Inputs {
		if input.Role == InputEntry && !seen[input.Path] {
			return fmt.Errorf(missingAnalysisProject, ErrInvalidResult)
		}
		if err := validateInputSelections(input, inputs, selectionComplete); err != nil {
			return err
		}
	}
	return nil
}

func validateInputSelections(input AnalysisInput, inputs map[string]AnalysisInput, complete map[string]bool) error {
	seen := map[string]bool{}
	for _, selection := range input.Selections {
		if seen[selection.Entry] || inputs[selection.Entry].Role != InputEntry || selection.Reason == "" {
			return fmt.Errorf(invalidInputSelection, ErrInvalidResult)
		}
		seen[selection.Entry] = true
		if selection.State == SelectionInactive && !complete[selection.Entry] {
			return fmt.Errorf(invalidInputSelection, ErrInvalidResult)
		}
		switch selection.State {
		case SelectionActive, SelectionConditional, SelectionInactive:
			if len(selection.Conditions) == 0 {
				return fmt.Errorf(invalidInputSelection, ErrInvalidResult)
			}
		case SelectionUnexplored:
			if len(selection.Conditions) != 0 {
				return fmt.Errorf(invalidInputSelection, ErrInvalidResult)
			}
		default:
			return fmt.Errorf(invalidInputSelection, ErrInvalidResult)
		}
		for _, condition := range selection.Conditions {
			if condition == "" {
				return fmt.Errorf(invalidInputSelection, ErrInvalidResult)
			}
		}
	}
	return nil
}
