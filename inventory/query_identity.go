package inventory

import (
	packageurl "github.com/package-url/packageurl-go"
	"sort"
	"strings"
)

// QueryScopePackageVersion identifies a package query without artifact qualifiers.
const QueryScopePackageVersion = "package_version"

// MavenPackageQuery returns the identity used by matchers that explicitly support
// Maven package/version queries. It never changes the observed component identity.
// Only classifier/type expressions may be omitted; unknown core fields are rejected.
func MavenPackageQuery(component Component) (Component, []string, bool) {
	p, err := packageurl.FromString(component.PURL)
	if err != nil || p.Type != packageurl.TypeMaven || component.Ecosystem != EcosystemForType(packageurl.TypeMaven) || p.Namespace == "" || p.Name == "" || strings.Contains(p.Namespace+p.Name+p.Version+component.Version, "${") || p.Subpath != "" || p.Version != "" && component.Version != "" && p.Version != component.Version {
		return Component{}, nil, false
	}
	ignored := make([]string, 0, len(p.Qualifiers))
	for _, q := range p.Qualifiers {
		if q.Key != "classifier" && q.Key != "type" {
			return Component{}, nil, false
		}
		ignored = append(ignored, q.Key)
	}
	p.Qualifiers = nil
	result := component
	result.PURL = p.ToString()
	result.Name, result.Namespace = p.Name, p.Namespace
	result.IdentityStatus = ""
	sort.Strings(ignored)
	return result, ignored, true
}
