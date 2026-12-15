package ledger

import (
	"testing"

	"pqc-network/core"
	"pqc-network/wallet"
)

const testNetwork = "PQC-SECURITY-TEST"

func testWallet(t *testing.T) *wallet.Wallet {
	t.Helper()
	w, err := wallet.Generate()
	if err != nil {
		t.Fatalf("wallet generation: %v", err)
	}
	return w
}

func testSignedTx(t *testing.T, w *wallet.Wallet, point core.OutPoint, recipient string, amount uint64) core.Transaction {
	t.Helper()

	tx := core.Transaction{
		Inputs: []core.TxInput{
			{Previous: point},
		},
		Outputs: []core.TxOutput{
			{Address: recipient, Amount: amount},
		},
	}

	if err := w.SignInput(testNetwork, &tx, 0); err != nil {
		t.Fatalf("sign transaction: %v", err)
	}
	return tx
}

func testLedger(t *testing.T) (*UTXOSet, *wallet.Wallet, core.OutPoint) {
	t.Helper()

	w := testWallet(t)
	s := NewUTXOSet()

	if err := s.AddGenesisOutput(w.Address, 100); err != nil {
		t.Fatal(err)
	}

	return s, w, core.OutPoint{
		TxID:  "genesis-test-allocation",
		Index: 0,
	}
}

func TestApplyValidSignedTransaction(t *testing.T) {
	s, sender, point := testLedger(t)
	recipient := testWallet(t)

	tx := testSignedTx(t, sender, point, recipient.Address, 100)

	if err := s.Apply(tx, testNetwork); err != nil {
		t.Fatalf("valid transaction rejected: %v", err)
	}

	if got := s.Balance(recipient.Address); got != 100 {
		t.Fatalf("recipient balance = %d, want 100", got)
	}

	if _, exists := s.Outputs[point]; exists {
		t.Fatal("spent UTXO still exists")
	}
}

func TestApplyRejectsDoubleSpend(t *testing.T) {
	s, sender, point := testLedger(t)
	recipient := testWallet(t)

	tx := testSignedTx(t, sender, point, recipient.Address, 100)

	if err := s.Apply(tx, testNetwork); err != nil {
		t.Fatalf("first transaction rejected: %v", err)
	}

	if err := s.Apply(tx, testNetwork); err == nil {
		t.Fatal("double spend was accepted")
	}
}

func TestApplyRejectsModifiedAmount(t *testing.T) {
	s, sender, point := testLedger(t)
	recipient := testWallet(t)

	tx := testSignedTx(t, sender, point, recipient.Address, 100)
	tx.Outputs[0].Amount = 99

	if err := s.Apply(tx, testNetwork); err == nil {
		t.Fatal("modified amount was accepted")
	}
}

func TestApplyRejectsModifiedRecipient(t *testing.T) {
	s, sender, point := testLedger(t)
	recipient := testWallet(t)
	attacker := testWallet(t)

	tx := testSignedTx(t, sender, point, recipient.Address, 100)
	tx.Outputs[0].Address = attacker.Address

	if err := s.Apply(tx, testNetwork); err == nil {
		t.Fatal("modified recipient was accepted")
	}
}

func TestApplyRejectsForeignSigningKey(t *testing.T) {
	s, sender, point := testLedger(t)
	recipient := testWallet(t)
	attacker := testWallet(t)

	tx := core.Transaction{
		Inputs: []core.TxInput{
			{Previous: point},
		},
		Outputs: []core.TxOutput{
			{Address: recipient.Address, Amount: 100},
		},
	}

	if err := attacker.SignInput(testNetwork, &tx, 0); err != nil {
		t.Fatal(err)
	}

	if err := s.Apply(tx, testNetwork); err == nil {
		t.Fatal("foreign signing key was accepted")
	}

	if sender.Address == attacker.Address {
		t.Fatal("test wallets unexpectedly share an address")
	}
}

func TestApplyRejectsDuplicateInput(t *testing.T) {
	s, sender, point := testLedger(t)
	recipient := testWallet(t)

	tx := core.Transaction{
		Inputs: []core.TxInput{
			{Previous: point},
			{Previous: point},
		},
		Outputs: []core.TxOutput{
			{Address: recipient.Address, Amount: 100},
		},
	}

	if err := sender.SignInput(testNetwork, &tx, 0); err != nil {
		t.Fatal(err)
	}
	if err := sender.SignInput(testNetwork, &tx, 1); err != nil {
		t.Fatal(err)
	}

	if err := s.Apply(tx, testNetwork); err == nil {
		t.Fatal("duplicate input was accepted")
	}
}
