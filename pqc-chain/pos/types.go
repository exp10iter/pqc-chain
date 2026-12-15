package pos

import (
	"errors"
)

const (
	ProtocolVersion = "PQC-CHAIN-PoS-v0.1"

	// Денежная система PQC: 8 знаков после запятой.
	AtomicUnitsPerPQC uint64 = 100_000_000

	// Значения в целых монетах.
	MaxSupplyPQC uint64 = 21_000_000
	MinStakePQC  uint64 = 1_000

	// Значения для балансов и расчётов.
	MaxSupplyAtomic uint64 = MaxSupplyPQC * AtomicUnitsPerPQC
	MinStakeAtomic  uint64 = MinStakePQC * AtomicUnitsPerPQC

	CommitteeSize       = 100
	SlotDurationSeconds = 120
	EpochSlots          = 10_080
	UnbondingDays       = 10
)

var (
	ErrInvalidValidator       = errors.New("invalid validator")
	ErrInsufficientStake      = errors.New("insufficient stake")
	ErrInvalidSeed            = errors.New("random seed must contain at least 32 bytes")
	ErrInsufficientValidators = errors.New("not enough eligible validators")
)

type Validator struct {
	ID        string `json:"id"`
	PublicKey []byte `json:"public_key"`
	Stake     uint64 `json:"stake"`
	Active    bool   `json:"active"`
}

type Committee struct {
	Epoch      uint64      `json:"epoch"`
	Validators []Validator `json:"validators"`
	SeedHash   string      `json:"seed_hash"`
}

type SlotAssignment struct {
	Slot        uint64 `json:"slot"`
	ValidatorID string `json:"validator_id"`
}

type Participation struct {
	ValidatorID string `json:"validator_id"`
	Assigned    uint64 `json:"assigned"`
	Missed      uint64 `json:"missed"`
}

func (p Participation) ExceedsMissThreshold() bool {
	if p.Assigned == 0 {
		return false
	}
	return p.Missed*10 > p.Assigned
}
