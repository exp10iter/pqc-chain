package pos

import (
	"errors"
	"math"
	"testing"
	"time"
)

func newConsistencyRegistry() *Registry {
	return NewRegistry(map[string]uint64{
		"v1": 5000 * AtomicUnitsPerPQC,
		"v2": 5000 * AtomicUnitsPerPQC,
	})
}

func createActiveValidator(t *testing.T, r *Registry, id string, amount uint64) {
	t.Helper()

	if err := r.Register(id, []byte("key-"+id)); err != nil {
		t.Fatal(err)
	}

	if err := r.Stake(id, amount, 0); err != nil {
		t.Fatal(err)
	}

	if err := r.BeginEpoch(1, time.Now()); err != nil {
		t.Fatal(err)
	}
}

// Повторный STAKE в одной эпохе должен объединять суммы,
// но не создавать дополнительные средства.
func TestConsistencyRepeatedStake(t *testing.T) {
	r := newConsistencyRegistry()

	if err := r.Register("v1", []byte("key-v1")); err != nil {
		t.Fatal(err)
	}

	first := uint64(400) * AtomicUnitsPerPQC
	second := uint64(600) * AtomicUnitsPerPQC

	if err := r.Stake("v1", first, 0); err != nil {
		t.Fatal(err)
	}

	if err := r.Stake("v1", second, 0); err != nil {
		t.Fatal(err)
	}

	record, err := r.Get("v1")
	if err != nil {
		t.Fatal(err)
	}

	expected := uint64(1000) * AtomicUnitsPerPQC
	expectedBalance := uint64(4000) * AtomicUnitsPerPQC

	if record.PendingStake != expected {
		t.Fatalf("pending stake: got %d, want %d",
			record.PendingStake, expected)
	}

	if record.AvailableBalance != expectedBalance {
		t.Fatalf("balance: got %d, want %d",
			record.AvailableBalance, expectedBalance)
	}

	if err := r.BeginEpoch(1, time.Now()); err != nil {
		t.Fatal(err)
	}

	record, err = r.Get("v1")
	if err != nil {
		t.Fatal(err)
	}

	if record.Validator.Stake != expected || !record.Validator.Active {
		t.Fatal("combined stake was not activated correctly")
	}
}

// Повторный UNSTAKE должен отклоняться.
func TestConsistencyDoubleUnstake(t *testing.T) {
	r := newConsistencyRegistry()

	createActiveValidator(t, r, "v1", 2*MinStakeAtomic)

	if err := r.RequestUnstake("v1", MinStakeAtomic, 1); err != nil {
		t.Fatal(err)
	}

	err := r.RequestUnstake("v1", MinStakeAtomic, 1)

	if !errors.Is(err, ErrPendingOperation) {
		t.Fatalf("expected ErrPendingOperation, got %v", err)
	}

	record, err := r.Get("v1")
	if err != nil {
		t.Fatal(err)
	}

	if record.PendingUnstake != MinStakeAtomic {
		t.Fatal("pending unstake was changed after rejected operation")
	}

	if err := r.BeginEpoch(2, time.Now()); err != nil {
		t.Fatal(err)
	}

	record, err = r.Get("v1")
	if err != nil {
		t.Fatal(err)
	}

	if record.Validator.Stake != MinStakeAtomic {
		t.Fatal("unexpected active stake after unstaking")
	}
}

// Операции должны использовать правильную эпоху.
func TestConsistencyEpochOrder(t *testing.T) {
	r := newConsistencyRegistry()

	if err := r.Register("v1", []byte("key-v1")); err != nil {
		t.Fatal(err)
	}

	if err := r.BeginEpoch(5, time.Now()); err != nil {
		t.Fatal(err)
	}

	if err := r.Stake("v1", MinStakeAtomic, 4); !errors.Is(err, ErrEpochOrder) {
		t.Fatalf("expected ErrEpochOrder for old epoch, got %v", err)
	}

	if err := r.Stake("v1", MinStakeAtomic, 5); err != nil {
		t.Fatal(err)
	}

	if err := r.BeginEpoch(5, time.Now()); !errors.Is(err, ErrEpochOrder) {
		t.Fatalf("expected ErrEpochOrder for repeated epoch, got %v", err)
	}
}

