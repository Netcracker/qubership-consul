package config

import (
	"strings"
	"testing"
)

func load(env map[string]string) (*Config, error) {
	base := map[string]string{"PUBLIC_URL": "https://consul.example.com"}
	for k, v := range env {
		base[k] = v
	}
	return Load(func(k string) string { return base[k] })
}

func TestSingleIdP(t *testing.T) {
	cfg, err := load(map[string]string{
		"OIDC_ISSUER":       "https://a.example.com/realms/x/",
		"OIDC_CLIENT_ID":    "ui",
		"OIDC_INTERNAL_URL": "http://kc-a:8080/realms/x/",
	})
	if err != nil {
		t.Fatal(err)
	}
	if cfg.OIDCIssuer != "https://a.example.com/realms/x" || cfg.OIDCClientID != "ui" ||
		cfg.OIDCInternalURL != "http://kc-a:8080/realms/x" || cfg.ConsulAuthMethod != "platform-idp" {
		t.Fatalf("cfg=%+v", cfg)
	}
}

func TestIdPErrors(t *testing.T) {
	for name, env := range map[string]map[string]string{
		"no issuer":       {"OIDC_CLIENT_ID": "ui"},
		"no client":       {"OIDC_ISSUER": "https://a.example.com/r"},
		"relative issuer": {"OIDC_ISSUER": "a.example.com/r", "OIDC_CLIENT_ID": "ui"},
		"two issuers":     {"OIDC_ISSUER": "https://a.example.com/r,https://b.example.com/r", "OIDC_CLIENT_ID": "ui"},
		"two clients":     {"OIDC_ISSUER": "https://a.example.com/r", "OIDC_CLIENT_ID": "ui-a,ui-b"},
		"two urls":        {"OIDC_ISSUER": "https://a.example.com/r", "OIDC_CLIENT_ID": "ui", "OIDC_INTERNAL_URL": "http://a,http://b"},
	} {
		if _, err := load(env); err == nil {
			t.Errorf("%s: want an error", name)
		}
	}
}

func TestConsulNativeTokenEnabled(t *testing.T) {
	for value, want := range map[string]bool{"": false, "false": false, "true": true} {
		cfg, err := load(map[string]string{"OIDC_ISSUER": "https://a.example.com/r", "OIDC_CLIENT_ID": "ui",
			"CONSUL_NATIVE_TOKEN_ENABLED": value})
		if err != nil || cfg.ConsulNativeTokenEnabled != want {
			t.Errorf("%q: cfg=%+v err=%v, want %v", value, cfg, err, want)
		}
	}
}

func TestCookieSecretSources(t *testing.T) {
	idp := map[string]string{"OIDC_ISSUER": "https://a.example.com/realms/x", "OIDC_CLIENT_ID": "ui"}
	with := func(extra map[string]string) map[string]string {
		m := map[string]string{}
		for k, v := range idp {
			m[k] = v
		}
		for k, v := range extra {
			m[k] = v
		}
		return m
	}

	cfg, err := load(with(map[string]string{"COOKIE_SECRET_KUBE_NAME": "keys", "POD_NAMESPACE": "consul"}))
	if err != nil || cfg.CookieSecretKubeName != "keys" || cfg.CookieSecretKubeKey != "cookie-secret" ||
		cfg.PodNamespace != "consul" || cfg.CookieSecretGenerated {
		t.Fatalf("kube secret: cfg=%+v err=%v", cfg, err)
	}

	cfg, err = load(with(map[string]string{"COOKIE_SECRET": strings.Repeat("x", 32), "COOKIE_SECRET_KUBE_NAME": "keys"}))
	if err != nil || cfg.CookieSecretKubeName != "" || string(cfg.CookieSecret) != strings.Repeat("x", 32) {
		t.Fatalf("an explicit COOKIE_SECRET must win: cfg=%+v err=%v", cfg, err)
	}

	cfg, err = load(with(nil))
	if err != nil || !cfg.CookieSecretGenerated {
		t.Fatalf("no source: cfg=%+v err=%v", cfg, err)
	}
}
