package npmdata

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"path"
	"strings"
)

// BudgetFS meters actual bytes even when a read or close fails. Callers retain
// ownership of bounded reading and may share Remaining across parser adapters.
type BudgetFS struct {
	fs.FS
	Remaining *int
}

func (s BudgetFS) Open(name string) (fs.File, error) {
	f, err := s.FS.Open(name)
	if err != nil {
		return nil, err
	}
	return &budgetFile{File: f, remaining: s.Remaining}, nil
}

type budgetFile struct {
	fs.File
	remaining *int
}

func (f *budgetFile) Read(p []byte) (int, error) {
	n, err := f.File.Read(p)
	*f.remaining -= min(n, *f.remaining)
	return n, err
}

func Read(ctx context.Context, sources fs.FS, name string, limit int, inputErr, limitErr error) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if !SafePath(name) {
		return nil, fmt.Errorf("%w: unsafe path", inputErr)
	}
	f, err := sources.Open(name)
	if err != nil {
		return nil, err
	}
	data, readErr := io.ReadAll(io.LimitReader(f, int64(limit)+1))
	closeErr := f.Close()
	if readErr != nil {
		return nil, readErr
	}
	if closeErr != nil {
		return nil, closeErr
	}
	if len(data) > limit {
		return nil, limitErr
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return data, nil
}
func SafePath(value string) bool {
	return fs.ValidPath(value) && !strings.ContainsAny(value, "\\:\x00") && path.Clean(value) == value
}
func ValidateJSON(data []byte, ErrInput, ErrLimit error) error {
	d := json.NewDecoder(strings.NewReader(string(data)))
	d.UseNumber()
	if err := jsonValue(d, 0, ErrInput, ErrLimit); err != nil {
		return err
	}
	if _, err := d.Token(); err != io.EOF {
		return fmt.Errorf("%w: trailing JSON", ErrInput)
	}
	return nil
}

func jsonValue(d *json.Decoder, depth int, ErrInput, ErrLimit error) error {
	if depth > 64 {
		return ErrLimit
	}
	t, err := d.Token()
	if err != nil {
		return err
	}
	delim, compound := t.(json.Delim)
	if !compound {
		return nil
	}
	seen := map[string]bool{}
	for d.More() {
		if delim == '{' {
			key, err := d.Token()
			if err != nil {
				return err
			}
			name, ok := key.(string)
			if !ok || seen[name] {
				return fmt.Errorf("%w: duplicate JSON key", ErrInput)
			}
			seen[name] = true
		}
		if err := jsonValue(d, depth+1, ErrInput, ErrLimit); err != nil {
			return err
		}
	}
	_, err = d.Token()
	return err
}
