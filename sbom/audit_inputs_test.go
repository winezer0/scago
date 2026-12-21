package sbom

import "testing"

func TestHasAuditDeclarations(t *testing.T) {
	for _, tc := range []struct {
		name     string
		document Document
		invalid  string
		want     bool
	}{
		{name: "range", document: Document{Components: []Component{{PURL: "pkg:pypi/example", Ecosystem: "PyPI", DeclaredVersion: ">1.0"}}}, want: true},
		{name: "no declaration", document: Document{Components: []Component{{PURL: "pkg:pypi/example", Ecosystem: "PyPI"}}}},
		{name: "actual version", document: Document{Components: []Component{{Version: "1.0", Ecosystem: "PyPI", DeclaredVersion: ">=1.0"}}}},
		{name: "malformed sibling", invalid: UnscannableReasonInvalidPURL, document: Document{Components: []Component{{Ecosystem: "PyPI", DeclaredVersion: ">1.0"}}}},
		{name: "unsupported ecosystem", document: Document{Components: []Component{{DeclaredVersion: ">1.0"}}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			parsed := Parsed{Document: tc.document}
			if tc.invalid != "" {
				parsed.Unscannable = []Unscannable{{Reason: tc.invalid}}
			}
			if got := HasAuditDeclarations(parsed); got != tc.want {
				t.Fatalf("got %v want %v", got, tc.want)
			}
		})
	}
}
