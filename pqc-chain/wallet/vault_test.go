package wallet

import (
	"crypto/mldsa"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestVaultRoundTrip(t *testing.T) {
	key, err := mldsa.GenerateKey(mldsa.MLDSA65())
	if err != nil {
		t.Fatal(err)
	}

	path := filepath.Join(t.TempDir(), "wallet.vault")
	password := []byte("test-password-2026")

	// Create encrypted vault.
	if err := SaveVault(path, password, key); err != nil {
		t.Fatalf("SaveVault: %v", err)
	}

	// Check file permissions.
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0600 {
		t.Fatalf("unexpected permissions: %o", info.Mode().Perm())
	}

	// Restore private key.
	restored, err := LoadVault(path, password)
	if err != nil {
		t.Fatalf("LoadVault: %v", err)
	}

	if !key.Equal(restored) {
		t.Fatal("restored private key differs from original")
	}

	// Wrong password must fail.
	if _, err := LoadVault(path, []byte("wrong-password")); !errors.Is(err, ErrVaultInvalid) {
		t.Fatalf("expected ErrVaultInvalid, got %v", err)
	}

	// Existing vault must not be overwritten.
	if err := SaveVault(path, password, key); !errors.Is(err, ErrVaultExists) {
		t.Fatalf("expected ErrVaultExists, got %v", err)
	}
}
