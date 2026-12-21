// Package sbom converts standard SBOM formats at the inventory boundary.
package sbom

import "github.com/winezer0/scago/inventory"

type Document = inventory.Document
type Component = inventory.Component
type Edge = inventory.Edge

const (
	SourceGenerated       = inventory.SourceGenerated
	SourceImported        = inventory.SourceImported
	RelationshipDependsOn = inventory.RelationshipDependsOn
	VersionSourceResolved = inventory.VersionSourceResolved
)

var (
	NormalizeProjectRoots     = inventory.NormalizeProjectRoots
	ProjectRootReferences     = inventory.ProjectRootReferences
	ProjectComponentReference = inventory.ProjectComponentReference
	EcosystemForPURL          = inventory.EcosystemForPURL
	ForMatching               = inventory.ForMatching
	NormalizeEdges            = inventory.NormalizeEdges
	MergeVersionEvidence      = inventory.MergeVersionEvidence
)

func canonicalProjectPURL(value string) string { return inventory.CanonicalPURL(value) }
