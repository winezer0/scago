package npmworkspace

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path"
	"sort"
	"strings"

	"github.com/winezer0/scago/internal/npmdata"
	"github.com/winezer0/scago/inventory"
)

const directoryBatch = 128

func depth(name string) int {
	if name == "." {
		return 0
	}
	return strings.Count(name, "/") + 1
}

func excluded(name string) bool {
	return name == ".git" || name == ".hg" || name == ".svn"
}

func otherLock(name string) bool { return name == "yarn.lock" || name == "pnpm-lock.yaml" }

// directory reads at most the remaining entry budget, including the sentinel
// that establishes truncation. It never uses fs.ReadDir's unbounded fallback.
func directory(ctx context.Context, source fs.FS, name string, remaining *int) ([]fs.DirEntry, error) {
	f, err := source.Open(name)
	if err != nil {
		return nil, err
	}
	reader, ok := f.(fs.ReadDirFile)
	if !ok {
		return nil, errors.Join(ErrInput, f.Close())
	}
	var entries []fs.DirEntry
	for {
		if err = ctx.Err(); err != nil {
			break
		}
		batch := min(directoryBatch, *remaining+1)
		var next []fs.DirEntry
		next, err = reader.ReadDir(batch)
		if len(next) > *remaining {
			next = next[:*remaining]
			err = ErrLimit
		}
		*remaining -= len(next)
		entries = append(entries, next...)
		if err != nil {
			break
		}
		if len(next) == 0 {
			err = io.ErrNoProgress
			break
		}
	}
	if errors.Is(err, io.EOF) {
		err = nil
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].Name() < entries[j].Name() })
	return entries, errors.Join(err, f.Close())
}

// Verify every explicit root segment without following symlinks. Sub alone does
// not confine symlinks on arbitrary FS implementations.
func confinedSub(ctx context.Context, source fs.FS, root string, budget int) (fs.FS, error) {
	parent := "."
	if root != "." {
		for _, part := range strings.Split(root, "/") {
			entries, err := directory(ctx, source, parent, &budget)
			if err != nil {
				return nil, err
			}
			found := false
			for _, entry := range entries {
				if entry.Name() != part {
					continue
				}
				if !entry.IsDir() || entry.Type()&fs.ModeSymlink != 0 {
					return nil, ErrInput
				}
				found = true
			}
			if !found {
				return nil, fs.ErrNotExist
			}
			parent = path.Join(parent, part)
		}
	}
	sub, err := fs.Sub(source, root)
	if links, ok := source.(fs.ReadLinkFS); ok && err == nil {
		return rootedLinks{FS: sub, links: links, root: root}, nil
	}
	return sub, err
}

func (s *scan) discover() {
	remaining := &s.remainingEntries
	var walk func(string)
	walk = func(dir string) {
		entries, err := directory(s.ctx, s.files.source, dir, remaining)
		if err != nil {
			s.analysis.DiscoveryComplete = false
			s.issue(diagnosticDiscovery, dir, err.Error(), err)
		}
		for _, entry := range entries {
			if s.ctx.Err() != nil {
				return
			}
			name := path.Join(dir, entry.Name())
			if excluded(entry.Name()) {
				continue
			}
			if !npmdata.SafePath(entry.Name()) || entry.Name() == "." || path.Base(entry.Name()) != entry.Name() {
				s.gap(name, ErrInput)
				continue
			}
			// Keep installations as one candidate; the installed adapter owns
			// their bounded traversal and link checks, never source discovery.
			if entry.Name() == modulesName {
				if len(s.inputs) == s.options.MaxInputs {
					s.gap(name, ErrLimit)
					return
				}
				s.installations[name] = true
				s.inputs[name] = &inventory.AnalysisInput{Path: name, Role: inventory.InputUnselected, Reason: "installed_snapshot"}
				continue
			}
			if entry.Type()&fs.ModeSymlink != 0 {
				s.gap(name, fmt.Errorf("%w: symlink not followed", ErrInput))
				continue
			}
			if entry.IsDir() {
				if depth(name) > s.options.MaxDepth {
					s.gap(name, ErrLimit)
					continue
				}
				if *remaining > 0 {
					walk(name)
				} else {
					s.gap(name, ErrLimit)
				}
				continue
			}
			if entry.Name() != manifestName && !isLock(entry.Name()) && !otherLock(entry.Name()) {
				continue
			}
			if !entry.Type().IsRegular() {
				s.gap(name, ErrInput)
				continue
			}
			if len(s.inputs) == s.options.MaxInputs {
				s.gap(name, ErrLimit)
				return
			}
			input := &inventory.AnalysisInput{Path: name, Role: inventory.InputUnselected, Reason: reasonIndependent}
			if otherLock(entry.Name()) {
				input.Role, input.Reason = inventory.InputExcluded, reasonUnsupported
			}
			s.inputs[name] = input
			s.files.allowed[name] = true
		}
	}
	walk(".")
	for _, name := range s.names() {
		if !otherLock(path.Base(name)) {
			continue
		}
		s.issue(diagnosticManager, name, "Unsupported package-manager lock retained as a coverage gap; npm facts are preserved without claiming package-manager selection or lock equivalence.", nil)
	}
}

func (s *scan) gap(name string, err error) {
	s.analysis.DiscoveryComplete = false
	s.issue(diagnosticDiscovery, name, err.Error(), err)
}
