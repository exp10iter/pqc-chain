package main

import (
	"fmt"
	"math"
	"os"
	"sort"
	"strconv"
	"strings"

	"pqc-network/core"
	"pqc-network/ledger"
	"pqc-network/storage"
	"pqc-network/wallet"
)

const (
	defaultPath      = "data/wallet.json"
	defaultChainPath = "data/chain-v2.json"
)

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

	switch args[0] {
	case "balance":
		if len(args) > 3 {
			return usage()
		}
		wp, cp := defaultPath, defaultChainPath
		if len(args) >= 2 {
			wp = args[1]
		}
		if len(args) == 3 {
			cp = args[2]
		}
		return balance(wp, cp)

	case "send":
		if len(args) < 3 || len(args) > 5 {
			return usage()
		}
		wp, cp := defaultPath, defaultChainPath
		if len(args) >= 4 {
			wp = args[3]
		}
		if len(args) == 5 {
			cp = args[4]
		}
		return send(args[1], args[2], wp, cp)

	case "create", "address", "info":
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
		}
	}
	return usage()
}

func usage() error {
	fmt.Println("PQC Wallet - ML-DSA-65")
	fmt.Println("  create [wallet-file]")
	fmt.Println("  address [wallet-file]")
	fmt.Println("  info [wallet-file]")
	fmt.Println("  balance [wallet-file] [chain-file]")
	fmt.Println("  send <recipient> <amount_PQC> [wallet-file] [chain-file]")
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

func parseAmount(value string) (uint64, error) {
	if strings.HasPrefix(value, "-") || strings.HasPrefix(value, "+") {
		return 0, fmt.Errorf("amount must be positive")
	}
	parts := strings.Split(value, ".")
	if len(parts) > 2 || parts[0] == "" {
		return 0, fmt.Errorf("invalid amount format")
	}
	whole, err := strconv.ParseUint(parts[0], 10, 64)
	if err != nil {
		return 0, fmt.Errorf("invalid whole amount")
	}
	frac := ""
	if len(parts) == 2 {
		frac = parts[1]
	}
	if len(frac) > 8 {
		return 0, fmt.Errorf("maximum precision is 8 decimal places")
	}
	for len(frac) < 8 {
		frac += "0"
	}
	var fractional uint64
	if frac != "" {
		fractional, err = strconv.ParseUint(frac, 10, 64)
		if err != nil {
			return 0, fmt.Errorf("invalid fractional amount")
		}
	}
	if whole > math.MaxUint64/core.Coin {
		return 0, fmt.Errorf("amount overflow")
	}
	units := whole * core.Coin
	if math.MaxUint64-units < fractional {
		return 0, fmt.Errorf("amount overflow")
	}
	units += fractional
	if units == 0 {
		return 0, fmt.Errorf("amount must be greater than zero")
	}
	return units, nil
}

func send(recipient, amountText, walletPath, chainPath string) error {
	if recipient == "" {
		return fmt.Errorf("recipient address is empty")
	}
	amount, err := parseAmount(amountText)
	if err != nil {
		return err
	}

	w, err := load(walletPath)
	if err != nil {
		return fmt.Errorf("load wallet: %w", err)
	}
	chain, err := storage.LoadChain(chainPath)
	if err != nil {
		return fmt.Errorf("load blockchain: %w", err)
	}

	set, err := ledger.BuildUTXO(chain)
	if err != nil {
		return fmt.Errorf("rebuild UTXO: %w", err)
	}

	type item struct {
		point  core.OutPoint
		amount uint64
	}
	var available []item
	for point, output := range set.Outputs {
		if output.Address == w.Address {
			available = append(available, item{point: point, amount: output.Amount})
		}
	}
	sort.Slice(available, func(i, j int) bool {
		if available[i].point.TxID == available[j].point.TxID {
			return available[i].point.Index < available[j].point.Index
		}
		return available[i].point.TxID < available[j].point.TxID
	})

	var total uint64
	var inputs []core.TxInput
	for _, coin := range available {
		if math.MaxUint64-total < coin.amount {
			return fmt.Errorf("wallet balance overflow")
		}
		total += coin.amount
		inputs = append(inputs, core.TxInput{Previous: coin.point})
		if total >= amount {
			break
		}
	}
	if total < amount {
		return fmt.Errorf("insufficient funds: have %d minimal units, need %d", total, amount)
	}

	outputs := []core.TxOutput{{Address: recipient, Amount: amount}}
	if change := total - amount; change > 0 {
		outputs = append(outputs, core.TxOutput{Address: w.Address, Amount: change})
	}
	tx := core.Transaction{Inputs: inputs, Outputs: outputs}

	for i := range tx.Inputs {
		if err := w.SignInput(chain.Params.NetworkID, &tx, i); err != nil {
			return fmt.Errorf("sign input %d: %w", i, err)
		}
	}

	// Validate against a reconstructed copy before mining.
	if err := set.Apply(tx, chain.Params.NetworkID); err != nil {
		return fmt.Errorf("transaction validation failed: %w", err)
	}

	txID, err := tx.ID()
	if err != nil {
		return err
	}

	_, err = chain.AddBlockWithTransactions(
		"local transfer "+txID, w.Address, []core.Transaction{tx},
	)
	if err != nil {
		return fmt.Errorf("mine transfer block: %w", err)
	}
	if err := storage.SaveChain(chainPath, chain); err != nil {
		return fmt.Errorf("save chain: %w", err)
	}

	fmt.Println("PQC transfer included in a locally mined block")
	fmt.Println("Transaction:", txID)
	fmt.Println("From:", w.Address)
	fmt.Println("To:", recipient)
	fmt.Printf("Amount: %d.%08d PQC\n", amount/core.Coin, amount%core.Coin)
	fmt.Printf("Change: %d.%08d PQC\n", (total-amount)/core.Coin, (total-amount)%core.Coin)
	fmt.Println("Chain height:", chain.LastBlock().Index)
	fmt.Println("Database:", chainPath)
	fmt.Println("Note: this is local block creation, not P2P broadcasting.")
	return nil
}

func balance(walletPath, chainPath string) error {
	w, err := load(walletPath)
	if err != nil {
		return fmt.Errorf("load wallet: %w", err)
	}
	chain, err := storage.LoadChain(chainPath)
	if err != nil {
		return fmt.Errorf("load blockchain: %w", err)
	}
	set, err := ledger.BuildUTXO(chain)
	if err != nil {
		return fmt.Errorf("rebuild UTXO: %w", err)
	}

	units := set.Balance(w.Address)
	fmt.Println("PQC Wallet Balance")
	fmt.Println("------------------")
	fmt.Println("Address:", w.Address)
	fmt.Printf("Balance: %d.%08d PQC\n", units/core.Coin, units%core.Coin)
	fmt.Println("UTXO outputs:", countAddressOutputs(set, w.Address))
	fmt.Println("Chain height:", chain.LastBlock().Index)
	fmt.Println("Chain status: VALID")
	fmt.Println("Database:", chainPath)
	return nil
}

func countAddressOutputs(set *ledger.UTXOSet, address string) int {
	count := 0
	for _, output := range set.Outputs {
		if output.Address == address {
			count++
		}
	}
	return count
}
