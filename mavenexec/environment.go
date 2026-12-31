package mavenexec

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/winezer0/processkit/processrunner"
)

// EnvironmentOptions supplies the approved directories for an explicit runtime
// environment. No host environment variables or Maven configuration are read.
type EnvironmentOptions struct {
	// SystemRoot optionally provides the Windows system directory. When empty,
	// Windows obtains it from the OS API. Unix rejects this Windows-only option.
	SystemRoot string
	// PathDirectories are absolute, existing directories approved by the caller,
	// such as the selected JDK/Maven bin directories. Host PATH is never copied.
	PathDirectories []string
}

// PrepareEnvironment explicitly constructs a runtime baseline for Options.Environment.
// It is never invoked implicitly by analysis. Windows supplies SYSTEMROOT/WINDIR,
// COMSPEC and the system command directory; Unix has no implicit PATH entries.
// The caller may add approved task variables to the returned independent map.
// HOME and temporary directories are assigned privately by the command workspace.
// This function creates no files, changes no process variables and needs no elevation.
func PrepareEnvironment(options EnvironmentOptions) (map[string]string, error) {
	environment, directories, err := platformEnvironment(options.SystemRoot)
	if err != nil {
		return nil, err
	}
	// Caller-approved tools precede the system command directory.
	directories = append(append([]string(nil), options.PathDirectories...), directories...)
	for _, directory := range directories {
		if !filepath.IsAbs(directory) || strings.ContainsAny(directory, "\x00\r\n"+string(os.PathListSeparator)) {
			return nil, fmt.Errorf("runtime PATH requires absolute directory entries")
		}
		info, err := os.Stat(directory)
		if err != nil || !info.IsDir() {
			return nil, fmt.Errorf("runtime PATH directory is unavailable")
		}
	}
	if len(directories) != 0 {
		environment["PATH"] = strings.Join(directories, string(os.PathListSeparator))
	}
	if err := processrunner.ValidateEnvironment(environment, true); err != nil {
		return nil, err
	}
	return environment, nil
}
