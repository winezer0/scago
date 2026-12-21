package dependencycache

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"
)

// lockRemovalGrace bounds Windows delete-pending waits without masking a
// permanently unwritable cache. Directory handles may briefly outlive Remove.
const lockRemovalGrace = 250 * time.Millisecond

func acquire(ctx context.Context, path string) (func() error, error) {
	var permissionSince time.Time
	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		err := os.Mkdir(path, 0700)
		if err == nil {
			return func() error { return os.Remove(path) }, nil
		}
		switch {
		case errors.Is(err, os.ErrExist):
			permissionSince = time.Time{}
			if info, e := os.Stat(path); e == nil && time.Since(info.ModTime()) > maxLockAge {
				// Requests have a 30s engine deadline. A two-minute lock is an abandoned writer.
				if e = os.Remove(path); e != nil && !errors.Is(e, os.ErrNotExist) {
					return nil, e
				}
				continue
			}
		case runtime.GOOS == "windows" && errors.Is(err, os.ErrPermission):
			// Windows reports ACCESS_DENIED while the prior directory deletion
			// is pending, rather than EXISTS. Treat it as brief contention.
			if permissionSince.IsZero() {
				permissionSince = time.Now()
			}
			if time.Since(permissionSince) >= lockRemovalGrace {
				return nil, err
			}
		default:
			return nil, err
		}
		timer := time.NewTimer(lockPoll)
		select {
		case <-ctx.Done():
			timer.Stop()
			return nil, ctx.Err()
		case <-timer.C:
		}
	}
}

func (t *Client) save(path string, e *entry) {
	if err := writeEntry(path, e); err != nil {
		t.failures.Add(1)
		return
	}
	t.prune()
}

func writeEntry(path string, e *entry) (err error) {
	f, err := os.CreateTemp(filepath.Dir(path), ".pending-")
	if err != nil {
		return err
	}
	closed := false
	defer func() {
		if !closed {
			if closeErr := f.Close(); err == nil {
				err = closeErr
			}
		}
		if removeErr := os.Remove(f.Name()); removeErr != nil && !errors.Is(removeErr, os.ErrNotExist) && err == nil {
			err = removeErr
		}
	}()
	if err = json.NewEncoder(f).Encode(e); err != nil {
		return err
	}
	if err = f.Sync(); err != nil {
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	closed = true
	// Readers only see whole entries. Windows cannot replace an existing open file;
	// the key lock serializes writers, and a miss during replacement is safe.
	if err = os.Rename(f.Name(), path); err == nil {
		return nil
	}
	if err = os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return os.Rename(f.Name(), path)
}

const (
	evictionInterval = time.Minute
	evictionMarker   = "eviction.checked"
)

func (t *Client) sweepRecent(marker string) bool {
	info, err := os.Stat(marker)
	if err != nil {
		return false
	}
	age := t.now().Sub(info.ModTime())
	return age >= 0 && age < evictionInterval
}
func (t *Client) prune() {
	root := filepath.Join(t.config.Directory, formatDirectory)
	marker := filepath.Join(root, evictionMarker)
	if t.sweepRecent(marker) {
		return
	}
	lock := filepath.Join(root, "eviction.lock")
	if err := os.Mkdir(lock, 0700); err != nil {
		if info, e := os.Stat(lock); e == nil && time.Since(info.ModTime()) > maxLockAge {
			if e = os.Remove(lock); e != nil {
				t.failures.Add(1)
			}
		}
		return
	}
	defer func() {
		if err := os.Remove(lock); err != nil {
			t.failures.Add(1)
		}
	}()
	if t.sweepRecent(marker) {
		return
	}
	type item struct {
		path string
		size int64
		used time.Time
	}
	var entries []item
	var total int64
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(path, entrySuffix) {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		entries = append(entries, item{path, info.Size(), info.ModTime()})
		total += info.Size()
		return nil
	})
	if err != nil {
		t.failures.Add(1)
		return
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].used.Before(entries[j].used) })
	for _, e := range entries {
		if total <= t.config.MaxBytes {
			break
		}
		// Do not remove an entry while another process is validating/writing it.
		if _, err := os.Stat(e.path + lockSuffix); err == nil {
			continue
		}
		if err := os.Remove(e.path); err != nil {
			t.failures.Add(1)
			continue
		}
		total -= e.size
	}
	if err := os.WriteFile(marker, nil, 0600); err != nil {
		t.failures.Add(1)
		return
	}
	if err := os.Chtimes(marker, t.now(), t.now()); err != nil {
		t.failures.Add(1)
	}

}
