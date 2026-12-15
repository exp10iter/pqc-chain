package pos

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
)

const (
	GenesisVersion = 1
	GenesisFile    = "genesis.json"
)

var ErrGenesisInvalid = errors.New("invalid genesis configuration")
var ErrGenesisExists = errors.New("genesis file already exists")

type GenesisAllocation struct {
	Account string `json:"account"`
	Purpose string `json:"purpose"`
	Amount  uint64 `json:"amount_atomic"`
}

type Genesis struct {
	Version     int                 `json:"version"`
	ChainID     string              `json:"chain_id"`
	MaxSupply   uint64              `json:"max_supply_atomic"`
	Allocations []GenesisAllocation `json:"allocations"`
	Checksum    string              `json:"checksum_sha256"`
}

// DefaultGenesis defines the approved 21,000,000 PQC allocation.
// Amounts are stored in atomic units (8 decimal places).
func DefaultGenesis() Genesis {
	unit := AtomicUnitsPerPQC
	return Genesis{
		Version:   GenesisVersion,
		ChainID:   "PQC-CHAIN-v1",
		MaxSupply: MaxSupplyAtomic,
		Allocations: []GenesisAllocation{
			{Account: "NETWORK_RESERVE", Purpose: "network reserve", Amount: 15_000_000 * unit},
			{Account: "VALIDATOR_REWARDS", Purpose: "validator rewards pool", Amount: 3_000_000 * unit},
			{Account: "PROJECT_DEVELOPMENT", Purpose: "project development", Amount: 2_000_000 * unit},
			{Account: "PARTICIPANTS", Purpose: "unallocated participant balances", Amount: 1_000_000 * unit},
		},
	}
}

func (g Genesis) payload() ([]byte, error) {
	copyGenesis := g
	copyGenesis.Checksum = ""
	return json.Marshal(copyGenesis)
}

func (g *Genesis) Seal() error {
	if err := g.Validate(); err != nil {
		return err
	}
	payload, err := g.payload()
	if err != nil {
		return err
	}
	sum := sha256.Sum256(payload)
	g.Checksum = hex.EncodeToString(sum[:])
	return nil
}

func (g Genesis) Validate() error {
	if g.Version != GenesisVersion || g.ChainID == "" || g.MaxSupply != MaxSupplyAtomic || len(g.Allocations) == 0 {
		return fmt.Errorf("%w: header or supply", ErrGenesisInvalid)
	}
	seen := make(map[string]bool, len(g.Allocations))
	var total uint64
	for _, a := range g.Allocations {
		if a.Account == "" || a.Purpose == "" || a.Amount == 0 || seen[a.Account] {
			return fmt.Errorf("%w: invalid or duplicate allocation", ErrGenesisInvalid)
		}
		seen[a.Account] = true
		if math.MaxUint64-total < a.Amount {
			return fmt.Errorf("%w: amount overflow", ErrGenesisInvalid)
		}
		total += a.Amount
	}
	if total != g.MaxSupply {
		return fmt.Errorf("%w: allocations total %d, expected %d", ErrGenesisInvalid, total, g.MaxSupply)
	}
	return nil
}

func (g Genesis) AccountBalances() map[string]uint64 {
	balances := make(map[string]uint64, len(g.Allocations))
	for _, a := range g.Allocations {
		balances[a.Account] = a.Amount
	}
	return balances
}

// SaveGenesis creates a new file exclusively; it never overwrites an existing genesis.
func SaveGenesis(path string, g Genesis) error {
	if path == "" {
		return fmt.Errorf("%w: empty path", ErrGenesisInvalid)
	}
	if err := g.Seal(); err != nil {
		return err
	}
	data, err := json.MarshalIndent(g, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		if errors.Is(err, os.ErrExist) {
			return ErrGenesisExists
		}
		return err
	}
	ok := false
	defer func() {
		f.Close()
		if !ok {
			_ = os.Remove(path)
		}
	}()
	if _, err = f.Write(data); err != nil {
		return err
	}
	if err = f.Sync(); err != nil {
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	ok = true
	return nil
}

func LoadGenesis(path string) (Genesis, error) {
	var g Genesis
	f, err := os.Open(path)
	if err != nil {
		return g, err
	}
	defer f.Close()
	dec := json.NewDecoder(io.LimitReader(f, 1<<20))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&g); err != nil {
		return g, fmt.Errorf("%w: %v", ErrGenesisInvalid, err)
	}
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		return g, fmt.Errorf("%w: trailing data", ErrGenesisInvalid)
	}
	checksum := g.Checksum
	if err := g.Validate(); err != nil {
		return g, err
	}
	g.Checksum = ""
	payload, err := g.payload()
	if err != nil {
		return g, err
	}
	sum := sha256.Sum256(payload)
	if checksum == "" || checksum != hex.EncodeToString(sum[:]) {
		return g, fmt.Errorf("%w: checksum mismatch", ErrGenesisInvalid)
	}
	g.Checksum = checksum
	return g, nil
}
