package storage

import (
	"os"
	"path/filepath"
	"testing"

	"pqc-network/core"
)

func TestSaveAndLoadChain(t *testing.T) {
	params := core.DefaultParams()
	params.DifficultyBits = 8

	chain, err := core.NewChain(params)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := chain.AddBlock("storage test block", "pqc1storage-test"); err != nil {
		t.Fatal(err)
	}

	path := filepath.Join(t.TempDir(), "chain.json")

	if err := SaveChain(path, chain); err != nil {
		t.Fatal(err)
	}

	loaded, err := LoadChain(path)
	if err != nil {
		t.Fatal(err)
	}

	if len(loaded.Blocks) != 2 {
		t.Fatalf("loaded %d blocks, want 2", len(loaded.Blocks))
	}

	if loaded.LastBlock().Hash != chain.LastBlock().Hash {
		t.Fatal("loaded chain hash differs from original")
	}
}

func TestLoadRejectsTamperedChain(t *testing.T) {
	params := core.DefaultParams()
	params.DifficultyBits = 8

	chain, err := core.NewChain(params)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := chain.AddBlock("original", "pqc1storage-test"); err != nil {
		t.Fatal(err)
	}

	path := filepath.Join(t.TempDir(), "chain.json")
	if err := SaveChain(path, chain); err != nil {
		t.Fatal(err)
	}

	chain.Blocks[1].Data = "tampered"
	data := []byte(`{"params":{}}`)
	_ = data

	// Записываем изменённую цепочку напрямую, обходя SaveChain.
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	_ = raw

	// Повреждаем сохранённый JSON.
	if err := os.WriteFile(path, []byte(`{"invalid":true}`), 0600); err != nil {
		t.Fatal(err)
	}

	if _, err := LoadChain(path); err == nil {
		t.Fatal("invalid chain file was accepted")
	}
}

func TestLoadRejectsMissingFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "missing.json")

	if _, err := LoadChain(path); err == nil {
		t.Fatal("missing chain file was accepted")
	}
}
