package network

import (
	"testing"

	"pqc-network/core"
	"pqc-network/ledger"
	"pqc-network/wallet"
)

func setupMempoolTest(t *testing.T) (
	*core.Chain,
	*wallet.Wallet,
	*wallet.Wallet,
	core.Transaction,
) {
	t.Helper()

	chain, err := core.NewChain(core.DefaultParams())
	if err != nil {
		t.Fatalf("create chain: %v", err)
	}

	sender, err := wallet.Generate()
	if err != nil {
		t.Fatalf("generate sender: %v", err)
	}

	recipient, err := wallet.Generate()
	if err != nil {
		t.Fatalf("generate recipient: %v", err)
	}

	_, err = chain.AddBlock("test funding", sender.Address)
	if err != nil {
		t.Fatalf("mine funding block: %v", err)
	}

	coinbase := chain.Blocks[1].Transactions[0]
	coinbaseID, err := ledger.CoinbaseOutPointID(coinbase, chain.Blocks[1].Index)
	if err != nil {
		t.Fatalf("coinbase ID: %v", err)
	}

	amount := coinbase.Outputs[0].Amount

	tx := core.Transaction{
		Inputs: []core.TxInput{
			{
				Previous: core.OutPoint{
					TxID:  coinbaseID,
					Index: 0,
				},
			},
		},
		Outputs: []core.TxOutput{
			{
				Address: recipient.Address,
				Amount:  amount,
			},
		},
	}

	if err := sender.SignInput(chain.Params.NetworkID, &tx, 0); err != nil {
		t.Fatalf("sign transaction: %v", err)
	}

	return chain, sender, recipient, tx
}

func TestMempoolAddValidTransaction(t *testing.T) {
	chain, _, _, tx := setupMempoolTest(t)

	pool, err := NewMempool(chain)
	if err != nil {
		t.Fatalf("create mempool: %v", err)
	}

	id, err := pool.Add(tx, chain.Params.NetworkID)
	if err != nil {
		t.Fatalf("add valid transaction: %v", err)
	}

	if id == "" {
		t.Fatal("empty transaction ID")
	}

	if pool.Len() != 1 {
		t.Fatalf("expected 1 transaction, got %d", pool.Len())
	}
}

func TestMempoolRejectsDuplicateTransaction(t *testing.T) {
	chain, _, _, tx := setupMempoolTest(t)

	pool, err := NewMempool(chain)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := pool.Add(tx, chain.Params.NetworkID); err != nil {
		t.Fatal(err)
	}

	if _, err := pool.Add(tx, chain.Params.NetworkID); err == nil {
		t.Fatal("expected duplicate transaction to be rejected")
	}

	if pool.Len() != 1 {
		t.Fatalf("expected 1 transaction, got %d", pool.Len())
	}
}

func TestMempoolRejectsDoubleSpend(t *testing.T) {
	chain, sender, recipient, tx1 := setupMempoolTest(t)

	otherRecipient, err := wallet.Generate()
	if err != nil {
		t.Fatal(err)
	}

	tx2 := core.Transaction{
		Inputs: []core.TxInput{
			{
				Previous: tx1.Inputs[0].Previous,
			},
		},
		Outputs: []core.TxOutput{
			{
				Address: otherRecipient.Address,
				Amount:  tx1.Outputs[0].Amount,
			},
		},
	}

	if err := sender.SignInput(chain.Params.NetworkID, &tx2, 0); err != nil {
		t.Fatal(err)
	}

	pool, err := NewMempool(chain)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := pool.Add(tx1, chain.Params.NetworkID); err != nil {
		t.Fatalf("add first transaction: %v", err)
	}

	if _, err := pool.Add(tx2, chain.Params.NetworkID); err == nil {
		t.Fatal("expected double spend to be rejected")
	}

	if pool.Len() != 1 {
		t.Fatalf("expected 1 transaction, got %d", pool.Len())
	}

	_ = recipient
}

func TestMempoolRejectsModifiedTransaction(t *testing.T) {
	chain, _, _, tx := setupMempoolTest(t)

	// Меняем сумму после подписания.
	tx.Outputs[0].Amount--

	pool, err := NewMempool(chain)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := pool.Add(tx, chain.Params.NetworkID); err == nil {
		t.Fatal("expected modified transaction to be rejected")
	}

	if pool.Len() != 0 {
		t.Fatalf("expected empty mempool, got %d", pool.Len())
	}
}

func TestMempoolRebuildAfterConfirmation(t *testing.T) {
	chain, _, _, tx := setupMempoolTest(t)

	pool, err := NewMempool(chain)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := pool.Add(tx, chain.Params.NetworkID); err != nil {
		t.Fatalf("add transaction: %v", err)
	}

	if _, err := chain.AddBlockWithTransactions(
		"confirm transaction",
		chain.Blocks[1].Transactions[0].Outputs[0].Address,
		[]core.Transaction{tx},
	); err != nil {
		t.Fatalf("mine confirmation block: %v", err)
	}

	if err := pool.Rebuild(chain); err != nil {
		t.Fatalf("rebuild mempool: %v", err)
	}

	if pool.Len() != 0 {
		t.Fatalf("expected empty mempool after confirmation, got %d", pool.Len())
	}
}
