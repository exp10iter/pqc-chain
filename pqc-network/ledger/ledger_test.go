package ledger

import (
	"testing"

	"crypto/mldsa"

	"pqc-network/core"
	pqccrypto "pqc-network/crypto"
)

func TestUTXOTransfer(t *testing.T) {
	const networkID = "PQC-TEST-v1"

	sk, err := mldsa.GenerateKey(mldsa.MLDSA65())
	if err != nil {
		t.Fatal(err)
	}

	alice := pqccrypto.AddressFromPublicKey(sk.PublicKey())
	set := NewUTXOSet()

	if err := set.AddGenesisOutput(alice, 1000); err != nil {
		t.Fatal(err)
	}

	tx := core.Transaction{
		Inputs: []core.TxInput{
			{Previous: core.OutPoint{
				TxID:  "genesis-test-allocation",
				Index: 0,
			}},
		},
		Outputs: []core.TxOutput{
			{Address: "pqc1bob-test", Amount: 600},
			{Address: alice, Amount: 390},
		},
	}

	if err := pqccrypto.SignInput(networkID, &tx, 0, sk); err != nil {
		t.Fatal(err)
	}

	if err := set.Apply(tx, networkID); err != nil {
		t.Fatal(err)
	}

	if got := set.Balance(alice); got != 390 {
		t.Fatalf("Alice balance: got %d, want 390", got)
	}
	if got := set.Balance("pqc1bob-test"); got != 600 {
		t.Fatalf("Bob balance: got %d, want 600", got)
	}
	if err := set.Apply(tx, networkID); err == nil {
		t.Fatal("double spend was accepted")
	}
}

func TestUTXORejectsTampering(t *testing.T) {
	const networkID = "PQC-TEST-v1"

	sk, err := mldsa.GenerateKey(mldsa.MLDSA65())
	if err != nil {
		t.Fatal(err)
	}

	alice := pqccrypto.AddressFromPublicKey(sk.PublicKey())
	set := NewUTXOSet()
	if err := set.AddGenesisOutput(alice, 1000); err != nil {
		t.Fatal(err)
	}

	tx := core.Transaction{
		Inputs: []core.TxInput{
			{Previous: core.OutPoint{
				TxID:  "genesis-test-allocation",
				Index: 0,
			}},
		},
		Outputs: []core.TxOutput{
			{Address: "pqc1bob-test", Amount: 900},
		},
	}

	if err := pqccrypto.SignInput(networkID, &tx, 0, sk); err != nil {
		t.Fatal(err)
	}

	// Меняем сумму после подписания.
	tx.Outputs[0].Amount = 1000

	if err := set.Apply(tx, networkID); err == nil {
		t.Fatal("tampered transaction was accepted")
	}

	// Баланс должен остаться неизменным.
	if got := set.Balance(alice); got != 1000 {
		t.Fatalf("Alice balance changed: got %d, want 1000", got)
	}
}

func TestUTXORejectsWrongNetwork(t *testing.T) {
	sk, err := mldsa.GenerateKey(mldsa.MLDSA65())
	if err != nil {
		t.Fatal(err)
	}

	address := pqccrypto.AddressFromPublicKey(sk.PublicKey())
	set := NewUTXOSet()
	if err := set.AddGenesisOutput(address, 100); err != nil {
		t.Fatal(err)
	}

	tx := core.Transaction{
		Inputs: []core.TxInput{
			{Previous: core.OutPoint{
				TxID:  "genesis-test-allocation",
				Index: 0,
			}},
		},
		Outputs: []core.TxOutput{
			{Address: "pqc1recipient", Amount: 90},
		},
	}

	if err := pqccrypto.SignInput("PQC-TEST-A", &tx, 0, sk); err != nil {
		t.Fatal(err)
	}
	if err := set.Apply(tx, "PQC-TEST-B"); err == nil {
		t.Fatal("transaction replayed on another network")
	}
}
