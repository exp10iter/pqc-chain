#!/data/data/com.termux/files/usr/bin/bash
set -euo pipefail

ROOT="$HOME/pqc-infrastructure-v1/pqc-network"
cd "$ROOT"

echo "=== PQC Network v2 installer ==="

for f in core/transaction.go core/block.go core/chain.go core/core_test.go cmd/node/main.go; do
    if [ ! -f "$f" ]; then
        echo "ERROR: missing file: $f"
        exit 1
    fi
done

BACKUP="backup-v2-$(date +%Y%m%d-%H%M%S)"
mkdir -p "$BACKUP"/{core,cmd/node}

cp core/transaction.go "$BACKUP/core/"
cp core/block.go "$BACKUP/core/"
cp core/chain.go "$BACKUP/core/"
cp core/core_test.go "$BACKUP/core/"
cp cmd/node/main.go "$BACKUP/cmd/node/"

echo "Backup: $BACKUP"

cat > core/transaction.go <<'EOF'
package core

import (
	"crypto/sha3"
	"encoding/hex"
	"encoding/json"
	"fmt"
)

type OutPoint struct {
	TxID  string `json:"txid"`
	Index uint32 `json:"index"`
}

type TxInput struct {
	Previous  OutPoint `json:"previous"`
	PublicKey []byte   `json:"public_key"`
	Signature []byte   `json:"signature"`
}

type TxOutput struct {
	Address string `json:"address"`
	Amount  uint64 `json:"amount"`
}

type Transaction struct {
	Coinbase bool       `json:"coinbase,omitempty"`
	Inputs   []TxInput  `json:"inputs"`
	Outputs  []TxOutput `json:"outputs"`
}

func (tx Transaction) ID() (string, error) {
	data, err := json.Marshal(tx)
	if err != nil {
		return "", err
	}
	hash := sha3.Sum256(data)
	return hex.EncodeToString(hash[:]), nil
}

func (tx Transaction) ValidateStructure() error {
	if len(tx.Outputs) == 0 {
		return fmt.Errorf("transaction has no outputs")
	}
	if tx.Coinbase && len(tx.Inputs) != 0 {
		return fmt.Errorf("coinbase transaction must not have inputs")
	}
	if !tx.Coinbase && len(tx.Inputs) == 0 {
		return fmt.Errorf("regular transaction must have inputs")
	}

	seen := make(map[OutPoint]bool)
	for i, output := range tx.Outputs {
		if output.Address == "" {
			return fmt.Errorf("output %d has empty address", i)
		}
		if output.Amount == 0 {
			return fmt.Errorf("output %d has zero amount", i)
		}
	}
	for i, input := range tx.Inputs {
		if input.Previous.TxID == "" {
			return fmt.Errorf("input %d has empty txid", i)
		}
		if seen[input.Previous] {
			return fmt.Errorf("duplicate input")
		}
		seen[input.Previous] = true
	}
	return nil
}
EOF

cat > core/block.go <<'EOF'
package core

import (
	"bytes"
	"crypto/sha3"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
)

type Block struct {
	Index        uint64        `json:"index"`
	Timestamp    int64         `json:"timestamp"`
	PrevHash     string        `json:"prev_hash"`
	Data         string        `json:"data"`
	Transactions []Transaction `json:"transactions"`
	Nonce        uint64        `json:"nonce"`
	Difficulty   uint8         `json:"difficulty"`
	Hash         string        `json:"hash"`
}

func (b Block) header(networkID string) []byte {
	var buf bytes.Buffer
	writeBytes := func(v []byte) {
		_ = binary.Write(&buf, binary.BigEndian, uint32(len(v)))
		_, _ = buf.Write(v)
	}

	writeBytes([]byte(networkID))
	_ = binary.Write(&buf, binary.BigEndian, b.Index)
	_ = binary.Write(&buf, binary.BigEndian, b.Timestamp)
	writeBytes([]byte(b.PrevHash))
	writeBytes([]byte(b.Data))

	txData, _ := json.Marshal(b.Transactions)
	writeBytes(txData)

	_ = binary.Write(&buf, binary.BigEndian, b.Nonce)
	_ = binary.Write(&buf, binary.BigEndian, b.Difficulty)
	return buf.Bytes()
}

func (b Block) CalculateHash(networkID string) string {
	sum := sha3.Sum256(b.header(networkID))
	return hex.EncodeToString(sum[:])
}

func HasValidProof(hashHex string, difficulty uint8) bool {
	raw, err := hex.DecodeString(hashHex)
	if err != nil || len(raw) != 32 || difficulty > 32 {
		return false
	}

	fullBytes := int(difficulty / 8)
	remainingBits := difficulty % 8

	for i := 0; i < fullBytes; i++ {
		if raw[i] != 0 {
			return false
		}
	}
	if remainingBits > 0 {
		mask := byte(0xFF << (8 - remainingBits))
		if raw[fullBytes]&mask != 0 {
			return false
		}
	}
	return true
}

func MineBlock(index uint64, timestamp int64, prevHash, data string, p Params) (Block, error) {
	return MineBlockWithTransactions(index, timestamp, prevHash, data, nil, p)
}

func MineBlockWithTransactions(index uint64, timestamp int64, prevHash, data string, transactions []Transaction, p Params) (Block, error) {
	if err := p.Validate(); err != nil {
		return Block{}, err
	}

	b := Block{
		Index:        index,
		Timestamp:    timestamp,
		PrevHash:     prevHash,
		Data:         data,
		Transactions: transactions,
		Difficulty:   p.DifficultyBits,
	}

	for nonce := uint64(0); ; nonce++ {
		b.Nonce = nonce
		b.Hash = b.CalculateHash(p.NetworkID)
		if HasValidProof(b.Hash, b.Difficulty) {
			return b, nil
		}
		if nonce == ^uint64(0) {
			return Block{}, fmt.Errorf("nonce space exhausted")
		}
	}
}
EOF

