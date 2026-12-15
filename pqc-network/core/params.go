package core

import "fmt"

const (
	Coin             uint64 = 100_000_000
	MaxSupplyPQC     uint64 = 21_000_000
	MaxSupplyUnits   uint64 = MaxSupplyPQC * Coin
	InitialRewardPQC uint64 = 50
)

type Params struct {
	NetworkID       string `json:"network_id"`
	InitialReward   uint64 `json:"initial_reward"`
	HalvingInterval uint64 `json:"halving_interval"`
	DifficultyBits  uint8  `json:"difficulty_bits"`
	MaxSupply       uint64 `json:"max_supply"`
}

func DefaultParams() Params {
	return Params{
		NetworkID:       "PQC-MAIN-DEV-v2",
		InitialReward:   InitialRewardPQC * Coin,
		HalvingInterval: 210_000,
		DifficultyBits:  12,
		MaxSupply:       MaxSupplyUnits,
	}
}

func (p Params) Validate() error {
	if p.NetworkID == "" {
		return fmt.Errorf("empty network ID")
	}
	if p.InitialReward == 0 || p.HalvingInterval == 0 {
		return fmt.Errorf("invalid emission parameters")
	}
	if p.MaxSupply == 0 || p.InitialReward > p.MaxSupply {
		return fmt.Errorf("invalid maximum supply")
	}
	if p.DifficultyBits > 32 {
		return fmt.Errorf("difficulty is too high for v0.1")
	}
	return nil
}

// BlockReward возвращает запланированную награду
// в минимальных единицах PQC до учёта остатка эмиссии.
func BlockReward(height uint64, p Params) uint64 {
	if p.HalvingInterval == 0 {
		return 0
	}

	halvings := height / p.HalvingInterval
	if halvings >= 64 {
		return 0
	}

	return p.InitialReward >> halvings
}

// BlockSubsidy ограничивает награду остатком доступной эмиссии.
// issued — количество уже выпущенных монет в минимальных единицах.
func BlockSubsidy(height uint64, p Params, issued uint64) (uint64, error) {
	if err := p.Validate(); err != nil {
		return 0, err
	}
	if issued > p.MaxSupply {
		return 0, fmt.Errorf("issued supply exceeds maximum supply")
	}

	remaining := p.MaxSupply - issued
	reward := BlockReward(height, p)

	if reward > remaining {
		reward = remaining
	}

	return reward, nil
}
