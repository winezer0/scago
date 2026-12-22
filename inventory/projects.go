package inventory

// separateProjectFacts stores a package's facts once while leaving source and
// consumed occurrences distinct. It must not run on a standard BOM projection,
// where both roles need their own component record and BOM reference.
func separateProjectFacts(document Document) Document {
	projects := make(map[string]int, len(document.ProjectComponents))
	for i, root := range document.ProjectComponents {
		if _, exists := projects[root.ID]; !exists {
			projects[root.ID] = i
		}
	}
	components := make([]Component, 0, len(document.Components))
	for _, component := range document.Components {
		if index, exists := projects[component.ID]; exists {
			MergeComponentEvidence(&document.ProjectComponents[index], component)
			continue
		}
		components = append(components, component)
	}
	document.Components = components
	return document
}
