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
	"time"
)

func main() {
	fmt.Println("================================")
	fmt.Println("       PQC CERTIFICATE AUTHORITY")
	fmt.Println("       ML-DSA-65 / FIPS 204")
	fmt.Println("================================")

	if len(os.Args) < 2 {
		fmt.Println("Commands:")
		fmt.Println("  init-root")
		fmt.Println("  prepare-intermediate")
		fmt.Println("  sign-intermediate CSR.pem")
		fmt.Println("  issue NAME")
		fmt.Println("  info")
		return
	}

	switch os.Args[1] {
	case "issue":
		if len(os.Args) < 3 {
			fmt.Println("Usage: pqcca issue NAME")
			return
		}
		check(issueCertificate(os.Args[2]))
	case "init-root":
		initRoot()
	case "prepare-intermediate":
		check(prepareIntermediate())
	case "sign-intermediate":
		if len(os.Args) != 3 {
			fmt.Println("Usage: pqcca sign-intermediate CSR.pem")
			return
		}
		check(signIntermediate(os.Args[2]))
	case "info":
		fmt.Println("PQC-CA laboratory is ready.")
		fmt.Println("Algorithm: ML-DSA-65")
		fmt.Println("Certificate: X.509")
	default:
		fmt.Println("Unknown command")
	}
}

func initRoot() {
	if _, err := os.Stat("root-key.pem"); err == nil {
		fmt.Println("Root key already exists. Refusing to overwrite.")
		return
	}

	fmt.Println("[1] Generating ML-DSA-65 key...")

	key, err := mldsa.GenerateKey(mldsa.MLDSA65())
	check(err)

	fmt.Println("[2] Creating root certificate...")

	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 128))
	check(err)

	template := &x509.Certificate{
		SerialNumber: serial,
		Subject:      pkixName(),
		NotBefore:    time.Now().Add(-5 * time.Minute),
		NotAfter:     time.Now().AddDate(10, 0, 0),
		KeyUsage: x509.KeyUsageCertSign |
			x509.KeyUsageCRLSign |
			x509.KeyUsageDigitalSignature,
		BasicConstraintsValid: true,
		IsCA:                  true,
		MaxPathLen:            1,
	}

	der, err := x509.CreateCertificate(
		rand.Reader, template, template,
		key.Public(), key,
	)
	check(err)

	keyDER, err := x509.MarshalPKCS8PrivateKey(key)
	check(err)

	err = os.WriteFile("root-key.pem", pem.EncodeToMemory(
		&pem.Block{Type: "PRIVATE KEY", Bytes: keyDER},
	), 0600)
	check(err)

	err = os.WriteFile("root-cert.pem", pem.EncodeToMemory(
		&pem.Block{Type: "CERTIFICATE", Bytes: der},
	), 0644)
	check(err)

	fmt.Println("[3] Root CA created successfully!")
	fmt.Println("Algorithm: ML-DSA-65")
	fmt.Println("Certificate: root-cert.pem")
	fmt.Println("Private key: root-key.pem")
	fmt.Println("IMPORTANT: Keep the private key secret.")
}

func pkixName() pkix.Name {
	return pkix.Name{
		CommonName:   "PQC-CA Root Authority",
		Organization: []string{"PQC Certificate Laboratory"},
		Country:      []string{"DE"},
	}
}

func check(err error) {
	if err != nil {
		fmt.Println("ERROR:", err)
		os.Exit(1)
	}
}
