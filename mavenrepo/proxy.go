package mavenrepo

import (
	"fmt"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
)

const (
	invalidProxy     = "invalid Maven proxy settings"
	defaultProxyPort = 8080
)

type selectedProxy struct {
	address  *url.URL
	protocol string
	bypass   []*regexp.Regexp
}

// ProxySelector compiles explicit settings proxies without reading host proxy
// variables. It returns an immutable selector; an empty list disables proxies.
// Caller credentials stay in URL userinfo for net/http, never in diagnostics.
func ProxySelector(proxies []Proxy) (func(*http.Request) (*url.URL, error), error) {
	var selected []selectedProxy
	for _, proxy := range proxies {
		if proxy.Active != nil && !*proxy.Active {
			continue
		}
		policy, err := compileProxy(proxy)
		if err != nil {
			return nil, err
		}
		selected = append(selected, policy)
	}
	return func(request *http.Request) (*url.URL, error) {
		if request == nil || request.URL == nil {
			return nil, fmt.Errorf(invalidProxy)
		}
		for _, protocol := range []string{request.URL.Scheme, httpScheme} {
			if policy := firstProxy(selected, protocol); policy != nil {
				return policy.forHost(request.URL.Hostname()), nil
			}
		}
		return nil, nil
	}, nil
}

func compileProxy(proxy Proxy) (selectedProxy, error) {
	if proxy.Protocol == "" {
		proxy.Protocol = httpScheme
	}
	if proxy.Port == 0 {
		proxy.Port = defaultProxyPort
	}
	if (proxy.Protocol != httpScheme && proxy.Protocol != httpsScheme) || proxy.Port < 1 || proxy.Port > 65535 || proxy.Host == "" || strings.ContainsAny(proxy.Host, "/@?#\\ \t\r\n") || strings.Contains(proxy.Host, "${") {
		return selectedProxy{}, fmt.Errorf(invalidProxy)
	}
	host := strings.TrimPrefix(strings.TrimSuffix(proxy.Host, "]"), "[")
	if strings.Contains(host, ":") && net.ParseIP(host) == nil {
		return selectedProxy{}, fmt.Errorf(invalidProxy)
	}
	if strings.ContainsAny(proxy.Username+proxy.Password, "\x00\r\n") || strings.Contains(proxy.Username+proxy.Password, "${") || strings.HasPrefix(strings.TrimSpace(proxy.Password), "{") {
		return selectedProxy{}, fmt.Errorf(invalidProxy)
	}
	address := &url.URL{Scheme: proxy.Protocol, Host: net.JoinHostPort(host, strconv.Itoa(proxy.Port))}
	if proxy.Username != "" || proxy.Password != "" {
		address.User = url.UserPassword(proxy.Username, proxy.Password)
	}
	policy := selectedProxy{address: address, protocol: proxy.Protocol}
	for _, pattern := range strings.FieldsFunc(proxy.NonProxyHosts, func(r rune) bool { return r == '|' || r == ',' }) {
		pattern = strings.TrimSpace(pattern)
		if pattern == "" {
			continue
		}
		expression, err := regexp.Compile("(?i)^" + strings.ReplaceAll(regexp.QuoteMeta(pattern), `\*`, ".*") + "$")
		if err != nil {
			return selectedProxy{}, fmt.Errorf(invalidProxy)
		}
		policy.bypass = append(policy.bypass, expression)
	}
	return policy, nil
}

func firstProxy(proxies []selectedProxy, protocol string) *selectedProxy {
	for i := range proxies {
		if proxies[i].protocol == protocol {
			return &proxies[i]
		}
	}
	return nil
}

func (proxy selectedProxy) forHost(host string) *url.URL {
	for _, pattern := range proxy.bypass {
		if pattern.MatchString(host) {
			return nil
		}
	}
	address := *proxy.address
	return &address
}
