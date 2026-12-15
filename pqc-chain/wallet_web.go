package main

import (
	"encoding/hex"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	walletpkg "pqc-chain/wallet"
)

const walletVaultPath = "wallet-data/default.vault"

func (a *webAPI) walletStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		webError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	_, err := os.Stat(walletVaultPath)
	if err == nil {
		webJSON(w, http.StatusOK, map[string]any{
			"ok": true, "exists": true, "algorithm": walletpkg.Algorithm,
		})
		return
	}
	if errors.Is(err, os.ErrNotExist) {
		webJSON(w, http.StatusOK, map[string]any{
			"ok": true, "exists": false, "algorithm": walletpkg.Algorithm,
		})
		return
	}
	webError(w, http.StatusInternalServerError, "cannot inspect wallet storage")
}

func (a *webAPI) walletCreate(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		webError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	var req struct {
		Password string `json:"password"`
	}
	if err := readJSON(w, r, &req); err != nil {
		webError(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	if len(req.Password) < 12 || len(req.Password) > 1024 {
		webError(w, http.StatusBadRequest, "password must contain 12..1024 bytes")
		return
	}

	key, address, err := walletpkg.Generate()
	if err != nil {
		webError(w, http.StatusInternalServerError, "wallet generation failed")
		return
	}

	password := []byte(req.Password)
	defer wipeWalletBytes(password)

	if err := walletpkg.SaveVault(walletVaultPath, password, key); err != nil {
		if errors.Is(err, walletpkg.ErrVaultExists) {
			webError(w, http.StatusConflict, "wallet already exists")
			return
		}
		webError(w, http.StatusInternalServerError, "wallet storage failed")
		return
	}

	webJSON(w, http.StatusCreated, map[string]any{
		"ok":        true,
		"address":   address,
		"algorithm": walletpkg.Algorithm,
		"message":   "Encrypted wallet created",
	})
}

func (a *webAPI) walletAddress(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		webError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	var req struct {
		Password string `json:"password"`
	}
	if err := readJSON(w, r, &req); err != nil {
		webError(w, http.StatusBadRequest, "invalid JSON")
		return
	}

	password := []byte(req.Password)
	defer wipeWalletBytes(password)

	key, err := walletpkg.LoadVault(walletVaultPath, password)
	if err != nil {
		webError(w, http.StatusUnauthorized, "wallet unavailable or incorrect password")
		return
	}

	address, err := walletpkg.Address(key.PublicKey().Bytes())
	if err != nil {
		webError(w, http.StatusInternalServerError, "address calculation failed")
		return
	}

	webJSON(w, http.StatusOK, map[string]any{
		"ok":        true,
		"address":   address,
		"algorithm": walletpkg.Algorithm,
	})
}

func (a *webAPI) walletSign(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		webError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	var req struct {
		Password string `json:"password"`
		To       string `json:"to"`
		Amount   uint64 `json:"amount"`
		Nonce    uint64 `json:"nonce"`
	}
	if err := readJSON(w, r, &req); err != nil {
		webError(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	req.To = strings.TrimSpace(req.To)

	if len(req.Password) < 1 || len(req.Password) > 1024 {
		webError(w, http.StatusBadRequest, "password is required")
		return
	}
	if req.Amount == 0 || req.To == "" || len(req.To) != 64 {
		webError(w, http.StatusBadRequest, "invalid destination or amount")
		return
	}
	if _, err := hex.DecodeString(req.To); err != nil {
		webError(w, http.StatusBadRequest, "destination must be a hexadecimal wallet address")
		return
	}

	password := []byte(req.Password)
	defer wipeWalletBytes(password)

	key, err := walletpkg.LoadVault(walletVaultPath, password)
	if err != nil {
		webError(w, http.StatusUnauthorized, "wallet unavailable or incorrect password")
		return
	}

	tx := walletpkg.Transfer{
		To:     req.To,
		Amount: req.Amount,
		Nonce:  req.Nonce,
	}
	if err := tx.Sign(key); err != nil {
		webError(w, http.StatusBadRequest, "transaction signing failed: "+err.Error())
		return
	}

	webJSON(w, http.StatusOK, map[string]any{
		"ok":          true,
		"transaction": tx,
		"message":     "Transaction signed locally; not broadcast or added to the chain",
	})
}

func (a *webAPI) walletVerify(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		webError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	var req struct {
		Transaction walletpkg.Transfer `json:"transaction"`
	}
	if err := readJSON(w, r, &req); err != nil {
		webError(w, http.StatusBadRequest, "invalid JSON")
		return
	}

	if err := req.Transaction.Verify(); err != nil {
		webJSON(w, http.StatusOK, map[string]any{
			"ok":      false,
			"valid":   false,
			"message": "Signature or transaction is invalid",
		})
		return
	}

	webJSON(w, http.StatusOK, map[string]any{
		"ok":      true,
		"valid":   true,
		"message": "ML-DSA-65 transaction signature is valid",
	})
}

func wipeWalletBytes(b []byte) {
	for i := range b {
		b[i] = 0
	}
}

// Keep this reference here to make the intended storage directory explicit.
var _ = filepath.Clean
