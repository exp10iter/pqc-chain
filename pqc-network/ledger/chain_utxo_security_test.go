package ledger

import (
	"testing"

	"pqc-network/core"
	"pqc-network/wallet"
)

const chainSecurityNetwork = "PQC-CHAIN-SECURITY-TEST"

func newSecurityTestChain(t *testing.T) (*core.Chain, *wallet.Wallet, core.OutPoint, uint64) {
	t.Helper()

	params := core.DefaultParams()
	params.NetworkID = chainSecurityNetwork
	params.DifficultyBits = 0

	chain, err := core.NewChain(params)
	if err != nil {
		t.Fatalf("create test chain: %v", err)
	}

	miner, err := wallet.Generate()
	if err != nil {
		t.Fatalf("generate miner wallet: %v", err)
	}

	firstBlock, err := chain.AddBlock("security-test-block-1", miner.Address)
	if err != nil {
		t.Fatalf("mine first block: %v", err)
	}

	if len(firstBlock.Transactions) == 0 {
		t.Fatal("first block has no coinbase transaction")
	}

	coinbase := firstBlock.Transactions[0]
	if !coinbase.Coinbase || len(coinbase.Outputs) == 0 {
		t.Fatal("first block has invalid coinbase transaction")
	}

	coinbaseID, err := CoinbaseOutPointID(coinbase, firstBlock.Index)
	if err != nil {
		t.Fatalf("calculate coinbase ID: %v", err)
	}

	point := core.OutPoint{
		TxID:  coinbaseID,
		Index: 0,
	}

	amount := coinbase.Outputs[0].Amount

	return chain, miner, point, amount
}

func makeChainSecurityTransaction(
	t *testing.T,
	sender *wallet.Wallet,
	point core.OutPoint,
	recipient string,
	amount uint64,
) core.Transaction {
	t.Helper()

	tx := core.Transaction{
		Inputs: []core.TxInput{
			{Previous: point},
		},
		Outputs: []core.TxOutput{
			{Address: recipient, Amount: amount},
		},
	}

	if err := sender.SignInput(chainSecurityNetwork, &tx, 0); err != nil {
		t.Fatalf("sign transaction: %v", err)
	}

	return tx
}

func TestBuildUTXORejectsRepeatedTransactionAcrossBlocks(t *testing.T) {
	chain, miner, point, amount := newSecurityTestChain(t)

	recipient, err := wallet.Generate()
	if err != nil {
		t.Fatalf("generate recipient wallet: %v", err)
	}

	tx := makeChainSecurityTransaction(
		t,
		miner,
		point,
		recipient.Address,
		amount,
	)

	if _, err := chain.AddBlockWithTransactions(
		"security-test-block-2",
		miner.Address,
		[]core.Transaction{tx},
	); err != nil {
		t.Fatalf("add block with original transaction: %v", err)
	}

	// Повторяем ту же транзакцию без изменений в следующем блоке.
	if _, err := chain.AddBlockWithTransactions(
		"security-test-block-3",
		miner.Address,
		[]core.Transaction{tx},
	); err != nil {
		t.Fatalf("add block containing repeated transaction: %v", err)
	}

	if err := chain.Validate(); err != nil {
		t.Fatalf("structural chain validation failed unexpectedly: %v", err)
	}

	if _, err := BuildUTXO(chain); err == nil {
		t.Fatal("UTXO replay accepted the same transaction in multiple blocks")
	}
}

func TestBuildUTXORejectsTwoTransactionsSpendingSameOutput(t *testing.T) {
	chain, miner, point, amount := newSecurityTestChain(t)

	recipientA, err := wallet.Generate()
	if err != nil {
		t.Fatalf("generate first recipient: %v", err)
	}

	recipientB, err := wallet.Generate()
	if err != nil {
		t.Fatalf("generate second recipient: %v", err)
	}

	txA := makeChainSecurityTransaction(
		t,
		miner,
		point,
		recipientA.Address,
		amount,
	)

	txB := makeChainSecurityTransaction(
		t,
		miner,
		point,
		recipientB.Address,
		amount,
	)

	idA, err := txA.ID()
	if err != nil {
		t.Fatalf("calculate first transaction ID: %v", err)
	}

	idB, err := txB.ID()
	if err != nil {
		t.Fatalf("calculate second transaction ID: %v", err)
	}

	if idA == idB {
		t.Fatal("test transactions unexpectedly have identical IDs")
	}

	if _, err := chain.AddBlockWithTransactions(
		"security-test-block-2",
		miner.Address,
		[]core.Transaction{txA},
	); err != nil {
		t.Fatalf("add first spending transaction: %v", err)
	}

	if _, err := chain.AddBlockWithTransactions(
		"security-test-block-3",
		miner.Address,
		[]core.Transaction{txB},
	); err != nil {
		t.Fatalf("add second spending transaction: %v", err)
	}

	if err := chain.Validate(); err != nil {
		t.Fatalf("structural chain validation failed unexpectedly: %v", err)
	}

	if _, err := BuildUTXO(chain); err == nil {
		t.Fatal("UTXO replay accepted two transactions spending the same output")
	}
}
