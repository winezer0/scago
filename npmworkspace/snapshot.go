package npmworkspace

import (
	"bytes"
	"context"
	"io/fs"
	"path"
	"time"

	"github.com/winezer0/scago/internal/npmdata"
)

// snapshot permits only discovered regular inputs. Parser companion lookups
// cannot discover symlinks, installations or files outside the selected root.
type snapshot struct {
	source    fs.FS
	ctx       context.Context
	allowed   map[string]bool
	data      map[string][]byte
	failures  map[string]error
	remaining int
}

func (s *snapshot) Open(name string) (fs.File, error) {
	if !npmdata.SafePath(name) || !s.allowed[name] {
		return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrNotExist}
	}
	if err := s.ctx.Err(); err != nil {
		return nil, err
	}
	if err := s.failures[name]; err != nil {
		return nil, err
	}
	data, ok := s.data[name]
	if !ok {
		if s.remaining < 1 {
			s.failures[name] = ErrLimit
			return nil, ErrLimit
		}
		var err error
		data, err = npmdata.Read(s.ctx, byteBudgetFS{s.source, &s.remaining}, name, s.remaining, ErrInput, ErrLimit)
		if err != nil {
			s.failures[name] = err
			return nil, err
		}
		s.data[name] = data
	}
	return &snapshotFile{Reader: bytes.NewReader(data), name: name, size: int64(len(data))}, nil
}

// Charge bytes even if reading or closing fails. The shared reader still owns
// bounded I/O and cleanup; this wrapper only meters actual reads (plus its one
// overflow sentinel) rather than letting failed inputs bypass the total budget.
type byteBudgetFS struct {
	fs.FS
	remaining *int
}

func (s byteBudgetFS) Open(name string) (fs.File, error) {
	f, err := s.FS.Open(name)
	if err != nil {
		return nil, err
	}
	return &byteBudgetFile{File: f, remaining: s.remaining}, nil
}

type byteBudgetFile struct {
	fs.File
	remaining *int
}

func (f *byteBudgetFile) Read(p []byte) (int, error) {
	n, err := f.File.Read(p)
	*f.remaining -= min(n, *f.remaining)
	return n, err
}

type snapshotFile struct {
	*bytes.Reader
	name string
	size int64
}

func (f *snapshotFile) Close() error               { return nil }
func (f *snapshotFile) Stat() (fs.FileInfo, error) { return snapshotInfo{f.name, f.size}, nil }

type snapshotInfo struct {
	name string
	size int64
}

func (i snapshotInfo) Name() string       { return path.Base(i.name) }
func (i snapshotInfo) Size() int64        { return i.size }
func (i snapshotInfo) Mode() fs.FileMode  { return 0444 }
func (i snapshotInfo) ModTime() time.Time { return time.Time{} }
func (i snapshotInfo) IsDir() bool        { return false }
func (i snapshotInfo) Sys() any           { return nil }
