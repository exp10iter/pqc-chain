package ledger

import (
	"testing"

	"pqc-network/core"
)

func TestBuildUTXOFromCoinbase(t *testing.T) {
	chain, err := core.NewChain(core.DefaultParams())
	if err != nil {
		t.Fatal(err)
	}

	address := "pqc1utxo-test"
	if _, err := chain.AddBlock("UTXO test", address); err != nil {
		t.Fatal(err)
	}

	set, err := BuildUTXO(chain)
	if err != nil {
		t.Fatal(err)
	}

	want := uint64(50) * core.Coin
	if got := set.Balance(address); got != want {
		t.Fatalf("balance = %d, want %d", got, want)
	}
}
