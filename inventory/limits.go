package inventory

const (
	ScopeDevelopment     = "development"
	ScopeOptional        = "optional"
	DefaultMaxComponents = 50000
	DefaultMaxNodes      = DefaultMaxComponents * 4
	DefaultMaxEdges      = DefaultMaxComponents * 4
)

// Limits bounds normalization work for native analyzer graphs.
type Limits struct{ Nodes, Components, Edges int }

// Defaults fills unspecified limits; callers can pass smaller positive limits.
func (limits Limits) Defaults() Limits {
	if limits.Nodes <= 0 {
		limits.Nodes = DefaultMaxNodes
	}
	if limits.Components <= 0 {
		limits.Components = DefaultMaxComponents
	}
	if limits.Edges <= 0 {
		limits.Edges = DefaultMaxEdges
	}
	return limits
}
