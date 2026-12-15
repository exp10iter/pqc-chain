package pos

import (
	"errors"
	"testing"
	"time"
)

func testRegistry() *Registry {
	return NewRegistry(map[string]uint64{
		"v1": 5000 * AtomicUnitsPerPQC,
	})
}

func TestRegistryRegister(t *testing.T) {
	r := testRegistry()

	if err := r.Register("v1", []byte("public-key-1")); err != nil {
		t.Fatal(err)
	}
	if err := r.Register("v1", []byte("public-key-2")); !errors.Is(err, ErrValidatorExists) {
		t.Fatalf("expected duplicate validator error, got %v", err)
	}
	if err := r.Register("v2", []byte("public-key-1")); !errors.Is(err, ErrPublicKeyExists) {
		t.Fatalf("expected duplicate key error, got %v", err)
	}
}

func TestStakeActivation(t *testing.T) {
	r := testRegistry()
	if err := r.Register("v1", []byte("key-1")); err != nil {
		t.Fatal(err)
	}

	amount := MinStakeAtomic
	if err := r.Stake("v1", amount, 0); err != nil {
		t.Fatal(err)
	}

	before, _ := r.Get("v1")
	if before.Validator.Active {
		t.Fatal("validator activated before next epoch")
	}
	if before.AvailableBalance != 4000*AtomicUnitsPerPQC {
		t.Fatal("incorrect available balance")
	}

	if err := r.BeginEpoch(1, time.Now()); err != nil {
		t.Fatal(err)
	}

	after, _ := r.Get("v1")
	if !after.Validator.Active || after.Validator.Stake != amount {
		t.Fatal("validator was not activated correctly")
	}
}

func TestUnstakeAndUnbonding(t *testing.T) {
	r := testRegistry()
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

	if err := r.Register("v1", []byte("key-1")); err != nil {
		t.Fatal(err)
	}
	if err := r.Stake("v1", MinStakeAtomic, 0); err != nil {
		t.Fatal(err)
	}
	if err := r.BeginEpoch(1, now); err != nil {
		t.Fatal(err)
	}

	if err := r.RequestUnstake("v1", MinStakeAtomic, 1); err != nil {
		t.Fatal(err)
	}
	if err := r.BeginEpoch(2, now); err != nil {
		t.Fatal(err)
	}

	if _, err := r.Withdraw("v1", now.Add(9*24*time.Hour)); !errors.Is(err, ErrNothingWithdrawable) {
		t.Fatalf("expected locked funds, got %v", err)
	}

	got, err := r.Withdraw("v1", now.Add(10*24*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if got != MinStakeAtomic {
		t.Fatalf("incorrect withdrawal: %d", got)
	}
}

func TestCannotUnstakeBelowMinimum(t *testing.T) {
	r := testRegistry()
	now := time.Now()

	if err := r.Register("v1", []byte("key-1")); err != nil {
		t.Fatal(err)
	}
	if err := r.Stake("v1", 2*MinStakeAtomic, 0); err != nil {
		t.Fatal(err)
	}
	if err := r.BeginEpoch(1, now); err != nil {
		t.Fatal(err)
	}

	err := r.RequestUnstake("v1", MinStakeAtomic+1, 1)
	if !errors.Is(err, ErrBelowMinimum) {
		t.Fatalf("expected minimum stake error, got %v", err)
	}
}

func TestInsufficientBalance(t *testing.T) {
	r := testRegistry()
	if err := r.Register("v1", []byte("key-1")); err != nil {
		t.Fatal(err)
	}

	err := r.Stake("v1", 6000*AtomicUnitsPerPQC, 0)
	if !errors.Is(err, ErrInsufficientFunds) {
		t.Fatalf("expected insufficient funds, got %v", err)
	}
}
