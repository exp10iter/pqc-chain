package main

import (
	"crypto/x509"
	"encoding/pem"
	"fmt"
	"os"
)

func main() {
	data, err := os.ReadFile("validator.csr.pem")
	if err != nil {
		panic(err)
	}

	block, _ := pem.Decode(data)
	if block == nil || block.Type != "CERTIFICATE REQUEST" {
		panic("Invalid CSR PEM")
	}

	csr, err := x509.ParseCertificateRequest(block.Bytes)
	if err != nil {
		panic(err)
	}

	if err := csr.CheckSignature(); err != nil {
		panic(err)
	}

	fmt.Println("CSR SIGNATURE VALID")
	fmt.Println("Subject:", csr.Subject.String())
	fmt.Println("Public key algorithm:", csr.PublicKeyAlgorithm)
	fmt.Println("Signature algorithm:", csr.SignatureAlgorithm)
}
