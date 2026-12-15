package crypto

import (
	"encoding/hex"
	"encoding/json"
	"fmt"

	"crypto/mldsa"

	"pqc-network/core"
)

const addressPrefix = "pqc1"

type signingPayload struct {
	NetworkID  string          `json:"network_id"`
	Inputs     []core.OutPoint `json:"inputs"`
	Outputs    []core.TxOutput `json:"outputs"`
	InputIndex uint32          `json:"input_index"`
}

func AddressFromPublicKey(pk *mldsa.PublicKey) string {
	// Адрес пока экспериментальный: первые 20 байт SHA3-256.
	// Для публичной сети потребуется окончательный формат адреса.
	encoded := pk.Bytes()
	hash := sha3Hash(encoded)
	return addressPrefix + hex.EncodeToString(hash[:20])
}

func sha3Hash(data []byte) [32]byte {
	return sha3Sum256(data)
}

func signingBytes(networkID string, tx core.Transaction, inputIndex int) ([]byte, error) {
	if inputIndex < 0 || inputIndex >= len(tx.Inputs) {
		return nil, fmt.Errorf("input index out of range")
	}

	payload := signingPayload{
		NetworkID:  networkID,
		Inputs:     make([]core.OutPoint, len(tx.Inputs)),
		Outputs:    tx.Outputs,
		InputIndex: uint32(inputIndex),
	}

	for i, input := range tx.Inputs {
		payload.Inputs[i] = input.Previous
	}

	return json.Marshal(payload)
}

func SignInput(networkID string, tx *core.Transaction, inputIndex int, sk *mldsa.PrivateKey) error {
	if tx == nil || sk == nil {
		return fmt.Errorf("nil transaction or private key")
	}
	if inputIndex < 0 || inputIndex >= len(tx.Inputs) {
		return fmt.Errorf("input index out of range")
	}
	if sk.PublicKey().Parameters() != mldsa.MLDSA65() {
		return fmt.Errorf("ML-DSA-65 key required")
	}

	pk := sk.PublicKey()
	tx.Inputs[inputIndex].PublicKey = pk.Bytes()

	message, err := signingBytes(networkID, *tx, inputIndex)
	if err != nil {
		return err
	}

	signature, err := sk.Sign(nil, message, nil)
	if err != nil {
		return err
	}

	tx.Inputs[inputIndex].Signature = signature
	return nil
}

func VerifyInput(networkID string, tx core.Transaction, inputIndex int, expectedAddress string) error {
	if inputIndex < 0 || inputIndex >= len(tx.Inputs) {
		return fmt.Errorf("input index out of range")
	}

	input := tx.Inputs[inputIndex]
	pk, err := mldsa.NewPublicKey(mldsa.MLDSA65(), input.PublicKey)
	if err != nil {
		return fmt.Errorf("invalid public key: %w", err)
	}

	if AddressFromPublicKey(pk) != expectedAddress {
		return fmt.Errorf("public key does not control referenced address")
	}

	message, err := signingBytes(networkID, tx, inputIndex)
	if err != nil {
		return err
	}

	if err := mldsa.Verify(pk, message, input.Signature, nil); err != nil {
		return fmt.Errorf("invalid ML-DSA-65 signature: %w", err)
	}

	return nil
}
