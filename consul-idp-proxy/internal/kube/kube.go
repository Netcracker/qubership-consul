// Package kube keeps the cookie key of the proxy in a Kubernetes Secret, so that all replicas use the
// same key and the key survives restarts and redeployments. It talks to the API server directly with
// the service account token of the pod; no client library is needed for two calls.
package kube

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

const (
	saDir          = "/var/run/secrets/kubernetes.io/serviceaccount"
	keyLength      = 48
	keyAlphabet    = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789"
	minKeyLength   = 32
	createdByLabel = "consul-idp-proxy"
)

// Client is a minimal client for the Secrets of one namespace.
type Client struct {
	// Base is the API server URL, for example https://10.0.0.1:443.
	Base      *url.URL
	Namespace string
	Token     string
	HTTP      *http.Client
}

// InCluster builds the client from the service account of the pod. namespace overrides the namespace of
// the service account when not empty.
func InCluster(namespace string) (*Client, error) {
	host, port := os.Getenv("KUBERNETES_SERVICE_HOST"), os.Getenv("KUBERNETES_SERVICE_PORT")
	if host == "" || port == "" {
		return nil, errors.New("not running in Kubernetes: KUBERNETES_SERVICE_HOST is not set")
	}
	token, err := os.ReadFile(saDir + "/token")
	if err != nil {
		return nil, fmt.Errorf("service account token: %w", err)
	}
	if namespace == "" {
		ns, err := os.ReadFile(saDir + "/namespace")
		if err != nil {
			return nil, fmt.Errorf("service account namespace: %w", err)
		}
		namespace = strings.TrimSpace(string(ns))
	}
	ca, err := os.ReadFile(saDir + "/ca.crt")
	if err != nil {
		return nil, fmt.Errorf("service account CA: %w", err)
	}
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(ca) {
		return nil, errors.New("no certificates in the service account CA")
	}
	t := http.DefaultTransport.(*http.Transport).Clone()
	t.TLSClientConfig = &tls.Config{MinVersion: tls.VersionTLS12, RootCAs: pool}
	return &Client{
		Base:      &url.URL{Scheme: "https", Host: net.JoinHostPort(host, port)},
		Namespace: namespace,
		Token:     strings.TrimSpace(string(token)),
		HTTP:      &http.Client{Transport: t, Timeout: 15 * time.Second},
	}, nil
}

type secret struct {
	APIVersion string            `json:"apiVersion"`
	Kind       string            `json:"kind"`
	Metadata   secretMeta        `json:"metadata"`
	Type       string            `json:"type,omitempty"`
	Data       map[string][]byte `json:"data,omitempty"`
}

type secretMeta struct {
	Name   string            `json:"name"`
	Labels map[string]string `json:"labels,omitempty"`
}

// SharedKey returns the value of key in the Secret name. When the Secret does not exist it is created
// with a random value; when another replica creates it at the same time, its value is used. labels are
// set on a created Secret. An existing Secret without the key, or with a value shorter than 32 bytes,
// is an error: the proxy does not overwrite a Secret it did not create.
func (c *Client) SharedKey(ctx context.Context, name, key string, labels map[string]string) (value string, created bool, err error) {
	for attempt := 0; attempt < 2; attempt++ {
		v, found, err := c.read(ctx, name, key)
		if err != nil {
			return "", false, err
		}
		if found {
			return v, false, nil
		}
		v, err = randomKey()
		if err != nil {
			return "", false, err
		}
		conflict, err := c.create(ctx, name, key, v, labels)
		if err != nil {
			return "", false, err
		}
		if !conflict {
			return v, true, nil
		}
		// Another replica created the Secret between the read and the create: read its value.
	}
	return "", false, fmt.Errorf("secret %s/%s: created concurrently but cannot be read", c.Namespace, name)
}

func (c *Client) read(ctx context.Context, name, key string) (string, bool, error) {
	resp, err := c.do(ctx, http.MethodGet, "/"+url.PathEscape(name), nil)
	if err != nil {
		return "", false, err
	}
	defer func() { _ = resp.Body.Close() }()
	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusNotFound:
		return "", false, nil
	default:
		return "", false, apiError(resp, "read", c.Namespace, name)
	}
	var s secret
	if err := json.NewDecoder(resp.Body).Decode(&s); err != nil {
		return "", false, fmt.Errorf("secret %s/%s: %w", c.Namespace, name, err)
	}
	v, ok := s.Data[key]
	if !ok {
		return "", false, fmt.Errorf("secret %s/%s exists but has no key %q", c.Namespace, name, key)
	}
	if len(bytes.TrimSpace(v)) < minKeyLength {
		return "", false, fmt.Errorf("secret %s/%s: key %q is shorter than %d characters", c.Namespace, name, key, minKeyLength)
	}
	return string(bytes.TrimSpace(v)), true, nil
}

func (c *Client) create(ctx context.Context, name, key, value string, labels map[string]string) (conflict bool, err error) {
	l := map[string]string{"app.kubernetes.io/created-by": createdByLabel}
	for k, v := range labels {
		l[k] = v
	}
	body, _ := json.Marshal(secret{
		APIVersion: "v1", Kind: "Secret", Type: "Opaque",
		Metadata: secretMeta{Name: name, Labels: l},
		Data:     map[string][]byte{key: []byte(value)},
	})
	resp, err := c.do(ctx, http.MethodPost, "", body)
	if err != nil {
		return false, err
	}
	defer func() { _ = resp.Body.Close() }()
	switch resp.StatusCode {
	case http.StatusCreated, http.StatusOK:
		return false, nil
	case http.StatusConflict:
		return true, nil
	default:
		return false, apiError(resp, "create", c.Namespace, name)
	}
}

func (c *Client) do(ctx context.Context, method, suffix string, body []byte) (*http.Response, error) {
	u := c.Base.JoinPath("/api/v1/namespaces", c.Namespace, "secrets").String() + suffix
	req, err := http.NewRequestWithContext(ctx, method, u, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+c.Token)
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	return c.HTTP.Do(req)
}

func apiError(resp *http.Response, op, ns, name string) error {
	msg, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
	return fmt.Errorf("%s secret %s/%s: HTTP %d: %s", op, ns, name, resp.StatusCode, strings.TrimSpace(string(msg)))
}

func randomKey() (string, error) {
	b := make([]byte, keyLength)
	limit := big.NewInt(int64(len(keyAlphabet)))
	for i := range b {
		n, err := rand.Int(rand.Reader, limit)
		if err != nil {
			return "", err
		}
		b[i] = keyAlphabet[n.Int64()]
	}
	return string(b), nil
}
