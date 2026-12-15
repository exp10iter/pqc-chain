package core

import (
	"crypto/sha3"
	"encoding/hex"
	"encoding/json"
	"fmt"
)

type OutPoint struct {
	TxID  string `json:"txid"`
	Index uint32 `json:"index"`
}

type TxInput struct {
	Previous  OutPoint `json:"previous"`
	PublicKey []byte   `json:"public_key"`
	Signature []byte   `json:"signature"`
}

type TxOutput struct {
	Address string `json:"address"`
	Amount  uint64 `json:"amount"`
}

type Transaction struct {
	Coinbase bool       `json:"coinbase,omitempty"`
	Inputs   []TxInput  `json:"inputs"`
	Outputs  []TxOutput `json:"outputs"`
}

func (tx Transaction) ID() (string, error) {
	data, err := json.Marshal(tx)
	if err != nil {
		return "", err
	}
	hash := sha3.Sum256(data)
	return hex.EncodeToString(hash[:]), nil
}

func (tx Transaction) ValidateStructure() error {
	if len(tx.Outputs) == 0 {
		return fmt.Errorf("transaction has no outputs")
	}
	if tx.Coinbase && len(tx.Inputs) != 0 {
		return fmt.Errorf("coinbase transaction must not have inputs")
	}
	if !tx.Coinbase && len(tx.Inputs) == 0 {
		return fmt.Errorf("regular transaction must have inputs")
	}

	seen := make(map[OutPoint]bool)
	for i, output := range tx.Outputs {
		if output.Address == "" {
			return fmt.Errorf("output %d has empty address", i)
		}
		if output.Amount == 0 {
			return fmt.Errorf("output %d has zero amount", i)
		}
	}
	for i, input := range tx.Inputs {
		if input.Previous.TxID == "" {
			return fmt.Errorf("input %d has empty txid", i)
		}
		if seen[input.Previous] {
			return fmt.Errorf("duplicate input")
		}
		seen[input.Previous] = true
	}
	return nil
}
