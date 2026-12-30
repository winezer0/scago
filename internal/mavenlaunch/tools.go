// Package mavenlaunch locates standard Maven tools and adapts their launch to
// the host platform. Process lifetime and cancellation remain owned by processkit.
package mavenlaunch

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

const (
	MavenHomeVariable        = "MAVEN_HOME"
	LegacyHomeVariable       = "M2_HOME"
	JavaHomeVariable         = "JAVA_HOME"
	ArgsVariable             = "MAVEN_ARGS"
	OptionsVariable          = "MAVEN_OPTS"
	BaseDirectoryVariable    = "MAVEN_BASEDIR"
	ProjectDirectoryVariable = "MAVEN_PROJECTBASEDIR"
	SkipRCVariable           = "MAVEN_SKIP_RC"
	HomeVariable             = "HOME"
	UserProfileVariable      = "USERPROFILE"
	JavaToolOptionsVariable  = "JAVA_TOOL_OPTIONS"
	pathVariable             = "PATH"
	binDirectory             = "bin"
	mavenName                = "mvn"
	javaName                 = "java"
	invalidMaven             = "standard Maven launcher could not be found; check the explicit Maven home, MAVEN_HOME, M2_HOME or PATH"
	invalidJava              = "explicit Java executable must resolve to an existing JDK bin/java executable"
)

// FindMaven gives an explicit absolute distribution directory precedence. An
// invalid explicit directory is an error. Otherwise valid environment homes are
// tried in order, then absolute PATH entries; the current directory is not used.
// The environment is a caller-owned snapshot with platform-normalized keys.
func FindMaven(home string, environment map[string]string) (string, error) {
	if home != "" {
		if launcher := distributionLauncher(home); launcher != "" {
			return launcher, nil
		}
		return "", fmt.Errorf(invalidMaven)
	}
	for _, key := range []string{MavenHomeVariable, LegacyHomeVariable} {
		if launcher := distributionLauncher(environment[key]); launcher != "" {
			return launcher, nil
		}
	}
	for _, directory := range filepath.SplitList(environment[pathVariable]) {
		if runtime.GOOS == "windows" {
			directory = strings.Trim(directory, `"`)
		}
		candidate := filepath.Join(directory, executableName(mavenName))
		if usableExecutable(candidate) {
			return candidate, nil
		}
	}
	return "", fmt.Errorf(invalidMaven)
}

// JavaHome derives JAVA_HOME only for an explicit executable. Symlinks are
// resolved so conventional system java links work; arbitrary launcher shims do
// not silently select a different JDK. Empty means Maven selects its own Java.
func JavaHome(executable string) (string, error) {
	if executable == "" {
		return "", nil
	}
	if !usableExecutable(executable) {
		return "", fmt.Errorf(invalidJava)
	}
	resolved, err := filepath.EvalSymlinks(executable)
	if err != nil || !sameToolName(filepath.Base(resolved), executableName(javaName)) || !sameToolName(filepath.Base(filepath.Dir(resolved)), binDirectory) {
		return "", fmt.Errorf(invalidJava)
	}
	return filepath.Dir(filepath.Dir(resolved)), nil
}

func sameToolName(actual, expected string) bool {
	if runtime.GOOS == "windows" {
		return strings.EqualFold(actual, expected)
	}
	return actual == expected
}

func distributionLauncher(home string) string {
	if home == "" || !filepath.IsAbs(home) {
		return ""
	}
	launcher := filepath.Join(home, binDirectory, executableName(mavenName))
	if !usableExecutable(launcher) {
		return ""
	}
	return launcher
}

func executableName(name string) string {
	if runtime.GOOS == "windows" {
		if name == mavenName {
			return name + ".cmd"
		}
		return name + ".exe"
	}
	return name
}

func usableExecutable(name string) bool {
	if !filepath.IsAbs(name) {
		return false
	}
	info, err := os.Stat(name)
	return err == nil && info.Mode().IsRegular() && (runtime.GOOS == "windows" || info.Mode().Perm()&0111 != 0)
}
