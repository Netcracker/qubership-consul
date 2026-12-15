// Command consul-idp-proxy logs users in at the platform IdP and forwards their requests to Consul
// with a Consul ACL token obtained through the JWT auth method. The proxy is stateless: the IdP
// session, the refresh token and the Consul token are kept in encrypted browser cookies.
package main

import (
	"context"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/Netcracker/qubership-consul/consul-idp-proxy/internal/config"
	"github.com/Netcracker/qubership-consul/consul-idp-proxy/internal/consul"
	"github.com/Netcracker/qubership-consul/consul-idp-proxy/internal/idp"
	"github.com/Netcracker/qubership-consul/consul-idp-proxy/internal/kube"
	"github.com/Netcracker/qubership-consul/consul-idp-proxy/internal/proxy"
	"github.com/Netcracker/qubership-consul/consul-idp-proxy/internal/seal"
)

func main() {
	if err := run(); err != nil {
		slog.Error("consul-idp-proxy failed", "error", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load(os.Getenv)
	if err != nil {
		return err
	}
	log := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: logLevel(cfg.LogLevel)}))
	slog.SetDefault(log)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	if cfg.CookieSecretKubeName != "" {
		key, err := sharedCookieKey(ctx, cfg, log)
		if err != nil {
			return fmt.Errorf("cookie key from the Secret %s: %w", cfg.CookieSecretKubeName, err)
		}
		cfg.CookieSecret = []byte(key)
	}
	if cfg.CookieSecretGenerated {
		cfg.CookieSecret = make([]byte, 32)
		_, _ = rand.Read(cfg.CookieSecret)
		log.Warn("COOKIE_SECRET is not set: using a random key, sessions end on restart and do not work with several replicas")
	}
	sealer, err := seal.New(cfg.CookieSecret)
	if err != nil {
		return err
	}

	idpRoots, err := idpCAPool(cfg.OIDCCAFile, log)
	if err != nil {
		return fmt.Errorf("IdP TLS: %w", err)
	}
	idpTransport, err := transport(idpRoots, cfg.OIDCInsecureSkipVerify, 0)
	if err != nil {
		return fmt.Errorf("IdP TLS: %w", err)
	}
	if cfg.OIDCInsecureSkipVerify {
		log.Warn("TLS verification towards the IdP is disabled (OIDC_INSECURE_SKIP_VERIFY)")
	}
	var providers []proxy.IdP
	for _, pc := range cfg.Providers {
		if pc.ClientID == config.PlaceholderClientID {
			log.Warn("OIDC client id is the placeholder: create this client in the IdP or set oidc.clientId", "issuer", pc.Issuer, "client_id", pc.ClientID)
		}
		if strings.Contains(pc.Issuer, "${") {
			log.Warn("OIDC issuer contains an unresolved variable", "issuer", pc.Issuer)
		}
		var provider *idp.Client
		// The IdP may start later than the proxy: retry discovery for a while.
		for attempt := 1; ; attempt++ {
			provider, err = idp.New(ctx, idp.Options{
				Issuer:        pc.Issuer,
				InternalURL:   pc.InternalURL,
				ClientID:      pc.ClientID,
				ClientSecret:  cfg.OIDCClientSecret,
				Scopes:        cfg.OIDCScopes,
				Audiences:     cfg.OIDCAudiences,
				UsernameClaim: cfg.UsernameClaim,
				ClockSkew:     cfg.ClockSkew,
				RedirectURL:   cfg.PublicPath("/auth/callback"),
				HTTPClient:    &http.Client{Transport: idpTransport, Timeout: 30 * time.Second},
			})
			if err == nil {
				break
			}
			if attempt == 30 || ctx.Err() != nil {
				return fmt.Errorf("OIDC discovery of %s: %w", pc.Issuer, err)
			}
			log.Warn("OIDC discovery failed, retrying", "issuer", pc.Issuer, "error", err)
			time.Sleep(2 * time.Second)
		}
		providers = append(providers, provider)
	}

	var consulRoots *x509.CertPool
	if cfg.ConsulCAFile != "" {
		certs, _, err := caCertificates(cfg.ConsulCAFile)
		if err != nil {
			return fmt.Errorf("consul TLS: %w", err)
		}
		if len(certs) == 0 {
			return fmt.Errorf("consul TLS: no certificates in %s", cfg.ConsulCAFile)
		}
		consulRoots = certPool(certs)
	}
	consulTransport, err := transport(consulRoots, false, cfg.UpstreamTimeout)
	if err != nil {
		return fmt.Errorf("consul TLS: %w", err)
	}
	cc := consul.New(cfg.ConsulAddr, &http.Client{Transport: consulTransport, Timeout: 30 * time.Second})

	srv := &http.Server{
		Addr:              cfg.ListenAddr,
		Handler:           proxy.New(cfg, providers, cc, sealer, consulTransport, log).Handler(),
		ReadHeaderTimeout: 10 * time.Second,
	}
	errc := make(chan error, 1)
	go func() {
		log.Info("listening", "addr", cfg.ListenAddr, "public_url", cfg.PublicURL.String(),
			"consul", cfg.ConsulAddr.String(), "issuers", len(cfg.Providers))
		errc <- srv.ListenAndServe()
	}()
	select {
	case err := <-errc:
		if !errors.Is(err, http.ErrServerClosed) {
			return err
		}
	case <-ctx.Done():
		log.Info("shutting down")
		sctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		return srv.Shutdown(sctx)
	}
	return nil
}

