package main

import (
	"bytes"
	"crypto"
	"crypto/mldsa"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"fmt"
	"math/big"
	"os"
	"strings"
	"time"
)

const (
	intermediateKeyFile  = "intermediate-key.pem"
	intermediateCSRFile  = "intermediate.csr.pem"
	intermediateCertFile = "intermediate-cert.pem"
)

func writeNewFile(path string, data []byte, mode os.FileMode) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
	if err != nil {
		return err
	}
	defer f.Close()
	if _, err := f.Write(data); err != nil {
		_ = os.Remove(path)
		return err
	}
	return f.Sync()
}

// prepareIntermediate runs on the online CA host.
// The private key never leaves that host.
func prepareIntermediate() error {
	for _, p := range []string{intermediateKeyFile, intermediateCSRFile} {
		if _, err := os.Stat(p); err == nil {
			return fmt.Errorf("%s already exists; refusing to overwrite", p)
		}
	}

	key, err := mldsa.GenerateKey(mldsa.MLDSA65())
	if err != nil {
		return err
	}

	template := &x509.CertificateRequest{
		Subject: pkix.Name{
			CommonName:   "PQC Infrastructure Intermediate CA",
			Organization: []string{"PQC Infrastructure"},
			Country:      []string{"DE"},
		},
	}

	csrDER, err := x509.CreateCertificateRequest(rand.Reader, template, key)
	if err != nil {
		return fmt.Errorf("create intermediate CSR: %w", err)
	}
	keyDER, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		return err
	}

	if err := writeNewFile(intermediateKeyFile, pem.EncodeToMemory(&pem.Block{
		Type: "PRIVATE KEY", Bytes: keyDER,
	}), 0600); err != nil {
		return err
	}
	if err := writeNewFile(intermediateCSRFile, pem.EncodeToMemory(&pem.Block{
		Type: "CERTIFICATE REQUEST", Bytes: csrDER,
	}), 0644); err != nil {
		_ = os.Remove(intermediateKeyFile)
		return err
	}

	fmt.Println("INTERMEDIATE CSR CREATED")
	fmt.Println("CSR:", intermediateCSRFile)
	fmt.Println("Private key:", intermediateKeyFile)
	fmt.Println("Transfer only the CSR to the offline Root CA.")
	return nil
}

// signIntermediate runs only on the offline Root CA machine.
func signIntermediate(csrPath string) error {
	csrPEM, err := os.ReadFile(csrPath)
	if err != nil {
		return err
	}
	csrBlock, _ := pem.Decode(csrPEM)
	if csrBlock == nil || csrBlock.Type != "CERTIFICATE REQUEST" {
		return fmt.Errorf("invalid CSR PEM")
	}
	csr, err := x509.ParseCertificateRequest(csrBlock.Bytes)
	if err != nil {
		return err
	}
	if err := csr.CheckSignature(); err != nil {
		return fmt.Errorf("CSR signature invalid: %w", err)
	}
	if !strings.Contains(strings.ToLower(fmt.Sprintf("%T", csr.PublicKey)), "mldsa") {
		return fmt.Errorf("CSR public key is not ML-DSA: %T", csr.PublicKey)
	}

	rootCert, rootKey, err := loadRootSigner()
	if err != nil {
		return err
	}

	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 159))
	if err != nil {
		return err
	}

	template := &x509.Certificate{
		SerialNumber:          serial,
		Subject:               csr.Subject,
		NotBefore:             time.Now().Add(-5 * time.Minute),
		NotAfter:              time.Now().AddDate(5, 0, 0),
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageCRLSign | x509.KeyUsageDigitalSignature,
		BasicConstraintsValid: true,
		IsCA:                  true,
		MaxPathLen:            0,
		MaxPathLenZero:        true,
	}

	der, err := x509.CreateCertificate(rand.Reader, template, rootCert, csr.PublicKey, rootKey)
	if err != nil {
		return fmt.Errorf("sign intermediate certificate: %w", err)
	}
	issued, err := x509.ParseCertificate(der)
	if err != nil {
		return err
	}
	roots := x509.NewCertPool()
	roots.AddCert(rootCert)
	if _, err := issued.Verify(x509.VerifyOptions{Roots: roots, KeyUsages: []x509.ExtKeyUsage{x509.ExtKeyUsageAny}}); err != nil {
		return fmt.Errorf("issued intermediate failed verification: %w", err)
	}

	out := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	if err := writeNewFile(intermediateCertFile, out, 0644); err != nil {
		return err
	}
	fmt.Println("INTERMEDIATE CERTIFICATE SIGNED")
	fmt.Println("Certificate:", intermediateCertFile)
	fmt.Println("Serial:", serial.Text(16))
	fmt.Println("Transfer the certificate to the online CA host.")
	return nil
}

