package wallet

import (
	"crypto/mldsa"
	"fmt"

	"pqc-network/core"
	pqccrypto "pqc-network/crypto"
)

const Algorithm = "ML-DSA-65"

type Wallet struct {
	PrivateKey *mldsa.PrivateKey
	PublicKey  *mldsa.PublicKey
	Address    string
}

func Generate() (*Wallet, error) {
	sk, err := mldsa.GenerateKey(mldsa.MLDSA65())
	if err != nil {
		return nil, fmt.Errorf("generate ML-DSA-65 key: %w", err)
	}

	pk := sk.PublicKey()
	address := pqccrypto.AddressFromPublicKey(pk)

	if address == "" {
		return nil, fmt.Errorf("empty wallet address")
	}

	return &Wallet{
		PrivateKey: sk,
		PublicKey:  pk,
		Address:    address,
	}, nil
}

func FromSeed(seed []byte) (*Wallet, error) {
	sk, err := mldsa.NewPrivateKey(mldsa.MLDSA65(), seed)
	if err != nil {
		return nil, fmt.Errorf("restore ML-DSA-65 key: %w", err)
	}

	pk := sk.PublicKey()

	return &Wallet{
		PrivateKey: sk,
		PublicKey:  pk,
		Address:    pqccrypto.AddressFromPublicKey(pk),
	}, nil
}

func (w *Wallet) SignInput(networkID string, tx *core.Transaction, index int) error {
	if w == nil || w.PrivateKey == nil {
		return fmt.Errorf("wallet has no private key")
	}
	return pqccrypto.SignInput(networkID, tx, index, w.PrivateKey)
}