// sharedCookieKey reads the cookie key from the Kubernetes Secret, or creates the Secret with a random key
// when it does not exist yet. Transient API errors are retried for about a minute.
func sharedCookieKey(ctx context.Context, cfg *config.Config, log *slog.Logger) (string, error) {
	kc, err := kube.InCluster(cfg.PodNamespace)
	if err != nil {
		return "", err
	}
	labels := map[string]string{"app.kubernetes.io/component": "idp-proxy"}
	for attempt := 1; ; attempt++ {
		key, created, err := kc.SharedKey(ctx, cfg.CookieSecretKubeName, cfg.CookieSecretKubeKey, labels)
		if err == nil {
			if created {
				log.Info("cookie key generated and stored", "secret", kc.Namespace+"/"+cfg.CookieSecretKubeName)
			} else {
				log.Info("cookie key loaded", "secret", kc.Namespace+"/"+cfg.CookieSecretKubeName)
			}
			return key, nil
		}
		if attempt == 12 || ctx.Err() != nil {
			return "", err
		}
		log.Warn("cannot get the cookie key, retrying", "error", err)
		time.Sleep(5 * time.Second)
	}
}

// idpCAPool returns the system trust store with the CAs of OIDC_CA_FILE (a file or a directory such as the mounted
// Secret defaultsslcertificate with any key names), or nil (the system trust store alone) when there are none:
// the Secret is optional.
func idpCAPool(path string, log *slog.Logger) (*x509.CertPool, error) {
	if path == "" {
		return nil, nil
	}
	certs, skipped, err := caCertificates(path)
	if errors.Is(err, os.ErrNotExist) {
		log.Warn("the IdP CA path does not exist, the system trust store is used", "path", path)
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if len(skipped) > 0 {
		log.Warn("files without certificates are ignored", "files", skipped)
	}
	if len(certs) == 0 {
		log.Warn("no IdP CA certificates found, the system trust store is used", "path", path)
		return nil, nil
	}
	log.Info("IdP CA certificates added to the system trust store", "path", path, "subjects", subjects(certs))
	return certPool(certs), nil
}

// transport clones the default transport; roots nil keeps the system trust store.
func transport(roots *x509.CertPool, insecure bool, responseTimeout time.Duration) (*http.Transport, error) {
	t := http.DefaultTransport.(*http.Transport).Clone()
	t.ResponseHeaderTimeout = responseTimeout
	if roots == nil && !insecure {
		return t, nil
	}
	t.TLSClientConfig = &tls.Config{MinVersion: tls.VersionTLS12, RootCAs: roots, InsecureSkipVerify: insecure} //nolint:gosec // dev stands only
	return t, nil
}

func logLevel(s string) slog.Level {
	switch s {
	case "debug":
		return slog.LevelDebug
	case "warn":
		return slog.LevelWarn
	case "error":
		return slog.LevelError
	default:
		return slog.LevelInfo
	}
}
