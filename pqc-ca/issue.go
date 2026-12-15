package main

import (
	"crypto/mldsa"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"fmt"
	"math/big"
	"os"
	"path/filepath"
	"time"
)

func issueCertificate(name string) error {
	if name == "" {
		return fmt.Errorf("certificate subject name is required")
	}
	issuerCert, issuerKey, err := loadIntermediateSigner()
	if err != nil {
		return err
	}

	clientKey, err := mldsa.GenerateKey(mldsa.MLDSA65())
	if err != nil {
		return err
	}
	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 159))
	if err != nil {
		return err
	}

	template := &x509.Certificate{
		SerialNumber: serial,
		Subject: pkix.Name{
			CommonName:   name,
			Organization: []string{"PQC Infrastructure"},
		},
		NotBefore:             time.Now().Add(-5 * time.Minute),
		NotAfter:              time.Now().AddDate(1, 0, 0),
		KeyUsage:              x509.KeyUsageDigitalSignature,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth},
		BasicConstraintsValid: true,
		IsCA:                  false,
	}

	certDER, err := x509.CreateCertificate(rand.Reader, template, issuerCert, clientKey.Public(), issuerKey)
	if err != nil {
		return fmt.Errorf("create client certificate: %w", err)
	}
	clientKeyDER, err := x509.MarshalPKCS8PrivateKey(clientKey)
	if err != nil {
		return err
	}
	if err := os.MkdirAll("certs", 0700); err != nil {
		return err
	}
	base := filepath.Join("certs", "cert-"+serial.Text(16))
	if err := writeNewFile(base+".pem", pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: certDER}), 0644); err != nil {
		return err
	}
	if err := writeNewFile(base+"-key.pem", pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: clientKeyDER}), 0600); err != nil {
		_ = os.Remove(base + ".pem")
		return err
	}

	fmt.Println("CERTIFICATE ISSUED")
	fmt.Println("Serial:", serial.Text(16))
	fmt.Println("Certificate:", base+".pem")
	fmt.Println("Private key:", base+"-key.pem")
	fmt.Println("Issuer: PQC Infrastructure Intermediate CA")
	return nil
}
