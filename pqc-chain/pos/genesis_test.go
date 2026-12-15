package pos

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestDefaultGenesisSupplyAndAllocation(t *testing.T) {
	g := DefaultGenesis()
	if err := g.Validate(); err != nil {
		t.Fatal(err)
	}
	balances := g.AccountBalances()
	if balances["NETWORK_RESERVE"] != 15_000_000*AtomicUnitsPerPQC {
		t.Fatal("wrong network reserve")
	}
	if balances["VALIDATOR_REWARDS"] != 3_000_000*AtomicUnitsPerPQC {
		t.Fatal("wrong rewards pool")
	}
	if balances["PROJECT_DEVELOPMENT"] != 2_000_000*AtomicUnitsPerPQC {
		t.Fatal("wrong development fund")
	}
	if balances["PARTICIPANTS"] != 1_000_000*AtomicUnitsPerPQC {
		t.Fatal("wrong participant fund")
	}
}

func TestGenesisSaveLoadAndNoOverwrite(t *testing.T) {
	path := filepath.Join(t.TempDir(), "genesis.json")
	if err := SaveGenesis(path, DefaultGenesis()); err != nil {
		t.Fatal(err)
	}
	loaded, err := LoadGenesis(path)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.MaxSupply != MaxSupplyAtomic {
		t.Fatal("wrong max supply")
	}
	if err := SaveGenesis(path, DefaultGenesis()); !errors.Is(err, ErrGenesisExists) {
		t.Fatalf("expected no-overwrite error, got %v", err)
	}
}

func TestGenesisRejectsTampering(t *testing.T) {
	path := filepath.Join(t.TempDir(), "genesis.json")
	if err := SaveGenesis(path, DefaultGenesis()); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for i := range data {
		if data[i] == '1' {
			data[i] = '2'
			break
		}
	}
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadGenesis(path); err == nil {
		t.Fatal("expected tampering to be rejected")
	}
}
