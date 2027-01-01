package npmgraph

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"strings"

	"github.com/winezer0/scago/inventory"
)

const DefaultMaxEntries = 200000
const DefaultMaxLinkHops = 64

var errSnapshotLink = errors.New("unverifiable snapshot link")

// InstalledOptions selects the project manifest and its sibling node_modules.
// Limits apply to the whole observation, including source-only link targets.
type InstalledOptions struct {
	Path                                                         string
	MaxBytes, MaxPackages, MaxRelations, MaxEntries, MaxLinkHops int
}

type installationReader struct {
	ctx                          context.Context
	fs                           fs.ReadLinkFS
	b                            *builder
	options                      InstalledOptions
	remaining, entries, packages int
	inputs                       map[string][]byte
	dirs                         map[string]bool
	loaded                       map[string]bool
	queue                        []string
	owners                       []string
	ownerPosition                int
	errs                         []error
}

// ResolveInstalled observes a caller-owned, stable snapshot. ReadLinkFS is
// required so that every traversed component can be checked before opening it.
// Use os.Root.FS for native filesystem containment; the snapshot must not mutate.
func ResolveInstalled(ctx context.Context, sources fs.FS, o InstalledOptions) (inventory.Result, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	b := newBuilder(ctx, Options{Path: o.Path})
	b.installed = true
	b.doc.Origin = inventory.Origin{Kind: inventory.OriginAnalyzer, AnalyzerID: b.engine(), AnalyzerVersion: inventory.ModuleVersion("github.com/winezer0/scago")}
	publish := func(err error) (inventory.Result, error) {
		r, e := inventory.NewResult(b.document(), inventory.Execution{Status: inventory.StatusComplete, Error: err})
		return r, errors.Join(err, e)
	}
	base, err := (Options{Path: o.Path, MaxBytes: o.MaxBytes, MaxPackages: o.MaxPackages, MaxRelations: o.MaxRelations}).defaults()
	if err != nil {
		return publish(err)
	}
	o.MaxBytes, o.MaxPackages, o.MaxRelations = base.MaxBytes, base.MaxPackages, base.MaxRelations
	if o.MaxEntries == 0 {
		o.MaxEntries = DefaultMaxEntries
	}
	if o.MaxLinkHops == 0 {
		o.MaxLinkHops = DefaultMaxLinkHops
	}
	if o.MaxEntries < 1 || o.MaxEntries > DefaultMaxEntries || o.MaxLinkHops < 1 || o.MaxLinkHops > DefaultMaxLinkHops {
		return publish(ErrLimit)
	}
	links, ok := sources.(fs.ReadLinkFS)
	if !ok {
		return publish(fmt.Errorf("%w: installation snapshots require fs.ReadLinkFS", ErrInput))
	}
	b.options = base
	b.rootKey = path.Dir(o.Path)
	if b.rootKey == "." {
		b.rootKey = ""
	}
	s := &installationReader{ctx: ctx, fs: links, b: b, options: o, remaining: o.MaxBytes, inputs: map[string][]byte{}, dirs: map[string]bool{}, loaded: map[string]bool{}}
	root, err := s.manifest(o.Path)
	if err != nil {
		s.gap("npm_installed_root_unavailable", b.rootKey, err)
	} else {
		b.entries[b.rootKey] = &entry{key: b.rootKey, canonical: b.rootKey, meta: root, valid: true, manifest: o.Path}
		s.owners = append(s.owners, b.rootKey)
		b.observeOverrides(root.Overrides, o.Path, true)
		if bundleDeclared(root.Workspaces) {
			b.issue("npm_installed_workspaces_unverified", b.rootKey, "Workspace declarations do not establish missing workspace installations.", true, nil)
		}
	}
	s.enqueue(path.Join(b.rootKey, modulesDir))
	for len(s.queue) > 0 || s.ownerPosition < len(s.owners) {
		if err = ctx.Err(); err != nil {
			s.errs = append(s.errs, err)
			break
		}
		if len(s.queue) > 0 {
			dir := s.queue[0]
			s.queue = s.queue[1:]
			if err = s.table(dir); err != nil {
				s.gap("npm_installed_directory_incomplete", dir, err)
			}
		} else {
			key := s.owners[s.ownerPosition]
			s.ownerPosition++
			err = s.lookup(s.b.entries[key])
			if err != nil {
				s.gap("npm_installed_lookup_incomplete", key, err)
			}
		}
		if errors.Is(err, ErrLimit) {
			break
		}
	}
	h := sha256.New()
	for _, key := range sortedKeys(s.inputs) {
		fmt.Fprintf(h, "%d:%s:%d:", len(key), key, len(s.inputs[key]))
		h.Write(s.inputs[key])
	}
	b.doc.Origin.InputFingerprint = hex.EncodeToString(h.Sum(nil))
	graphErr := b.build()
	if ctx.Err() != nil {
		graphErr = b.retainFacts(errors.Join(graphErr, ctx.Err()), "npm_installed_execution_interrupted", false)
	}
	return publish(errors.Join(errors.Join(s.errs...), graphErr))
}

