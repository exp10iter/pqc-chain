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
		Outputs:  []TxOutput{{Address: minerAddress, Amount: reward}},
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
