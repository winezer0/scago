package inventory

import (
	"reflect"
	"testing"
)

func TestUnresolvedQualifierIdentity(t *testing.T) {
	c := Component{PURL: "pkg:maven/org.openjfx/javafx-base@21?classifier=%24%7Bjavafx.platform%7D", Name: "javafx-base", Namespace: "org.openjfx", Version: "21", Ecosystem: "Maven"}
	d := Normalize(Document{Components: []Component{c}})
	if len(d.Components) != 1 || d.Components[0].IdentityStatus != IdentityIncomplete || len(d.Diagnostics) != 1 || !d.Diagnostics[0].IncompleteForScope(true) {
		t.Fatalf("%+v", d)
	}
	if len(ForMatching(d).Components) != 0 {
		t.Fatal("unresolved identity became concrete query")
	}
	if !reflect.DeepEqual(d, Normalize(d)) {
		t.Fatal("normalization is not idempotent")
	}
	data, err := Marshal(d)
	if err != nil {
		t.Fatal(err)
	}
	back, err := Unmarshal(data)
	if err != nil || !reflect.DeepEqual(d, back) {
		t.Fatalf("roundtrip err=%v", err)
	}
	if !IdentityComplete(Component{PURL: "pkg:maven/org.openjfx/javafx-base@21?classifier=win"}) {
		t.Fatal("complete classifier rejected")
	}
}
