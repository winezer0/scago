package npmgraph

import (
	"context"
	"fmt"
	"io/fs"
	"sort"

	"github.com/winezer0/scago/internal/npmdata"
)

type reader struct {
	ctx       context.Context
	sources   fs.FS
	remaining int
	inputs    map[string][]byte
}

func (r *reader) read(name string) ([]byte, error) {
	data, err := npmdata.Read(r.ctx, r.sources, name, r.remaining, ErrInput, ErrLimit)
	if err != nil {
		return nil, err
	}
	r.remaining -= len(data)
	r.inputs[name] = data
	return data, nil
}

// validateJSON rejects duplicate keys and excessive nesting before typed decoding.
// A bounded input prevents allocations from depending on arbitrary file sizes.
func validateJSON(data []byte) error { return npmdata.ValidateJSON(data, ErrInput, ErrLimit) }
func safePath(value string) bool     { return npmdata.SafePath(value) }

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
