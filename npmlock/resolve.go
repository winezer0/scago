package npmlock

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"path"

	"github.com/winezer0/scago/inventory"
)

// Resolve analyzes exactly one explicit v1/v2/v3 lockfile in sources. Associated
// root/local importer manifests are optional. v1 uses root manifest declarations;
// v2/v3 use manifests for consistency and override observations. No directories are enumerated, archives opened or
// installs/network requests performed. The caller owns and confines sources;
// use os.Root.FS for filesystem symlink containment and keep the snapshot stable.
// Errors describe invalid input, limits or cancellation; an accompanying Result
// retains facts collected before failure. Publication contract errors also return.
func Resolve(ctx context.Context, sources fs.FS, options Options) (inventory.Result, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	options, err := options.defaults()
	if err != nil {
		return failure(err)
	}
	if sources == nil {
		return failure(fmt.Errorf("%w: missing source snapshot", ErrInput))
	}
	r := &reader{ctx: ctx, sources: sources, remaining: options.MaxBytes, inputs: map[string][]byte{}}
	data, err := r.read(options.Path)
	if err != nil {
		return failure(err)
	}
	if err = validateJSON(data); err != nil {
		return failure(err)
	}
	var lock lockfile
	if err = json.Unmarshal(data, &lock); err != nil {
		return failure(err)
	}
	if lock.LockfileVersion < 1 || lock.LockfileVersion > 3 {
		return failure(ErrVersion)
	}
	b := newBuilder(ctx, options)
	var legacyErr error
	if lock.LockfileVersion == 1 {
		legacyErr = b.loadLegacy(&lock, r)
		if len(lock.Packages) == 0 {
			return failure(legacyErr)
		}
	}
	if len(lock.Packages) == 0 || len(lock.Packages) > options.MaxPackages {
		return failure(fmt.Errorf("%w: package count", ErrLimit))
	}
	root := lock.Packages[""]
	if len(root) == 0 || string(root) == "null" {
		return failure(fmt.Errorf("%w: missing root importer", ErrInput))
	}
	if err = b.load(lock); err != nil {
		return failure(err)
	}
	manifestErr := b.readManifests(r)
	hash := sha256.New()
	for _, name := range sortedKeys(r.inputs) {
		fmt.Fprintf(hash, "%d:%s:%d:", len(name), name, len(r.inputs[name]))
		hash.Write(r.inputs[name])
	}
	b.doc.Origin = inventory.Origin{Kind: inventory.OriginAnalyzer, AnalyzerID: analyzer, AnalyzerVersion: inventory.ModuleVersion("github.com/winezer0/scago"), InputFingerprint: hex.EncodeToString(hash.Sum(nil))}
	err = errors.Join(legacyErr, manifestErr, b.build())
	result, publishErr := inventory.NewResult(b.document(), inventory.Execution{Status: inventory.StatusComplete, Error: err})
	return result, errors.Join(err, publishErr)
}

func failure(err error) (inventory.Result, error) {
	result, publishErr := inventory.NewResult(inventory.Document{Source: inventory.SourceGenerated, Origin: inventory.Origin{Kind: inventory.OriginAnalyzer, AnalyzerID: analyzer}}, inventory.Execution{Error: err})
	return result, errors.Join(err, publishErr)
}

func (b *builder) readManifests(r *reader) error {
	for _, key := range sortedKeys(b.entries) {
		e := b.entries[key]
		if b.legacy && key == "" {
			continue // The v1 importer was already read while preparing its declarations.
		}
		if _, read := b.manifests[key]; read {
			continue
		}
		if !e.valid || e.meta.Link || !isImporter(key) {
			continue
		}
		name := path.Join(path.Dir(b.options.Path), key, manifestName)
		m, err := r.readManifest(name)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		b.observeOverrides(m.Overrides, name, key == "")
		b.manifests[e.key] = manifest{metadata: m, source: name}
	}
	return nil
}

func (r *reader) readManifest(name string) (metadata, error) {
	var m metadata
	data, err := r.read(name)
	if err != nil {
		return m, err
	}
	if bytes.Equal(bytes.TrimSpace(data), []byte("null")) {
		return m, fmt.Errorf("%w: null manifest", ErrInput)
	}
	if err := validateJSON(data); err != nil {
		return m, err
	}
	err = json.Unmarshal(data, &m)
	return m, err
}
