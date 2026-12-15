package pos

import (
	"errors"
	"math"
	"sync"
	"time"
)

var (
	ErrValidatorExists     = errors.New("validator already exists")
	ErrPublicKeyExists     = errors.New("public key already registered")
	ErrAccountNotFound     = errors.New("validator not found")
	ErrInvalidAmount       = errors.New("amount must be positive")
	ErrInsufficientFunds   = errors.New("insufficient available balance")
	ErrInsufficientActive  = errors.New("insufficient active stake")
	ErrBelowMinimum        = errors.New("remaining stake would be below minimum")
	ErrPendingOperation    = errors.New("another stake operation is pending")
	ErrEpochOrder          = errors.New("invalid epoch order")
	ErrNothingWithdrawable = errors.New("nothing is withdrawable")
	ErrBalanceOverflow     = errors.New("balance overflow")
)

type ValidatorStatus string

const (
	StatusRegistered ValidatorStatus = "REGISTERED"
	StatusPending    ValidatorStatus = "PENDING"
	StatusActive     ValidatorStatus = "ACTIVE"
	StatusInactive   ValidatorStatus = "INACTIVE"
)

type UnbondingTranche struct {
	Amount   uint64    `json:"amount"`
	UnlockAt time.Time `json:"unlock_at"`
}

type RegistryRecord struct {
	Validator        Validator          `json:"validator"`
	Status           ValidatorStatus    `json:"status"`
	AvailableBalance uint64             `json:"available_balance"`
	PendingStake     uint64             `json:"pending_stake"`
	ActivateAtEpoch  uint64             `json:"activate_at_epoch"`
	PendingUnstake   uint64             `json:"pending_unstake"`
	UnstakeAtEpoch   uint64             `json:"unstake_at_epoch"`
	Unbonding        []UnbondingTranche `json:"unbonding"`
}

type Registry struct {
	mu         sync.RWMutex
	records    map[string]*RegistryRecord
	publicKeys map[string]string
	balances   map[string]uint64
	epoch      uint64
	hasEpoch   bool
}

func NewRegistry(initialBalances map[string]uint64) *Registry {
	r := &Registry{
		records:    make(map[string]*RegistryRecord),
		publicKeys: make(map[string]string),
		balances:   make(map[string]uint64),
	}

	for id, amount := range initialBalances {
		r.balances[id] = amount
	}

	return r
}

func (r *Registry) Register(id string, publicKey []byte) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	if id == "" || len(publicKey) == 0 {
		return ErrInvalidValidator
	}

	if _, exists := r.records[id]; exists {
		return ErrValidatorExists
	}

	key := string(publicKey)
	if _, exists := r.publicKeys[key]; exists {
		return ErrPublicKeyExists
	}

	initialBalance := r.balances[id]
	delete(r.balances, id)

	r.records[id] = &RegistryRecord{
		Validator: Validator{
			ID:        id,
			PublicKey: append([]byte(nil), publicKey...),
		},
		Status:           StatusRegistered,
		AvailableBalance: initialBalance,
		Unbonding:        []UnbondingTranche{},
	}

	r.publicKeys[key] = id

	return nil
}

func (r *Registry) checkEpoch(epoch uint64) error {
	if r.hasEpoch && epoch != r.epoch {
		return ErrEpochOrder
	}
	return nil
}

func (r *Registry) Stake(id string, amount, currentEpoch uint64) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	if amount == 0 {
		return ErrInvalidAmount
	}

	v, ok := r.records[id]
	if !ok {
		return ErrAccountNotFound
	}

	if err := r.checkEpoch(currentEpoch); err != nil {
		return err
	}

	if currentEpoch == math.MaxUint64 {
		return ErrEpochOrder
	}

	if v.PendingUnstake > 0 {
		return ErrPendingOperation
	}

	if amount > v.AvailableBalance {
		return ErrInsufficientFunds
	}

	if v.PendingStake > 0 && v.ActivateAtEpoch != currentEpoch+1 {
		return ErrPendingOperation
	}

	if math.MaxUint64-v.Validator.Stake < v.PendingStake {
		return ErrBalanceOverflow
	}

	combinedStake := v.Validator.Stake + v.PendingStake

	if math.MaxUint64-combinedStake < amount {
		return ErrBalanceOverflow
	}

	if math.MaxUint64-v.PendingStake < amount {
		return ErrBalanceOverflow
	}

	v.AvailableBalance -= amount
	v.PendingStake += amount
	v.ActivateAtEpoch = currentEpoch + 1
	v.Status = StatusPending

	return nil
}

