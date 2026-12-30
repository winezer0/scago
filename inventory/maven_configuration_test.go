package inventory

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestMavenConfigurationContextRejectsInvalidExecutionInputs(t *testing.T) {
	for _, test := range []struct {
		name, body string
		valid      bool
	}{
		{"command", `"mode":"command","command":{"executable":"mvn","plugin":"pinned-tree","exit_code":0}`, true},
		{"command limits", `"mode":"command","command":{"executable":"java","plugin":"pinned-tree","timeout_nanos":10,"max_tree_bytes":4096,"max_tree_depth":32,"exit_code":0}`, true},
		{"negative command timeout", `"mode":"command","command":{"executable":"java","plugin":"tree","timeout_nanos":-1}`, false},
		{"negative command bytes", `"mode":"command","command":{"executable":"java","plugin":"tree","max_tree_bytes":-1}`, false},
		{"negative command depth", `"mode":"command","command":{"executable":"java","plugin":"tree","max_tree_depth":-1}`, false},
		{"command configuration", `"mode":"command","command":{"executable":"mvn","plugin":"pinned-tree","exit_code":0},"configuration":{"discover_host":false,"sources":[{"kind":"user","path":"settings.xml","sha256":"` + strings.Repeat("a", 64) + `"}]}`, true},
		{"unknown mode", `"mode":"automatic"`, false},
		{"missing command", `"mode":"command"`, false},
		{"incomplete command", `"mode":"command","command":{"executable":"mvn"}`, false},
		{"command property secret", `"mode":"command","command":{"executable":"mvn","plugin":"tree"},"environment":{"properties":{"password":"secret"}}`, false},
		{"command invalid target", `"mode":"command","command":{"executable":"mvn","plugin":"tree"},"environment":{"jvm_bitness":3}`, false},
		{"bad source digest", `"mode":"command","command":{"executable":"mvn","plugin":"tree"},"configuration":{"sources":[{"kind":"user","path":"settings.xml","sha256":"bad"}]}`, false},
		{"unknown source kind", `"mode":"command","command":{"executable":"mvn","plugin":"tree"},"configuration":{"sources":[{"kind":"arbitrary","path":"settings.xml","sha256":"` + strings.Repeat("a", 64) + `"}]}`, false},
		{"command in static", `"mode":"static","command":{"executable":"mvn","plugin":"tree"}`, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			input := `{"policy":"test","fingerprint":"` + strings.Repeat("b", 64) + `","source_path":"pom.xml","maven":{` + test.body + `}}`
			var context ResolutionContext
			err := json.Unmarshal([]byte(input), &context)
			if (err == nil) != test.valid {
				t.Fatalf("validation=%v want valid=%v", err, test.valid)
			}
		})
	}
}

func TestCommandContextOwnershipAndResultReadBack(t *testing.T) {
	context := &ResolutionContext{Policy: "test", Fingerprint: strings.Repeat("a", 64), SourcePath: "pom.xml", Maven: &MavenResolutionContext{
		Mode: MavenModeCommand, Command: &MavenCommandContext{Executable: "mvn", Plugin: "tree", JavaVersion: "17"},
		Configuration: &MavenConfigurationContext{Sources: []MavenConfigurationSource{{Kind: MavenSettingsUser, Path: "settings.xml", SHA256: strings.Repeat("b", 64)}}},
	}}
	result, err := NewResult(Document{Resolution: context, Components: []Component{{PURL: "pkg:maven/g/library@1"}}}, Execution{Status: StatusComplete})
	if err != nil {
		t.Fatal(err)
	}
	context.Maven.Command.JavaVersion = "21"
	context.Maven.Configuration.Sources[0].Path = "changed.xml"
	if result.Document.Resolution.Maven.Command.JavaVersion != "17" || result.Document.Resolution.Maven.Configuration.Sources[0].Path != "settings.xml" {
		t.Fatal("published context retained caller ownership")
	}
	encoded, err := json.Marshal(result)
	if err != nil {
		t.Fatal(err)
	}
	var restored Result
	if err = json.Unmarshal(encoded, &restored); err != nil {
		t.Fatal(err)
	}
	if restored.SchemaVersion != SchemaVersion || restored.Document.Resolution.Maven.Mode != MavenModeCommand {
		t.Fatal("execution mode lost on read-back")
	}
}
