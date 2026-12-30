package sbom

import "testing"

func TestCycloneDXKeepsSourceAndConsumedModuleDirectness(t *testing.T) {
	const input = `{"bomFormat":"CycloneDX","specVersion":"1.6","version":1,
	"metadata":{"component":{"type":"application","bom-ref":"server","name":"server","purl":"pkg:maven/fixture/server@1"}},
	"components":[
	{"type":"application","bom-ref":"source-common","name":"common","purl":"pkg:maven/fixture/common@1"},
	{"type":"library","bom-ref":"consumed-common","name":"common","purl":"pkg:maven/fixture/common@1"},
	{"type":"library","bom-ref":"declared","name":"leaf","version":"1","purl":"pkg:maven/fixture/leaf@1"},
	{"type":"library","bom-ref":"mediated","name":"leaf","version":"2","purl":"pkg:maven/fixture/leaf@2"}],
	"dependencies":[{"ref":"server","dependsOn":["consumed-common"]},{"ref":"source-common","dependsOn":["declared"]},{"ref":"consumed-common","dependsOn":["mediated"]}]}`
	parsed, err := Parse([]byte(input), FormatCycloneDXJSON, "", 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, roundTrip := range []bool{false, true} {
		if roundTrip {
			data, err := MarshalCycloneDX(parsed.Document)
			if err != nil {
				t.Fatal(err)
			}
			parsed, err = Parse(data, FormatCycloneDXJSON, "", 0, 0)
			if err != nil {
				t.Fatal(err)
			}
		}
		matching := ForMatching(parsed.Document)
		if len(matching.Components) != 3 {
			t.Fatalf("unexpected matching inventory: %+v", matching.Components)
		}
		for _, component := range matching.Components {
			if component.Direct != (component.Version == "1") {
				t.Fatalf("roundTrip=%v consumed module changed directness: %+v", roundTrip, component)
			}
		}
		// The matching projection itself must also be a valid export: stripping
		// a root version must not strip the consumed occurrence's version.
		data, err := MarshalCycloneDX(matching)
		if err != nil {
			t.Fatal(err)
		}
		projected, err := Parse(data, FormatCycloneDXJSON, "", 0, 0)
		if err != nil {
			t.Fatal(err)
		}
		if len(ForMatching(projected.Document).Components) != 3 {
			t.Fatal("matching export lost consumed identity")
		}
	}
}

func TestCycloneDXDuplicateOccurrencesAggregateDirectness(t *testing.T) {
	const input = `{"bomFormat":"CycloneDX","specVersion":"1.6","version":1,
	"metadata":{"component":{"type":"application","bom-ref":"root","name":"root"}},
	"components":[{"type":"library","bom-ref":"indirect","name":"shared","purl":"pkg:npm/shared@1"},{"type":"library","bom-ref":"direct","name":"shared","purl":"pkg:npm/shared@1"},{"type":"library","bom-ref":"parent","name":"parent","purl":"pkg:npm/parent@1"}],
	"dependencies":[{"ref":"root","dependsOn":["direct","parent"]},{"ref":"parent","dependsOn":["indirect"]}]}`
	parsed, err := Parse([]byte(input), FormatCycloneDXJSON, "", 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, component := range parsed.Document.Components {
		if !component.Direct {
			t.Fatalf("a direct occurrence was lost during aggregation: %+v", component)
		}
	}
}
