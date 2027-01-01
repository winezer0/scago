package npmgraph

import (
	"path"
	"strings"

	"deps.dev/util/semver"
	"github.com/winezer0/scago/inventory"
	"github.com/winezer0/scago/npmsource"
)

const (
	contextRequirementCheck          = "npm_requirement_check"
	contextRequirement               = "npm_requirement"
	contextSelectedVersion           = "npm_selected_version"
	requirementIdentityMismatch      = "identity_mismatch"
	requirementLinkUnverified        = "link_target_unverified"
	requirementVersionUnverified     = "version_unverified"
	requirementConstraintUnsupported = "constraint_unsupported"
	requirementVersionMismatch       = "version_mismatch"
)

// Empty means verified within the lock-snapshot contract. Distinguish an
// unsupported expression from a supported constraint that the selected identity
// contradicts. Override observations never replace the original requirement.
func requirementFailure(req requirement, c inventory.Component, owner, target *entry) string {
	name, expression, alias := aliasTarget(req.version)
	actual := c.Name
	if c.Namespace != "" {
		actual = c.Namespace + "/" + c.Name
	}
	if alias && name != actual || !alias && req.name != actual {
		return requirementIdentityMismatch
	}
	if target.meta.Link && strings.HasPrefix(expression, npmsource.FilePrefix) {
		relative := strings.TrimPrefix(expression, npmsource.FilePrefix)
		if !path.IsAbs(relative) && !strings.ContainsAny(relative, "\\:") {
			resolved := path.Clean(path.Join(owner.canonical, relative))
			if safePath(resolved) && resolved == target.canonical {
				return ""
			}
		}
		return requirementLinkUnverified
	}
	if npmsource.IsSource(expression) {
		if npmsource.ValidIdentity(actual, c.Version) {
			return ""
		}
		return requirementVersionUnverified
	}
	constraint, err := semver.NPM.ParseConstraint(expression)
	if err != nil {
		return requirementConstraintUnsupported
	}
	version, err := semver.NPM.Parse(c.Version)
	if err != nil {
		return requirementVersionUnverified
	}
	if !constraint.MatchVersion(version) {
		return requirementVersionMismatch
	}
	return ""
}