func loadRootSigner() (*x509.Certificate, crypto.Signer, error) {
	certPEM, err := os.ReadFile("root-cert.pem")
	if err != nil {
		return nil, nil, err
	}
	cb, _ := pem.Decode(certPEM)
	if cb == nil || cb.Type != "CERTIFICATE" {
		return nil, nil, fmt.Errorf("invalid root certificate PEM")
	}
	cert, err := x509.ParseCertificate(cb.Bytes)
	if err != nil {
		return nil, nil, err
	}
	if !cert.IsCA || !cert.BasicConstraintsValid {
		return nil, nil, fmt.Errorf("root certificate is not a valid CA")
	}
	if err := cert.CheckSignatureFrom(cert); err != nil {
		return nil, nil, fmt.Errorf("root is not self-signed: %w", err)
	}

	keyPEM, err := os.ReadFile("root-key.pem")
	if err != nil {
		return nil, nil, err
	}
	kb, _ := pem.Decode(keyPEM)
	if kb == nil || kb.Type != "PRIVATE KEY" {
		return nil, nil, fmt.Errorf("invalid root private key PEM")
	}
	parsed, err := x509.ParsePKCS8PrivateKey(kb.Bytes)
	if err != nil {
		return nil, nil, err
	}
	signer, ok := parsed.(crypto.Signer)
	if !ok {
		return nil, nil, fmt.Errorf("root key does not implement crypto.Signer")
	}

	certPub, err := x509.MarshalPKIXPublicKey(cert.PublicKey)
	if err != nil {
		return nil, nil, err
	}
	keyPub, err := x509.MarshalPKIXPublicKey(signer.Public())
	if err != nil {
		return nil, nil, err
	}
	if !bytes.Equal(certPub, keyPub) {
		return nil, nil, fmt.Errorf("root private key does not match root certificate")
	}
	return cert, signer, nil
}

func loadIntermediateSigner() (*x509.Certificate, crypto.Signer, error) {
	certPEM, err := os.ReadFile(intermediateCertFile)
	if err != nil {
		return nil, nil, fmt.Errorf("load intermediate certificate: %w", err)
	}
	cb, _ := pem.Decode(certPEM)
	if cb == nil || cb.Type != "CERTIFICATE" {
		return nil, nil, fmt.Errorf("invalid intermediate certificate PEM")
	}
	cert, err := x509.ParseCertificate(cb.Bytes)
	if err != nil {
		return nil, nil, err
	}
	if !cert.IsCA || !cert.BasicConstraintsValid || cert.MaxPathLen != 0 {
		return nil, nil, fmt.Errorf("intermediate CA constraints invalid")
	}

	keyPEM, err := os.ReadFile(intermediateKeyFile)
	if err != nil {
		return nil, nil, fmt.Errorf("load intermediate private key: %w", err)
	}
	kb, _ := pem.Decode(keyPEM)
	if kb == nil || kb.Type != "PRIVATE KEY" {
		return nil, nil, fmt.Errorf("invalid intermediate private key PEM")
	}
	parsed, err := x509.ParsePKCS8PrivateKey(kb.Bytes)
	if err != nil {
		return nil, nil, err
	}
	signer, ok := parsed.(crypto.Signer)
	if !ok {
		return nil, nil, fmt.Errorf("intermediate key does not implement crypto.Signer")
	}

	certPub, err := x509.MarshalPKIXPublicKey(cert.PublicKey)
	if err != nil {
		return nil, nil, err
	}
	keyPub, err := x509.MarshalPKIXPublicKey(signer.Public())
	if err != nil {
		return nil, nil, err
	}
	if !bytes.Equal(certPub, keyPub) {
		return nil, nil, fmt.Errorf("intermediate private key does not match certificate")
	}

	rootPEM, err := os.ReadFile("root-cert.pem")
	if err != nil {
		return nil, nil, err
	}
	rb, _ := pem.Decode(rootPEM)
	if rb == nil || rb.Type != "CERTIFICATE" {
		return nil, nil, fmt.Errorf("invalid root certificate PEM")
	}
	root, err := x509.ParseCertificate(rb.Bytes)
	if err != nil {
		return nil, nil, err
	}
	roots := x509.NewCertPool()
	roots.AddCert(root)
	if _, err := cert.Verify(x509.VerifyOptions{Roots: roots, KeyUsages: []x509.ExtKeyUsage{x509.ExtKeyUsageAny}}); err != nil {
		return nil, nil, fmt.Errorf("intermediate trust verification failed: %w", err)
	}
	return cert, signer, nil
}
