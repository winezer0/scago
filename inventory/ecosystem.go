package inventory

import "strings"

// EcosystemForType maps the thirteen supported package URL types to query ecosystems.
func EcosystemForType(value string) string {
	switch strings.ToLower(value) {
	case "golang":
		return "Go"
	case "maven":
		return "Maven"
	case "npm":
		return "npm"
	case "pypi":
		return "PyPI"
	case "cargo":
		return "crates.io"
	case "gem":
		return "RubyGems"
	case "nuget":
		return "NuGet"
	case "composer":
		return "Packagist"
	case "hex":
		return "Hex"
	case "pub":
		return "Pub"
	case "swift":
		return "SwiftURL"
	case "deb":
		return "Debian"
	case "apk":
		return "Alpine"
	default:
		return ""
	}
}
