package wallet

import (
	"os"
	"path/filepath"
	"testing"
)

func TestWalletSaveLoad(t *testing.T) {
	path := filepath.Join(t.TempDir(), "wallet.json")
	w, err := Generate()
	if err != nil {
		t.Fatal(err)
	}

	if err := Save(path, "correct horse battery staple", w); err != nil {
		t.Fatal(err)
	}

	loaded, err := Load(path, "correct horse battery staple")
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Address != w.Address {
		t.Fatalf("address mismatch: %s != %s", loaded.Address, w.Address)
	}

	if _, err := Load(path, "incorrect password"); err == nil {
		t.Fatal("wrong password unexpectedly worked")
	}

	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0600 {
		t.Fatalf("wallet permissions = %o, want 600", info.Mode().Perm())
	}
}

func TestWalletRejectsShortPassword(t *testing.T) {
	w, err := Generate()
	if err != nil {
		t.Fatal(err)
	}
	if err := Save(filepath.Join(t.TempDir(), "wallet.json"), "short", w); err == nil {
		t.Fatal("short password accepted")
	}
}
