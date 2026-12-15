package main

import (
	"bytes"
	"crypto/mldsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/asn1"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"os"
	"time"
)

var validatorRoleOID = asn1.ObjectIdentifier{
	1, 3, 6, 1, 4, 1, 55555, 1, 1,
}

const validatorEventType = "VALIDATOR_AUTHORIZED"

type ValidatorAuthorization struct {
	Type        string `json:"type"`
	Version     int    `json:"version"`
	ValidatorID string `json:"validator_id"`
	Algorithm   string `json:"algorithm"`
	Certificate []byte `json:"certificate_der"`
	RootSHA256  string `json:"root_sha256"`
}

func parseCertificate(data []byte) (*x509.Certificate, error) {
	block, _ := pem.Decode(data)
	if block == nil || block.Type != "CERTIFICATE" {
		return nil, fmt.Errorf("invalid certificate PEM")
	}
	return x509.ParseCertificate(block.Bytes)
}

func validateValidatorCertificate(
	certDER []byte,
	rootPath string,
) (*x509.Certificate, error) {

	cert, err := x509.ParseCertificate(certDER)
	if err != nil {
		return nil, err
	}

	rootData, err := os.ReadFile(rootPath)
	if err != nil {
		return nil, err
	}

	root, err := parseCertificate(rootData)
	if err != nil {
		return nil, err
	}

	if !root.IsCA || !root.BasicConstraintsValid {
		return nil, fmt.Errorf("invalid Root CA constraints")
	}

	if err := root.CheckSignatureFrom(root); err != nil {
		return nil, fmt.Errorf("invalid Root CA self-signature: %w", err)
	}

	if cert.IsCA {
		return nil, fmt.Errorf("validator certificate must not be a CA")
	}

	if cert.Subject.CommonName != "PQC Validator validator-001" {
		return nil, fmt.Errorf("unexpected validator identity")
	}

	if cert.KeyUsage&x509.KeyUsageDigitalSignature == 0 {
		return nil, fmt.Errorf("digital signature usage missing")
	}

	now := time.Now()
	if now.Before(cert.NotBefore) || now.After(cert.NotAfter) {
		return nil, fmt.Errorf("validator certificate expired or not yet valid")
	}

	if err := cert.CheckSignatureFrom(root); err != nil {
		return nil, fmt.Errorf("Root signature invalid: %w", err)
	}

	found := false

	for _, ext := range cert.Extensions {
		if !ext.Id.Equal(validatorRoleOID) {
			continue
		}

		if !ext.Critical {
			return nil, fmt.Errorf("validator role extension must be critical")
		}

		var role string
		rest, err := asn1.Unmarshal(ext.Value, &role)
		if err != nil || len(rest) != 0 {
			return nil, fmt.Errorf("invalid validator role extension")
		}

		if role != "PQC-CHAIN-VALIDATOR-v1:validator-001" {
			return nil, fmt.Errorf("unexpected validator role")
		}

		found = true
	}

	if !found {
		return nil, fmt.Errorf("validator role extension missing")
	}

	rootHash := sha256.Sum256(root.Raw)
	_ = rootHash

	return cert, nil
}

func checkLocalValidator(certPath, rootPath string) error {
	data, err := os.ReadFile(certPath)
	if err != nil {
		return err
	}

	cert, err := parseCertificate(data)
	if err != nil {
		return err
	}

	_, err = validateValidatorCertificate(cert.Raw, rootPath)
	if err != nil {
		return err
	}

	seed, err := os.ReadFile(keyFile)
	if err != nil {
		return err
	}

	key, err := mldsa.NewPrivateKey(mldsa.MLDSA65(), seed)
	if err != nil {
		return err
	}

	localPub, err := x509.MarshalPKIXPublicKey(key.PublicKey())
	if err != nil {
		return err
	}

	certPub, err := x509.MarshalPKIXPublicKey(cert.PublicKey)
	if err != nil {
		return err
	}

	if !bytes.Equal(localPub, certPub) {
		return fmt.Errorf("validator certificate does not match node.key")
	}

	return nil
}

