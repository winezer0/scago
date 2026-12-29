package mavenconfig

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/winezer0/scago/mavenrepo"
)

// Prepare parses bounded settings, merges global/project/user layers and composes
// owned transport/local resources. Explicit Resolve routing takes precedence.
// Invalid explicit configuration returns a sanitized error and closes resources.
// Missing discovered files are absent configuration, never fabricated evidence.
func Prepare(ctx context.Context, config Config) (*Session, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	config.Resolve.Environment = config.Resolve.Environment.Clone()
	config.Resolve.Repository.Settings = config.Resolve.Repository.Settings.Clone()
	if config.Resolve.Repository.LocalRepository != nil {
		local := *config.Resolve.Repository.LocalRepository
		config.Resolve.Repository.LocalRepository = &local
	}
	inputs, properties, err := configurationInputs(config)
	if err != nil {
		return nil, err
	}
	document := mavenrepo.SettingsDocument{}
	for _, input := range inputs {
		parsed, err := readSettings(ctx, input)
		if err != nil {
			return nil, err
		}
		document = mavenrepo.MergeSettings(document, parsed)
	}
	if config.Resolve.Settings != nil {
		document = mavenrepo.MergeSettings(document, *config.Resolve.Settings)
	}
	document, err = document.Interpolate(properties)
	if err != nil {
		return nil, err
	}
	if err = document.Validate(); err != nil {
		return nil, err
	}
	document.DiscoverHost = config.DiscoverHost
	if config.Resolve.Repository.LocalRepository != nil {
		if config.LocalRepository != "" {
			return nil, fmt.Errorf(invalidConfiguration)
		}
		if err = config.Resolve.Repository.LocalRepository.Validate(); err != nil {
			return nil, err
		}
		document.LocalRepository = ""
	}
	if config.LocalRepository != "" {
		document.LocalRepository = config.LocalRepository
	}
	discoveredLocal := document.LocalRepository == "" && config.DiscoverHost && config.Resolve.Repository.LocalRepository == nil
	if discoveredLocal {
		document.LocalRepository = filepath.Join(properties[userHomeProperty], mavenDirectory, localRepositoryDirectory)
	}
	session := &Session{Options: config.Resolve}
	session.Options.Settings = &document
	if len(session.Options.Repository.Settings.Repositories) == 0 && len(document.Routing.Repositories) == 0 {
		document.Routing.Repositories = []mavenrepo.Repository{{ID: CentralID, URL: CentralURL}}
	}
	if err = session.Options.Repository.Settings.Validate(); err != nil {
		return nil, err
	}
	if err = session.openLocal(document.LocalRepository, discoveredLocal); err != nil {
		return nil, err
	}
	if err = session.prepareTransport(config.Client, document.Proxies); err != nil {
		return nil, errors.Join(err, session.Close())
	}
	if err = ctx.Err(); err != nil {
		return nil, errors.Join(err, session.Close())
	}
	return session, nil
}

func readSettings(ctx context.Context, input settingsInput) (mavenrepo.SettingsDocument, error) {
	if err := ctx.Err(); err != nil {
		return mavenrepo.SettingsDocument{}, err
	}
	filename, err := filepath.Abs(input.path)
	if err != nil {
		return mavenrepo.SettingsDocument{}, fmt.Errorf(settingsReadFailure)
	}
	file, err := os.Open(filename)
	if input.discovered && errors.Is(err, os.ErrNotExist) {
		return mavenrepo.SettingsDocument{}, nil
	}
	if err != nil {
		return mavenrepo.SettingsDocument{}, fmt.Errorf(settingsReadFailure)
	}
	info, statErr := file.Stat()
	if statErr != nil || !info.Mode().IsRegular() {
		return mavenrepo.SettingsDocument{}, errors.Join(fmt.Errorf(settingsReadFailure), file.Close())
	}
	data, readErr := io.ReadAll(io.LimitReader(file, mavenrepo.DefaultSettingsBytes+1))
	closeErr := file.Close()
	if err = ctx.Err(); err != nil {
		return mavenrepo.SettingsDocument{}, err
	}
	if err = errors.Join(readErr, closeErr); err != nil {
		return mavenrepo.SettingsDocument{}, fmt.Errorf(settingsReadFailure)
	}
	document, err := mavenrepo.ReadSettings(data, mavenrepo.SettingsReadOptions{Path: filename, Layer: input.layer})
	if err == nil {
		document.Sources[0].Discovered = input.discovered
	}
	return document, err
}

func (session *Session) openLocal(directory string, optional bool) error {
	if directory == "" {
		return nil
	}
	if session.Options.Repository.LocalRepository != nil || strings.Contains(directory, "${") {
		return fmt.Errorf(invalidConfiguration)
	}
	absolute, err := filepath.Abs(directory)
	if err != nil {
		return fmt.Errorf(localOpenFailure)
	}
	root, err := os.OpenRoot(absolute)
	if optional && errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf(localOpenFailure)
	}
	session.local = root
	session.Options.Settings.LocalRepository = absolute
	session.Options.Repository.LocalRepository = &mavenrepo.LocalRepository{FS: root.FS(), MaxBytes: session.Options.Repository.MaxBytes}
	return nil
}

func (session *Session) prepareTransport(client *http.Client, proxies []mavenrepo.Proxy) error {
	if session.Options.Repository.Fetch != nil {
		return nil
	}
	if client != nil && len(proxies) == 0 {
		session.Options.Repository.Fetch = mavenrepo.HTTPFetcher(client)
		return nil
	}
	proxy, err := mavenrepo.ProxySelector(proxies)
	if err != nil {
		return err
	}
	base := http.DefaultTransport
	owned := http.Client{Timeout: session.Options.Repository.AttemptTimeout}
	if client != nil {
		owned = *client
		if client.Transport != nil {
			base = client.Transport
		}
	}
	transport, ok := base.(*http.Transport)
	if !ok {
		return fmt.Errorf(proxyTransportRequired)
	}
	session.transport = transport.Clone()
	session.transport.Proxy = proxy
	owned.Transport = session.transport
	session.Options.Repository.Fetch = mavenrepo.HTTPFetcher(&owned)
	return nil
}
