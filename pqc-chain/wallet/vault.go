package wallet

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/mldsa"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"golang.org/x/crypto/scrypt"
)

const (
	vaultVersion = 1
	vaultN       = 1 << 15
	vaultR       = 8
	vaultP       = 1
	vaultKeySize = 32
	vaultSaltLen = 16
)

var (
	ErrVaultExists  = errors.New("wallet vault already exists")
	ErrVaultInvalid = errors.New("invalid wallet vault or incorrect password")
)

type vaultFile struct {
	Version    int    `json:"version"`
	KDF        string `json:"kdf"`
	N          int    `json:"n"`
	R          int    `json:"r"`
	P          int    `json:"p"`
	Salt       string `json:"salt"`
	Nonce      string `json:"nonce"`
	Ciphertext string `json:"ciphertext"`
}

func wipe(data []byte) {
	for i := range data {
		data[i] = 0
	}
}

// SaveVault encrypts an ML-DSA-65 private-key seed.
// It never overwrites an existing vault.
func SaveVault(path string, password []byte, key *mldsa.PrivateKey) error {
	if len(password) < 12 {
		return errors.New("password must contain at least 12 bytes")
	}
	if key == nil {
		return errors.New("private key is nil")
	}
	if path == "" {
		return errors.New("vault path is empty")
	}

	seed := key.Bytes()
	defer wipe(seed)

	if len(seed) != 32 {
		return errors.New("unexpected ML-DSA-65 seed size")
	}

	salt := make([]byte, vaultSaltLen)
	if _, err := rand.Read(salt); err != nil {
		return err
	}

	derived, err := scrypt.Key(password, salt, vaultN, vaultR, vaultP, vaultKeySize)
	if err != nil {
		return err
	}
	defer wipe(derived)

	block, err := aes.NewCipher(derived)
	if err != nil {
		return err
	}

	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return err
	}

	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return err
	}

	aad := []byte("PQC-CHAIN-WALLET-VAULT-v1")
	ciphertext := gcm.Seal(nil, nonce, seed, aad)

	record := vaultFile{
		Version:    vaultVersion,
		KDF:        "scrypt",
		N:          vaultN,
		R:          vaultR,
		P:          vaultP,
		Salt:       base64.RawStdEncoding.EncodeToString(salt),
		Nonce:      base64.RawStdEncoding.EncodeToString(nonce),
		Ciphertext: base64.RawStdEncoding.EncodeToString(ciphertext),
	}

	data, err := json.MarshalIndent(record, "", "  ")
	if err != nil {
		return err
	}

	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}

	// O_EXCL prevents overwriting an existing wallet.
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		if errors.Is(err, os.ErrExist) {
			return ErrVaultExists
		}
		return err
	}

	ok := false
	defer func() {
		file.Close()
		if !ok {
			os.Remove(path)
		}
	}()

	if _, err := file.Write(data); err != nil {
		return err
	}
	if err := file.Sync(); err != nil {
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}

	ok = true
	return nil
}

// LoadVault decrypts the vault and reconstructs the ML-DSA-65 private key.
func LoadVault(path string, password []byte) (*mldsa.PrivateKey, error) {
	if len(password) < 1 {
		return nil, ErrVaultInvalid
	}

	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	data, err := io.ReadAll(io.LimitReader(file, 1<<20))
	if err != nil {
		return nil, err
	}

	var record vaultFile
	if err := json.Unmarshal(data, &record); err != nil {
		return nil, ErrVaultInvalid
	}

	if record.Version != vaultVersion ||
		record.KDF != "scrypt" ||
		record.N != vaultN ||
		record.R != vaultR ||
		record.P != vaultP {
		return nil, ErrVaultInvalid
	}

	salt, err := base64.RawStdEncoding.DecodeString(record.Salt)
	if err != nil || len(salt) != vaultSaltLen {
		return nil, ErrVaultInvalid
	}

	nonce, err := base64.RawStdEncoding.DecodeString(record.Nonce)
	if err != nil {
		return nil, ErrVaultInvalid
	}

	ciphertext, err := base64.RawStdEncoding.DecodeString(record.Ciphertext)
	if err != nil {
		return nil, ErrVaultInvalid
	}

	derived, err := scrypt.Key(password, salt, vaultN, vaultR, vaultP, vaultKeySize)
	if err != nil {
		return nil, fmt.Errorf("derive vault key: %w", err)
	}
	defer wipe(derived)

	block, err := aes.NewCipher(derived)
	if err != nil {
		return nil, ErrVaultInvalid
	}

	gcm, err := cipher.NewGCM(block)
	if err != nil || len(nonce) != gcm.NonceSize() {
		return nil, ErrVaultInvalid
	}

	seed, err := gcm.Open(nil, nonce, ciphertext, []byte("PQC-CHAIN-WALLET-VAULT-v1"))
	if err != nil {
		return nil, ErrVaultInvalid
	}
	defer wipe(seed)

	if len(seed) != 32 {
		return nil, ErrVaultInvalid
	}

	key, err := mldsa.NewPrivateKey(mldsa.MLDSA65(), seed)
	if err != nil {
		return nil, ErrVaultInvalid
	}

	return key, nil
}
