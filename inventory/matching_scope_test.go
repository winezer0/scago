package inventory

import "testing"

func TestMatchingDoesNotApplyAnImplicitAuditScope(t *testing.T) {
	for _, scope := range []string{"", ScopeDevelopment, ScopeOptional} {
		t.Run(scope, func(t *testing.T) {
			component := Component{Name: "library", PURL: "pkg:maven/g/library@1", Version: "1", Ecosystem: "Maven", Scope: scope}
			result, err := (Result{Document: Document{Components: []Component{component}}}).Normalize()
			if err != nil {
				t.Fatal(err)
			}
			if got := ForMatching(result.Document); len(got.Components) != 1 || got.Components[0].PURL != component.PURL {
				t.Fatalf("matching silently removed an eligible component: %+v", got.Components)
			}
			view, err := result.ForScope(Scope{ExcludeDev: true})
			if err != nil {
				t.Fatal(err)
			}
			want := 1
			if scope == ScopeDevelopment {
				want = 0
			}
			if len(ForMatching(view.Document).Components) != want || len(result.Document.Components) != 1 {
				t.Fatal("explicit scope was ignored or changed the original inventory")
			}
		})
	}
}
