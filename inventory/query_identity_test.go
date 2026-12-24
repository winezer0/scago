package inventory

import (
	"reflect"
	"testing"
)

func TestMavenPackageQueryPreservesObservedIdentity(t *testing.T) {
	for _, tc := range []struct {
		purl, version string
		ok            bool
	}{
		{"pkg:maven/org.openjfx/javafx-base@21?classifier=%24%7Bplatform%7D", "21", true},
		{"pkg:maven/org.openjfx/javafx-base@21?classifier=win&type=jar", "21", true},
		{"pkg:maven/org.openjfx/javafx-base@%24%7Bversion%7D", "${version}", false},
		{"pkg:maven/org.openjfx/javafx-base@21?arch=%24%7Barch%7D", "21", false},
		{"pkg:maven/org.openjfx/javafx-base@21", "22", false},
		{"pkg:deb/debian/libc@1?arch=amd64", "1", false},
	} {
		t.Run(tc.purl, func(t *testing.T) {
			original := Component{PURL: tc.purl, Version: tc.version, Ecosystem: "Maven", IdentityStatus: IdentityIncomplete}
			got, fields, ok := MavenPackageQuery(original)
			if ok != tc.ok {
				t.Fatalf("ok=%v expected %v", ok, tc.ok)
			}
			if ok && (got.PURL != "pkg:maven/org.openjfx/javafx-base@21" || got.IdentityStatus != "" || len(fields) == 0 || original.PURL != tc.purl) {
				t.Fatalf("projection=%+v fields=%v", got, fields)
			}
		})
	}
}

func TestStandaloneDeclarationsRoundTripAndMerge(t *testing.T) {
	optional := true
	d := Declaration{SubjectPURL: "pkg:maven/g/optional@1", OwnerPURL: "pkg:maven/g/library@1", Version: "1", Optional: &optional, Disposition: DeclarationNotPropagated, Reason: ReasonExternalOptional, Context: map[string]string{"module": "pom.xml"}, Evidence: []Reference{{Location: &Location{Path: "library.pom", LineBase: -1, ColumnBase: -1}}}}
	input := WithOrigin(Document{Declarations: []Declaration{d, d}}, Origin{Kind: OriginAnalyzer, AnalyzerID: "one"})
	if len(input.Declarations) != 1 || input.Declarations[0].ID == "" || len(input.Components) != 0 {
		t.Fatalf("%+v", input)
	}
	if err := ValidateReferences(input); err != nil {
		t.Fatal(err)
	}
	data, err := Marshal(input)
	if err != nil {
		t.Fatal(err)
	}
	back, err := Unmarshal(data)
	if err != nil || !reflect.DeepEqual(input, back) {
		t.Fatalf("roundtrip %v", err)
	}
	second := WithOrigin(Document{Declarations: []Declaration{d}}, Origin{Kind: OriginAnalyzer, AnalyzerID: "two"})
	merged := Merge(Results{"one": {Origin: input.Origin, Document: input}, "two": {Origin: second.Origin, Document: second}})
	if len(merged.Declarations) != 2 || len(ForMatching(merged).Components) != 0 {
		t.Fatalf("%+v", merged)
	}
}
