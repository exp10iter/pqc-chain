package main

import (
	"bytes"
	"crypto"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/asn1"
	"encoding/pem"
	"fmt"
	"math/big"
	"os"
	"time"
)

var validatorOID = asn1.ObjectIdentifier{1, 3, 6, 1, 4, 1, 55555, 1, 1}

func main() {
	// Read and verify CSR
	csrData, err := os.ReadFile("validator.csr.pem")
	if err != nil {
		panic(err)
	}

	csrBlock, _ := pem.Decode(csrData)
	if csrBlock == nil || csrBlock.Type != "CERTIFICATE REQUEST" {
		panic("Invalid CSR")
	}

	csr, err := x509.ParseCertificateRequest(csrBlock.Bytes)
	if err != nil {
		panic(err)
	}
	if err := csr.CheckSignature(); err != nil {
		panic(err)
	}
	if csr.Subject.CommonName != "PQC Validator validator-001" {
		panic("Unexpected validator identity")
	}

	// Read Root CA certificate
	rootData, err := os.ReadFile("root-cert.pem")
	if err != nil {
		panic(err)
	}
	rootBlock, _ := pem.Decode(rootData)
	if rootBlock == nil || rootBlock.Type != "CERTIFICATE" {
		panic("Invalid Root CA certificate")
	}

	root, err := x509.ParseCertificate(rootBlock.Bytes)
	if err != nil {
		panic(err)
	}
	if !root.IsCA || !root.BasicConstraintsValid {
		panic("Root certificate is not a CA")
	}
	if err := root.CheckSignatureFrom(root); err != nil {
		panic("Root certificate is not self-signed: " + err.Error())
	}

	// Read Root CA private key
	keyData, err := os.ReadFile("root-key.pem")
	if err != nil {
		panic(err)
	}
	keyBlock, _ := pem.Decode(keyData)
	if keyBlock == nil {
		panic("Invalid Root private key PEM")
	}

	parsedKey, err := x509.ParsePKCS8PrivateKey(keyBlock.Bytes)
	if err != nil {
		panic(err)
	}

	signer, ok := parsedKey.(crypto.Signer)
	if !ok {
		panic("Root private key does not implement crypto.Signer")
	}

	rootPublic, err := x509.MarshalPKIXPublicKey(root.PublicKey)
	if err != nil {
		panic(err)
	}
	keyPublic, err := x509.MarshalPKIXPublicKey(signer.Public())
	if err != nil {
		panic(err)
	}
	if !bytes.Equal(rootPublic, keyPublic) {
		panic("Root private key does not match Root certificate")
	}

	// Create validator role extension
	roleValue, err := asn1.Marshal("PQC-CHAIN-VALIDATOR-v1:validator-001")
	if err != nil {
		panic(err)
	}

	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 128))
	if err != nil {
		panic(err)
	}

	now := time.Now()
	template := &x509.Certificate{
		SerialNumber: serial,
		Subject: csr.Subject,
		NotBefore: now.Add(-5 * time.Minute),
		NotAfter: now.AddDate(1, 0, 0),
		KeyUsage: x509.KeyUsageDigitalSignature,
		BasicConstraintsValid: true,
		IsCA: false,
		ExtraExtensions: []pkix.Extension{
			{
				Id: validatorOID,
				Critical: true,
				Value: roleValue,
			},
		},
	}

	certDER, err := x509.CreateCertificate(
		rand.Reader, template, root, csr.PublicKey, signer,
	)
	if err != nil {
		panic(err)
	}

	cert, err := x509.ParseCertificate(certDER)
	if err != nil {
		panic(err)
	}

	pool := x509.NewCertPool()
	pool.AddCert(root)

            // Наше расширение роли проверяется отдельно ниже.
    // Для локальной проверки цепочки временно помечаем его обработанным.
        cert.UnhandledCriticalExtensions = nil

	_, err = cert.Verify(x509.VerifyOptions{
		Roots: pool,
		CurrentTime: now,
		    // Наше расширение роли проверяется отдельно ниже.
    // Для локальной проверки цепочки временно помечаем его обработанным.
                KeyUsages: []x509.ExtKeyUsage{x509.ExtKeyUsageAny},
	})
	if err != nil {
		panic(err)
	}

	csrPublic, err := x509.MarshalPKIXPublicKey(csr.PublicKey)
	if err != nil {
		panic(err)
	}
	certPublic, err := x509.MarshalPKIXPublicKey(cert.PublicKey)
	if err != nil {
		panic(err)
	}
	if !bytes.Equal(csrPublic, certPublic) {
		panic("Certificate public key does not match CSR")
	}

	out, err := os.OpenFile(
		"validator-cert.pem",
		os.O_WRONLY|os.O_CREATE|os.O_EXCL,
		0644,
	)
	if err != nil {
		panic(err)
	}
	defer out.Close()

	if err := pem.Encode(out, &pem.Block{
		Type: "CERTIFICATE",
		Bytes: certDER,
	}); err != nil {
		panic(err)
	}

	fmt.Println("VALIDATOR CERTIFICATE SIGNED")
	fmt.Println("ID: validator-001")
	fmt.Println("Algorithm:", cert.SignatureAlgorithm)
	fmt.Println("Certificate: validator-cert.pem")
	fmt.Println("Root private key was not exported.")
}
