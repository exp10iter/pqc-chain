package main

import (
	"crypto/mldsa"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"os"

	"golang.org/x/crypto/sha3"
)

func main() {
	out := flag.String("out", "participants.key", "private key output file")
	flag.Parse()

	if _, err := os.Stat(*out); err == nil {
		fmt.Fprintln(os.Stderr, "ERROR: файл уже существует. Перезапись запрещена.")
		os.Exit(1)
	} else if !errors.Is(err, os.ErrNotExist) {
		fmt.Fprintln(os.Stderr, "ERROR:", err)
		os.Exit(1)
	}

	key, err := mldsa.GenerateKey(mldsa.MLDSA65())
	if err != nil {
		fmt.Fprintln(os.Stderr, "Key generation failed:", err)
		os.Exit(1)
	}

	// Сохраняем только закрытые данные ключа.
	privateData := key.Bytes()

	f, err := os.OpenFile(
		*out,
		os.O_WRONLY|os.O_CREATE|os.O_EXCL,
		0600,
	)
	if err != nil {
		fmt.Fprintln(os.Stderr, "Cannot save private key:", err)
		os.Exit(1)
	}

	if _, err := f.Write(privateData); err != nil {
		f.Close()
		os.Remove(*out)
		fmt.Fprintln(os.Stderr, "Write failed:", err)
		os.Exit(1)
	}

	if err := f.Sync(); err != nil {
		f.Close()
		os.Remove(*out)
		fmt.Fprintln(os.Stderr, "Sync failed:", err)
		os.Exit(1)
	}

	if err := f.Close(); err != nil {
		os.Remove(*out)
		fmt.Fprintln(os.Stderr, "Close failed:", err)
		os.Exit(1)
	}

	publicKey := key.PublicKey().Bytes()
	addressHash := sha3.Sum256(publicKey)

	fmt.Println("PQC-CHAIN OFFLINE WALLET")
	fmt.Println("Algorithm: ML-DSA-65")
	fmt.Println("Address:", hex.EncodeToString(addressHash[:]))
	fmt.Println("Public key:", hex.EncodeToString(publicKey))
	fmt.Println("Private key saved:", *out)
	fmt.Println("Permissions: 0600")
	fmt.Println()
	fmt.Println("IMPORTANT: Keep this private key offline.")
}
