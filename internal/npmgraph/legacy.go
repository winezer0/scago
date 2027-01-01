package npmgraph

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"path"

	"github.com/winezer0/scago/inventory"
)

const (
	diagnosticLegacyRoot     = "npm_lock_v1_root_unverified"
	diagnosticLegacyMetadata = "npm_lock_v1_metadata_unverified"
)

// A v1 dependency object describes installation nesting; requires describes
// declarations. Flatten only the former, then use the existing ancestor lookup
// and graph builder for the latter. Top-level installations are not root edges.
type legacyRecord struct {
	Name         string                     `json:"name"`
	Version      string                     `json:"version"`
	Resolved     string                     `json:"resolved"`
	Requires     map[string]string          `json:"requires"`
	Dependencies map[string]json.RawMessage `json:"dependencies"`
	Bundled      json.RawMessage            `json:"bundled"`
}

func (b *builder) loadLegacy(lock *lockfile, r *reader) error {
	lock.Packages = nil // v1 input cannot inject a second, unverified installation table.
	var deps map[string]json.RawMessage
	if string(lock.Dependencies) == "null" {
		return fmt.Errorf("%w: null v1 dependencies", ErrInput)
	}
	if len(lock.Dependencies) != 0 {
		if err := json.Unmarshal(lock.Dependencies, &deps); err != nil {
			return err
		}
	}
	b.legacy = true
	root := metadata{Name: lock.Name, Version: lock.Version}
	name := path.Join(path.Dir(b.options.Path), manifestName)
	m, manifestErr := r.readManifest(name)
	if manifestErr == nil {
		if root.Name == "" {
			root.Name = m.Name
		}
		if root.Version == "" {
			root.Version = m.Version
		}
		root.Dependencies, root.DevDependencies = m.Dependencies, m.DevDependencies
		root.OptionalDependencies, root.PeerDependencies, root.PeerMeta = m.OptionalDependencies, m.PeerDependencies, m.PeerMeta
		b.manifests[""] = manifest{metadata: m, source: name}
		b.observeOverrides(m.Overrides, name, true)
	} else {
		b.issue(diagnosticLegacyRoot, "", "v1 lacks root declarations; without a readable manifest directness and scope remain unknown.", true, nil)
		if errors.Is(manifestErr, fs.ErrNotExist) {
			manifestErr = nil
		}
	}
	data, err := json.Marshal(root)
	if err != nil {
		return err
	}
	lock.Packages = map[string]json.RawMessage{"": data}
	type pending struct {
		base string
		deps map[string]json.RawMessage
	}
	queue := []pending{{deps: deps}}
	count := 1
	for len(queue) > 0 {
		item := queue[len(queue)-1]
		queue = queue[:len(queue)-1]
		for _, declared := range sortedKeys(item.deps) {
			if err := b.ctx.Err(); err != nil {
				return errors.Join(manifestErr, err)
			}
			if count == b.options.MaxPackages {
				return errors.Join(manifestErr, ErrLimit)
			}
			count++
			key := path.Join(item.base, modulesDir, declared)
			var record legacyRecord
			raw := item.deps[declared]
			if !validName(declared) || string(raw) == "null" || json.Unmarshal(raw, &record) != nil {
				b.issue(diagnosticRecord, key, "Invalid v1 installation record; no path or version was inferred.", true, nil)
				continue
			}
			meta := metadata{Name: record.Name, Version: record.Version, Resolved: record.Resolved, Dependencies: record.Requires, Bundled: record.Bundled}
			encoded, err := json.Marshal(meta)
			if err != nil {
				return errors.Join(manifestErr, err)
			}
			lock.Packages[key] = encoded
			queue = append(queue, pending{key, record.Dependencies})
		}
	}
	return manifestErr
}

func (b *builder) legacyManifestEvidence(name string) []inventory.Reference {
	return []inventory.Reference{{Kind: inventory.EvidenceManifest, AnalyzerID: analyzer, OriginalName: name, Location: &inventory.Location{Path: path.Join(path.Dir(b.options.Path), manifestName), LineBase: -1, ColumnBase: -1}}}
}
