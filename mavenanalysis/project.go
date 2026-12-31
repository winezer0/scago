package mavenanalysis

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"path"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/winezer0/scago/inventory"
	"github.com/winezer0/scago/maven"
)

// ConfigurationSource records accepted bytes and whether their supported
// options were applied. It never contains configuration values or credentials.
type ConfigurationSource struct {
	Path    string `json:"path"`
	SHA256  string `json:"sha256,omitempty"`
	Applied bool   `json:"applied"`
}

const configurationBytes = 64 << 10

func projectConfiguration(ctx context.Context, sources fs.FS, options maven.ResolveOptions) (maven.ResolveOptions, []ConfigurationSource, []inventory.Diagnostic, error) {
	var names []string
	if options.Workspace {
		err := fs.WalkDir(sources, ".", func(name string, item fs.DirEntry, walkErr error) error {
			if err := ctx.Err(); err != nil {
				return err
			}
			if walkErr != nil {
				return walkErr
			}
			if len(names) >= 64 {
				return fs.SkipAll
			}
			if !item.IsDir() && (path.Base(name) == "maven.config" || path.Base(name) == "jvm.config") && path.Base(path.Dir(name)) == ".mvn" {
				names = append(names, name)
			}
			return nil
		})
		if err != nil {
			return options, nil, nil, err
		}
	} else {
		entry := options.Path
		if entry == "" {
			entry = maven.DefaultPath
		}
		for directory := path.Dir(entry); ; directory = path.Dir(directory) {
			config := path.Join(directory, ".mvn")
			if info, err := fs.Stat(sources, config); err == nil && info.IsDir() {
				names = []string{path.Join(config, "maven.config"), path.Join(config, "jvm.config")}
				break
			}
			if directory == "." {
				break
			}
		}
	}
	options.Environment = options.Environment.Clone()
	properties := map[string]string{}
	var profiles []string
	var accepted []ConfigurationSource
	var issues []inventory.Diagnostic
	for _, name := range names {
		if err := ctx.Err(); err != nil {
			return options, nil, nil, err
		}
		file, err := sources.Open(name)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		var data []byte
		if err == nil {
			data, err = io.ReadAll(io.LimitReader(file, configurationBytes+1))
			err = errors.Join(err, file.Close())
		}
		if err := ctx.Err(); err != nil {
			return options, nil, nil, err
		}
		source := ConfigurationSource{Path: name}
		if err == nil && len(data) <= configurationBytes {
			sum := sha256.Sum256(data)
			source.SHA256 = hex.EncodeToString(sum[:])
		}
		unsupported := err != nil || len(data) > configurationBytes || !utf8.Valid(data) || strings.TrimSpace(string(data)) != "" && (options.Workspace || path.Base(name) == "jvm.config")
		if !unsupported {
			for _, line := range strings.Split(string(data), "\n") {
				line = strings.TrimSpace(line)
				if line == "" || strings.HasPrefix(line, "#") {
					continue
				}
				switch {
				case strings.HasPrefix(line, "-D"):
					key, value, found := strings.Cut(strings.TrimPrefix(line, "-D"), "=")
					if key == "" || strings.ContainsAny(key, " \t\x00") || strings.ContainsRune(value, 0) {
						unsupported = true
						continue
					}
					if !found {
						value = "true"
					}
					if slices.Contains([]string{"maven.repo.local", "user.home", "java.io.tmpdir", "maven.home", "maven.ext.class.path", "classworlds.conf"}, key) {
						unsupported = true
						continue
					}
					properties[key] = value
				case strings.HasPrefix(line, "-P"):
					value := strings.TrimPrefix(line, "-P")
					if value == "" || strings.ContainsAny(value, " \t\x00") {
						unsupported = true
						continue
					}
					selected := strings.Split(value, ",")
					if slices.Contains(selected, "") {
						unsupported = true
						continue
					}
					profiles = append(profiles, selected...)
				default:
					unsupported = true
				}
			}
			source.Applied = true
		}
		if unsupported {
			issues = append(issues, inventory.Diagnostic{Code: "mvn_project_configuration_unverified", Message: fmt.Sprintf("Project configuration at %s is only partially modeled or unavailable; static analysis does not execute JVM flags, goals or per-entry workspace launcher configuration.", name), Category: inventory.DiagnosticCoverage, CoverageImpact: inventory.CoverageIncomplete})
		}
		accepted = append(accepted, source)
	}
	maps.Copy(properties, options.Environment.Properties)
	options.Environment.Properties = properties
	options.Environment.Profiles = append(slices.Clone(profiles), options.Environment.Profiles...)
	return options, accepted, issues, nil
}
