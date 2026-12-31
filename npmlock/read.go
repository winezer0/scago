package npmlock

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"path"
	"sort"
	"strings"
)

type reader struct {
	ctx       context.Context
	sources   fs.FS
	remaining int
	inputs    map[string][]byte
}

func (r *reader) read(name string) ([]byte, error) {
	if err := r.ctx.Err(); err != nil {
		return nil, err
	}
	if !safePath(name) {
		return nil, fmt.Errorf("%w: unsafe path", ErrInput)
	}
	f, err := r.sources.Open(name)
	if err != nil {
		return nil, err
	}
	data, readErr := io.ReadAll(io.LimitReader(f, int64(r.remaining)+1))
	closeErr := f.Close()
	if readErr != nil {
		return nil, readErr
	}
	if closeErr != nil {
		return nil, closeErr
	}
	if len(data) > r.remaining {
		return nil, ErrLimit
	}
	if err := r.ctx.Err(); err != nil {
		return nil, err
	}
	r.remaining -= len(data)
	r.inputs[name] = data
	return data, nil
}

// validateJSON rejects duplicate keys and excessive nesting before typed decoding.
// A bounded input prevents allocations from depending on arbitrary file sizes.
func validateJSON(data []byte) error {
	d := json.NewDecoder(strings.NewReader(string(data)))
	d.UseNumber()
	if err := jsonValue(d, 0); err != nil {
		return err
	}
	if _, err := d.Token(); err != io.EOF {
		return fmt.Errorf("%w: trailing JSON", ErrInput)
	}
	return nil
}

func jsonValue(d *json.Decoder, depth int) error {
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
		if err := jsonValue(d, depth+1); err != nil {
			return err
		}
	}
	_, err = d.Token()
	return err
}

func safePath(value string) bool {
	return fs.ValidPath(value) && !strings.ContainsAny(value, "\\:\x00") && path.Clean(value) == value
}

func sortedKeys[T any](values map[string]T) []string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

func (o Options) defaults() (Options, error) {
	if o.MaxBytes == 0 {
		o.MaxBytes = DefaultMaxBytes
	}
	if o.MaxPackages == 0 {
		o.MaxPackages = DefaultMaxPackages
	}
	if o.MaxRelations == 0 {
		o.MaxRelations = DefaultMaxRelations
	}
	if !safePath(o.Path) || o.Path == "." {
		return o, fmt.Errorf("%w: explicit lockfile path required", ErrInput)
	}
	if o.MaxBytes < 1 || o.MaxBytes > DefaultMaxBytes || o.MaxPackages < 1 || o.MaxPackages > DefaultMaxPackages || o.MaxRelations < 1 || o.MaxRelations > DefaultMaxRelations {
		return o, ErrLimit
	}
	return o, nil
}
