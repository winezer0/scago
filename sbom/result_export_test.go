package sbom

import (
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/winezer0/scago/inventory"
)

func TestResultExportCarriesCoverageWithoutChangingCandidates(t *testing.T) {
	for _, test := range []struct {
		name, status string
		scope        *inventory.Scope
		gap          bool
	}{
		{"complete", inventory.StatusComplete, nil, false},
		{"unknown", "", nil, false},
		{"partial", inventory.StatusPartial, nil, true},
		{"downgraded", inventory.StatusComplete, nil, true},
		{"explicit scope", inventory.StatusComplete, &inventory.Scope{ExcludeDev: true}, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			input := inventory.Result{Status: test.status, Scope: test.scope, Document: Document{Components: []Component{{Name: "library", PURL: "pkg:maven/g/library@1", Version: "1", Ecosystem: "Maven"}}}}
			if test.gap {
				input.Diagnostics = []inventory.Diagnostic{{Code: "metadata_unavailable", CoverageImpact: inventory.CoverageIncomplete}}
			}
			data, err := MarshalCycloneDXResult(input)
			if err != nil {
				t.Fatal(err)
			}
			var output cycloneDXDocument
			if err := json.Unmarshal(data, &output); err != nil {
				t.Fatal(err)
			}
			properties := map[string]string{}
			for _, property := range output.Properties {
				properties[property.Name] = property.Value
			}
			wantStatus := inventory.StatusComplete
			if test.gap || test.status == "" {
				wantStatus = inventory.StatusPartial
			}
			wantScope := `{}`
			if test.scope != nil {
				wantScope = `{"exclude_dev":true}`
			}
			if properties["scago:analysis-status"] != wantStatus || properties["scago:projection"] != "inventory" || properties["scago:audit-scope"] != wantScope || properties["scago:full-result-format"] != "scago-json" {
				t.Fatalf("coverage summary=%v", properties)
			}
			if test.gap && properties["scago:incomplete-reasons"] != `["metadata_unavailable"]` {
				t.Fatal("execution-level coverage reason was lost")
			}
			if test.status == "" && properties["scago:incomplete-reasons"] != `["analysis_coverage_unknown"]` {
				t.Fatal("unknown producer coverage was lost")
			}
			parsed, err := Parse(data, FormatCycloneDXJSON, "", 0, 0)
			if err != nil {
				t.Fatal(err)
			}
			if len(ForMatching(parsed.Document).Components) != 1 {
				t.Fatal("coverage claims removed a valid vulnerability candidate")
			}
			incomplete := false
			for _, diagnostic := range parsed.Document.Diagnostics {
				incomplete = incomplete || diagnostic.Incomplete()
			}
			if incomplete != (test.gap || test.status == "") {
				t.Fatal("producer partial was hidden or complete claim proved a gap")
			}
			plain, err := MarshalCycloneDX(input.Document)
			if err != nil || strings.Contains(string(plain), "scago:analysis-status") {
				t.Fatal("document-only export invented an execution status", err)
			}
		})
	}
	if _, err := MarshalCycloneDXResult(inventory.Result{SchemaVersion: "1.1"}); err == nil {
		t.Fatal("result export accepted an obsolete execution contract")
	}
	if _, err := MarshalCycloneDXResult(inventory.Result{Status: inventory.StatusFailed, Document: Document{Components: []Component{{Name: "library", PURL: "pkg:maven/g/library@1", Version: "1", Ecosystem: "Maven"}}}}); err == nil {
		t.Fatal("result export accepted failed status with usable dependency facts")
	}
}

func TestThirdPartyCycloneDXPropertiesCannotChangeMatchingCandidates(t *testing.T) {
	for _, format := range []string{FormatCycloneDXJSON, FormatCycloneDXXML} {
		for _, properties := range []string{"", "unknown", "complete", "partial", "failed", "opensca"} {
			t.Run(format+"/"+properties, func(t *testing.T) {
				name, value := "", ""
				switch properties {
				case "unknown":
					name, value = "vendor:conditional-expression", "unsupported=true"
				case "complete", "partial", "failed":
					name, value = "scago:analysis-status", properties
				case "opensca":
					name, value = "opensca:diagnostic", "dependency model unavailable"
				}
				input := thirdPartyCycloneDX(format, name, value)
				parsed, err := Parse([]byte(input), format, "", 0, 0)
				if err != nil {
					t.Fatal(err)
				}
				got := map[string]bool{}
				for _, component := range ForMatching(parsed.Document).Components {
					got[component.PURL] = true
				}
				want := map[string]bool{"pkg:maven/g/library@1": true, "pkg:maven/g/library@2": true}
				if !reflect.DeepEqual(got, want) || len(parsed.Document.Nodes) != 2 {
					t.Fatalf("third-party facts changed: %v nodes=%d", got, len(parsed.Document.Nodes))
				}
				incomplete := false
				for _, diagnostic := range parsed.Document.Diagnostics {
					incomplete = incomplete || diagnostic.Incomplete()
				}
				if incomplete != (properties == "partial" || properties == "failed" || properties == "opensca") {
					t.Fatalf("producer assertion coverage=%v", incomplete)
				}
				encoded, err := inventory.Marshal(parsed.Document)
				if err != nil {
					t.Fatal(err)
				}
				read, err := inventory.Unmarshal(encoded)
				if err != nil || !reflect.DeepEqual(read.Diagnostics, parsed.Document.Diagnostics) {
					t.Fatal("producer evidence was lost during audit persistence", err)
				}
			})
		}
	}
}

func TestStandardExportsRejectObsoleteInventorySchema(t *testing.T) {
	for _, schema := range []string{"1.0", "1.1", "1.2", "1.3", "1.4", "1.5"} {
		t.Run(schema, func(t *testing.T) {
			document := Document{SchemaVersion: schema, Components: []Component{{PURL: "pkg:maven/fixture/library@1", Version: "1", Ecosystem: "Maven"}}}
			if _, err := MarshalCycloneDX(document); !errors.Is(err, inventory.ErrSchema) {
				t.Fatalf("old document converted: %v", err)
			}
			if _, err := MarshalCycloneDXResult(inventory.Result{Document: document, Status: inventory.StatusComplete}); !errors.Is(err, inventory.ErrSchema) {
				t.Fatalf("old result converted: %v", err)
			}
			if document.SchemaVersion != schema {
				t.Fatal("historical input modified")
			}
		})
	}
}

func thirdPartyCycloneDX(format, name, value string) string {
	if format == FormatCycloneDXXML {
		properties := ""
		if name != "" {
			properties = `<properties><property name="` + name + `">` + value + `</property></properties>`
		}
		return `<bom xmlns="http://cyclonedx.org/schema/bom/1.6"><components><component type="library" bom-ref="first"><name>library</name><version>1</version><purl>pkg:maven/g/library@1</purl></component><component type="library" bom-ref="second"><name>library</name><version>2</version><purl>pkg:maven/g/library@2</purl></component></components>` + properties + `</bom>`
	}
	properties := ""
	if name != "" {
		properties = `,"properties":[{"name":"` + name + `","value":"` + value + `"}]`
	}
	return `{"bomFormat":"CycloneDX","specVersion":"1.6","components":[{"type":"library","bom-ref":"first","name":"library","version":"1","purl":"pkg:maven/g/library@1"},{"type":"library","bom-ref":"second","name":"library","version":"2","purl":"pkg:maven/g/library@2"}]` + properties + `}`
}
