#!/data/data/com.termux/files/usr/bin/bash
set -euo pipefail

EXPECTED="398f371dab5c1bf6c445adcd674db6ff4d3c916382058f195ec0e2eb5acd50a8"
CHAIN="data/chain-v2.json"
BACKUP="$HOME/pqc-network-backups/transfers-$(date +%Y%m%d-%H%M%S)"

echo "=== PQC Network: transaction upgrade ==="

if [ ! -f "$CHAIN" ]; then
  echo "ERROR: chain file not found"
  exit 1
fi

BEFORE="$(sha256sum "$CHAIN" | awk '{print $1}')"
if [ "$BEFORE" != "$EXPECTED" ]; then
  echo "ERROR: chain checksum mismatch; no files changed"
  echo "Expected: $EXPECTED"
  echo "Actual:   $BEFORE"
  exit 1
fi

mkdir -p "$BACKUP"
for f in core/chain.go ledger/chain_utxo.go storage/chain.go cmd/wallet/main.go; do
  mkdir -p "$BACKUP/$(dirname "$f")"
  cp -p "$f" "$BACKUP/$f"
done
cp -p "$CHAIN" "$BACKUP/chain-v2.json"

export PROJECT="$PWD"

python3 <<'PY'
import os
from pathlib import Path

root = Path(os.environ["PROJECT"])

files = {}

files["core/chain.go"] = r'''package core

import (
	"fmt"
	"math"
	"reflect"
	"time"
)

const GenesisTimestamp int64 = 1735689600
const GenesisData = "PQC genesis block v0.2"

type Chain struct {
	Params Params  `json:"params"`
	Blocks []Block `json:"blocks"`
}

func NewChain(p Params) (*Chain, error) {
	if err := p.Validate(); err != nil {
		return nil, err
	}
	genesis, err := MineBlock(0, GenesisTimestamp, "", GenesisData, p)
	if err != nil {
		return nil, err
	}
	return &Chain{Params: p, Blocks: []Block{genesis}}, nil
}

func (c *Chain) LastBlock() Block {
	return c.Blocks[len(c.Blocks)-1]
}

func (c *Chain) issuedSupply() (uint64, error) {
	var issued uint64
	for i := 1; i < len(c.Blocks); i++ {
		if len(c.Blocks[i].Transactions) == 0 {
			return 0, fmt.Errorf("block %d has no coinbase", i)
		}
		for _, output := range c.Blocks[i].Transactions[0].Outputs {
			if math.MaxUint64-issued < output.Amount {
				return 0, fmt.Errorf("issued supply overflow")
			}
			issued += output.Amount
		}
	}
	return issued, nil
}

func (c *Chain) AddBlock(data, minerAddress string) (Block, error) {
	return c.AddBlockWithTransactions(data, minerAddress, nil)
}

// AddBlockWithTransactions creates a block with coinbase first,
// followed by regular transactions. Full UTXO validation is performed
// by ledger.BuildUTXO when the chain is saved or loaded.
func (c *Chain) AddBlockWithTransactions(data, minerAddress string, txs []Transaction) (Block, error) {
	if len(c.Blocks) == 0 {
		return Block{}, fmt.Errorf("chain has no genesis block")
	}
	if minerAddress == "" {
		return Block{}, fmt.Errorf("miner address is empty")
	}

	prev := c.LastBlock()
	height := prev.Index + 1

	issued, err := c.issuedSupply()
	if err != nil {
		return Block{}, err
	}
	reward, err := BlockSubsidy(height, c.Params, issued)
	if err != nil {
		return Block{}, err
	}
	if reward == 0 {
		return Block{}, fmt.Errorf("no block subsidy remains")
	}

	coinbase := Transaction{
		Coinbase: true,
		Outputs: []TxOutput{{Address: minerAddress, Amount: reward}},
	}
	if err := coinbase.ValidateStructure(); err != nil {
		return Block{}, err
	}

	transactions := make([]Transaction, 0, len(txs)+1)
	transactions = append(transactions, coinbase)
	for i, tx := range txs {
		if tx.Coinbase {
			return Block{}, fmt.Errorf("regular transaction %d is coinbase", i)
		}
		if err := tx.ValidateStructure(); err != nil {
			return Block{}, fmt.Errorf("invalid transaction %d: %w", i, err)
		}
		transactions = append(transactions, tx)
	}

	now := time.Now().Unix()
	if now <= prev.Timestamp {
		now = prev.Timestamp + 1
	}

	next, err := MineBlockWithTransactions(
		height, now, prev.Hash, data, transactions, c.Params,
	)
	if err != nil {
		return Block{}, err
	}
	c.Blocks = append(c.Blocks, next)
	return next, nil
}

func (c *Chain) Validate() error {
	if err := c.Params.Validate(); err != nil {
		return err
	}
	if len(c.Blocks) == 0 {
		return fmt.Errorf("empty chain")
	}

	expectedGenesis, err := MineBlock(0, GenesisTimestamp, "", GenesisData, c.Params)
	if err != nil {
		return err
	}
	if !reflect.DeepEqual(c.Blocks[0], expectedGenesis) {
		return fmt.Errorf("genesis block mismatch")
	}

	var issued uint64

	for i := 1; i < len(c.Blocks); i++ {
		prev, curr := c.Blocks[i-1], c.Blocks[i]

		if curr.Index != prev.Index+1 {
			return fmt.Errorf("invalid block index at position %d", i)
		}
		if curr.PrevHash != prev.Hash {
			return fmt.Errorf("invalid previous hash at block %d", curr.Index)
		}
		if curr.Timestamp <= prev.Timestamp {
			return fmt.Errorf("invalid timestamp at block %d", curr.Index)
		}
		if curr.Difficulty != c.Params.DifficultyBits {
			return fmt.Errorf("unexpected difficulty at block %d", curr.Index)
		}
		if len(curr.Transactions) == 0 {
			return fmt.Errorf("block %d has no coinbase transaction", curr.Index)
		}

		coinbase := curr.Transactions[0]
		if !coinbase.Coinbase {
			return fmt.Errorf("block %d has no leading coinbase transaction", curr.Index)
		}
		if err := coinbase.ValidateStructure(); err != nil {
			return fmt.Errorf("invalid coinbase at block %d: %w", curr.Index, err)
		}
		for j, tx := range curr.Transactions[1:] {
			if tx.Coinbase {
				return fmt.Errorf("unexpected coinbase at block %d transaction %d", curr.Index, j+1)
			}
			if err := tx.ValidateStructure(); err != nil {
				return fmt.Errorf("invalid transaction at block %d transaction %d: %w", curr.Index, j+1, err)
			}
		}

		reward, err := BlockSubsidy(curr.Index, c.Params, issued)
		if err != nil {
			return err
		}

		var total uint64
		for _, output := range coinbase.Outputs {
			if math.MaxUint64-total < output.Amount {
				return fmt.Errorf("coinbase amount overflow at block %d", curr.Index)
			}
			total += output.Amount
		}
		if total != reward {
			return fmt.Errorf("invalid coinbase reward at block %d: got %d, want %d", curr.Index, total, reward)
		}
		if math.MaxUint64-issued < total {
			return fmt.Errorf("issued supply overflow")
		}
		issued += total
		if issued > c.Params.MaxSupply {
			return fmt.Errorf("maximum supply exceeded at block %d", curr.Index)
		}

		if curr.Hash != curr.CalculateHash(c.Params.NetworkID) {
			return fmt.Errorf("hash mismatch at block %d", curr.Index)
		}
		if !HasValidProof(curr.Hash, curr.Difficulty) {
			return fmt.Errorf("invalid proof of work at block %d", curr.Index)
		}
	}
	return nil
}
'''

