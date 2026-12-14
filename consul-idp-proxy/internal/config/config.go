// Package config reads the proxy configuration from environment variables.
package config

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

// Config is the proxy configuration.
type Config struct {
	ListenAddr string
	// PublicURL is the external URL of the proxy as the browser sees it (no path).
	PublicURL *url.URL

	ConsulAddr   *url.URL
	ConsulCAFile string
	// ConsulAuthMethod is the base name of the JWT auth methods, see AuthMethodName.
	ConsulAuthMethod string

	// Providers are the IdPs users can log in at. The first one is the default login target;
	// /auth/login?idp=N picks another.
	Providers        []Provider
	OIDCClientSecret string
	OIDCScopes       []string
	// OIDCAudiences, when not empty, must intersect the aud claim.
	OIDCAudiences []string
	OIDCCAFile    string
	// OIDCInsecureSkipVerify disables TLS verification towards the IdP (dev stands only).
	OIDCInsecureSkipVerify bool
	UsernameClaim          string
	ClockSkew              time.Duration

	// CookieSecret is the key material for cookie encryption; all replicas must share it.
	CookieSecret []byte
	// CookieSecretGenerated is true when no secret was configured and a random one is used.
	CookieSecretGenerated bool
	// CookieSecretKubeName, when set and COOKIE_SECRET is not, is the Kubernetes Secret that keeps the
	// shared key: the first replica creates it with a random value, the others read it.
	CookieSecretKubeName string
	// CookieSecretKubeKey is the key in that Secret (default cookie-secret).
	CookieSecretKubeKey string
	// PodNamespace is the namespace of the Secret; empty: the namespace of the service account.
	PodNamespace string
	CookieSecure bool

	// RefreshTokenLoginBefore: send the user to the IdP login form when the refresh token expires sooner.
	RefreshTokenLoginBefore time.Duration
	// ConsulTokenRefreshBefore: get a new Consul token when the current one expires sooner.
	ConsulTokenRefreshBefore time.Duration
	// SessionMaxAge caps the browser session regardless of the IdP refresh token lifetime.
	SessionMaxAge time.Duration
	// UpstreamTimeout is the response header timeout towards Consul (must exceed blocking query wait).
	UpstreamTimeout time.Duration
	LogLevel        string
}

// Provider is one IdP: an issuer and the client registered in it.
type Provider struct {
	// Issuer is the external issuer; it must equal the iss claim of the IdP tokens.
	Issuer string
	// InternalURL is an optional in-cluster base URL of the same realm for server-side calls.
	InternalURL string
	ClientID    string
	// AuthMethod is the Consul JWT auth method that validates the tokens of this IdP.
	AuthMethod string
}

// AuthMethodName is the Consul auth method of the IdP with the given index: the base name for the
// first one, base-N for the others. The ACL Configurator and the chart use the same rule.
func AuthMethodName(base string, index int) string {
	if index == 0 {
		return base
	}
	return fmt.Sprintf("%s-%d", base, index)
}

// PlaceholderClientID is the default client id of the chart: the client must be created in the IdP.
const PlaceholderClientID = "consul-ui"

