// Package npmlock reads explicit npm package-lock v1/v2/v3 snapshots without
// executing commands, discovering host configuration or accessing the network.
package npmlock

import (
	"encoding/json"
	"errors"

	"github.com/winezer0/scago/internal/npmdata"
)

const (
	DefaultMaxBytes       = 16 << 20
	DefaultMaxPackages    = 50000
	DefaultMaxRelations   = 200000
	analyzer              = "scago-npm-lock"
	ecosystem             = "npm"
	manifestName          = "package.json"
	modulesDir            = "node_modules"
	rootLabel             = "root"
	lockVersionSource     = "package-lock"
	contextInstall        = "npm_install_path"
	contextRecord         = "npm_lock_record"
	contextScope          = "npm_scope"
	contextDeclaredName   = "npm_declared_name"
	runtimeScope          = "runtime"
	dependencies          = "dependencies"
	devDependencies       = "devDependencies"
	optionalDependencies  = "optionalDependencies"
	peerDependencies      = "peerDependencies"
	diagnosticRecord      = "npm_lock_record_invalid"
	diagnosticIdentity    = "npm_lock_identity_unverified"
	diagnosticLink        = "npm_lock_link_invalid"
	diagnosticMissing     = "npm_lock_dependency_missing"
	diagnosticOptional    = "npm_lock_optional_absent"
	diagnosticRange       = "npm_lock_requirement_unverified"
	diagnosticOrphan      = "npm_lock_path_unverified"
	diagnosticManifest    = "npm_lock_manifest_mismatch"
	diagnosticUnsupported = "npm_lock_metadata_unsupported"
	reasonMissing         = "npm_lock_not_installed"
	reasonMismatch        = "npm_manifest_not_reconciled"
)

// ContextInstallPath identifies the lock-relative installation/importer path
// on an occurrence. The root importer has an empty value.
const ContextInstallPath = contextInstall

var (
	ErrInput   = errors.New("invalid npm lock input")
	ErrLimit   = errors.New("npm lock input limit exceeded")
	ErrVersion = errors.New("only npm package-lock v1, v2 and v3 are supported")
)

// Options selects one root-relative lockfile and bounds the entire analysis.
// Zero limits use defaults; positive limits may only reduce those defaults.
type Options struct {
	Path         string
	MaxBytes     int
	MaxPackages  int
	MaxRelations int
}

type metadata = npmdata.Manifest

type lockfile struct {
	Name            string                     `json:"name"`
	Version         string                     `json:"version"`
	LockfileVersion int                        `json:"lockfileVersion"`
	Packages        map[string]json.RawMessage `json:"packages"`
	Dependencies    json.RawMessage            `json:"dependencies"`
}

type entry struct {
	key           string
	meta          metadata
	canonical     string
	valid         bool
	aliasConflict bool
}

type requirement struct {
	name, version, kind string
	optional            bool
	optionalUnknown     bool
}
