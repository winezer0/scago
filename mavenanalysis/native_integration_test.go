package mavenanalysis

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/winezer0/scago/inventory"
	"github.com/winezer0/scago/maven"
	"github.com/winezer0/scago/mavenexec"
	"github.com/winezer0/scago/mavenrepo"
)

// Explicitly configured synthetic projects only. The local HTTP mirror serves
// an existing, caller-supplied repository snapshot; no host settings or remote
// repositories are consulted. The second run must work fully offline.
func TestUnifiedNativeProductionResources(t *testing.T) {
	home, java, seed := os.Getenv("SCAGO_MAVEN_LAUNCH_HOME"), os.Getenv("SCAGO_MAVEN_LAUNCH_JAVA"), os.Getenv("SCAGO_MAVEN_LAUNCH_REPOSITORY")
	if home == "" || java == "" || seed == "" {
		t.Skip("explicit Maven/JDK/repository snapshot is not configured")
	}
	var requests atomic.Int64
	files := http.FileServer(http.Dir(seed))
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { requests.Add(1); files.ServeHTTP(w, r) }))
	defer server.Close()
	source := t.TempDir()
	for name, data := range map[string]string{
		"pom.xml":           `<project><modelVersion>4.0.0</modelVersion><groupId>${namespace}</groupId><artifactId>root</artifactId><version>${revision}</version><properties><namespace>scago.synthetic</namespace></properties><profiles><profile><id>unexpected-host</id><activation><property><name>env.SCAGO_TEST_HOST_SECRET</name></property></activation><properties><namespace>wrong-host-activation</namespace></properties></profile></profiles></project>`,
		".mvn/maven.config": "-Drevision=2\n",
	} {
		file := filepath.Join(source, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(file), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("SCAGO_TEST_HOST_SECRET", "must-be-absent")
	paths := []string{filepath.Dir(java), filepath.Join(home, "bin")}
	if os.PathSeparator == '/' {
		paths = append(paths, "/usr/bin", "/bin")
	}
	environment, err := mavenexec.PrepareEnvironment(mavenexec.EnvironmentOptions{PathDirectories: paths})
	if err != nil {
		t.Fatal(err)
	}
	options := Options{Mode: Auto, AllowExecution: true, Resolve: maven.ResolveOptions{AllowProjectRepositories: true, Repository: maven.Repository{Settings: mavenrepo.Settings{Mirrors: []mavenrepo.Mirror{{ID: "fixture", MirrorOf: "*", URL: server.URL}}}}}, Command: mavenexec.Options{MavenHome: home, JavaExecutable: java, Environment: environment, WorkDirectory: source, Cache: &mavenexec.RepositoryCache{Directory: t.TempDir(), Namespace: "synthetic/authorized-mirror"}, JVMOptions: []string{"-Xmx256m"}, Timeout: 2 * time.Minute}}
	ctx, cancel := context.WithTimeout(t.Context(), 4*time.Minute)
	defer cancel()
	first, err := Resolve(ctx, nil, options)
	if err != nil || first.Result.Status != inventory.StatusComplete || first.SelectedMode != Native {
		t.Fatalf("cold=%v status=%s diagnostics=%+v", err, first.Result.Status, first.Result.AllDiagnostics())
	}
	if requests.Load() == 0 {
		t.Fatal("cold cache did not use supplied mirror")
	}
	options.Resolve.Repository.Offline = true
	before := requests.Load()
	second, err := Resolve(ctx, nil, options)
	if err != nil || second.Result.Status != inventory.StatusComplete || second.SelectedMode != Native {
		t.Fatalf("warm=%v status=%s diagnostics=%+v", err, second.Result.Status, second.Result.AllDiagnostics())
	}
	if requests.Load() != before {
		t.Fatal("offline warm execution contacted mirror")
	}
	for _, report := range []Report{first, second} {
		if len(report.Result.Document.ProjectComponents) != 1 || report.Result.Document.ProjectComponents[0].Version != "2" || report.Result.Document.ProjectComponents[0].Namespace != "scago.synthetic" || report.Result.Document.Resolution.Maven.Command.MavenVersion == "" {
			t.Fatal("actual project configuration/command observation lost")
		}
		metrics := report.Attempts[0].Resources
		if metrics == nil || metrics.CopiedBytes != 0 || metrics.SourceChanged || !metrics.SourceVerified {
			t.Fatalf("borrowed metrics=%+v", metrics)
		}
		if _, err := json.Marshal(report); err != nil {
			t.Fatal(err)
		}
	}
	if first.Attempts[0].Resources.RepositoryNamespace != second.Attempts[0].Resources.RepositoryNamespace {
		t.Fatal("warm run changed cache partition")
	}
	t.Logf("Maven %s; cold mirror requests=%d; warm requests=0; source/repository copied bytes=0", second.Result.Document.Resolution.Maven.Command.MavenVersion, before)
}