// Load reads the configuration. getenv is os.Getenv in production.
func Load(getenv func(string) string) (*Config, error) {
	var errs []error
	get := func(key, def string) string {
		if v := strings.TrimSpace(getenv(key)); v != "" {
			return v
		}
		return def
	}
	required := func(key string) string {
		v := get(key, "")
		if v == "" {
			errs = append(errs, fmt.Errorf("%s is required", key))
		}
		return v
	}
	absURL := func(key, raw string) *url.URL {
		if raw == "" {
			return nil
		}
		u, err := url.Parse(raw)
		if err != nil || u.Scheme == "" || u.Host == "" {
			errs = append(errs, fmt.Errorf("%s must be an absolute URL, got %q", key, raw))
			return nil
		}
		return u
	}
	duration := func(key string, def time.Duration) time.Duration {
		raw := get(key, "")
		if raw == "" {
			return def
		}
		d, err := time.ParseDuration(raw)
		if err != nil || d < 0 {
			errs = append(errs, fmt.Errorf("%s must be a non-negative duration, got %q", key, raw))
			return def
		}
		return d
	}
	boolean := func(key string, def bool) bool {
		raw := get(key, "")
		if raw == "" {
			return def
		}
		b, err := strconv.ParseBool(raw)
		if err != nil {
			errs = append(errs, fmt.Errorf("%s must be a boolean, got %q", key, raw))
			return def
		}
		return b
	}
	secret := func(key string) string {
		v := get(key, "")
		if file := get(key+"_FILE", ""); file != "" {
			b, err := os.ReadFile(file)
			if err != nil {
				errs = append(errs, fmt.Errorf("cannot read %s_FILE: %w", key, err))
			}
			v = strings.TrimSpace(string(b))
		}
		return v
	}

	cfg := &Config{
		ListenAddr:               get("LISTEN_ADDR", ":8080"),
		ConsulCAFile:             get("CONSUL_CA_FILE", ""),
		ConsulAuthMethod:         get("CONSUL_AUTH_METHOD", "platform-idp"),
		OIDCClientSecret:         secret("OIDC_CLIENT_SECRET"),
		OIDCScopes:               splitList(get("OIDC_SCOPES", "openid profile email")),
		OIDCAudiences:            splitList(get("OIDC_AUDIENCES", "")),
		OIDCCAFile:               get("OIDC_CA_FILE", ""),
		OIDCInsecureSkipVerify:   boolean("OIDC_INSECURE_SKIP_VERIFY", false),
		UsernameClaim:            get("USERNAME_CLAIM", "preferred_username"),
		ClockSkew:                duration("CLOCK_SKEW", 30*time.Second),
		RefreshTokenLoginBefore:  duration("REFRESH_TOKEN_LOGIN_BEFORE", time.Minute),
		ConsulTokenRefreshBefore: duration("CONSUL_TOKEN_REFRESH_BEFORE", 2*time.Minute),
		SessionMaxAge:            duration("SESSION_MAX_AGE", 12*time.Hour),
		UpstreamTimeout:          duration("UPSTREAM_TIMEOUT", 11*time.Minute),
		LogLevel:                 strings.ToLower(get("LOG_LEVEL", "info")),
	}
	issuers := splitList(first(get("OIDC_ISSUERS", ""), get("OIDC_ISSUER", "")))
	clients := splitList(first(get("OIDC_CLIENT_IDS", ""), get("OIDC_CLIENT_ID", "")))
	internals := strings.Split(first(get("OIDC_INTERNAL_URLS", ""), get("OIDC_INTERNAL_URL", "")), ",")
	switch {
	case len(issuers) == 0:
		errs = append(errs, errors.New("OIDC_ISSUERS is required"))
	case len(clients) != len(issuers):
		errs = append(errs, fmt.Errorf("OIDC_CLIENT_IDS must list one client per issuer: %d issuers, %d clients", len(issuers), len(clients)))
	case len(internals) > len(issuers):
		errs = append(errs, errors.New("OIDC_INTERNAL_URLS has more entries than OIDC_ISSUERS"))
	default:
		for i, iss := range issuers {
			p := Provider{
				Issuer:     strings.TrimSuffix(iss, "/"),
				ClientID:   clients[i],
				AuthMethod: AuthMethodName(cfg.ConsulAuthMethod, i),
			}
			if i < len(internals) {
				p.InternalURL = strings.TrimSuffix(strings.TrimSpace(internals[i]), "/")
			}
			absURL("OIDC_ISSUERS", p.Issuer)
			absURL("OIDC_INTERNAL_URLS", p.InternalURL)
			cfg.Providers = append(cfg.Providers, p)
		}
	}
	cfg.PublicURL = absURL("PUBLIC_URL", required("PUBLIC_URL"))
	if cfg.PublicURL != nil && strings.Trim(cfg.PublicURL.Path, "/") != "" {
		errs = append(errs, fmt.Errorf("PUBLIC_URL must not contain a path, got %q", cfg.PublicURL.Path))
	}
	cfg.ConsulAddr = absURL("CONSUL_ADDR", get("CONSUL_ADDR", "http://localhost:8500"))

	if s := secret("COOKIE_SECRET"); s != "" {
		if len(s) < 32 {
			errs = append(errs, errors.New("COOKIE_SECRET must be at least 32 characters"))
		}
		cfg.CookieSecret = []byte(s)
	} else if name := get("COOKIE_SECRET_KUBE_NAME", ""); name != "" {
		cfg.CookieSecretKubeName = name
		cfg.CookieSecretKubeKey = get("COOKIE_SECRET_KUBE_KEY", "cookie-secret")
		cfg.PodNamespace = get("POD_NAMESPACE", "")
	} else {
		cfg.CookieSecretGenerated = true
	}
	cfg.CookieSecure = boolean("COOKIE_SECURE", cfg.PublicURL != nil && cfg.PublicURL.Scheme == "https")

	if err := errors.Join(errs...); err != nil {
		return nil, err
	}
	return cfg, nil
}

// PublicOrigin returns scheme://host of the public URL.
func (c *Config) PublicOrigin() string {
	return c.PublicURL.Scheme + "://" + c.PublicURL.Host
}

// PublicPath returns the public URL joined with an absolute path.
func (c *Config) PublicPath(p string) string {
	return c.PublicOrigin() + p
}

func splitList(s string) []string {
	return strings.FieldsFunc(s, func(r rune) bool { return r == ',' || r == ' ' })
}

func first(a, b string) string {
	if a != "" {
		return a
	}
	return b
}