cat > core/chain.go <<'EOF'
package core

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

func (c *Chain) AddBlock(data, minerAddress string) (Block, error) {
	if len(c.Blocks) == 0 {
		return Block{}, fmt.Errorf("chain has no genesis block")
	}
	if minerAddress == "" {
		return Block{}, fmt.Errorf("miner address is empty")
	}

	prev := c.LastBlock()
	height := prev.Index + 1
	var issued uint64

	for i := 1; i < len(c.Blocks); i++ {
		for _, tx := range c.Blocks[i].Transactions {
			for _, output := range tx.Outputs {
				if math.MaxUint64-issued < output.Amount {
					return Block{}, fmt.Errorf("issued supply overflow")
				}
				issued += output.Amount
			}
		}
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
		Outputs: []TxOutput{{
			Address: minerAddress,
			Amount:  reward,
		}},
	}
	if err := coinbase.ValidateStructure(); err != nil {
		return Block{}, err
	}

	now := time.Now().Unix()
	if now <= prev.Timestamp {
		now = prev.Timestamp + 1
	}

	next, err := MineBlockWithTransactions(
		height, now, prev.Hash, data, []Transaction{coinbase}, c.Params,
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
		if len(curr.Transactions) != 1 {
			return fmt.Errorf("block %d must contain exactly one coinbase transaction", curr.Index)
		}

		coinbase := curr.Transactions[0]
		if !coinbase.Coinbase {
			return fmt.Errorf("block %d has no coinbase transaction", curr.Index)
		}
		if err := coinbase.ValidateStructure(); err != nil {
			return fmt.Errorf("invalid coinbase at block %d: %w", curr.Index, err)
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
EOF

cat > core/core_test.go <<'EOF'
package core

import "testing"

func TestBlockRewardHalving(t *testing.T) {
	p := DefaultParams()
	tests := []struct {
		height uint64
		want   uint64
	}{
		{0, 50 * Coin},
		{209999, 50 * Coin},
		{210000, 25 * Coin},
		{420000, 12*Coin + 50000000},
	}
	for _, tt := range tests {
		if got := BlockReward(tt.height, p); got != tt.want {
			t.Fatalf("reward at height %d: got %d, want %d", tt.height, got, tt.want)
		}
	}
}

func TestChainMiningAndValidation(t *testing.T) {
	p := DefaultParams()
	p.DifficultyBits = 8

	chain, err := NewChain(p)
	if err != nil {
		t.Fatal(err)
	}
	block, err := chain.AddBlock("test block", "pqc1miner")
	if err != nil {
		t.Fatal(err)
	}
	if len(block.Transactions) != 1 {
		t.Fatal("expected one coinbase transaction")
	}
	if block.Transactions[0].Outputs[0].Amount != 50*Coin {
		t.Fatal("incorrect mining reward")
	}
	if err := chain.Validate(); err != nil {
		t.Fatal(err)
	}

	chain.Blocks[1].Data = "tampered"
	if err := chain.Validate(); err == nil {
		t.Fatal("tampered chain unexpectedly validated")
	}
}

func TestChainRejectsExcessiveCoinbase(t *testing.T) {
	p := DefaultParams()
	p.DifficultyBits = 8
	chain, err := NewChain(p)
	if err != nil {
		t.Fatal(err)
	}
	block, err := chain.AddBlock("test", "pqc1miner")
	if err != nil {
		t.Fatal(err)
	}
	block.Transactions[0].Outputs[0].Amount++
	block.Hash = block.CalculateHash(p.NetworkID)
	for !HasValidProof(block.Hash, block.Difficulty) {
		block.Nonce++
		block.Hash = block.CalculateHash(p.NetworkID)
	}
	chain.Blocks[1] = block
	if err := chain.Validate(); err == nil {
		t.Fatal("excessive coinbase unexpectedly validated")
	}
}
EOF

python3 - <<'PY'
from pathlib import Path
p = Path("cmd/node/main.go")
s = p.read_text()

old = '''case "add":
		if len(args) < 2 || len(args) > 3 {
			return usage()
		}

		data := args[1]
		path := defaultDB

		if len(args) == 3 {
			path = args[2]
		}

		return addBlock(path, data)'''

new = '''case "add":
		if len(args) < 3 || len(args) > 4 {
			return usage()
		}

		data := args[1]
		minerAddress := args[2]
		path := defaultDB

		if len(args) == 4 {
			path = args[3]
		}

		return addBlock(path, data, minerAddress)'''

if old not in s:
    raise SystemExit("Could not locate add command block; no further changes made to node.go")

s = s.replace(old, new, 1)
s = s.replace('fmt.Println("  add \\"block data\\" [database]")',
              'fmt.Println("  add \\"block data\\" \\"miner_address\\" [database]")', 1)

start = s.find("func addBlock(")
if start < 0:
    raise SystemExit("Could not locate addBlock function")

s = s[:start] + '''func addBlock(path, data, minerAddress string) error {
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
'''
p.write_text(s)
PY

gofmt -w core/*.go cmd/node/main.go

echo
echo "=== Running tests ==="
go test ./...

echo
echo "=== Build node ==="
go build -o pqc-node ./cmd/node

echo
echo "=== Installation complete ==="
echo "Backup directory: $BACKUP"