func (s *installationReader) gap(code, key string, err error) {
	s.b.issue(code, key, err.Error(), true, nil)
	// Missing/unsafe inputs are coverage gaps. Limits and cancellation are also
	// execution errors; both forms keep observations obtained before the gap.
	if errors.Is(err, ErrLimit) || errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		s.errs = append(s.errs, err)
	}
	s.inputs["error:"+key] = []byte(err.Error())
}

func (s *installationReader) enqueue(dir string) {
	if !s.dirs[dir] {
		s.dirs[dir] = true
		s.queue = append(s.queue, dir)
	}
}

func (s *installationReader) table(dir string) error {
	items, err := s.directory(dir)
	if errors.Is(err, fs.ErrNotExist) && !errors.Is(err, errSnapshotLink) {
		s.inputs["absent:"+dir] = nil
		return nil
	}
	var errs []error
	if err != nil {
		errs = append(errs, err)
	}
	for _, item := range items {
		if !item.IsDir() && item.Type()&fs.ModeSymlink == 0 {
			continue
		}
		if strings.HasPrefix(item.Name(), ".") {
			continue
		}
		key := path.Join(dir, item.Name())
		if strings.HasPrefix(item.Name(), "@") {
			children, e := s.directory(key)
			if e != nil {
				s.gap("npm_installed_scope_incomplete", key, e)
				errs = append(errs, e)
			}
			for _, child := range children {
				if (child.IsDir() || child.Type()&fs.ModeSymlink != 0) && validName(item.Name()+"/"+child.Name()) {
					if e = s.install(path.Join(key, child.Name())); e != nil {
						errs = append(errs, e)
						if errors.Is(e, ErrLimit) {
							return errors.Join(errs...)
						}
					}
				}
			}
		} else if validName(item.Name()) {
			if e := s.install(key); e != nil {
				errs = append(errs, e)
				if errors.Is(e, ErrLimit) {
					return errors.Join(errs...)
				}
			}
		}
	}
	return errors.Join(errs...)
}

func (s *installationReader) install(key string) error {
	if existing := s.b.entries[key]; existing != nil && existing.observed {
		return nil
	}
	if s.packages == s.options.MaxPackages {
		return ErrLimit
	}
	s.packages++
	e := &entry{key: key, canonical: key, observed: true}
	s.b.entries[key] = e // An invalid nearer installation must block ancestor fallback.
	canonical, err := s.real(key, fs.ModeDir)
	if err != nil {
		s.gap(diagnosticLink, key, err)
		return err
	}
	e.canonical = canonical
	target := s.b.entries[canonical]
	if canonical == key {
		target = nil
	}
	if target == nil || !s.loaded[canonical] {
		m, e2 := s.manifest(path.Join(canonical, manifestName))
		if e2 != nil {
			s.gap(diagnosticRecord, key, e2)
			return e2
		}
		target = &entry{key: canonical, canonical: canonical, meta: m, valid: true, manifest: path.Join(canonical, manifestName)}
		if canonical == key {
			target.observed = true
		}
		s.b.entries[canonical] = target
		s.loaded[canonical] = true
		s.b.observeOverrides(m.Overrides, target.manifest, false)
	}
	if canonical != key {
		e.meta = target.meta
		e.meta.Link = true
		e.valid = true
		e.manifest = target.manifest
	} else {
		e = target
	}
	s.enqueue(path.Join(canonical, modulesDir))
	if !s.loaded["dependencies:"+canonical] {
		s.loaded["dependencies:"+canonical] = true
		s.owners = append(s.owners, canonical)
	}
	return nil
}

// Read only named ancestor candidates needed by observed declarations. The
// selected tree is enumerated in full; ancestors of linked sources are not.
func (s *installationReader) lookup(owner *entry) error {
	if owner == nil || !owner.valid {
		return nil
	}
	for _, req := range requirements(owner.meta, s.b.projectEntry(owner.key)) {
		if !validName(req.name) {
			continue
		}
		for base := owner.canonical; ; base = path.Dir(base) {
			if path.Base(base) != modulesDir {
				candidate := path.Join(base, modulesDir, req.name)
				if _, ok := s.b.entries[candidate]; ok {
					break
				}
				_, err := s.real(candidate, fs.ModeDir)
				if err == nil {
					if err = s.install(candidate); err != nil && errors.Is(err, ErrLimit) {
						return err
					}
					break
				}
				if !errors.Is(err, fs.ErrNotExist) || errors.Is(err, errSnapshotLink) {
					s.b.entries[candidate] = &entry{key: candidate, canonical: candidate, observed: true}
					s.gap(diagnosticLink, candidate, err)
					if errors.Is(err, ErrLimit) || s.ctx.Err() != nil {
						return err
					}
					break
				}
				s.inputs["absent:"+candidate] = nil
			}
			if base == "." || base == "" {
				break
			}
		}
	}
	return nil
}
