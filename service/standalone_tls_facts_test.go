//go:build !minimal

package service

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

func TestTLSKeyPairServerNameFactsComeFromCertificate(t *testing.T) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	template := &x509.Certificate{
		SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "decoy.example"},
		DNSNames: []string{"decoy.example"}, NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour),
		KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	keyDER, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	certFile, keyFile := filepath.Join(dir, "cert.pem"), filepath.Join(dir, "key.pem")
	if err := os.WriteFile(certFile, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(keyFile, pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: keyDER}), 0o600); err != nil {
		t.Fatal(err)
	}
	pair, revision, err := loadRuntimeTLSMaterial(certFile, keyFile)
	if err != nil || revision == "" {
		t.Fatalf("load installed TLS material: revision=%q err=%v", revision, err)
	}
	if !tlsCertificateAcceptsServerName(&pair, "decoy.example") {
		t.Fatal("certificate DNS name was not accepted")
	}
	if tlsCertificateAcceptsServerName(&pair, "other.example") || tlsCertificateAcceptsServerName(&pair, "") {
		t.Fatal("unverified TLS server name was accepted")
	}
	if _, _, err := loadRuntimeTLSMaterial(certFile, filepath.Join(dir, "missing.key")); err == nil {
		t.Fatal("invalid key pair was accepted")
	}
}
