package main

import (
	"bytes"
	"crypto/mldsa"
	"crypto/x509"
	"encoding/asn1"
	"encoding/pem"
	"fmt"
	"os"
	"time"
)

var roleOID = asn1.ObjectIdentifier{1, 3, 6, 1, 4, 1, 55555, 1, 1}

func readCert(path string) *x509.Certificate {
	data, err := os.ReadFile(path)
	if err != nil {
		panic(err)
	}
	block, _ := pem.Decode(data)
	if block == nil || block.Type != "CERTIFICATE" {
		panic("Invalid certificate PEM: " + path)
	}
	cert, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		panic(err)
	}
	return cert
}

func main() {
	root := readCert("root-cert.pem")
	cert := readCert("validator-cert.pem")

	if !root.IsCA || !root.BasicConstraintsValid {
		panic("Root is not a valid CA")
	}
	if err := root.CheckSignatureFrom(root); err != nil {
		panic("Root self-signature invalid: " + err.Error())
	}

	if cert.IsCA {
		panic("Validator certificate must not be a CA")
	}
	if cert.Subject.CommonName != "PQC Validator validator-001" {
		panic("Unexpected validator identity")
	}
	if cert.KeyUsage&x509.KeyUsageDigitalSignature == 0 {
		panic("DigitalSignature usage missing")
	}

	now := time.Now()
	if now.Before(cert.NotBefore) || now.After(cert.NotAfter) {
		panic("Validator certificate is not currently valid")
	}

	if err := cert.CheckSignatureFrom(root); err != nil {
		panic("Root signature invalid: " + err.Error())
	}

	foundRole := false
	for _, ext := range cert.Extensions {
		if ext.Id.Equal(roleOID) {
			if !ext.Critical {
				panic("Validator role extension is not critical")
			}
			var role string
			rest, err := asn1.Unmarshal(ext.Value, &role)
			if err != nil || len(rest) != 0 {
				panic("Invalid validator role extension")
			}
			if role != "PQC-CHAIN-VALIDATOR-v1:validator-001" {
				panic("Unexpected validator role")
			}
			foundRole = true
		}
	}
	if !foundRole {
		panic("Validator role extension missing")
	}

	seed, err := os.ReadFile("node.key")
	if err != nil {
		panic(err)
	}
	key, err := mldsa.NewPrivateKey(mldsa.MLDSA65(), seed)
	if err != nil {
		panic(err)
	}

	localPub, err := x509.MarshalPKIXPublicKey(key.PublicKey())
	if err != nil {
		panic(err)
	}
	certPub, err := x509.MarshalPKIXPublicKey(cert.PublicKey)
	if err != nil {
		panic(err)
	}
	if !bytes.Equal(localPub, certPub) {
		panic("Certificate public key does not match node.key")
	}

	fmt.Println("VALIDATOR AUTHORIZATION VERIFIED")
	fmt.Println("ID: validator-001")
	fmt.Println("Algorithm: ML-DSA-65")
	fmt.Println("Root signature: VALID")
	fmt.Println("Role extension: VALID")
	fmt.Println("Local key match: VALID")
}