files["ledger/chain_utxo.go"] = r'''package ledger

import (
	"crypto/sha3"
	"encoding/hex"
	"fmt"
	"math"

	"pqc-network/core"
)

func CoinbaseOutPointID(tx core.Transaction, height uint64) (string, error) {
	txID, err := tx.ID()
	if err != nil {
		return "", err
	}
	payload := fmt.Sprintf("PQC-COINBASE-UTXO-v1|%d|%s", height, txID)
	hash := sha3.Sum256([]byte(payload))
	return hex.EncodeToString(hash[:]), nil
}

// BuildUTXO replays the entire chain. Regular transactions are applied
// before the current block's coinbase, preventing same-block reward spends.
func BuildUTXO(chain *core.Chain) (*UTXOSet, error) {
	if chain == nil {
		return nil, fmt.Errorf("nil blockchain")
	}
	if err := chain.Validate(); err != nil {
		return nil, fmt.Errorf("blockchain validation failed: %w", err)
	}

	set := NewUTXOSet()
	seenTx := make(map[string]bool)

	for _, block := range chain.Blocks {
		if len(block.Transactions) == 0 {
			if block.Index == 0 {
				continue
			}
			return nil, fmt.Errorf("block %d has no transactions", block.Index)
		}

		coinbase := block.Transactions[0]
		if !coinbase.Coinbase {
			return nil, fmt.Errorf("block %d has no leading coinbase", block.Index)
		}

		for _, tx := range block.Transactions[1:] {
			if tx.Coinbase {
				return nil, fmt.Errorf("unexpected coinbase in block %d", block.Index)
			}

			txID, err := tx.ID()
			if err != nil {
				return nil, err
			}
			if seenTx[txID] {
				return nil, fmt.Errorf("duplicate transaction: %s", txID)
			}

			var inTotal, outTotal uint64
			for _, input := range tx.Inputs {
				output, ok := set.Outputs[input.Previous]
				if !ok {
					return nil, fmt.Errorf("transaction %s spends missing output", txID)
				}
				if math.MaxUint64-inTotal < output.Amount {
					return nil, fmt.Errorf("transaction input overflow")
				}
				inTotal += output.Amount
			}
			for _, output := range tx.Outputs {
				if math.MaxUint64-outTotal < output.Amount {
					return nil, fmt.Errorf("transaction output overflow")
				}
				outTotal += output.Amount
			}
			if inTotal != outTotal {
				return nil, fmt.Errorf("transaction %s: fees and value burning are disabled; inputs %d, outputs %d", txID, inTotal, outTotal)
			}

			if err := set.Apply(tx, chain.Params.NetworkID); err != nil {
				return nil, fmt.Errorf("transaction %s rejected: %w", txID, err)
			}
			seenTx[txID] = true
		}

		coinbaseID, err := CoinbaseOutPointID(coinbase, block.Index)
		if err != nil {
			return nil, fmt.Errorf("calculate coinbase ID: %w", err)
		}
		for i, output := range coinbase.Outputs {
			point := core.OutPoint{TxID: coinbaseID, Index: uint32(i)}
			if _, exists := set.Outputs[point]; exists {
				return nil, fmt.Errorf("duplicate coinbase UTXO: %s:%d", coinbaseID, i)
			}
			set.Outputs[point] = output
		}
	}
	return set, nil
}
'''

