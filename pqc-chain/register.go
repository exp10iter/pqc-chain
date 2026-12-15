package main

import (
	"crypto/sha256"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"os"
)

type CertificateEvent struct {
	Type               string `json:"type"`
	Version            int    `json:"version"`
	CertificateSHA256  string `json:"certificate_sha256"`
	IssuerSHA256       string `json:"issuer_sha256"`
	RootSHA256         string `json:"root_sha256"`
	SignatureAlgorithm string `json:"signature_algorithm"`
}

func readCertificate(path string) (*x509.Certificate, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	block, _ := pem.Decode(data)
	if block == nil || block.Type != "CERTIFICATE" {
		return nil, fmt.Errorf("invalid certificate PEM: %s", path)
	}
	return x509.ParseCertificate(block.Bytes)
}

// registerCertificate verifies the leaf -> intermediate -> root chain before
// recording the leaf certificate fingerprint in the ledger.
func registerCertificate(certPath, intermediatePath, rootPath string) error {
	cert, err := readCertificate(certPath)
	if err != nil {
		return err
	}
	intermediate, err := readCertificate(intermediatePath)
	if err != nil {
		return err
	}
	root, err := readCertificate(rootPath)
	if err != nil {
		return err
	}

	if !root.IsCA || !root.BasicConstraintsValid {
		return fmt.Errorf("invalid root CA constraints")
	}
	if err := root.CheckSignatureFrom(root); err != nil {
		return fmt.Errorf("root is not self-signed: %w", err)
	}
	if !intermediate.IsCA || !intermediate.BasicConstraintsValid || intermediate.MaxPathLen != 0 {
		return fmt.Errorf("invalid intermediate CA constraints")
	}
	if err := intermediate.CheckSignatureFrom(root); err != nil {
		return fmt.Errorf("intermediate is not signed by supplied root: %w", err)
	}
	if cert.IsCA {
		return fmt.Errorf("CA certificates cannot be registered as client certificates")
	}

	roots := x509.NewCertPool()
	roots.AddCert(root)
	intermediates := x509.NewCertPool()
	intermediates.AddCert(intermediate)

	if _, err := cert.Verify(x509.VerifyOptions{
		Roots:         roots,
		Intermediates: intermediates,
		KeyUsages:     []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth},
	}); err != nil {
		return fmt.Errorf("certificate verification failed: %w", err)
	}

	certHash := sha256.Sum256(cert.Raw)
	issuerHash := sha256.Sum256(intermediate.Raw)
	rootHash := sha256.Sum256(root.Raw)

	event := CertificateEvent{
		Type:               "CERTIFICATE_ISSUED",
		Version:            2,
		CertificateSHA256:  hex.EncodeToString(certHash[:]),
		IssuerSHA256:       hex.EncodeToString(issuerHash[:]),
		RootSHA256:         hex.EncodeToString(rootHash[:]),
		SignatureAlgorithm: cert.SignatureAlgorithm.String(),
	}
	eventData, err := json.Marshal(event)
	if err != nil {
		return err
	}
	if err := addBlock(string(eventData)); err != nil {
		return err
	}

	fmt.Println("CERTIFICATE REGISTERED")
	fmt.Println("Fingerprint:", event.CertificateSHA256)
	fmt.Println("Intermediate:", event.IssuerSHA256)
	fmt.Println("Root:", event.RootSHA256)
	return nil
}
