package main

import (
	"bytes"
	"crypto/mldsa"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"fmt"
	"os"
)

func main() {
	seed, err := os.ReadFile("node.key")
	if err != nil {
		panic(err)
	}

	key, err := mldsa.NewPrivateKey(mldsa.MLDSA65(), seed)
	if err != nil {
		panic(err)
	}

	pub, err := os.ReadFile("node-new.pub")
	if err != nil {
		panic(err)
	}

	if !bytes.Equal(key.PublicKey().Bytes(), pub) {
		panic("validator public key mismatch")
	}

	template := &x509.CertificateRequest{
		Subject: pkix.Name{
			CommonName:   "PQC Validator validator-001",
			Organization: []string{"PQC Infrastructure"},
			Country:      []string{"DE"},
		},
	}

	der, err := x509.CreateCertificateRequest(
		rand.Reader, template, key,
	)
	if err != nil {
		panic(err)
	}

	csr := pem.EncodeToMemory(&pem.Block{
		Type:  "CERTIFICATE REQUEST",
		Bytes: der,
	})

	f, err := os.OpenFile(
		"validator.csr.pem",
		os.O_WRONLY|os.O_CREATE|os.O_EXCL,
		0644,
	)
	if err != nil {
		panic(err)
	}
	defer f.Close()

	if _, err := f.Write(csr); err != nil {
		panic(err)
	}

	fmt.Println("VALIDATOR CSR CREATED")
	fmt.Println("ID: validator-001")
	fmt.Println("Algorithm: ML-DSA-65")
	fmt.Println("File: validator.csr.pem")
	fmt.Println("Private key remains on this host.")
}
