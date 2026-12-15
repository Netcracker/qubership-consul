package main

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
	"testing"
	"time"
)

func testCA(t *testing.T, cn string) []byte {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: cn},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(time.Hour),
		IsCA:                  true,
		BasicConstraintsValid: true,
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	return der
}

func pemOf(der []byte) []byte {
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
}

func write(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestCACertificates_DirectoryWithAnyKeyNames(t *testing.T) {
	dir := t.TempDir()
	// Two PEM certificates in one file, one DER certificate, a private key and a hidden entry of a Secret volume.
	write(t, filepath.Join(dir, "secret-cert-00.cer"), append(pemOf(testCA(t, "a")), pemOf(testCA(t, "b"))...))
	write(t, filepath.Join(dir, "secret-cert-01.cer"), testCA(t, "c"))
	write(t, filepath.Join(dir, "tls.key"), pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: []byte{1}}))
	if err := os.Mkdir(filepath.Join(dir, "..data"), 0o700); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(dir, "..data", "x.crt"), pemOf(testCA(t, "hidden")))

	certs, skipped, err := caCertificates(dir)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]bool{}
	for _, c := range certs {
		got[c.Subject.CommonName] = true
	}
	if len(certs) != 3 || !got["a"] || !got["b"] || !got["c"] {
		t.Errorf("unexpected certificates %v", subjects(certs))
	}
	if len(skipped) != 1 || filepath.Base(skipped[0]) != "tls.key" {
		t.Errorf("unexpected skipped files %v", skipped)
	}
}

func TestCACertificates_SingleFile(t *testing.T) {
	f := filepath.Join(t.TempDir(), "ca.crt")
	write(t, f, pemOf(testCA(t, "a")))
	certs, _, err := caCertificates(f)
	if err != nil || len(certs) != 1 {
		t.Fatalf("certs %d, err %v", len(certs), err)
	}
}

func TestCACertificates_EmptyDirectory(t *testing.T) {
	certs, skipped, err := caCertificates(t.TempDir())
	if err != nil || len(certs) != 0 || len(skipped) != 0 {
		t.Fatalf("certs %d, skipped %v, err %v", len(certs), skipped, err)
	}
}

func TestCACertificates_Missing(t *testing.T) {
	if _, _, err := caCertificates(filepath.Join(t.TempDir(), "none")); !os.IsNotExist(err) {
		t.Fatalf("expected not exist, got %v", err)
	}
}
