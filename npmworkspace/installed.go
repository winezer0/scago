package npmworkspace

import (
	"errors"
	"io"
	"io/fs"
	"path"

	"github.com/winezer0/scago/internal/npmdata"
	"github.com/winezer0/scago/inventory"
	"github.com/winezer0/scago/npminstalled"
)

// Preserve link inspection when narrowing a caller's filesystem to Root. Link
// texts stay relative to their containing directory in that narrowed snapshot.
type rootedLinks struct {
	fs.FS
	links fs.ReadLinkFS
	root  string
}

func (r rootedLinks) Lstat(name string) (fs.FileInfo, error) {
	if !npmdata.SafePath(name) {
		return nil, ErrInput
	}
	return r.links.Lstat(path.Join(r.root, name))
}

func (r rootedLinks) ReadLink(name string) (string, error) {
	if !npmdata.SafePath(name) {
		return "", ErrInput
	}
	return r.links.ReadLink(path.Join(r.root, name))
}

func (s *scan) resolveInstalled(manifest string) (inventory.Result, error) {
	links, ok := s.files.source.(fs.ReadLinkFS)
	if !ok {
		return failure(errors.Join(ErrInput, errors.New("existing installations require fs.ReadLinkFS; no manifest fallback")))
	}
	source := &installedFS{s: s, links: links, linkBytes: map[string]bool{}}
	return npminstalled.Resolve(s.ctx, source, npminstalled.Options{Path: manifest})
}

func (s *scan) selectInstallation(manifest, entry string, selected bool) {
	name := path.Join(path.Dir(manifest), modulesName)
	input := s.inputs[name]
	if input == nil || !s.installations[name] {
		return
	}
	if !selected {
		input.Role, input.Reason = inventory.InputExcluded, "npm_lock_precedence"
		return // Presence of the lock is sufficient; its validity is separate.
	}
	input.Role, input.Reason = inventory.InputModule, "installed_snapshot"
	input.Selections = append(input.Selections, inventory.InputSelection{Entry: entry, State: inventory.SelectionActive, Reason: input.Reason, Conditions: []string{entry}})
	input.Snapshot = s.results[entry].Document.Origin.InputFingerprint
	for i := range s.analysis.Projects {
		if s.analysis.Projects[i].Entry == entry {
			s.analysis.Projects[i].Modules = append(s.analysis.Projects[i].Modules, name)
		}
	}
}

// The installed parser checks links and owns graph semantics. This adapter only
// shares the source scan's cumulative I/O budget and immutable file cache.
type installedFS struct {
	s         *scan
	links     fs.ReadLinkFS
	linkBytes map[string]bool
}

func installedLimit() error { return errors.Join(ErrLimit, npminstalled.ErrLimit) }

func (f *installedFS) Lstat(name string) (fs.FileInfo, error) {
	if err := f.s.ctx.Err(); err != nil {
		return nil, err
	}
	if f.s.remainingEntries < 1 {
		return nil, installedLimit()
	}
	f.s.remainingEntries--
	return f.links.Lstat(name)
}

func (f *installedFS) ReadLink(name string) (string, error) {
	text, err := f.links.ReadLink(name)
	if err != nil || f.linkBytes[name] {
		return text, err
	}
	f.linkBytes[name] = true
	if len(text) > f.s.files.remaining {
		f.s.files.remaining = 0
		return "", installedLimit()
	}
	f.s.files.remaining -= len(text)
	return text, nil
}

func (f *installedFS) Open(name string) (fs.File, error) {
	info, err := f.Lstat(name)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		file, err := f.s.files.openObserved(name)
		if errors.Is(err, ErrLimit) {
			err = errors.Join(err, npminstalled.ErrLimit)
		}
		return file, err
	}
	file, err := f.links.Open(name)
	if err != nil {
		return nil, err
	}
	dir, ok := file.(fs.ReadDirFile)
	if !ok {
		return nil, errors.Join(ErrInput, file.Close())
	}
	return &installedDir{ReadDirFile: dir, source: f}, nil
}

type installedDir struct {
	fs.ReadDirFile
	source *installedFS
}

func (d *installedDir) ReadDir(n int) ([]fs.DirEntry, error) {
	s := d.source.s
	if err := s.ctx.Err(); err != nil {
		return nil, err
	}
	if n < 1 {
		return nil, ErrInput // no unbounded fallback
	}
	batch, err := d.ReadDirFile.ReadDir(min(n, s.remainingEntries+1))
	count := 0
	for _, entry := range batch {
		if s.remainingEntries == 0 || len(entry.Name()) > s.files.remaining {
			s.files.remaining -= min(len(entry.Name()), s.files.remaining)
			return batch[:count], installedLimit()
		}
		s.remainingEntries--
		s.files.remaining -= len(entry.Name())
		count++
	}
	if len(batch) == 0 && err == nil {
		err = io.ErrNoProgress
	}
	return batch, err
}
