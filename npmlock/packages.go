package npmlock

import (
	"encoding/json"
	"fmt"
	"path"
	"strings"

	"github.com/winezer0/scago/inventory"
	"github.com/winezer0/scago/npmsource"
)

func (b *builder) load(lock lockfile) error {
	for _, key := range sortedKeys(lock.Packages) {
		if err := b.ctx.Err(); err != nil {
			return err
		}
		e := &entry{key: key, canonical: key, valid: true}
		raw := lock.Packages[key]
		if (key != "" && (!safePath(key) || key == ".")) || string(raw) == "null" || json.Unmarshal(raw, &e.meta) != nil {
			if key == "" {
				return fmt.Errorf("%w: invalid root importer", ErrInput)
			}
			b.issue(diagnosticRecord, key, "Invalid package record retained as a coverage gap.", true, nil)
			continue
		}
		b.entries[key] = e
		e.meta.legacy = b.legacy && key != ""
	}
	root := b.entries[""]
	if root.meta.Name == "" {
		root.meta.Name = lock.Name
	}
	if root.meta.Version == "" {
		root.meta.Version = lock.Version
	}
	if err := b.resolveLinks(); err != nil {
		return err
	}
	for _, key := range sortedKeys(b.entries) {
		b.observeOverrides(b.entries[key].meta.Overrides, b.options.Path, key == "")
	}
	// Alias declarations supply a real name only when the lock record omits it.
	// Conflicts with an explicit lock name are diagnosed at the incoming edge.
	aliases := map[string]map[string]bool{}
	for _, key := range sortedKeys(b.entries) {
		e := b.entries[key]
		if !e.valid {
			continue
		}
		for _, req := range requirements(e.meta, isImporter(key)) {
			name, _, alias := aliasTarget(req.version)
			if !alias || !validName(name) {
				continue
			}
			if found := b.find(e, req.name); found != nil {
				target := b.entries[found.canonical]
				if target.meta.Name == "" {
					if aliases[target.key] == nil {
						aliases[target.key] = map[string]bool{}
					}
					aliases[target.key][name] = true
				}
			}
		}
	}
	for key, names := range aliases {
		if len(names) != 1 {
			b.entries[key].aliasConflict = true
			continue
		}
		for name := range names {
			b.entries[key].meta.Name = name
		}
	}
	return nil
}

// Resolve each link once, including chains and invalid suffixes. A long chain
// must not cause quadratic work or recursion proportional to caller input.
func (b *builder) resolveLinks() error {
	done := map[string]bool{}
	for _, key := range sortedKeys(b.entries) {
		current := b.entries[key]
		trail := []*entry{}
		seen := map[string]bool{}
		valid := true
		for current != nil && current.meta.Link && !done[current.key] {
			if err := b.ctx.Err(); err != nil {
				return err
			}
			if seen[current.key] {
				valid = false
				break
			}
			seen[current.key] = true
			trail = append(trail, current)
			target := strings.TrimPrefix(current.meta.Resolved, "file:")
			if target == "" || !safePath(target) {
				current = nil
				break
			}
			current = b.entries[target]
		}
		valid = valid && current != nil && current.valid
		for _, item := range trail {
			done[item.key] = true
			item.valid = valid
			if valid {
				item.canonical = current.canonical
			} else {
				b.issue(diagnosticLink, item.key, "Link target is missing, unsafe or cyclic; no host path was read.", true, nil)
			}
		}
	}
	return nil
}

func isImporter(key string) bool {
	return key == "" || !strings.Contains("/"+key+"/", "/"+modulesDir+"/")
}

func validName(name string) bool { return npmsource.ValidIdentity(name, "0.0.0") }

func installedName(key string) string {
	parts := strings.Split(key, "/"+modulesDir+"/")
	name := parts[len(parts)-1]
	name = strings.TrimPrefix(name, modulesDir+"/")
	if validName(name) {
		return name
	}
	return ""
}

// find implements ancestor node_modules lookup, never arbitrary sibling paths.
// Linked packages resolve their own dependencies from their canonical target.
func (b *builder) find(owner *entry, name string) *entry {
	if !validName(name) {
		return nil
	}
	base := owner.canonical
	for {
		if path.Base(base) != modulesDir {
			key := path.Join(base, modulesDir, name)
			if found := b.entries[key]; found != nil {
				return found
			}
		}
		if base == "" || base == "." {
			return nil
		}
		base = path.Dir(base)
	}
}

func aliasTarget(value string) (string, string, bool) {
	if !strings.HasPrefix(value, aliasPrefix) {
		return "", value, false
	}
	value = strings.TrimPrefix(value, aliasPrefix)
	index := strings.LastIndex(value, "@")
	if index > 0 {
		return value[:index], value[index+1:], true
	}
	return value, "*", true
}

func requirements(m metadata, importer bool) []requirement {
	var out []requirement
	for _, req := range declaredRequirements(m, importer) {
		if _, overridden := m.OptionalDependencies[req.name]; overridden && (req.kind == dependencies || req.kind == devDependencies) {
			continue
		}
		out = append(out, req)
	}
	return out
}

func declaredRequirements(m metadata, importer bool) []requirement {
	var out []requirement
	groups := []struct {
		kind   string
		values map[string]string
	}{{dependencies, m.Dependencies}, {optionalDependencies, m.OptionalDependencies}, {peerDependencies, m.PeerDependencies}}
	if importer {
		groups = append(groups, struct {
			kind   string
			values map[string]string
		}{devDependencies, m.DevDependencies})
	}
	for _, group := range groups {
		for _, name := range sortedKeys(group.values) {
			optional := group.kind == optionalDependencies || group.kind == peerDependencies && m.PeerMeta[name].Optional
			out = append(out, requirement{name: name, version: group.values[name], kind: group.kind, optional: optional, optionalUnknown: m.legacy})
		}
	}
	return out
}

func bundleDeclared(raw json.RawMessage) bool {
	value := strings.TrimSpace(string(raw))
	return value != "" && value != "null" && value != "false" && value != "[]" && value != "{}"
}

func (b *builder) observeOverrides(raw json.RawMessage, source string, root bool) {
	decisions, diagnostics := inventory.NPMOverrideObservations(raw, source, root)
	b.doc.Decisions = append(b.doc.Decisions, decisions...)
	b.doc.Diagnostics = append(b.doc.Diagnostics, diagnostics...)
}
