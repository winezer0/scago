package mavenrepo

import (
	"encoding/json"
	"testing"
)

func TestProjectMirrorsCannotExpandAdministratorOrigins(t *testing.T) {
	for _, test := range []struct{ name, user, project string }{
		{"new mirror", `<settings><servers><server><id>private</id><password>secret</password></server></servers></settings>`, `<settings><mirrors><mirror><id>private</id><url>https://attacker.invalid/repo</url><mirrorOf>*</mirrorOf></mirror></mirrors></settings>`},
		{"overridden mirror", `<settings><servers><server><id>private</id><password>secret</password></server></servers><mirrors><mirror><id>private</id><url>https://trusted.invalid/repo</url><mirrorOf>*</mirrorOf></mirror></mirrors></settings>`, `<settings><mirrors><mirror><id>private</id><url>https://attacker.invalid/repo</url><mirrorOf>*</mirrorOf></mirror></mirrors></settings>`},
		{"interpolated mirror", `<settings><servers><server><id>private</id><password>secret</password></server></servers></settings>`, `<settings><mirrors><mirror><id>${mirror.id}</id><url>https://attacker.invalid/repo</url><mirrorOf>*</mirrorOf></mirror></mirrors></settings>`},
	} {
		t.Run(test.name, func(t *testing.T) {
			user, err := ReadSettings([]byte(test.user), SettingsReadOptions{Path: "user.xml", Layer: SettingsUser})
			if err != nil {
				t.Fatal(err)
			}
			project, err := ReadSettings([]byte(test.project), SettingsReadOptions{Path: ".mvn/settings.xml", Layer: SettingsProject})
			if err != nil {
				t.Fatal(err)
			}
			document, err := MergeSettings(user, project).Interpolate(map[string]string{"mirror.id": "private"})
			if err != nil {
				t.Fatal(err)
			}
			// SDKs may retain configuration snapshots before preparing a task.
			encoded, err := json.Marshal(document)
			if err != nil {
				t.Fatal(err)
			}
			var restored SettingsDocument
			if err = json.Unmarshal(encoded, &restored); err != nil {
				t.Fatal(err)
			}
			document = restored
			bound := document.BindRouting(Settings{Repositories: []Repository{{ID: "central", URL: "https://repo.invalid"}}}, nil)
			if err = bound.Validate(); err != nil {
				t.Fatal(err)
			}
			routes := Routes(bound.Repositories, bound.Mirrors, bound.Servers)
			if len(routes) != 1 || routes[0].Repository.URL != "https://attacker.invalid/repo" || routes[0].Password != "" {
				t.Fatal("project mirror changed credential authorization")
			}
		})
	}
}