files["storage/chain.go"] = r'''package storage

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"pqc-network/core"
	"pqc-network/ledger"
)

const maxChainFileSize = 64 << 20

func validateFullChain(chain *core.Chain) error {
	if err := chain.Validate(); err != nil {
		return err
	}
	if _, err := ledger.BuildUTXO(chain); err != nil {
		return fmt.Errorf("UTXO/signature validation failed: %w", err)
	}
	return nil
}

func SaveChain(path string, chain *core.Chain) error {
	if chain == nil {
		return fmt.Errorf("nil chain")
	}
	if err := validateFullChain(chain); err != nil {
		return fmt.Errorf("refusing to save invalid chain: %w", err)
	}

	data, err := json.MarshalIndent(chain, "", "  ")
	if err != nil {
		return fmt.Errorf("encode chain: %w", err)
	}
	if int64(len(data)) > maxChainFileSize {
		return fmt.Errorf("chain file exceeds size limit")
	}

	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return fmt.Errorf("create storage directory: %w", err)
	}
	tmp, err := os.CreateTemp(dir, ".chain-*.tmp")
	if err != nil {
		return fmt.Errorf("create temporary file: %w", err)
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)

	if err := tmp.Chmod(0600); err != nil {
		tmp.Close()
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return fmt.Errorf("write chain: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return fmt.Errorf("sync chain: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close chain: %w", err)
	}
	if err := os.Rename(tmpName, path); err != nil {
		return fmt.Errorf("replace chain file: %w", err)
	}
	if d, err := os.Open(dir); err == nil {
		_ = d.Sync()
		_ = d.Close()
	}
	return nil
}

func LoadChain(path string) (*core.Chain, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, fmt.Errorf("stat chain file: %w", err)
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("chain path is not a regular file")
	}
	if info.Size() > maxChainFileSize {
		return nil, fmt.Errorf("chain file exceeds size limit")
	}

	file, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open chain: %w", err)
	}
	defer file.Close()

	decoder := json.NewDecoder(io.LimitReader(file, maxChainFileSize+1))
	decoder.DisallowUnknownFields()

	var chain core.Chain
	if err := decoder.Decode(&chain); err != nil {
		return nil, fmt.Errorf("decode chain: %w", err)
	}
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		return nil, fmt.Errorf("unexpected trailing data in chain file")
	}
	if err := validateFullChain(&chain); err != nil {
		return nil, fmt.Errorf("chain validation failed: %w", err)
	}
	return &chain, nil
}
'''

