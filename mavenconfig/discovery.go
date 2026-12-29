package mavenconfig

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/winezer0/scago/mavenrepo"
)

type settingsInput struct {
	path       string
	layer      string
	discovered bool
}

func configurationInputs(config Config) ([]settingsInput, map[string]string, error) {
	properties := map[string]string{}
	for key, value := range config.Resolve.Environment.Properties {
		properties[key] = value
	}
	home, mavenHome := config.UserHome, config.MavenHome
	if config.DiscoverHost {
		if home == "" {
			var err error
			home, err = os.UserHomeDir()
			if err != nil {
				return nil, nil, fmt.Errorf(invalidConfiguration)
			}
		}
		if mavenHome == "" {
			mavenHome = discoverMavenHome()
		}
		addHostProperties(properties, os.Environ())
	}
	if home != "" {
		if _, exists := properties[userHomeProperty]; !exists {
			properties[userHomeProperty] = home
		}
	}
	var inputs []settingsInput
	global, user := config.GlobalSettings, config.UserSettings
	if global == "" && config.DiscoverHost && mavenHome != "" {
		global = filepath.Join(mavenHome, mavenConfigDirectory, settingsFilename)
	}
	if global != "" {
		inputs = append(inputs, settingsInput{global, mavenrepo.SettingsGlobal, config.GlobalSettings == ""})
	}
	if config.ProjectSettings != "" {
		inputs = append(inputs, settingsInput{config.ProjectSettings, mavenrepo.SettingsProject, false})
	}
	if user == "" && config.DiscoverHost {
		user = filepath.Join(home, mavenDirectory, settingsFilename)
	}
	if user != "" {
		inputs = append(inputs, settingsInput{user, mavenrepo.SettingsUser, config.UserSettings == ""})
	}
	return inputs, properties, nil
}

func addHostProperties(properties map[string]string, environment []string) {
	for _, entry := range environment {
		key, value, ok := strings.Cut(entry, "=")
		if !ok {
			continue
		}
		if _, exists := properties[environmentPrefix+key]; !exists {
			properties[environmentPrefix+key] = value
		}
	}
}

func discoverMavenHome() string {
	for _, name := range []string{mavenHomeVariable, mavenHomeLegacyVariable} {
		if value := os.Getenv(name); value != "" {
			return value
		}
	}
	executable, err := exec.LookPath("mvn")
	if err != nil {
		return ""
	}
	resolved, err := filepath.EvalSymlinks(executable)
	if err != nil {
		return ""
	}
	return filepath.Dir(filepath.Dir(resolved))
}
