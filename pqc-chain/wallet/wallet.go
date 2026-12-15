// Package wallet implements PQC-CHAIN wallet identities and signed transfers.
// It is a protocol building block; it is not yet wired into block consensus.
package wallet

import (
    "crypto/mldsa"
    "encoding/hex"
    "errors"
    "fmt"

    "golang.org/x/crypto/sha3"
)

const (
    Algorithm = "ML-DSA-65"
    Context   = "PQC-CHAIN-WALLET-v1"
)

var ErrInvalidPublicKey = errors.New("invalid ML-DSA-65 public key")

// Address derives a stable lowercase hexadecimal address from the raw public key.
func Address(publicKey []byte) (string, error) {
    if _, err := mldsa.NewPublicKey(mldsa.MLDSA65(), publicKey); err != nil {
        return "", fmt.Errorf("%w: %v", ErrInvalidPublicKey, err)
    }
    sum := sha3.Sum256(publicKey)
    return hex.EncodeToString(sum[:]), nil
}

// Generate creates a new wallet. The private key bytes are secret and must
// only be stored locally with restrictive file permissions.
func Generate() (*mldsa.PrivateKey, string, error) {
    privateKey, err := mldsa.GenerateKey(mldsa.MLDSA65())
    if err != nil { return nil, "", err }
    address, err := Address(privateKey.PublicKey().Bytes())
    if err != nil { return nil, "", err }
    return privateKey, address, nil
}

// ImportPrivateKey reconstructs a key from the seed bytes used by crypto/mldsa.
func ImportPrivateKey(seed []byte) (*mldsa.PrivateKey, error) {
    key, err := mldsa.NewPrivateKey(mldsa.MLDSA65(), seed)
    if err != nil { return nil, fmt.Errorf("invalid private key: %w", err) }
    return key, nil
}
