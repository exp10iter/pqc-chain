package core

import "testing"

func TestBlockRewardHalving(t *testing.T) {
	p := DefaultParams()
	tests := []struct {
		height uint64
		want   uint64
	}{
		{0, 50 * Coin},
		{209999, 50 * Coin},
		{210000, 25 * Coin},
		{420000, 12*Coin + 50000000},
	}
	for _, tt := range tests {
		if got := BlockReward(tt.height, p); got != tt.want {
			t.Fatalf("reward at height %d: got %d, want %d", tt.height, got, tt.want)
		}
	}
}

func TestChainMiningAndValidation(t *testing.T) {
	p := DefaultParams()
	p.DifficultyBits = 8

	chain, err := NewChain(p)
	if err != nil {
		t.Fatal(err)
	}
	block, err := chain.AddBlock("test block", "pqc1miner")
	if err != nil {
		t.Fatal(err)
	}
	if len(block.Transactions) != 1 {
		t.Fatal("expected one coinbase transaction")
	}
	if block.Transactions[0].Outputs[0].Amount != 50*Coin {
		t.Fatal("incorrect mining reward")
	}
	if err := chain.Validate(); err != nil {
		t.Fatal(err)
	}

	chain.Blocks[1].Data = "tampered"
	if err := chain.Validate(); err == nil {
		t.Fatal("tampered chain unexpectedly validated")
	}
}

func TestChainRejectsExcessiveCoinbase(t *testing.T) {
	p := DefaultParams()
	p.DifficultyBits = 8
	chain, err := NewChain(p)
	if err != nil {
		t.Fatal(err)
	}
	block, err := chain.AddBlock("test", "pqc1miner")
	if err != nil {
		t.Fatal(err)
	}
	block.Transactions[0].Outputs[0].Amount++
	block.Hash = block.CalculateHash(p.NetworkID)
	for !HasValidProof(block.Hash, block.Difficulty) {
		block.Nonce++
		block.Hash = block.CalculateHash(p.NetworkID)
	}
	chain.Blocks[1] = block
	if err := chain.Validate(); err == nil {
		t.Fatal("excessive coinbase unexpectedly validated")
	}
}
