package ledger

import (
	"fmt"
	"math"

	"pqc-network/core"
	pqccrypto "pqc-network/crypto"
)

type UTXOSet struct {
	Outputs map[core.OutPoint]core.TxOutput
}

func NewUTXOSet() *UTXOSet {
	return &UTXOSet{Outputs: make(map[core.OutPoint]core.TxOutput)}
}

func (s *UTXOSet) Balance(address string) uint64 {
	var balance uint64

	for _, output := range s.Outputs {
		if output.Address != address {
			continue
		}
		if math.MaxUint64-balance < output.Amount {
			return math.MaxUint64
		}
		balance += output.Amount
	}
	return balance
}

func (s *UTXOSet) Apply(tx core.Transaction, networkID string) error {
	if err := tx.ValidateStructure(); err != nil {
		return err
	}
	if len(tx.Inputs) == 0 {
		return fmt.Errorf("coinbase transactions are not supported yet")
	}

	var inputTotal uint64
	seen := make(map[core.OutPoint]bool)

	// Сначала проверяем ВСЕ входы и подписи.
	// До завершения проверок реестр не изменяется.
	for i, input := range tx.Inputs {
		if seen[input.Previous] {
			return fmt.Errorf("duplicate input")
		}
		seen[input.Previous] = true

		output, exists := s.Outputs[input.Previous]
		if !exists {
			return fmt.Errorf("referenced output does not exist")
		}

		if err := pqccrypto.VerifyInput(networkID, tx, i, output.Address); err != nil {
			return fmt.Errorf("input %d signature check failed: %w", i, err)
		}

		if math.MaxUint64-inputTotal < output.Amount {
			return fmt.Errorf("input amount overflow")
		}
		inputTotal += output.Amount
	}

	var outputTotal uint64
	for _, output := range tx.Outputs {
		if math.MaxUint64-outputTotal < output.Amount {
			return fmt.Errorf("output amount overflow")
		}
		outputTotal += output.Amount
	}

	if outputTotal > inputTotal {
		return fmt.Errorf("transaction creates excess value")
	}

	txID, err := tx.ID()
	if err != nil {
		return err
	}

	for _, input := range tx.Inputs {
		delete(s.Outputs, input.Previous)
	}

	for i, output := range tx.Outputs {
		s.Outputs[core.OutPoint{
			TxID:  txID,
			Index: uint32(i),
		}] = output
	}

	return nil
}

// Только для тестового начального состояния.
// Не использовать как механизм эмиссии публичной сети.
func (s *UTXOSet) AddGenesisOutput(address string, amount uint64) error {
	if address == "" || amount == 0 {
		return fmt.Errorf("invalid genesis output")
	}

	point := core.OutPoint{
		TxID:  "genesis-test-allocation",
		Index: uint32(len(s.Outputs)),
	}
	s.Outputs[point] = core.TxOutput{
		Address: address,
		Amount:  amount,
	}
	return nil
}
