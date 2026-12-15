#!/data/data/com.termux/files/usr/bin/bash
set -euo pipefail

cd "$HOME/pqc-infrastructure-v1/pqc-network"

mkdir -p wallet cmd/wallet data

cat > wallet/wallet.go <<'EOF'
package wallet

import (
	"crypto/mldsa"
	"fmt"

	pqccrypto "pqc-network/crypto"
	"pqc-network/core"
)

const Algorithm = "ML-DSA-65"

type Wallet struct {
	PrivateKey *mldsa.PrivateKey
	PublicKey  *mldsa.PublicKey
	Address    string
}

func Generate() (*Wallet, error) {
	sk, err := mldsa.GenerateKey(mldsa.MLDSA65())
	if err != nil {
		return nil, fmt.Errorf("generate ML-DSA-65 key: %w", err)
	}

	pk := sk.PublicKey()
	address := pqccrypto.AddressFromPublicKey(pk)

	if address == "" {
		return nil, fmt.Errorf("empty wallet address")
	}

	return &Wallet{
		PrivateKey: sk,
		PublicKey:  pk,
		Address:    address,
	}, nil
}

func FromSeed(seed []byte) (*Wallet, error) {
	sk, err := mldsa.NewPrivateKey(mldsa.MLDSA65(), seed)
	if err != nil {
		return nil, fmt.Errorf("restore ML-DSA-65 key: %w", err)
	}

	pk := sk.PublicKey()

	return &Wallet{
		PrivateKey: sk,
		PublicKey:  pk,
		Address:    pqccrypto.AddressFromPublicKey(pk),
	}, nil
}

func (w *Wallet) SignInput(networkID string, tx *core.Transaction, index int) error {
	if w == nil || w.PrivateKey == nil {
		return fmt.Errorf("wallet has no private key")
	}
	return pqccrypto.SignInput(networkID, tx, index, w.PrivateKey)
}
EOF

cat > wallet/keystore.go <<'EOF'
package wallet

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/mldsa"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

const (
	keystoreVersion = 1
	kdfIterations   = 300000
)

type KeyStore struct {
	Version    int    `json:"version"`
	Algorithm  string `json:"algorithm"`
	KDF        string `json:"kdf"`
	Iterations int    `json:"iterations"`
	Salt       string `json:"salt"`
	Nonce      string `json:"nonce"`
	Ciphertext string `json:"ciphertext"`
	PublicKey  string `json:"public_key"`
	Address    string `json:"address"`
}

func pbkdf2SHA256(password, salt []byte, iterations, keyLen int) []byte {
	const hLen = 32
	blocks := (keyLen + hLen - 1) / hLen
	result := make([]byte, 0, blocks*hLen)

	for block := 1; block <= blocks; block++ {
		input := make([]byte, len(salt)+4)
		copy(input, salt)
		input[len(salt)] = byte(block >> 24)
		input[len(salt)+1] = byte(block >> 16)
		input[len(salt)+2] = byte(block >> 8)
		input[len(salt)+3] = byte(block)

		mac := hmacSHA256(password, input)
		u := mac
		t := append([]byte(nil), u...)

		for i := 1; i < iterations; i++ {
			u = hmacSHA256(password, u)
			for j := range t {
				t[j] ^= u[j]
			}
		}
		result = append(result, t...)
	}

	return result[:keyLen]
}

func hmacSHA256(key, data []byte) []byte {
	const blockSize = 64

	if len(key) > blockSize {
		sum := sha256.Sum256(key)
		key = sum[:]
	}

	k := make([]byte, blockSize)
	copy(k, key)

	inner := make([]byte, blockSize)
	outer := make([]byte, blockSize)

	for i := 0; i < blockSize; i++ {
		inner[i] = k[i] ^ 0x36
		outer[i] = k[i] ^ 0x5c
	}

	ih := sha256.New()
	_, _ = ih.Write(inner)
	_, _ = ih.Write(data)
	innerSum := ih.Sum(nil)

	oh := sha256.New()
	_, _ = oh.Write(outer)
	_, _ = oh.Write(innerSum)
	return oh.Sum(nil)
}

func Save(path, password string, w *Wallet) error {
	if w == nil || w.PrivateKey == nil || w.PublicKey == nil {
		return fmt.Errorf("invalid wallet")
	}
	if len(password) < 12 {
		return fmt.Errorf("password must contain at least 12 characters")
	}

	seed := w.PrivateKey.Bytes()
	if len(seed) != mldsa.PrivateKeySize {
		return fmt.Errorf("unexpected ML-DSA seed size: %d", len(seed))
	}

	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return err
	}

	key := pbkdf2SHA256([]byte(password), salt, kdfIterations, 32)
	block, err := aes.NewCipher(key)
	if err != nil {
		return err
	}

	aead, err := cipher.NewGCM(block)
	if err != nil {
		return err
	}

	nonce := make([]byte, aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return err
	}

	aad := []byte(Algorithm + "|" + w.Address)
	ciphertext := aead.Seal(nil, nonce, seed, aad)

	store := KeyStore{
		Version:    keystoreVersion,
		Algorithm:  Algorithm,
		KDF:        "PBKDF2-HMAC-SHA256",
		Iterations: kdfIterations,
		Salt:       hex.EncodeToString(salt),
		Nonce:      hex.EncodeToString(nonce),
		Ciphertext: hex.EncodeToString(ciphertext),
		PublicKey:  hex.EncodeToString(w.PublicKey.Bytes()),
		Address:    w.Address,
	}

	data, err := json.MarshalIndent(store, "", "  ")
	if err != nil {
		return err
	}

	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}

	if _, err := os.Stat(path); err == nil {
		return fmt.Errorf("wallet file already exists: %s", path)
	} else if !os.IsNotExist(err) {
		return err
	}

	tmp, err := os.CreateTemp(dir, ".wallet-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)

	if err := tmp.Chmod(0600); err != nil {
		tmp.Close()
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}

	if err := os.Link(tmpName, path); err != nil {
		return fmt.Errorf("install wallet file: %w", err)
	}
	return nil
}

