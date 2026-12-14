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

func TestProvidersAlignedByIndex(t *testing.T) {
	cfg, err := load(map[string]string{
		"OIDC_ISSUERS":       "https://a.example.com/realms/x, https://b.example.com/realms/y/",
		"OIDC_CLIENT_IDS":    "ui-a,ui-b",
		"OIDC_INTERNAL_URLS": "http://kc-a:8080/realms/x",
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Providers) != 2 {
		t.Fatalf("providers = %d", len(cfg.Providers))
	}
	a, b := cfg.Providers[0], cfg.Providers[1]
	if a.ClientID != "ui-a" || a.InternalURL != "http://kc-a:8080/realms/x" || a.AuthMethod != "platform-idp" {
		t.Fatalf("first provider: %+v", a)
	}
	if b.Issuer != "https://b.example.com/realms/y" || b.ClientID != "ui-b" || b.InternalURL != "" || b.AuthMethod != "platform-idp-1" {
		t.Fatalf("second provider: %+v", b)
	}
}

func TestSingularVariablesStillWork(t *testing.T) {
	cfg, err := load(map[string]string{"OIDC_ISSUER": "https://a.example.com/realms/x", "OIDC_CLIENT_ID": "ui"})
	if err != nil || len(cfg.Providers) != 1 || cfg.Providers[0].ClientID != "ui" {
		t.Fatalf("cfg=%+v err=%v", cfg, err)
	}
}

func TestProviderErrors(t *testing.T) {
	for name, env := range map[string]map[string]string{
		"no issuer":       {"OIDC_CLIENT_IDS": "ui"},
		"count mismatch":  {"OIDC_ISSUERS": "https://a.example.com/r,https://b.example.com/r", "OIDC_CLIENT_IDS": "ui"},
		"too many urls":   {"OIDC_ISSUERS": "https://a.example.com/r", "OIDC_CLIENT_IDS": "ui", "OIDC_INTERNAL_URLS": "http://a,http://b"},
		"relative issuer": {"OIDC_ISSUERS": "a.example.com/r", "OIDC_CLIENT_IDS": "ui"},
	} {
		if _, err := load(env); err == nil {
			t.Errorf("%s: want an error", name)
		}
	}
}

func TestAuthMethodName(t *testing.T) {
	if AuthMethodName("m", 0) != "m" || !strings.HasSuffix(AuthMethodName("m", 2), "-2") {
		t.Fatal("unexpected names")
	}
}

func TestCookieSecretSources(t *testing.T) {
	idp := map[string]string{"OIDC_ISSUERS": "https://a.example.com/realms/x", "OIDC_CLIENT_IDS": "ui"}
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
