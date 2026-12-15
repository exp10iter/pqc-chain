#!/data/data/com.termux/files/usr/bin/bash
set -euo pipefail

ROOT="$HOME/pqc-infrastructure-v1/pqc-network"
cd "$ROOT"

echo "=== PQC Network repair ==="

# Переносим резервные копии за пределы Go-модуля.
mkdir -p "$HOME/pqc-network-backups"

for d in backup-v2-*; do
    if [ -d "$d" ]; then
        mv "$d" "$HOME/pqc-network-backups/"
        echo "Backup moved: $d"
    fi
done

# Резервная копия текущего node main.
mkdir -p "$HOME/pqc-network-backups/repair"
cp cmd/node/main.go "$HOME/pqc-network-backups/repair/main.go.before-repair"

# Полностью исправляем CLI.
cat > cmd/node/main.go <<'EOF'
package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"pqc-network/core"
	"pqc-network/storage"
)

const defaultDB = "data/chain-v2.json"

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
	case "init":
		path := defaultDB
		if len(args) == 2 {
			path = args[1]
		} else if len(args) > 2 {
			return usage()
		}
		return initialize(path)

	case "status":
		path := defaultDB
		if len(args) == 2 {
			path = args[1]
		} else if len(args) > 2 {
			return usage()
		}
		return status(path)

	case "add":
		if len(args) < 3 || len(args) > 4 {
			return usage()
		}

		data := args[1]
		minerAddress := args[2]
		path := defaultDB

		if len(args) == 4 {
			path = args[3]
		}

		return addBlock(path, data, minerAddress)

	default:
		return usage()
	}
}

func usage() error {
	fmt.Println("PQC Network Node")
	fmt.Println("Commands:")
	fmt.Println("  init [database]")
	fmt.Println("  status [database]")
	fmt.Println("  add \"block data\" \"miner_address\" [database]")
	return nil
}

func initialize(path string) error {
	if _, err := os.Stat(path); err == nil {
		return fmt.Errorf("database already exists: %s", path)
	} else if !os.IsNotExist(err) {
		return err
	}

	chain, err := core.NewChain(core.DefaultParams())
	if err != nil {
		return err
	}

	if err := storage.SaveChain(path, chain); err != nil {
		return err
	}

	fmt.Println("PQC blockchain initialized")
	fmt.Println("Database:", path)
	fmt.Println("Genesis:", chain.LastBlock().Hash)
	return nil
}

func status(path string) error {
	chain, err := storage.LoadChain(path)
	if err != nil {
		return err
	}

	last := chain.LastBlock()

	fmt.Println("PQC Network Node")
	fmt.Println("----------------")
	fmt.Println("Status: VALID")
	fmt.Println("Database:", path)
	fmt.Println("Blocks:", len(chain.Blocks))
	fmt.Println("Height:", last.Index)
	fmt.Println("Last hash:", last.Hash)
	fmt.Println("Timestamp:", last.Timestamp)
	fmt.Println("Difficulty:", last.Difficulty)

	return nil
}

func addBlock(path, data, minerAddress string) error {
	if strings.TrimSpace(data) == "" {
		return fmt.Errorf("block data cannot be empty")
	}
	if strings.TrimSpace(minerAddress) == "" {
		return fmt.Errorf("miner address cannot be empty")
	}

	chain, err := storage.LoadChain(path)
	if err != nil {
		return fmt.Errorf("load blockchain: %w", err)
	}

	block, err := chain.AddBlock(data, minerAddress)
	if err != nil {
		return fmt.Errorf("mine block: %w", err)
	}

	if err := storage.SaveChain(path, chain); err != nil {
		return fmt.Errorf("save blockchain: %w", err)
	}

	fmt.Println("Block successfully mined")
	fmt.Println("Height:", block.Index)
	fmt.Println("Hash:", block.Hash)
	fmt.Println("Nonce:", block.Nonce)
	fmt.Println("Miner:", minerAddress)
	fmt.Println("Reward:", block.Transactions[0].Outputs[0].Amount)
	fmt.Println("Database:", filepath.Clean(path))

	return nil
}
EOF

# Обновляем старые вызовы AddBlock в тестах storage.
python3 - <<'PY'
from pathlib import Path

p = Path("storage/chain_test.go")
s = p.read_text()

s = s.replace(
    'chain.AddBlock("storage test block")',
    'chain.AddBlock("storage test block", "pqc1storage-test")'
)
s = s.replace(
    'chain.AddBlock("original")',
    'chain.AddBlock("original", "pqc1storage-test")'
)

p.write_text(s)
PY

echo "=== Formatting ==="
gofmt -w core/*.go crypto/*.go ledger/*.go storage/*.go cmd/node/*.go

echo "=== Running tests ==="
go test ./...

echo "=== Building node ==="
go build -o pqc-node ./cmd/node

echo "=== Repair finished ==="
