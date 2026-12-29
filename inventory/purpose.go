package inventory

const (
	// PurposeBuildTool identifies a build tool occurrence, not a BOM producer.
	PurposeBuildTool = "build_tool"
	// PurposeDependency identifies an ordinary dependency occurrence.
	PurposeDependency = "dependency"
	// ContextPurpose carries occurrence purpose through a standard SBOM projection.
	ContextPurpose = "purpose"
	// CycloneDXPurposeProperty is optional; unknown producer properties never filter candidates.
	CycloneDXPurposeProperty = "scago:purpose"
	invalidOccurrencePurpose = "node %s has invalid purpose %s"
)
