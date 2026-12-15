package network

import (
	"fmt"
	"math"
	"sync"

	"pqc-network/core"
	"pqc-network/ledger"
)

const DefaultMempoolLimit = 1000

type Mempool struct {
	mu      sync.RWMutex
	base    *ledger.UTXOSet
	pending []core.Transaction
	ids     map[string]struct{}
	limit   int
}

func NewMempool(chain *core.Chain) (*Mempool, error) {
	base, err := ledger.BuildUTXO(chain)
	if err != nil {
		return nil, fmt.Errorf("build base UTXO: %w", err)
	}

	return &Mempool{
		base:  base,
		ids:   make(map[string]struct{}),
		limit: DefaultMempoolLimit,
	}, nil
}

func cloneTransaction(tx core.Transaction) core.Transaction {
	out := tx
	out.Inputs = make([]core.TxInput, len(tx.Inputs))
	for i, input := range tx.Inputs {
		out.Inputs[i] = input
		out.Inputs[i].PublicKey = append([]byte(nil), input.PublicKey...)
		out.Inputs[i].Signature = append([]byte(nil), input.Signature...)
	}
	out.Outputs = append([]core.TxOutput(nil), tx.Outputs...)
	return out
}

func cloneUTXO(src *ledger.UTXOSet) *ledger.UTXOSet {
	dst := ledger.NewUTXOSet()
	for point, output := range src.Outputs {
		dst.Outputs[point] = output
	}
	return dst
}

func validateValueConservation(tx core.Transaction, set *ledger.UTXOSet) error {
	var inputTotal uint64
	var outputTotal uint64

	for _, input := range tx.Inputs {
		output, ok := set.Outputs[input.Previous]
		if !ok {
			return fmt.Errorf("referenced output does not exist")
		}
		if math.MaxUint64-inputTotal < output.Amount {
			return fmt.Errorf("input amount overflow")
		}
		inputTotal += output.Amount
	}

	for _, output := range tx.Outputs {
		if math.MaxUint64-outputTotal < output.Amount {
			return fmt.Errorf("output amount overflow")
		}
		outputTotal += output.Amount
	}

	if inputTotal != outputTotal {
		return fmt.Errorf(
			"fees are disabled: inputs %d, outputs %d",
			inputTotal, outputTotal,
		)
	}
	return nil
}

// replay applies transactions to a private UTXO copy.
// No shared state is modified if validation fails.
func replay(base *ledger.UTXOSet, txs []core.Transaction, networkID string) (*ledger.UTXOSet, error) {
	state := cloneUTXO(base)

	for i, tx := range txs {
		if tx.Coinbase {
			return nil, fmt.Errorf("pending transaction %d is coinbase", i)
		}
		if err := validateValueConservation(tx, state); err != nil {
			return nil, fmt.Errorf("pending transaction %d: %w", i, err)
		}
		if err := state.Apply(tx, networkID); err != nil {
			return nil, fmt.Errorf("pending transaction %d rejected: %w", i, err)
		}
	}
	return state, nil
}

func (m *Mempool) Add(tx core.Transaction, networkID string) (string, error) {
	if m == nil {
		return "", fmt.Errorf("nil mempool")
	}
	if tx.Coinbase {
		return "", fmt.Errorf("coinbase transaction cannot enter mempool")
	}
	if err := tx.ValidateStructure(); err != nil {
		return "", fmt.Errorf("invalid transaction: %w", err)
	}

	txID, err := tx.ID()
	if err != nil {
		return "", fmt.Errorf("calculate transaction ID: %w", err)
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	if _, exists := m.ids[txID]; exists {
		return "", fmt.Errorf("transaction already exists in mempool")
	}
	if len(m.pending) >= m.limit {
		return "", fmt.Errorf("mempool is full")
	}

	candidate := cloneTransaction(tx)
	all := make([]core.Transaction, 0, len(m.pending)+1)
	for _, pending := range m.pending {
		all = append(all, pending)
	}
	all = append(all, candidate)

	if _, err := replay(m.base, all, networkID); err != nil {
		return "", err
	}

	m.pending = all
	m.ids[txID] = struct{}{}
	return txID, nil
}

func (m *Mempool) Snapshot() []core.Transaction {
	if m == nil {
		return nil
	}

	m.mu.RLock()
	defer m.mu.RUnlock()

	result := make([]core.Transaction, len(m.pending))
	for i, tx := range m.pending {
		result[i] = cloneTransaction(tx)
	}
	return result
}

func (m *Mempool) Len() int {
	if m == nil {
		return 0
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	return len(m.pending)
}

// Rebuild replaces the confirmed UTXO view and revalidates pending
// transactions in their existing order. Invalid transactions are dropped.
func (m *Mempool) Rebuild(chain *core.Chain) error {
	if m == nil {
		return fmt.Errorf("nil mempool")
	}

	newBase, err := ledger.BuildUTXO(chain)
	if err != nil {
		return fmt.Errorf("build updated UTXO: %w", err)
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	accepted := make([]core.Transaction, 0, len(m.pending))
	newIDs := make(map[string]struct{})

	state := cloneUTXO(newBase)
	for _, tx := range m.pending {
		txID, err := tx.ID()
		if err != nil {
			continue
		}
		if _, exists := newIDs[txID]; exists {
			continue
		}
		if err := validateValueConservation(tx, state); err != nil {
			continue
		}
		if err := state.Apply(tx, chain.Params.NetworkID); err != nil {
			continue
		}

		accepted = append(accepted, tx)
		newIDs[txID] = struct{}{}
	}

	m.base = newBase
	m.pending = accepted
	m.ids = newIDs
	return nil
}
