package mavenrepo

import (
	"strings"
	"testing"
)

func TestMirrorRouting(t *testing.T) {
	for _, tc := range []struct {
		pattern, id, address string
		want                 bool
	}{
		{"*,!private", "private", "https://repo.example", false},
		{"external:*", "private", "https://repo.example", true},
		{"external:*", "private", "http://127.0.0.1/repo", false},
		{"external:http:*", "private", "https://repo.example", false},
		{"external:http:*", "private", "http://repo.example", true},
		{"", "", "https://repo.example", false},
	} {
		t.Run(tc.pattern+tc.address, func(t *testing.T) {
			if got := MirrorMatches(tc.pattern, Repository{ID: tc.id, URL: tc.address}); got != tc.want {
				t.Fatalf("got %v want %v", got, tc.want)
			}
		})
	}
	mirrors := []Mirror{{ID: "all", URL: "https://all.example", MirrorOf: "*"}, {ID: "exact", URL: "https://exact.example", MirrorOf: "private"}}
	routes := Routes([]Repository{{ID: "private", URL: "https://private.example"}}, mirrors, []Server{{ID: "private", Password: "must-not-follow"}, {ID: "exact", Password: "selected"}})
	if len(routes) != 1 || routes[0].Repository.ID != "exact" || routes[0].Password != "selected" {
		t.Fatalf("incorrect route identity")
	}
	mirrors[1].Blocked = true
	if len(Routes([]Repository{{ID: "private"}}, mirrors, nil)) != 0 {
		t.Fatal("blocked route retained")
	}
}

func TestValidateURL(t *testing.T) {
	for _, address := range []string{"https://repo.example/maven", "http://localhost:8080/repo"} {
		if err := ValidateURL(address); err != nil {
			t.Fatal(err)
		}
	}
	for _, address := range []string{"file:///repo", "https://user:secret@repo.example", "https://repo.example?", "https://repo.example?q=x", "https://repo.example/#fragment"} {
		if err := ValidateURL(address); err == nil {
			t.Fatal("accepted invalid URL")
		}
	}
}

func TestMirrorRoutesCombineRepositoryPolicies(t *testing.T) {
	yes, no := true, false
	repositories := []Repository{
		{ID: "releases", URL: "https://one.example", Releases: &yes, Snapshots: &no},
		{ID: "snapshots", URL: "https://two.example", Releases: &no, Snapshots: &yes},
	}
	routes := Routes(repositories, []Mirror{{ID: "combined", URL: "https://mirror.example", MirrorOf: "*"}}, nil)
	if len(routes) != 1 || !routes[0].Repository.Allows(false) || !routes[0].Repository.Allows(true) {
		t.Fatal("repeated mirror did not combine policies")
	}
}

func TestMetadata(t *testing.T) {
	for _, tc := range []struct {
		name, body      string
		required, valid bool
	}{
		{"normal", "<metadata><groupId>g</groupId><artifactId>a</artifactId><versioning><versions><version>1</version></versions></versioning></metadata>", true, true},
		{"empty", "<metadata><versioning><versions/></versioning></metadata>", true, true},
		{"missing", "<metadata/>", true, false},
		{"optional", "<metadata/>", false, true},
		{"wrong identity", "<metadata><groupId>other</groupId></metadata>", false, false},
		{"second root", "<metadata/><metadata/>", false, false},
		{"trailing text", "<metadata/>garbage", false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := ReadMetadata(strings.NewReader(tc.body), MetadataOptions{Group: "g", Artifact: "a", RequireVersions: tc.required})
			if (err == nil) != tc.valid {
				t.Fatalf("valid=%v err=%v", tc.valid, err)
			}
		})
	}
}
