package npmgraph

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path"
	"sort"
	"strings"

	"github.com/winezer0/scago/internal/npmdata"
)

// real resolves each component lexically within the supplied filesystem. It
// never asks the host to evaluate an absolute link or a parent outside the root.
// kind is either zero (a regular manifest) or ModeDir (an installation directory).
// Check the final target using the same metered Lstat walk, before any Open.
func (s *installationReader) real(name string, kind fs.FileMode) (string, error) {
	if !safePath(name) {
		return "", ErrInput
	}
	if len(name) > s.options.MaxBytes {
		return "", ErrLimit
	}
	pending := strings.Split(name, "/")
	var done []string
	mode := fs.ModeDir // The supplied FS root and traversed parents are directories.
	seen := map[string]bool{}
	hops := 0
	for len(pending) > 0 {
		if err := s.ctx.Err(); err != nil {
			return "", err
		}
		part := pending[0]
		pending = pending[1:]
		if part == "." || part == "" {
			continue
		}
		if part == ".." {
			if len(done) == 0 {
				return "", fmt.Errorf("%w: link leaves snapshot", ErrInput)
			}
			done = done[:len(done)-1]
			mode = fs.ModeDir
			continue
		}
		current := path.Join(append(append([]string{}, done...), part)...)
		if s.entries == s.options.MaxEntries {
			return "", ErrLimit
		}
		s.entries++
		info, err := s.fs.Lstat(current)
		if err != nil {
			if hops > 0 {
				return "", fmt.Errorf("%w: %w", errSnapshotLink, err)
			}
			return "", err
		}
		if info.Mode()&fs.ModeSymlink != 0 {
			hops++
			if hops > s.options.MaxLinkHops {
				return "", fmt.Errorf("%w: link hop count", ErrLimit)
			}
			state := current + "\x00" + strings.Join(pending, "/")
			if seen[state] {
				return "", fmt.Errorf("%w: cyclic link", ErrInput)
			}
			seen[state] = true
			target, err := s.fs.ReadLink(current)
			if err != nil {
				return "", err
			}
			if _, seen := s.inputs["link:"+current]; !seen {
				if len(target) > s.remaining {
					return "", ErrLimit
				}
				s.remaining -= len(target)
				s.inputs["link:"+current] = []byte(target)
			}
			// ReadLink on native Windows snapshots may use backslashes. Normalize
			// separators before checking root/volume escapes, never via host APIs.
			target = strings.ReplaceAll(target, "\\", "/")
			if target == "" || path.IsAbs(target) || strings.ContainsAny(target, ":\x00") {
				return "", fmt.Errorf("%w: non-relative link", ErrInput)
			}
			pending = append(strings.Split(target, "/"), pending...)
			continue
		}
		if len(pending) > 0 && !info.IsDir() {
			return "", fmt.Errorf("%w: non-directory path", ErrInput)
		}
		done = append(done, part)
		mode = info.Mode()
	}
	if mode.Type() != kind {
		return "", fmt.Errorf("%w: unexpected snapshot file type", ErrInput)
	}
	if len(done) == 0 {
		return ".", nil
	}
	return strings.Join(done, "/"), nil
}

func (s *installationReader) manifest(name string) (metadata, error) {
	canonical, err := s.real(name, 0)
	if err != nil {
		return metadata{}, err
	}
	if data, ok := s.inputs["file:"+canonical]; ok {
		m, err := npmdata.DecodeManifest(data, ErrInput, ErrLimit)
		m.Link, m.Legacy, m.InBundle = false, false, false
		return m, err
	}
	data, err := npmdata.Read(s.ctx, npmdata.BudgetFS{FS: s.fs, Remaining: &s.remaining}, canonical, s.remaining, ErrInput, ErrLimit)
	if err != nil {
		return metadata{}, err
	}
	s.inputs["file:"+canonical] = data
	m, err := npmdata.DecodeManifest(data, ErrInput, ErrLimit)
	// These lock-only fields must never control an observed installation graph.
	m.Link = false
	m.Legacy = false
	m.InBundle = false
	return m, err
}

func (s *installationReader) directory(name string) ([]fs.DirEntry, error) {
	canonical, err := s.real(name, fs.ModeDir)
	if err != nil {
		return nil, err
	}
	f, err := s.fs.Open(canonical)
	if err != nil {
		return nil, err
	}
	d, ok := f.(fs.ReadDirFile)
	if !ok {
		return nil, errors.Join(fmt.Errorf("%w: directory requires bounded ReadDir", ErrInput), f.Close())
	}
	var out []fs.DirEntry
	for {
		if err = s.ctx.Err(); err != nil {
			break
		}
		// Read one lookahead entry to distinguish exact budget exhaustion from EOF.
		n := min(128, s.options.MaxEntries-s.entries+1)
		var batch []fs.DirEntry
		batch, err = d.ReadDir(n)
		for _, e := range batch {
			if s.entries == s.options.MaxEntries {
				err = ErrLimit
				break
			}
			s.entries++
			if !fs.ValidPath(e.Name()) || strings.Contains(e.Name(), "/") || strings.ContainsAny(e.Name(), "\\:\x00") {
				err = ErrInput
				break
			}
			if len(e.Name()) > s.remaining {
				err = ErrLimit
				break
			}
			s.remaining -= len(e.Name())
			out = append(out, e)
		}
		if err != nil {
			break
		}
		if len(batch) == 0 {
			err = io.ErrNoProgress
			break
		}
	}
	if errors.Is(err, io.EOF) {
		err = nil
	}
	err = errors.Join(err, f.Close())
	sort.Slice(out, func(i, j int) bool { return out[i].Name() < out[j].Name() })
	var listing strings.Builder
	for _, e := range out {
		fmt.Fprintf(&listing, "%d:%s:%d;", len(e.Name()), e.Name(), e.Type())
	}
	s.inputs["dir:"+canonical] = []byte(listing.String())
	return out, err
}