func authorizeValidator(certPath, rootPath string) error {
	if err := checkLocalValidator(certPath, rootPath); err != nil {
		return err
	}

	chain, err := readChain()
	if err != nil {
		return err
	}

	if len(chain) == 0 {
		return fmt.Errorf("empty chain")
	}

	for _, b := range chain {
		var event ValidatorAuthorization
		if json.Unmarshal([]byte(b.Data), &event) == nil &&
			event.Type == validatorEventType {
			return fmt.Errorf("validator authorization already exists")
		}
	}

	data, err := os.ReadFile(certPath)
	if err != nil {
		return err
	}

	cert, err := parseCertificate(data)
	if err != nil {
		return err
	}

	rootData, err := os.ReadFile(rootPath)
	if err != nil {
		return err
	}

	root, err := parseCertificate(rootData)
	if err != nil {
		return err
	}

	rootHash := sha256.Sum256(root.Raw)

	event := ValidatorAuthorization{
		Type:        validatorEventType,
		Version:     1,
		ValidatorID: "validator-001",
		Algorithm:   "ML-DSA-65",
		Certificate: cert.Raw,
		RootSHA256:  hex.EncodeToString(rootHash[:]),
	}

	raw, err := json.Marshal(event)
	if err != nil {
		return err
	}

	last := chain[len(chain)-1]

	b, err := createBlock(last.Index+1, string(raw), last.Hash)
	if err != nil {
		return err
	}

	chain = append(chain, b)

	if err := saveChain(chain); err != nil {
		return err
	}

	fmt.Println("VALIDATOR AUTHORIZED")
	fmt.Println("ID: validator-001")
	fmt.Println("Block:", b.Index)
	fmt.Println("Algorithm: ML-DSA-65")

	return nil
}

func validatorAuthorizationFromChain(chain []Block) (*x509.Certificate, int, error) {
	foundIndex := -1
	var authorizedCert *x509.Certificate

	for i, b := range chain {
		var event ValidatorAuthorization
		if err := json.Unmarshal([]byte(b.Data), &event); err != nil {
			continue
		}

		if event.Type != validatorEventType {
			continue
		}

		if foundIndex >= 0 {
			return nil, -1, fmt.Errorf("multiple validator authorization events")
		}

		if event.Version != 1 ||
			event.ValidatorID != "validator-001" ||
			event.Algorithm != "ML-DSA-65" {
			return nil, -1, fmt.Errorf("invalid validator authorization event")
		}

		cert, err := validateValidatorCertificate(
			event.Certificate,
			"root-cert.pem",
		)
		if err != nil {
			return nil, -1, err
		}

		rootData, err := os.ReadFile("root-cert.pem")
		if err != nil {
			return nil, -1, err
		}

		root, err := parseCertificate(rootData)
		if err != nil {
			return nil, -1, err
		}

		rootHash := sha256.Sum256(root.Raw)
		if event.RootSHA256 != hex.EncodeToString(rootHash[:]) {
			return nil, -1, fmt.Errorf("Root fingerprint mismatch")
		}

		pub, err := x509.MarshalPKIXPublicKey(cert.PublicKey)
		if err != nil {
			return nil, -1, err
		}

		blockPub, err := mldsa.NewPublicKey(mldsa.MLDSA65(), b.PublicKey)
		if err != nil {
			return nil, -1, err
		}

		if !bytes.Equal(pub, mustMarshalPublicKey(blockPub)) {
			return nil, -1, fmt.Errorf("authorization block signer mismatch")
		}

		foundIndex = i
		authorizedCert = cert
	}

	if foundIndex < 0 {
		return nil, -1, fmt.Errorf("no validator authorization in chain")
	}

	return authorizedCert, foundIndex, nil
}

func mustMarshalPublicKey(pub *mldsa.PublicKey) []byte {
	raw, _ := x509.MarshalPKIXPublicKey(pub)
	return raw
}

func requireAuthorizedValidator() error {
	chain, err := readChain()
	if err != nil {
		return err
	}

	cert, _, err := validatorAuthorizationFromChain(chain)
	if err != nil {
		return err
	}

	seed, err := os.ReadFile(keyFile)
	if err != nil {
		return err
	}

	key, err := mldsa.NewPrivateKey(mldsa.MLDSA65(), seed)
	if err != nil {
		return err
	}

	localPub, err := x509.MarshalPKIXPublicKey(key.PublicKey())
	if err != nil {
		return err
	}

	certPub, err := x509.MarshalPKIXPublicKey(cert.PublicKey)
	if err != nil {
		return err
	}

	if !bytes.Equal(localPub, certPub) {
		return fmt.Errorf("local node is not the authorized validator")
	}

	return nil
}
