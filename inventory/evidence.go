package inventory

// VersionSourceResolved identifies a selected native dependency graph version,
// independently of the engine that produced it.
const VersionSourceResolved = "resolved"

// MergeVersionEvidence retains declared syntax and the strongest version evidence.
// Callers merge only components with the same canonical PURL.
func MergeVersionEvidence(target *Component, incoming Component) {
	if target.DeclaredVersion == "" {
		target.DeclaredVersion = incoming.DeclaredVersion
	}
	rank := func(source string) int {
		switch source {
		case "actual":
			return 5
		case VersionSourceResolved:
			return 4
		case "declared_exact":
			return 3
		case "published_endpoint":
			return 2
		case "boundary_fallback":
			return 1
		default:
			return 0
		}
	}
	if rank(incoming.VersionSource) > rank(target.VersionSource) {
		target.VersionSource = incoming.VersionSource
	}
}
