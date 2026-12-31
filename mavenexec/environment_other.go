//go:build !windows

package mavenexec

import "fmt"

func platformEnvironment(systemRoot string) (map[string]string, []string, error) {
	if systemRoot != "" {
		return nil, nil, fmt.Errorf("SystemRoot is a Windows-only runtime option")
	}
	return map[string]string{}, nil, nil
}
