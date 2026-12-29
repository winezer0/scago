package inventory

import "testing"

func TestToolScopePreservesSamePackageDependencyOccurrence(t *testing.T) {
	origin := Origin{Kind: OriginAnalyzer, AnalyzerID: "fixture"}
	component := Component{PURL: "pkg:maven/g/shared@1", Name: "shared", Version: "1", Ecosystem: "Maven"}
	root := Component{PURL: "pkg:maven/g/app@1"}
	root.ID = ComponentID(root, origin)
	component.ID = ComponentID(component, origin)
	project := Occurrence(root, origin, "project", nil)
	project.Project = true
	dependency := Occurrence(component, origin, "dependency", nil)
	dependency.Purpose = PurposeDependency
	tool := Occurrence(component, origin, "tool", nil)
	tool.Purpose = PurposeBuildTool
	result, err := (Result{Origin: origin, Document: Document{Origin: origin, ProjectComponents: []Component{root}, Components: []Component{component}, Nodes: []Node{project, dependency, tool}, Relations: []Relation{Dependency(project.ID, dependency.ID), Dependency(project.ID, tool.ID)}}}).Normalize()
	if err != nil {
		t.Fatal(err)
	}
	view, err := result.ForScope(Scope{ExcludeTools: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(view.Document.Nodes) != 2 || len(view.Document.Components) != 1 || len(ForMatching(view.Document).Components) != 1 {
		t.Fatalf("tool scope removed ordinary occurrence: %+v", view)
	}
	chained, err := view.ForScope(Scope{DirectOnly: true})
	if err != nil || chained.Scope == nil || !chained.Scope.ExcludeTools {
		t.Fatal("chained scope lost tool policy")
	}
	if len(result.Document.Nodes) != 3 {
		t.Fatal("scope changed original")
	}
	invalid := result
	invalid.Document.Nodes[1].Purpose = "producer"
	if err := invalid.Validate(); err == nil {
		t.Fatal("invalid purpose accepted")
	}
}

func TestOccurrencePurposeDoesNotSplitPackageOrQueryIdentity(t *testing.T) {
	dependency := Component{PURL: "pkg:maven/g/shared@1"}
	tool := dependency
	tool.Context = map[string]string{ContextPurpose: PurposeBuildTool}
	if ComponentID(dependency, Origin{}) != ComponentID(tool, Origin{}) || QueryID(dependency, "1") != QueryID(tool, "1") {
		t.Fatal("usage split physical package/query identity")
	}
	if Occurrence(dependency, Origin{}, "same", nil).ID == Occurrence(tool, Origin{}, "same", nil).ID {
		t.Fatal("different usage occurrences merged")
	}
}
