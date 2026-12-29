package maven

import (
	"errors"

	"github.com/winezer0/scago/inventory"
)

const (
	defaultModelDepth = 128
	fileModelPrefix   = "file:"
	remoteModelPrefix = "remote:"
)

var errResolutionBudget = errors.New(resolutionLimitMessage)

func budgetDiagnostic(source string) inventory.Diagnostic {
	return diagnostic(diagnosticResolutionLimit, resolutionLimitMessage, source)
}

// scanBudget belongs to one Resolve, including every reactor rebuild and target.
// Model admissions count distinct attempted source/POM identities, including
// in-flight and failed reads. Graph allocations count retained raw occurrences,
// distinct component identities and effective/omitted dependency records.
type scanBudget struct {
	options      ResolveOptions
	models       map[string]bool
	nodes, edges int
	components   map[string]int
	metadata     *metadataBudget
}

func newScanBudget(options ResolveOptions) *scanBudget {
	return &scanBudget{options: options, models: map[string]bool{}, components: map[string]int{}, metadata: newMetadataBudget(options.MetadataLimits)}
}

func (b *scanBudget) admitModel(key string) bool {
	if b.models[key] {
		return true
	}
	if len(b.models) >= b.options.MaxModels {
		return false
	}
	b.models[key] = true
	return true
}

// graphAllocation is transactional: discarded mediation drafts and unresolved
// hypotheses release their reservations. Completed module graphs retain them.
type graphAllocation struct {
	budget       *scanBudget
	nodes, edges int
	components   map[string]int
}

func (b *scanBudget) graph() *graphAllocation {
	return &graphAllocation{budget: b, components: map[string]int{}}
}

func (a *graphAllocation) node(component string, edge bool) bool {
	b := a.budget
	if b.nodes >= b.options.Limits.Nodes || b.components[component] == 0 && len(b.components) >= b.options.Limits.Components || edge && b.edges >= b.options.Limits.Edges {
		return false
	}
	b.nodes++
	a.nodes++
	b.components[component]++
	a.components[component]++
	if edge {
		b.edges++
		a.edges++
	}
	return true
}

func (a *graphAllocation) edge() bool {
	if a.budget.edges >= a.budget.options.Limits.Edges {
		return false
	}
	a.budget.edges++
	a.edges++
	return true
}

func (a *graphAllocation) release() {
	a.budget.nodes -= a.nodes
	a.budget.edges -= a.edges
	for key, count := range a.components {
		a.budget.components[key] -= count
		if a.budget.components[key] == 0 {
			delete(a.budget.components, key)
		}
	}
	a.nodes, a.edges, a.components = 0, 0, map[string]int{}
}
