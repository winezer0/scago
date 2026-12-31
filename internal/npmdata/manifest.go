package npmdata

import (
	"bytes"
	"encoding/json"
	"fmt"
)

type Manifest struct {
	Legacy               bool              `json:"-"`
	Name                 string            `json:"name"`
	Version              string            `json:"version"`
	Resolved             string            `json:"resolved"`
	Link                 bool              `json:"link"`
	Dev                  bool              `json:"dev"`
	Dependencies         map[string]string `json:"dependencies"`
	DevDependencies      map[string]string `json:"devDependencies"`
	OptionalDependencies map[string]string `json:"optionalDependencies"`
	PeerDependencies     map[string]string `json:"peerDependencies"`
	PeerMeta             map[string]struct {
		Optional bool `json:"optional"`
	} `json:"peerDependenciesMeta"`
	Overrides  json.RawMessage `json:"overrides"`
	Bundled    json.RawMessage `json:"bundledDependencies"`
	Bundle     json.RawMessage `json:"bundleDependencies"`
	Workspaces json.RawMessage `json:"workspaces"`
	InBundle   bool            `json:"inBundle"`
}

func DecodeManifest(data []byte, inputErr, limitErr error) (Manifest, error) {
	var m Manifest
	if bytes.Equal(bytes.TrimSpace(data), []byte("null")) {
		return m, fmt.Errorf("%w: null manifest", inputErr)
	}
	if err := ValidateJSON(data, inputErr, limitErr); err != nil {
		return m, err
	}
	err := json.Unmarshal(data, &m)
	return m, err
}
