package controllers

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"
	"time"

	consulApi "github.com/hashicorp/consul/api"
)

const idpMethodsJSON = `[{"name":"platform-idp","jwksUrl":"https://idp.example/realms/master/protocol/openid-connect/certs",` +
	`"issuer":"https://idp.example/realms/master","audiences":["consul-ui"]}]`

func setupIdpEnv(t *testing.T) {
	t.Setenv("IDP_AUTH_METHODS", idpMethodsJSON)
	t.Setenv("IDP_USERNAME_CLAIM", "")
	t.Setenv("IDP_JWKS_CA_CERT", "")
	t.Setenv("IDP_JWKS_CA_DIR", "")
}

func testCADER(t *testing.T, cn string) []byte {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: cn},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour), IsCA: true, BasicConstraintsValid: true}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	return der
}

func TestIdpJWKSCACert_DirectoryWithAnyKeyNames(t *testing.T) {
	setupIdpEnv(t)
	dir := t.TempDir()
	a, b := testCADER(t, "a"), testCADER(t, "b")
	pemA := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: a})
	pemB := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: b})
	files := map[string][]byte{
		"secret-cert-00.cer": pemA,
		"secret-cert-01.cer": b, // DER
		"duplicate.pem":      pemA,
		"tls.key":            pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: []byte{1}}),
	}
	for name, data := range files {
		if err := os.WriteFile(filepath.Join(dir, name), data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("IDP_JWKS_CA_DIR", dir)

	got, err := idpJWKSCACert()
	if err != nil {
		t.Fatal(err)
	}
	blocks := []string{string(pemA), string(pemB)}
	sort.Strings(blocks)
	if want := strings.TrimSpace(strings.Join(blocks, "")); got != want {
		t.Errorf("unexpected bundle\n got: %q\nwant: %q", got, want)
	}
}

func TestIdpJWKSCACert_MissingOrEmptyDirectory(t *testing.T) {
	setupIdpEnv(t)
	for _, dir := range []string{filepath.Join(t.TempDir(), "none"), t.TempDir()} {
		t.Setenv("IDP_JWKS_CA_DIR", dir)
		if got, err := idpJWKSCACert(); err != nil || got != "" {
			t.Errorf("%s: got %q, err %v", dir, got, err)
		}
	}
}

func TestIdpJWKSCACert_EnvWins(t *testing.T) {
	setupIdpEnv(t)
	t.Setenv("IDP_JWKS_CA_CERT", "pem")
	t.Setenv("IDP_JWKS_CA_DIR", t.TempDir())
	if got, _ := idpJWKSCACert(); got != "pem" {
		t.Errorf("got %q", got)
	}
}

func TestEnsureIdpAuthMethods_NotConfigured_DoesNothing(t *testing.T) {
	t.Setenv("IDP_AUTH_METHODS", "")
	mock := &mockACLClient{authMethodReadFunc: noAuthMethod}
	useACLClient(t, mock)

	if err := EnsureIdpAuthMethods(); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(mock.authMethodCreated) != 0 || len(mock.authMethodUpdated) != 0 {
		t.Fatal("the method must not be written when it is not configured")
	}
}

func TestEnsureIdpAuthMethods_Create(t *testing.T) {
	setupIdpEnv(t)
	t.Setenv("IDP_JWKS_CA_CERT", "-----BEGIN CERTIFICATE-----\nabc\n-----END CERTIFICATE-----\n")
	mock := &mockACLClient{authMethodReadFunc: noAuthMethod}
	useACLClient(t, mock)

	if err := EnsureIdpAuthMethods(); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(mock.authMethodCreated) != 1 || len(mock.authMethodUpdated) != 0 {
		t.Fatalf("expected one create and no update, got %d/%d", len(mock.authMethodCreated), len(mock.authMethodUpdated))
	}
	am := mock.authMethodCreated[0]
	if am.Name != "platform-idp" || am.Type != "jwt" || am.MaxTokenTTL != 15*time.Minute {
		t.Errorf("unexpected method %+v", am)
	}
	want := map[string]interface{}{
		"JWKSURL":           "https://idp.example/realms/master/protocol/openid-connect/certs",
		"BoundIssuer":       "https://idp.example/realms/master",
		"BoundAudiences":    []string{"consul-ui"},
		"JWTSupportedAlgs":  []string{"RS256"},
		"ClaimMappings":     map[string]string{"preferred_username": "username"},
		"ListClaimMappings": map[string]string{"/realm_access/roles": "roles"},
		"JWKSCACert":        "-----BEGIN CERTIFICATE-----\nabc\n-----END CERTIFICATE-----",
	}
	if !reflect.DeepEqual(am.Config, want) {
		t.Errorf("unexpected config\n got: %v\nwant: %v", am.Config, want)
	}
}

func TestEnsureIdpAuthMethods_CustomUsernameClaim_NoCA_NoAudiences(t *testing.T) {
	setupIdpEnv(t)
	t.Setenv("IDP_USERNAME_CLAIM", "email")
	t.Setenv("IDP_AUTH_METHODS", `[{"name":"platform-idp","jwksUrl":"https://idp.example/certs","issuer":"https://idp.example"}]`)
	mock := &mockACLClient{authMethodReadFunc: noAuthMethod}
	useACLClient(t, mock)

	if err := EnsureIdpAuthMethods(); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	cfg := mock.authMethodCreated[0].Config
	if !reflect.DeepEqual(cfg["ClaimMappings"], map[string]string{"email": "username"}) {
		t.Errorf("unexpected claim mappings %v", cfg["ClaimMappings"])
	}
	if _, ok := cfg["JWKSCACert"]; ok {
		t.Error("JWKSCACert must be absent when there is no CA")
	}
	if _, ok := cfg["BoundAudiences"]; ok {
		t.Error("BoundAudiences must be absent when no audience is configured")
	}
}

func TestEnsureIdpAuthMethods_Unchanged_NoUpdate(t *testing.T) {
	setupIdpEnv(t)
	first := &mockACLClient{authMethodReadFunc: noAuthMethod}
	useACLClient(t, first)
	if err := EnsureIdpAuthMethods(); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	stored := consulStoredMethod(t, first.authMethodCreated[0])

	mock := &mockACLClient{
		authMethodReadFunc: func(string, *consulApi.QueryOptions) (*consulApi.ACLAuthMethod, *consulApi.QueryMeta, error) {
			return stored, nil, nil
		},
	}
	useACLClient(t, mock)
	if err := EnsureIdpAuthMethods(); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(mock.authMethodUpdated) != 0 || len(mock.authMethodCreated) != 0 {
		t.Errorf("unchanged method must not be written, got %d updates, %d creates", len(mock.authMethodUpdated), len(mock.authMethodCreated))
	}
}

func TestEnsureIdpAuthMethods_Changed_Updated(t *testing.T) {
	setupIdpEnv(t)
	stored := &consulApi.ACLAuthMethod{
		Name:        "platform-idp",
		Type:        "jwt",
		Description: "Auth method of the platform IdP for the Consul UI users",
		MaxTokenTTL: 15 * time.Minute,
		Config: map[string]interface{}{
			"JWKSURL":     "https://old.example/certs",
			"BoundIssuer": "https://old.example",
		},
	}
	mock := &mockACLClient{
		authMethodReadFunc: func(string, *consulApi.QueryOptions) (*consulApi.ACLAuthMethod, *consulApi.QueryMeta, error) {
			return stored, nil, nil
		},
	}
	useACLClient(t, mock)

	if err := EnsureIdpAuthMethods(); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(mock.authMethodUpdated) != 1 {
		t.Fatalf("expected one update, got %d", len(mock.authMethodUpdated))
	}
	if got := mock.authMethodUpdated[0].Config["BoundIssuer"]; got != "https://idp.example/realms/master" {
		t.Errorf("BoundIssuer: got %v", got)
	}
}

func TestEnsureIdpAuthMethods_MissingSettings_Error(t *testing.T) {
	setupIdpEnv(t)
	t.Setenv("IDP_AUTH_METHODS", `[{"name":"platform-idp","jwksUrl":"","issuer":"https://idp.example"}]`)
	mock := &mockACLClient{authMethodReadFunc: noAuthMethod}
	useACLClient(t, mock)

	if err := EnsureIdpAuthMethods(); err == nil {
		t.Fatal("expected an error for a missing JWKS URL")
	}
	if len(mock.authMethodCreated) != 0 {
		t.Error("the method must not be written with incomplete settings")
	}
}

func TestEnsureIdpAuthMethods_SeveralIssuers(t *testing.T) {
	t.Setenv("IDP_USERNAME_CLAIM", "")
	t.Setenv("IDP_JWKS_CA_CERT", "")
	t.Setenv("IDP_AUTH_METHODS", `[`+
		`{"name":"platform-idp","jwksUrl":"https://a.example/certs","issuer":"https://a.example/realms/x","audiences":["ui-a"]},`+
		`{"name":"platform-idp-1","jwksUrl":"https://b.example/certs","issuer":"https://b.example/realms/y","audiences":["ui-b"]}]`)
	mock := &mockACLClient{authMethodReadFunc: noAuthMethod}
	useACLClient(t, mock)

	if err := EnsureIdpAuthMethods(); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(mock.authMethodCreated) != 2 {
		t.Fatalf("expected two methods, got %d", len(mock.authMethodCreated))
	}
	second := mock.authMethodCreated[1]
	if second.Name != "platform-idp-1" || second.Config["BoundIssuer"] != "https://b.example/realms/y" ||
		!reflect.DeepEqual(second.Config["BoundAudiences"], []string{"ui-b"}) {
		t.Errorf("unexpected second method %+v", second)
	}
}

func TestEnsureIdpAuthMethods_InvalidJSON_Error(t *testing.T) {
	t.Setenv("IDP_AUTH_METHODS", "not json")
	useACLClient(t, &mockACLClient{authMethodReadFunc: noAuthMethod})
	if err := EnsureIdpAuthMethods(); err == nil {
		t.Fatal("expected an error")
	}
}
