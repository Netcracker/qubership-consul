package main

import (
	"bytes"
	"crypto/x509"
	"encoding/pem"
	"os"
	"path/filepath"
	"strings"
)

// caCertificates reads the CA certificates from a file or from every file of a directory, for example a mounted
// Secret whose key names are not known in advance. A file may hold several PEM certificates or one DER certificate.
// Files without certificates (keys, other data) are returned in skipped. Hidden entries of a Secret volume
// (..data and the timestamped directory) are ignored.
func caCertificates(path string) (certs []*x509.Certificate, skipped []string, err error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, nil, err
	}
	files := []string{path}
	if info.IsDir() {
		entries, err := os.ReadDir(path)
		if err != nil {
			return nil, nil, err
		}
		files = files[:0]
		for _, e := range entries {
			if strings.HasPrefix(e.Name(), ".") {
				continue
			}
			p := filepath.Join(path, e.Name())
			// The keys of a Secret volume are symlinks: Stat follows them.
			if st, err := os.Stat(p); err != nil || st.IsDir() {
				continue
			}
			files = append(files, p)
		}
	}
	for _, f := range files {
		data, err := os.ReadFile(f)
		if err != nil {
			return nil, nil, err
		}
		c := parseCertificates(data)
		if len(c) == 0 {
			skipped = append(skipped, f)
			continue
		}
		certs = append(certs, c...)
	}
	return certs, skipped, nil
}

// parseCertificates returns the certificates of PEM data, or of DER data when there is no PEM block.
func parseCertificates(data []byte) []*x509.Certificate {
	if !bytes.Contains(data, []byte("-----BEGIN")) {
		certs, err := x509.ParseCertificates(data)
		if err != nil {
			return nil
		}
		return certs
	}
	var certs []*x509.Certificate
	for rest := data; ; {
		var block *pem.Block
		block, rest = pem.Decode(rest)
		if block == nil {
			return certs
		}
		if block.Type != "CERTIFICATE" {
			continue
		}
		if c, err := x509.ParseCertificate(block.Bytes); err == nil {
			certs = append(certs, c)
		}
	}
}

// certPool returns the system trust store with the certificates added.
func certPool(certs []*x509.Certificate) *x509.CertPool {
	pool, err := x509.SystemCertPool()
	if err != nil || pool == nil {
		pool = x509.NewCertPool()
	}
	for _, c := range certs {
		pool.AddCert(c)
	}
	return pool
}

func subjects(certs []*x509.Certificate) []string {
	s := make([]string, 0, len(certs))
	for _, c := range certs {
		s = append(s, c.Subject.String())
	}
	return s
}
