package mavenexec

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows"
)

func platformEnvironment(systemRoot string) (map[string]string, []string, error) {
	if systemRoot == "" {
		var err error
		systemRoot, err = windows.GetSystemWindowsDirectory()
		if err != nil {
			return nil, nil, fmt.Errorf("Windows system directory could not be obtained")
		}
	}
	if !filepath.IsAbs(systemRoot) || strings.ContainsAny(systemRoot, "\x00\r\n;") {
		return nil, nil, fmt.Errorf("Windows system directory must be an absolute directory")
	}
	info, err := os.Stat(systemRoot)
	if err != nil || !info.IsDir() {
		return nil, nil, fmt.Errorf("Windows system directory is unavailable")
	}
	systemRoot = filepath.Clean(systemRoot)
	systemCommands := filepath.Join(systemRoot, "System32")
	return map[string]string{"SYSTEMROOT": systemRoot, "WINDIR": systemRoot, "COMSPEC": filepath.Join(systemCommands, "cmd.exe")}, []string{systemCommands}, nil
}
