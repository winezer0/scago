package npmworkspace

import (
	"encoding/json"
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/winezer0/scago/internal/npmdata"
	"github.com/winezer0/scago/npmmanifest"
)

// Workspace declarations establish ownership only. They never resolve local
// requirements by package name or invent dependency edges between source trees.
func (s *scan) observeManifests() {
	for _, name := range s.names() {
		if path.Base(name) != manifestName {
			continue
		}
		data, err := npmdata.Read(s.ctx, s.files, name, npmmanifest.DefaultMaxBytes, ErrInput, ErrLimit)
		if err != nil {
			s.workspaceGaps[name] = true
			continue
		} // The authoritative parser publishes the error.
		m, err := npmdata.DecodeManifest(data, ErrInput, ErrLimit)
		if err == nil {
			s.manifests[name] = m
		}
	}
	for _, owner := range s.names() {
		m, ok := s.manifests[owner]
		if !ok {
			continue
		}
		patterns, err := workspacePatterns(m.Workspaces)
		if err != nil {
			s.workspaceGaps[owner] = true
			s.issue(diagnosticWorkspace, owner, err.Error(), nil)
			continue
		}
		for _, pattern := range patterns {
			if s.workspaceChecks == s.options.MaxWorkspaceChecks || s.ctx.Err() != nil {
				s.workspaceGaps[owner] = true
				err := s.ctx.Err()
				if err == nil {
					err = ErrLimit
				}
				s.issue(diagnosticWorkspace, owner, "Workspace matching was not completed.", err)
				break
			}
			s.matchWorkspace(owner, pattern)
		}
	}
}

func workspacePatterns(raw json.RawMessage) ([]string, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return nil, nil
	}
	var patterns []string
	if err := json.Unmarshal(raw, &patterns); err == nil {
		return patterns, nil
	}
	var object map[string]json.RawMessage
	if err := json.Unmarshal(raw, &object); err != nil || object["packages"] == nil {
		return nil, fmt.Errorf("%w: unsupported workspaces shape", ErrInput)
	}
	if string(object["packages"]) == "null" {
		return nil, fmt.Errorf("%w: null workspaces.packages", ErrInput)
	}
	if err := json.Unmarshal(object["packages"], &patterns); err != nil {
		return nil, fmt.Errorf("%w: invalid workspaces.packages", ErrInput)
	}
	if len(object) != 1 {
		return patterns, fmt.Errorf("%w: unsupported workspaces object fields", ErrInput)
	}
	return patterns, nil
}

func (s *scan) matchWorkspace(owner, pattern string) {
	s.workspaceChecks++
	pattern = strings.TrimSuffix(strings.TrimPrefix(pattern, "./"), "/")
	if !validPattern(pattern) {
		s.workspaceGaps[owner] = true
		s.issue(diagnosticWorkspace, owner, "Unsupported or unsafe workspace pattern: "+pattern, nil)
		return
	}
	base := path.Dir(owner)
	matched := false
	for _, name := range s.names() {
		if s.ctx.Err() != nil {
			s.workspaceGaps[owner] = true
			s.issue(diagnosticWorkspace, owner, "Workspace matching was canceled.", s.ctx.Err())
			return
		}
		if name == owner || path.Base(name) != manifestName {
			continue
		}
		if s.workspaceChecks == s.options.MaxWorkspaceChecks {
			s.workspaceGaps[owner] = true
			s.issue(diagnosticWorkspace, owner, "Workspace matching budget exhausted.", ErrLimit)
			return
		}
		s.workspaceChecks++
		dir := path.Dir(name)
		if base != "." {
			if !strings.HasPrefix(dir, base+"/") {
				continue
			}
			dir = strings.TrimPrefix(dir, base+"/")
		}
		if !glob(pattern, dir) {
			continue
		}
		matched = true
		if !slices.Contains(s.inputs[name].Owners, owner) {
			s.inputs[name].Owners = append(s.inputs[name].Owners, owner)
		}
	}
	if !matched {
		s.workspaceGaps[owner] = true
		s.issue(diagnosticWorkspace, owner, "Workspace pattern has no discovered manifest: "+pattern, nil)
	}
}

const maxPatternBytes = 4096

func validPattern(pattern string) bool {
	if pattern == "" || len(pattern) > maxPatternBytes || strings.Count(pattern, "/") > DefaultMaxDepth || strings.ContainsAny(pattern, "\\:\x00!{}()") || strings.HasPrefix(pattern, "/") {
		return false
	}
	for _, segment := range strings.Split(pattern, "/") {
		if segment == "" || segment == "." || segment == ".." {
			return false
		}
		if segment != "**" && strings.Contains(segment, "**") {
			return false
		}
		if _, err := path.Match(segment, ""); err != nil {
			return false
		}
	}
	return true
}

// A dynamic program bounds ** matching by pattern segments × directory depth,
// rather than exponential recursive wildcard expansion.
func glob(pattern, dir string) bool {
	parts, dirs := strings.Split(pattern, "/"), strings.Split(dir, "/")
	previous := make([]bool, len(dirs)+1)
	previous[0] = true
	for _, part := range parts {
		next := make([]bool, len(dirs)+1)
		if part == "**" {
			next[0] = previous[0]
		}
		for j, name := range dirs {
			if part == "**" {
				next[j+1] = previous[j+1] || next[j]
				continue
			}
			match, _ := path.Match(part, name)
			next[j+1] = previous[j] && match
		}
		previous = next
	}
	return previous[len(dirs)]
}