files["cmd/wallet/main.go"] = r'''package main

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
		if len(args) >= 2 { wp = args[1] }
		if len(args) == 3 { cp = args[2] }
		return balance(wp, cp)

	case "send":
		if len(args) < 3 || len(args) > 5 {
			return usage()
		}
		wp, cp := defaultPath, defaultChainPath
		if len(args) >= 4 { wp = args[3] }
		if len(args) == 5 { cp = args[4] }
		return send(args[1], args[2], wp, cp)

	case "create", "address", "info":
		path := defaultPath
		if len(args) == 2 { path = args[1] } else if len(args) > 2 { return usage() }
		switch args[0] {
		case "create":
			return create(path)
		case "address":
			w, err := load(path)
			if err != nil { return err }
			fmt.Println(w.Address)
			return nil
		case "info":
			w, err := load(path)
			if err != nil { return err }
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
	if err != nil { return err }
	w, err := wallet.Generate()
	if err != nil { return err }
	if err := wallet.Save(path, pass, w); err != nil { return err }
	fmt.Println("PQC wallet created")
	fmt.Println("Algorithm:", wallet.Algorithm)
	fmt.Println("Address:", w.Address)
	fmt.Println("File:", path)
	fmt.Println("Permissions: 0600")
	return nil
}

func load(path string) (*wallet.Wallet, error) {
	pass, err := password()
	if err != nil { return nil, err }
	if strings.TrimSpace(pass) == "" { return nil, fmt.Errorf("empty password") }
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
	if err != nil { return 0, fmt.Errorf("invalid whole amount") }
	frac := ""
	if len(parts) == 2 { frac = parts[1] }
	if len(frac) > 8 { return 0, fmt.Errorf("maximum precision is 8 decimal places") }
	for len(frac) < 8 { frac += "0" }
	var fractional uint64
	if frac != "" {
		fractional, err = strconv.ParseUint(frac, 10, 64)
		if err != nil { return 0, fmt.Errorf("invalid fractional amount") }
	}
	if whole > math.MaxUint64/core.Coin {
		return 0, fmt.Errorf("amount overflow")
	}
	units := whole * core.Coin
	if math.MaxUint64-units < fractional {
		return 0, fmt.Errorf("amount overflow")
	}
	units += fractional
	if units == 0 { return 0, fmt.Errorf("amount must be greater than zero") }
	return units, nil
}

func send(recipient, amountText, walletPath, chainPath string) error {
	if recipient == "" { return fmt.Errorf("recipient address is empty") }
	amount, err := parseAmount(amountText)
	if err != nil { return err }

	w, err := load(walletPath)
	if err != nil { return fmt.Errorf("load wallet: %w", err) }
	chain, err := storage.LoadChain(chainPath)
	if err != nil { return fmt.Errorf("load blockchain: %w", err) }

	set, err := ledger.BuildUTXO(chain)
	if err != nil { return fmt.Errorf("rebuild UTXO: %w", err) }

	type item struct {
		point core.OutPoint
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
		if math.MaxUint64-total < coin.amount { return fmt.Errorf("wallet balance overflow") }
		total += coin.amount
		inputs = append(inputs, core.TxInput{Previous: coin.point})
		if total >= amount { break }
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
	if err != nil { return err }

	_, err = chain.AddBlockWithTransactions(
		"local transfer "+txID, w.Address, []core.Transaction{tx},
	)
	if err != nil { return fmt.Errorf("mine transfer block: %w", err) }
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
	if err != nil { return fmt.Errorf("load wallet: %w", err) }
	chain, err := storage.LoadChain(chainPath)
	if err != nil { return fmt.Errorf("load blockchain: %w", err) }
	set, err := ledger.BuildUTXO(chain)
	if err != nil { return fmt.Errorf("rebuild UTXO: %w", err) }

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
		if output.Address == address { count++ }
	}
	return count
}
'''

for name, content in files.items():
    path = root / name
    path.write_text(content, encoding="utf-8")
    print("UPDATED", name)
PY

echo "=== Formatting ==="
gofmt -w core/chain.go ledger/chain_utxo.go storage/chain.go cmd/wallet/main.go

echo "=== Tests ==="
go test ./...

echo "=== Builds ==="
go build -o pqc-node ./cmd/node
go build -o pqc-wallet ./cmd/wallet

AFTER="$(sha256sum "$CHAIN" | awk '{print $1}')"
if [ "$AFTER" != "$EXPECTED" ]; then
  echo "ERROR: chain file changed unexpectedly"
  echo "Expected: $EXPECTED"
  echo "Actual:   $AFTER"
  echo "Backup: $BACKUP"
  exit 1
fi

echo
echo "=== INSTALLATION SUCCESS ==="
echo "Backup: $BACKUP"
echo "Chain checksum unchanged: $AFTER"
echo "Executables: pqc-node, pqc-wallet"
