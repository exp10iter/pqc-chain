package ledger

import (
	"crypto/sha3"
	"encoding/hex"
	"fmt"
	"math"

	"pqc-network/core"
)

func CoinbaseOutPointID(tx core.Transaction, height uint64) (string, error) {
	txID, err := tx.ID()
	if err != nil {
		return "", err
	}
	payload := fmt.Sprintf("PQC-COINBASE-UTXO-v1|%d|%s", height, txID)
	hash := sha3.Sum256([]byte(payload))
	return hex.EncodeToString(hash[:]), nil
}

// BuildUTXO replays the entire chain. Regular transactions are applied
// before the current block's coinbase, preventing same-block reward spends.
func BuildUTXO(chain *core.Chain) (*UTXOSet, error) {
	if chain == nil {
		return nil, fmt.Errorf("nil blockchain")
	}
	if err := chain.Validate(); err != nil {
		return nil, fmt.Errorf("blockchain validation failed: %w", err)
	}

	set := NewUTXOSet()
	seenTx := make(map[string]bool)

	for _, block := range chain.Blocks {
		if len(block.Transactions) == 0 {
			if block.Index == 0 {
				continue
			}
			return nil, fmt.Errorf("block %d has no transactions", block.Index)
		}

		coinbase := block.Transactions[0]
		if !coinbase.Coinbase {
			return nil, fmt.Errorf("block %d has no leading coinbase", block.Index)
		}

		for _, tx := range block.Transactions[1:] {
			if tx.Coinbase {
				return nil, fmt.Errorf("unexpected coinbase in block %d", block.Index)
			}

			txID, err := tx.ID()
			if err != nil {
				return nil, err
			}
			if seenTx[txID] {
				return nil, fmt.Errorf("duplicate transaction: %s", txID)
			}

			var inTotal, outTotal uint64
			for _, input := range tx.Inputs {
				output, ok := set.Outputs[input.Previous]
				if !ok {
					return nil, fmt.Errorf("transaction %s spends missing output", txID)
				}
				if math.MaxUint64-inTotal < output.Amount {
					return nil, fmt.Errorf("transaction input overflow")
				}
				inTotal += output.Amount
			}
			for _, output := range tx.Outputs {
				if math.MaxUint64-outTotal < output.Amount {
					return nil, fmt.Errorf("transaction output overflow")
				}
				outTotal += output.Amount
			}
			if inTotal != outTotal {
				return nil, fmt.Errorf("transaction %s: fees and value burning are disabled; inputs %d, outputs %d", txID, inTotal, outTotal)
			}

			if err := set.Apply(tx, chain.Params.NetworkID); err != nil {
				return nil, fmt.Errorf("transaction %s rejected: %w", txID, err)
			}
			seenTx[txID] = true
		}

		coinbaseID, err := CoinbaseOutPointID(coinbase, block.Index)
		if err != nil {
			return nil, fmt.Errorf("calculate coinbase ID: %w", err)
		}
		for i, output := range coinbase.Outputs {
			point := core.OutPoint{TxID: coinbaseID, Index: uint32(i)}
			if _, exists := set.Outputs[point]; exists {
				return nil, fmt.Errorf("duplicate coinbase UTXO: %s:%d", coinbaseID, i)
			}
			set.Outputs[point] = output
		}
	}
	return set, nil
}