func Load(path, password string) (*Wallet, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("wallet path is not a regular file")
	}
	if info.Mode().Perm()&0077 != 0 {
		return nil, fmt.Errorf("wallet permissions are too open; run chmod 600 %q", path)
	}
	if info.Size() > 1<<20 {
		return nil, fmt.Errorf("wallet file is too large")
	}

	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}

	var store KeyStore
	if err := json.Unmarshal(data, &store); err != nil {
		return nil, fmt.Errorf("invalid wallet file: %w", err)
	}
	if store.Version != keystoreVersion || store.Algorithm != Algorithm ||
		store.KDF != "PBKDF2-HMAC-SHA256" ||
		store.Iterations != kdfIterations {
		return nil, fmt.Errorf("unsupported wallet format")
	}

	salt, err := hex.DecodeString(store.Salt)
	if err != nil || len(salt) != 16 {
		return nil, fmt.Errorf("invalid wallet salt")
	}
	nonce, err := hex.DecodeString(store.Nonce)
	if err != nil {
		return nil, fmt.Errorf("invalid wallet nonce")
	}
	ciphertext, err := hex.DecodeString(store.Ciphertext)
	if err != nil {
		return nil, fmt.Errorf("invalid wallet ciphertext")
	}

	key := pbkdf2SHA256([]byte(password), salt, store.Iterations, 32)
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	if len(nonce) != aead.NonceSize() {
		return nil, fmt.Errorf("invalid wallet nonce size")
	}

	seed, err := aead.Open(nil, nonce, ciphertext, []byte(Algorithm+"|"+store.Address))
	if err != nil {
		return nil, fmt.Errorf("cannot decrypt wallet: wrong password or damaged file")
	}

	w, err := FromSeed(seed)
	if err != nil {
		return nil, err
	}

	if hex.EncodeToString(w.PublicKey.Bytes()) != store.PublicKey ||
		w.Address != store.Address {
		return nil, fmt.Errorf("wallet key integrity check failed")
	}

	return w, nil
}

var _ io.Reader = rand.Reader
EOF

cat > cmd/wallet/main.go <<'EOF'
package main

import (
	"fmt"
	"os"
	"strings"

	"pqc-network/wallet"
)

const defaultPath = "data/wallet.json"

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "ERROR:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 0 {
		return usage()
	}

	path := defaultPath
	if len(args) == 2 {
		path = args[1]
	} else if len(args) > 2 {
		return usage()
	}

	switch args[0] {
	case "create":
		return create(path)
	case "address":
		w, err := load(path)
		if err != nil {
			return err
		}
		fmt.Println(w.Address)
		return nil
	case "info":
		w, err := load(path)
		if err != nil {
			return err
		}
		fmt.Println("PQC Wallet")
		fmt.Println("Algorithm:", wallet.Algorithm)
		fmt.Println("Address:", w.Address)
		fmt.Println("Key status: decrypted in memory")
		return nil
	default:
		return usage()
	}
}

func usage() error {
	fmt.Println("PQC Wallet - ML-DSA-65")
	fmt.Println("Commands:")
	fmt.Println("  create [wallet-file]")
	fmt.Println("  address [wallet-file]")
	fmt.Println("  info [wallet-file]")
	return nil
}

func password() (string, error) {
	p := os.Getenv("PQC_WALLET_PASSWORD")
	if len(p) < 12 {
		return "", fmt.Errorf("set PQC_WALLET_PASSWORD to a password of at least 12 characters")
	}
	return p, nil
}

func create(path string) error {
	pass, err := password()
	if err != nil {
		return err
	}

	w, err := wallet.Generate()
	if err != nil {
		return err
	}
	if err := wallet.Save(path, pass, w); err != nil {
		return err
	}

	fmt.Println("PQC wallet created")
	fmt.Println("Algorithm:", wallet.Algorithm)
	fmt.Println("Address:", w.Address)
	fmt.Println("File:", path)
	fmt.Println("Permissions: 0600")
	return nil
}

func load(path string) (*wallet.Wallet, error) {
	pass, err := password()
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(pass) == "" {
		return nil, fmt.Errorf("empty password")
	}
	return wallet.Load(path, pass)
}
EOF

cat > wallet/wallet_test.go <<'EOF'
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
EOF

echo "=== Formatting ==="
gofmt -w wallet/*.go cmd/wallet/*.go

echo "=== Wallet tests ==="
go test ./wallet ./cmd/wallet

echo "=== Full project tests ==="
go test ./...

echo "=== Build wallet ==="
go build -o pqc-wallet ./cmd/wallet

echo "=== Wallet installation complete ==="
