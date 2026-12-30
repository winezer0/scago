package mavenconfig

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestOptedInSettingsDiscoveryUsesSharedLauncher(t *testing.T) {
	home, install := t.TempDir(), t.TempDir()
	launcher := filepath.Join(install, "bin", "mvn")
	if runtime.GOOS == "windows" {
		launcher += ".cmd"
	}
	writeFixture(t, launcher, "")
	if err := os.Chmod(launcher, 0700); err != nil {
		t.Fatal(err)
	}
	settings := filepath.Join(install, "conf", "settings.xml")
	writeFixture(t, settings, `<settings><offline>true</offline></settings>`)
	resolvedSettings, err := filepath.EvalSymlinks(settings)
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("MAVEN_HOME", install)
	t.Setenv("M2_HOME", "")
	t.Setenv("PATH", "")
	session, err := Prepare(context.Background(), Config{UserHome: home, DiscoverHost: true})
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := session.Close(); err != nil {
			t.Error(err)
		}
	}()
	if len(session.Options.Settings.Sources) != 1 || session.Options.Settings.Sources[0].Path != resolvedSettings || !session.Options.Settings.Sources[0].Discovered || session.Options.Settings.Offline == nil || !*session.Options.Settings.Offline {
		t.Fatalf("discovered settings not applied: %+v", session.Options.Settings)
	}
}
