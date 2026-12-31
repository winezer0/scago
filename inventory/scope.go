package inventory

// Scope selects an audit view of a full result. Unknown scope remains eligible;
// directness follows project occurrence edges rather than a merged package flag.
type Scope struct {
	ExcludeTools bool `json:"exclude_tools,omitempty"`
	ExcludeDev   bool `json:"exclude_dev,omitempty"`
	DirectOnly   bool `json:"direct_only,omitempty"`
}

// ForScope projects dependency facts and owned diagnostics together without
// changing the original result. Task execution problems and unknown attribution
// survive. Partial without explanatory diagnostics remains conservatively partial.
func (result Result) ForScope(scope Scope) (Result, error) {
	result, err := result.Normalize()
	if err != nil {
		return Result{}, err
	}
	if result.Scope != nil {
		scope.ExcludeTools = scope.ExcludeTools || result.Scope.ExcludeTools
		scope.ExcludeDev = scope.ExcludeDev || result.Scope.ExcludeDev
		scope.DirectOnly = scope.DirectOnly || result.Scope.DirectOnly
	}
	if result.Status == StatusFailed || (!scope.ExcludeDev && !scope.DirectOnly && !scope.ExcludeTools) {
		return result, nil
	}
	result.Scope = &scope
	hadGaps := incompleteDiagnostics(result.AllDiagnostics())
	instantiated := map[string]bool{}
	for _, node := range result.Document.Nodes {
		instantiated[node.ComponentID] = true
	}
	retained := scopeOccurrences(result.Document, scope)
	result.Document.Declarations = scopeOwnedDeclarations(result.Document, scope)
	result.Document = scopeIncomingDeclarations(result.Document, retained, scope)
	result.Document = retainOccurrences(result.Document, retained)
	result.Document = retainScopeComponents(result.Document, instantiated, scope)
	result.Document.Diagnostics = scopeDiagnostics(result.Document.Diagnostics, result.Document, scope)
	result.Diagnostics = scopeDiagnostics(result.Diagnostics, result.Document, scope)
	if scope.DirectOnly {
		result.Document.Diagnostics = append(result.Document.Diagnostics, unknownDirectnessDiagnostics(result.Document)...)
	}
	if result.Status == StatusPartial && hadGaps && !incompleteDiagnostics(result.AllDiagnostics()) {
		result.Status = StatusComplete
	}
	return result.Normalize()
}

func scopeOccurrences(document Document, scope Scope) map[string]bool {
	components := map[string]Component{}
	for _, values := range [][]Component{document.Components, document.ProjectComponents} {
		for _, component := range values {
			components[component.ID] = component
		}
	}
	declarations := map[string][]Declaration{}
	for _, record := range declarationsIn(document) {
		if record.component != "" {
			declarations[record.value.NodeID] = append(declarations[record.value.NodeID], record.value)
		}
	}
	eligible := map[string]bool{}
	for _, node := range document.Nodes {
		component := components[node.ComponentID]
		component.Declarations = declarations[node.ID]
		allowed := (!scope.ExcludeDev || !DevelopmentOnly(component)) && (!scope.ExcludeTools || node.Purpose != PurposeBuildTool)
		if scope.DirectOnly {
			allowed = allowed && node.Directness != DirectnessTransitive
		}
		eligible[node.ID] = node.Project || allowed
	}
	// A child reachable only through a removed path disappears. Disconnected
	// evidence without a verified project path must not silently be discarded.
	original, projected := reachableOccurrences(document, nil), reachableOccurrences(document, eligible)
	for _, node := range document.Nodes {
		unknownDirectness := scope.DirectOnly && node.Directness == DirectnessUnknown
		eligible[node.ID] = eligible[node.ID] && (projected[node.ID] || !original[node.ID] || unknownDirectness)
	}
	return eligible
}

func reachableOccurrences(document Document, allowed map[string]bool) map[string]bool {
	children := map[string][]string{}
	for _, relation := range document.Relations {
		if relation.Relationship == RelationshipDependsOn {
			children[relation.From] = append(children[relation.From], relation.To)
		}
	}
	var pending []string
	for _, node := range document.Nodes {
		if node.Project {
			pending = append(pending, node.ID)
		}
	}
	reached := map[string]bool{}
	for len(pending) > 0 {
		id := pending[len(pending)-1]
		pending = pending[:len(pending)-1]
		if reached[id] || allowed != nil && !allowed[id] {
			continue
		}
		reached[id] = true
		pending = append(pending, children[id]...)
	}
	return reached
}

func retainScopeComponents(document Document, instantiated map[string]bool, scope Scope) Document {
	used := map[string]bool{}
	for _, node := range document.Nodes {
		used[node.ComponentID] = true
	}
	directComponents := map[string]bool{}
	for _, node := range document.Nodes {
		if node.Directness == DirectnessDirect {
			directComponents[node.ComponentID] = true
		}
	}
	keep := func(values []Component) []Component {
		var output []Component
		for _, component := range values {
			if !instantiated[component.ID] && scope.ExcludeTools && component.Context[ContextPurpose] == PurposeBuildTool {
				continue
			}
			if !used[component.ID] && instantiated[component.ID] {
				continue
			}
			if instantiated[component.ID] {
				component.Direct = directComponents[component.ID]
			}
			if DevelopmentOnly(component) {
				component.Scope = ScopeDevelopment
			} else if component.Scope == ScopeDevelopment {
				component.Scope = ""
			}
			output = append(output, component)
		}
		return output
	}
	document.Components, document.ProjectComponents = keep(document.Components), keep(document.ProjectComponents)
	document.ProjectPURL = ""
	return NormalizeProjectRoots(document)
}

func scopeDiagnostics(values []Diagnostic, document Document, scope Scope) []Diagnostic {
	nodes, components, declarations := map[string]bool{}, map[string]bool{}, map[string]bool{}
	for _, values := range [][]Component{document.Components, document.ProjectComponents} {
		for _, component := range values {
			components[component.ID] = true
		}
	}
	for _, node := range document.Nodes {
		nodes[node.ID], components[node.ComponentID] = true, true
	}
	for _, record := range declarationsIn(document) {
		declarations[record.value.ID] = true
	}
	var output []Diagnostic
	for _, diagnostic := range values {
		if diagnostic.Category == DiagnosticExecution || !diagnostic.AttributionComplete || len(diagnostic.Occurrences) == 0 {
			output = append(output, diagnostic)
			continue
		}
		var occurrences []DiagnosticOccurrence
		for _, occurrence := range diagnostic.Occurrences {
			keep := true
			switch {
			case occurrence.DeclarationRef != "":
				keep = declarations[occurrence.DeclarationRef]
			case occurrence.NodeRef != "":
				keep = nodes[occurrence.NodeRef]
			case occurrence.ComponentRef != "":
				keep = components[occurrence.ComponentRef]
			case scope.ExcludeDev && occurrence.Scope == ScopeDevelopment:
				keep = false
			}
			if keep {
				occurrences = append(occurrences, occurrence)
			}
		}
		if len(occurrences) == 0 {
			continue
		}
		if len(occurrences) != len(diagnostic.Occurrences) {
			diagnostic.OccurrenceCount = 0
		} // The source count cannot be partitioned reliably.
		diagnostic.Occurrences = occurrences
		output = append(output, diagnostic)
	}
	return clearDiagnosticLinks(output, document)
}
