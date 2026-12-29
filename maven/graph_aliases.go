package maven

import (
	"sort"

	"deps.dev/util/semver"
	"github.com/winezer0/scago/inventory"
	"github.com/winezer0/scago/versionaudit/mavenversion"
)

// graphSelection is local to one module's mediation lifecycle. Version choices
// constrain descriptor reads; alias choices select a complete artifact identity.
// Neither is shared with another reactor, module or target hypothesis.
type graphSelection struct {
	versions map[string]string
	aliases  map[string]Artifact
}

type aliasCandidate struct {
	owner       *graphNode
	artifact    Artifact
	declaration modelDependency
}

func artifactKey(artifact Artifact) string {
	return dependencyKey(Dependency{Coordinate: artifactCoordinate(artifact), Type: Field{Value: artifact.Type}, Classifier: Field{Value: artifact.Classifier}})
}

type aliasGroups map[string]string

func (groups aliasGroups) root(key string) string {
	if _, exists := groups[key]; !exists {
		groups[key] = key
	}
	root := key
	for groups[root] != root {
		root = groups[root]
	}
	for groups[key] != key {
		next := groups[key]
		groups[key] = root
		key = next
	}
	return root
}

func (groups aliasGroups) join(left, right string) {
	left, right = groups.root(left), groups.root(right)
	if left < right {
		groups[right] = left
	} else {
		groups[left] = right
	}
}

// aliasSelections mirrors Maven ConflictMarker: physical variant keys from all
// relocation steps and the final artifact participate in the same conflict
// group. Finalized reachability excludes constraints from rejected subtrees.
func (graph *dependencyGraph) aliasSelections() (map[string]Artifact, []inventory.Diagnostic) {
	groups := aliasGroups{}
	reachable := map[*graphNode]bool{}
	for _, node := range graph.nodes {
		reachable[node] = true
	}
	var candidates []aliasCandidate
	for _, candidate := range graph.candidates {
		// Unknown versions remain requirements, even though they cannot win.
		// Dropping them here would let an alias override contradictory ranges.
		if reachable[candidate.owner] && concreteIdentity(candidate.artifact) {
			candidates = append(candidates, candidate)
			groups.add(candidate)
		}
	}
	byGroup, active := map[string][]aliasCandidate{}, map[string]bool{}
	for _, candidate := range candidates {
		key := groups.root(artifactKey(candidate.artifact))
		byGroup[key] = append(byGroup[key], candidate)
		active[key] = active[key] || len(candidate.declaration.relocations) > 0
	}
	members := map[string][]string{}
	for key := range groups {
		root := groups.root(key)
		members[root] = append(members[root], key)
	}
	selected, issues := map[string]Artifact{}, []inventory.Diagnostic(nil)
	// Sorting only determines diagnostics and stable group traversal, never the
	// original declaration order used to break nonsibling, equal-depth ties.
	var keys []string
	for key := range byGroup {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		if !active[key] {
			continue
		}
		winner, valid := selectAliasCandidate(byGroup[key])
		if !valid {
			issues = append(issues, diagnostic(diagnosticVersionConflict, versionConflictMessage, key))
		}
		for _, member := range members[key] {
			selected[member] = winner
		}
	}
	return selected, issues
}

func (groups aliasGroups) add(candidate aliasCandidate) {
	key := artifactKey(candidate.artifact)
	groups.root(key)
	for _, relocation := range candidate.declaration.relocations {
		groups.join(key, artifactKey(relocation.from))
		groups.join(key, artifactKey(relocation.to))
	}
}

func selectAliasCandidate(candidates []aliasCandidate) (Artifact, bool) {
	var requirements []string
	for _, candidate := range candidates {
		requirements = append(requirements, text(candidate.declaration.value.Version))
	}
	constraints, err := mavenversion.ParseConstraints(requirements)
	var winner *aliasCandidate
	for index := range candidates {
		candidate := &candidates[index]
		if err != nil || !candidate.artifact.valid() || !constraints.Matches(candidate.artifact.Version) {
			continue
		}
		if winner == nil || nearerAliasCandidate(*candidate, *winner) {
			winner = candidate
		}
	}
	if winner != nil {
		return winner.artifact, true
	}
	unknown := candidates[0].artifact
	unknown.Version = ""
	return unknown, false
}

func nearerAliasCandidate(candidate, winner aliasCandidate) bool {
	if candidate.owner == winner.owner {
		return semver.Maven.Compare(candidate.artifact.Version, winner.artifact.Version) > 0
	}
	return candidate.owner.depth < winner.owner.depth
}

func (selection graphSelection) key() string {
	aliases := map[string]string{}
	for key, artifact := range selection.aliases {
		aliases[key] = graphReference(&graphNode{artifact: artifact})
	}
	return selectionKey(selection.versions) + "\x00" + selectionKey(aliases)
}