func (r *Registry) RequestUnstake(id string, amount, currentEpoch uint64) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	if amount == 0 {
		return ErrInvalidAmount
	}

	v, ok := r.records[id]
	if !ok {
		return ErrAccountNotFound
	}

	if err := r.checkEpoch(currentEpoch); err != nil {
		return err
	}

	if currentEpoch == math.MaxUint64 {
		return ErrEpochOrder
	}

	if v.PendingStake > 0 || v.PendingUnstake > 0 {
		return ErrPendingOperation
	}

	if amount > v.Validator.Stake {
		return ErrInsufficientActive
	}

	remaining := v.Validator.Stake - amount

	if remaining > 0 && remaining < MinStakeAtomic {
		return ErrBelowMinimum
	}

	v.PendingUnstake = amount
	v.UnstakeAtEpoch = currentEpoch + 1

	return nil
}

func (r *Registry) BeginEpoch(epoch uint64, now time.Time) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	if r.hasEpoch && epoch <= r.epoch {
		return ErrEpochOrder
	}

	// Сначала проверяем все операции.
	// Так мы не оставим реестр частично изменённым при ошибке.
	for _, v := range r.records {
		if v.PendingStake > 0 && epoch >= v.ActivateAtEpoch {
			if math.MaxUint64-v.Validator.Stake < v.PendingStake {
				return ErrBalanceOverflow
			}
		}

		if v.PendingUnstake > v.Validator.Stake {
			return ErrBalanceOverflow
		}
	}

	// После успешной проверки применяем изменения.
	for _, v := range r.records {
		if v.PendingStake > 0 && epoch >= v.ActivateAtEpoch {
			v.Validator.Stake += v.PendingStake
			v.PendingStake = 0
			v.ActivateAtEpoch = 0

			v.Validator.Active = v.Validator.Stake >= MinStakeAtomic

			if v.Validator.Active {
				v.Status = StatusActive
			} else {
				v.Status = StatusRegistered
			}
		}

		if v.PendingUnstake > 0 && epoch >= v.UnstakeAtEpoch {
			amount := v.PendingUnstake

			v.Validator.Stake -= amount
			v.PendingUnstake = 0
			v.UnstakeAtEpoch = 0

			v.Unbonding = append(v.Unbonding, UnbondingTranche{
				Amount:   amount,
				UnlockAt: now.Add(UnbondingDays * 24 * time.Hour),
			})

			v.Validator.Active = v.Validator.Stake >= MinStakeAtomic

			if v.Validator.Active {
				v.Status = StatusActive
			} else {
				v.Status = StatusInactive
			}
		}
	}

	r.epoch = epoch
	r.hasEpoch = true

	return nil
}

func (r *Registry) Withdraw(id string, now time.Time) (uint64, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	v, ok := r.records[id]
	if !ok {
		return 0, ErrAccountNotFound
	}

	var amount uint64

	remaining := make([]UnbondingTranche, 0, len(v.Unbonding))

	for _, tranche := range v.Unbonding {
		if !now.Before(tranche.UnlockAt) {
			if math.MaxUint64-amount < tranche.Amount {
				return 0, ErrBalanceOverflow
			}
			amount += tranche.Amount
		} else {
			remaining = append(remaining, tranche)
		}
	}

	if amount == 0 {
		return 0, ErrNothingWithdrawable
	}

	if math.MaxUint64-v.AvailableBalance < amount {
		return 0, ErrBalanceOverflow
	}

	v.AvailableBalance += amount
	v.Unbonding = remaining

	return amount, nil
}

func (r *Registry) Get(id string) (RegistryRecord, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	v, ok := r.records[id]
	if !ok {
		return RegistryRecord{}, ErrAccountNotFound
	}

	result := *v
	result.Validator.PublicKey = append([]byte(nil), v.Validator.PublicKey...)
	result.Unbonding = append([]UnbondingTranche(nil), v.Unbonding...)

	return result, nil
}

func (r *Registry) Snapshot() []Validator {
	r.mu.RLock()
	defer r.mu.RUnlock()

	result := make([]Validator, 0)

	for _, v := range r.records {
		if v.Validator.Active && v.Validator.Stake >= MinStakeAtomic {
			item := v.Validator
			item.PublicKey = append([]byte(nil), item.PublicKey...)
			result = append(result, item)
		}
	}

	return result
}
