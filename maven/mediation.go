package maven

import (
	"context"
	"errors"
	"reflect"
	"sort"
	"strings"

	"deps.dev/util/semver"
	"github.com/winezer0/scago/inventory"
	"github.com/winezer0/scago/mavenrepo"
	"github.com/winezer0/scago/versionaudit/mavenversion"
)

type versionRequirement struct {
	version      string
	artifact     Artifact
	repositories []mavenrepo.Repository
}

func (r *resolution) versions(request versionRequirement) ([]string, bool) {
	repository := r.repository(request.repositories)
	key := request.artifact.Group + ":" + request.artifact.Name + ":" + repositoryKey(repository.Settings)
	var values []string
	available := false
	if repository.LocalRepository != nil {
		versions, ok := r.sources.catalog(r.ctx, localDescriptorPrefix+key, func(ctx context.Context) ([]string, error) {
			return r.sources.catalogInput(ctx, request.artifact.gav(), func(ctx context.Context) ([]string, error) {
				return repository.LocalRepository.Versions(ctx, request.artifact.Group, request.artifact.Name)
			})
		})
		if ok {
			values, available = append(values, versions...), true
		}
	}
	if r.options.Versions != nil {
		versions, ok := r.sources.catalog(r.ctx, callerCatalogPrefix+key, func(ctx context.Context) ([]string, error) {
			return r.sources.catalogInput(ctx, request.artifact.gav(), func(ctx context.Context) ([]string, error) {
				return r.options.Versions(ctx, request.artifact.Group, request.artifact.Name)
			})
		})
		if ok {
			values, available = append(values, versions...), true
		}
	}
	for _, model := range r.reactor {
		if !model.ambiguous && model.artifact.Group == request.artifact.Group && model.artifact.Name == request.artifact.Name {
			values, available = append(values, model.artifact.Version), true
		}
	}
	if !repository.Offline && repository.Fetch != nil {
		r.recordCatalogLayouts(repository.Settings, request.artifact)
		versions, ok := r.sources.catalog(r.ctx, nativeCatalogPrefix+key, func(ctx context.Context) ([]string, error) {
			return (mavenrepo.Catalog{Settings: repository.Settings, Fetch: repository.Fetch, AcceptMetadata: r.sources.admitCatalogMetadata}).Versions(ctx, request.artifact.Group, request.artifact.Name)
		})
		if ok {
			values, available = append(values, versions...), true
		}
	}
	return values, available
}

// Range selection combines every reachable remote catalog. Unlike an ordered
// descriptor fallback, a missing layout can hide a higher matching version even
// when another catalog supplied usable candidates. Keep those candidates and gap.
func (r *resolution) recordCatalogLayouts(settings mavenrepo.Settings, artifact Artifact) {
	for _, route := range mavenrepo.Routes(settings.Repositories, settings.Mirrors, settings.Servers) {
		if route.Repository.ValidateLayout() != nil {
			r.discoveryDiagnostics = append(r.discoveryDiagnostics, diagnostic(inventory.MetadataLayout, unsupportedLayoutMessage, artifact.gav()))
		}
	}
}

func (r *resolution) selectVersion(requests []versionRequirement) (string, error) {
	var requirements []string
	for _, request := range requests {
		requirements = append(requirements, request.version)
	}
	constraints, err := mavenversion.ParseConstraints(requirements)
	if err != nil {
		return "", err
	}
	if constraints.Pin != "" {
		if constraints.Matches(constraints.Pin) {
			return constraints.Pin, nil
		}
		return "", errors.New(versionConflictMessage)
	}
	if version := constraints.Preferred(requirements); version != "" {
		return version, nil
	}
	var candidates []string
	for _, request := range requests {
		if versions, ok := r.versions(request); ok {
			candidates = append(candidates, versions...)
		}
	}
	sort.SliceStable(candidates, func(i, j int) bool { return semver.Maven.Compare(candidates[i], candidates[j]) > 0 })
	for _, candidate := range candidates {
		if constraints.Matches(candidate) {
			return candidate, nil
		}
	}
	return "", errors.New(versionConflictMessage)
}

func (r *resolution) mediate(root *moduleContext) *dependencyGraph {
	forced := graphSelection{versions: map[string]string{}, aliases: map[string]Artifact{}}
	seen := map[string]int{}
	var history []graphSelection
	cycleStart := 0
	for pass := 0; pass < maxMediationPasses && r.ctx.Err() == nil; pass++ {
		graph := r.buildGraph(root, forced)
		next := graphSelection{versions: map[string]string{}}
		var issues []inventory.Diagnostic
		for key, requests := range graph.requests {
			hard := false
			for _, request := range requests {
				hard = hard || mavenversion.IsHardRequirement(request.version)
			}
			if !hard {
				continue
			}
			version, err := r.selectVersion(requests)
			next.versions[key] = version
			if err != nil {
				issues = append(issues, diagnostic(diagnosticVersionConflict, versionConflictMessage, key))
			}
		}
		var aliasIssues []inventory.Diagnostic
		next.aliases, aliasIssues = graph.aliasSelections()
		issues = append(issues, aliasIssues...)
		if reflect.DeepEqual(next, forced) {
			graph.diagnostics = append(graph.diagnostics, issues...)
			return graph
		}
		graph.allocation.release()
		key := next.key()
		history = append(history, next)
		if previous, repeated := seen[key]; repeated {
			cycleStart = previous
			break
		}
		seen[key] = len(history) - 1
		forced = next
	}
	graph := r.buildGraph(root, unstableSelection(history[cycleStart:]))
	graph.diagnostics = append(graph.diagnostics, diagnostic(diagnosticMediationUnstable, mediationUnstableMessage, root.model.reference.Location.Path))
	return graph
}

func unstableSelection(history []graphSelection) graphSelection {
	blocked := graphSelection{map[string]string{}, map[string]Artifact{}}
	for _, selected := range history {
		for key, version := range selected.versions {
			blocked.versions[key] = version
		}
		for key, artifact := range selected.aliases {
			blocked.aliases[key] = artifact
		}
	}
	for key, version := range blocked.versions {
		for _, selected := range history {
			if value, ok := selected.versions[key]; !ok || value != version {
				blocked.versions[key] = ""
				break
			}
		}
	}
	for key, artifact := range blocked.aliases {
		for _, selected := range history {
			if value, ok := selected.aliases[key]; !ok || value != artifact {
				artifact.Version = ""
				blocked.aliases[key] = artifact
				break
			}
		}
	}
	return blocked
}

func selectionKey(values map[string]string) string {
	var items []string
	for key, value := range values {
		items = append(items, key+"="+value)
	}
	sort.Strings(items)
	return strings.Join(items, "\x00")
}
