package inventory

import "runtime/debug"

// ModuleVersion reports Go build metadata. A local development build remains
// explicitly marked as such, instead of borrowing a published dependency tag.
func ModuleVersion(modulePath string) string {
	build, ok := debug.ReadBuildInfo()
	if !ok {
		return ""
	}
	if build.Main.Path == modulePath {
		return build.Main.Version
	}
	for _, dependency := range build.Deps {
		if dependency.Path != modulePath {
			continue
		}
		if dependency.Replace != nil {
			if dependency.Replace.Version != "" {
				return dependency.Replace.Version
			}
			return "(devel)"
		}
		return dependency.Version
	}
	return ""
}
