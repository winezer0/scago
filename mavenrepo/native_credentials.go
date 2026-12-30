package mavenrepo

import (
	"crypto/sha256"
	"encoding/hex"
	"slices"
	"sort"
	"strings"
)

type nativeCredentialProjection struct {
	namespace string
	servers   map[string]Server
	retained  map[string]Server
	aliases   map[string][]string
}

func nativeCredentialSettings(document SettingsDocument, routing Settings, namespace string) (Settings, []SettingsProfile, error) {
	projection := nativeCredentialProjection{namespace: namespace, servers: map[string]Server{}, retained: map[string]Server{}, aliases: map[string][]string{}}
	for _, server := range routing.Servers {
		projection.servers[server.ID] = server
		if server.Origins == nil {
			projection.retained[server.ID] = server
		}
	}
	routing = routing.Clone()
	for i := range routing.Repositories {
		repository := &routing.Repositories[i]
		repository.ID = projection.repositoryID(*repository)
	}
	profiles := slices.Clone(document.Profiles)
	for i := range profiles {
		content, err := rewriteProfileRepositories(profiles[i].Content, projection.repositoryID)
		if err != nil {
			return Settings{}, nil, err
		}
		profiles[i].Content = content
	}
	var mirrors []Mirror
	for _, mirror := range routing.Mirrors {
		mirror.ID = projection.endpointID(mirror.ID, mirror.URL)
		mirrors = append(mirrors, projection.mirrors(mirror)...)
	}
	routing.Mirrors, routing.Servers = mirrors, nil
	ids := make([]string, 0, len(projection.retained))
	for id := range projection.retained {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		server := projection.retained[id]
		server.Origins = nil // Native Maven does not enforce origin restrictions.
		routing.Servers = append(routing.Servers, server)
	}
	return routing, profiles, nil
}

func (projection *nativeCredentialProjection) endpointID(id, address string) string {
	server, exists := projection.servers[id]
	if !exists || server.Origins == nil || !serverAllows(server, address) || ValidateURL(address) != nil {
		return id
	}
	privateID := projection.privateID(id + "\x00" + address)
	server.ID = privateID
	projection.retained[privateID] = server
	return privateID
}

func (projection *nativeCredentialProjection) privateID(identity string) string {
	digest := sha256.Sum256([]byte(identity))
	return projection.namespace + "-" + hex.EncodeToString(digest[:16])
}

func (projection *nativeCredentialProjection) repositoryID(repository Repository) string {
	privateID := projection.endpointID(repository.ID, repository.URL)
	if privateID != repository.ID && !slices.Contains(projection.aliases[repository.ID], privateID) {
		projection.aliases[repository.ID] = append(projection.aliases[repository.ID], privateID)
	}
	return privateID
}

func (projection *nativeCredentialProjection) mirrors(mirror Mirror) []Mirror {
	if aliases := projection.aliases[mirror.MirrorOf]; len(aliases) > 0 {
		result := []Mirror{mirror}
		for _, alias := range aliases {
			owned := mirror
			owned.ID, owned.MirrorOf = projection.privateID(mirror.ID+"\x00"+alias), alias
			if server, exists := projection.retained[mirror.ID]; exists {
				server.ID = owned.ID
				projection.retained[owned.ID] = server
			}
			result = append(result, owned)
		}
		return result
	}
	var tokens []string
	for _, token := range strings.Split(mirror.MirrorOf, ",") {
		tokens = append(tokens, token)
		id := strings.TrimPrefix(token, "!")
		prefix := strings.TrimSuffix(token, id)
		for _, alias := range projection.aliases[id] {
			tokens = append(tokens, prefix+alias)
		}
	}
	mirror.MirrorOf = strings.Join(tokens, ",")
	return []Mirror{mirror}
}