// Проверка переполнения при добавлении стейка.
func TestConsistencyStakeOverflow(t *testing.T) {
	r := newConsistencyRegistry()

	if err := r.Register("v1", []byte("key-v1")); err != nil {
		t.Fatal(err)
	}

	r.mu.Lock()
	record := r.records["v1"]
	record.Validator.Stake = math.MaxUint64 - 5
	record.AvailableBalance = 10
	r.mu.Unlock()

	err := r.Stake("v1", 10, 0)

	if !errors.Is(err, ErrBalanceOverflow) {
		t.Fatalf("expected ErrBalanceOverflow, got %v", err)
	}

	after, err := r.Get("v1")
	if err != nil {
		t.Fatal(err)
	}

	if after.Validator.Stake != math.MaxUint64-5 {
		t.Fatal("stake changed after rejected overflow operation")
	}

	if after.AvailableBalance != 10 {
		t.Fatal("balance changed after rejected overflow operation")
	}
}

// Ошибка применения эпохи не должна оставлять реестр частично изменённым.
func TestConsistencyBeginEpochAtomicity(t *testing.T) {
	r := newConsistencyRegistry()

	if err := r.Register("v1", []byte("key-v1")); err != nil {
		t.Fatal(err)
	}

	if err := r.Register("v2", []byte("key-v2")); err != nil {
		t.Fatal(err)
	}

	if err := r.Stake("v1", MinStakeAtomic, 0); err != nil {
		t.Fatal(err)
	}

	r.mu.Lock()

	// Вторая запись специально подготавливается к переполнению.
	v2 := r.records["v2"]
	v2.Validator.Stake = math.MaxUint64
	v2.PendingStake = 1
	v2.ActivateAtEpoch = 1
	v2.Status = StatusPending

	r.mu.Unlock()

	err := r.BeginEpoch(1, time.Now())

	if !errors.Is(err, ErrBalanceOverflow) {
		t.Fatalf("expected ErrBalanceOverflow, got %v", err)
	}

	v1, err := r.Get("v1")
	if err != nil {
		t.Fatal(err)
	}

	if v1.PendingStake != MinStakeAtomic {
		t.Fatal("first validator was partially modified")
	}

	if v1.Validator.Stake != 0 {
		t.Fatal("first validator stake was unexpectedly activated")
	}

	r.mu.RLock()
	epoch := r.epoch
	hasEpoch := r.hasEpoch
	r.mu.RUnlock()

	if hasEpoch || epoch != 0 {
		t.Fatal("epoch changed after failed BeginEpoch")
	}
}

// Нельзя зачислить размороженные средства,
// если это приведёт к переполнению баланса.
func TestConsistencyWithdrawOverflow(t *testing.T) {
	r := newConsistencyRegistry()

	if err := r.Register("v1", []byte("key-v1")); err != nil {
		t.Fatal(err)
	}

	r.mu.Lock()

	record := r.records["v1"]
	record.AvailableBalance = math.MaxUint64
	record.Unbonding = []UnbondingTranche{
		{
			Amount:   100,
			UnlockAt: time.Now().Add(-time.Hour),
		},
	}

	r.mu.Unlock()

	_, err := r.Withdraw("v1", time.Now())

	if !errors.Is(err, ErrBalanceOverflow) {
		t.Fatalf("expected ErrBalanceOverflow, got %v", err)
	}

	after, err := r.Get("v1")
	if err != nil {
		t.Fatal(err)
	}

	if after.AvailableBalance != math.MaxUint64 {
		t.Fatal("balance changed after rejected withdrawal")
	}

	if len(after.Unbonding) != 1 {
		t.Fatal("unbonding tranche was removed after rejected withdrawal")
	}
}
