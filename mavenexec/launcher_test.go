package mavenexec

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"testing/fstest"

	"github.com/winezer0/scago/inventory"
)

func TestOptionalNativeToolsUseTaskEnvironment(t *testing.T) {
	for _, source := range []string{"MAVEN_HOME", "M2_HOME", "PATH"} {
		t.Run(source, func(t *testing.T) {
			sources, options, _ := nativeFixture(t)
			home := options.MavenHome
			options.MavenHome, options.JavaExecutable = "", ""
			options.Environment = map[string]string{"MAVEN_HOME": "", "M2_HOME": "", "PATH": "", "JAVA_HOME": ""}
			options.Environment[source] = home
			if source == "PATH" {
				options.Environment[source] = filepath.Join(home, "bin")
			}
			result, err := Resolve(context.Background(), sources, options)
			if err != nil || result.Status != inventory.StatusComplete || filepath.Dir(filepath.Dir(result.Document.Resolution.Maven.Command.Executable)) != home {
				t.Fatalf("task environment not used: %v %+v", err, result.Document.Resolution)
			}
		})
	}
}

func TestInvalidExplicitJavaDoesNotFallBack(t *testing.T) {
	sources, options, _ := nativeFixture(t)
	options.Environment = map[string]string{"JAVA_HOME": filepath.Dir(filepath.Dir(options.JavaExecutable))}
	options.JavaExecutable += ".missing"
	if _, err := Resolve(context.Background(), sources, options); err == nil {
		t.Fatal("invalid explicit Java silently used environment JDK")
	}
}

func TestProjectLauncherFilesAreCopiedAndFingerprintInputs(t *testing.T) {
	sources, options, _ := nativeFixture(t)
	files := map[string]string{".mvn/maven.config": "-Poptional\n", ".mvn/jvm.config": "-Dfeature=yes\n"}
	for name, content := range files {
		sources[name] = &fstest.MapFile{Data: []byte(content)}
	}
	workspace, err := newCommandWorkspace(context.Background(), sources, options)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := workspace.close(); err != nil {
			t.Error(err)
		}
	})
	for name, content := range files {
		data, readErr := os.ReadFile(filepath.Join(workspace.project, filepath.FromSlash(name)))
		if readErr != nil || string(data) != content || workspace.sources[name] != nativeDigest([]byte(content)) {
			t.Fatalf("project configuration lost: %s %v", name, readErr)
		}
	}
	if len(workspace.diagnostics) != 0 {
		t.Fatalf("preserved configuration marked omitted: %+v", workspace.diagnostics)
	}
	first, err := Resolve(context.Background(), sources, options)
	if err != nil {
		t.Fatal(err)
	}
	sources[".mvn/jvm.config"].Data = []byte("-Dfeature=no\n")
	second, err := Resolve(context.Background(), sources, options)
	if err != nil || first.Document.Origin.InputSnapshot == second.Document.Origin.InputSnapshot {
		t.Fatalf("project JVM configuration omitted from snapshot: %v", err)
	}
}
