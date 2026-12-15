package main

import (
	"fmt"
	"os"
	"time"

	"pqc-chain/pos"
)

const (
	validatorID = "recovery-validator"
	accountID   = "recovery-account"
)

func fail(format string, args ...any) {
	fmt.Fprintf(os.Stderr, "ERROR: "+format+"\n", args...)
	os.Exit(1)
}

func saveState(path string) {
	initialBalances := map[string]uint64{
		validatorID: 5000 * pos.AtomicUnitsPerPQC,
		accountID:   2500 * pos.AtomicUnitsPerPQC,
	}

	registry := pos.NewRegistry(initialBalances)

	publicKey := []byte("recovery-test-validator-public-key")

	if err := registry.Register(validatorID, publicKey); err != nil {
		fail("Register: %v", err)
	}

	stake := uint64(1000) * pos.AtomicUnitsPerPQC

	if err := registry.Stake(validatorID, stake, 0); err != nil {
		fail("Stake: %v", err)
	}

	if err := registry.SaveRegistry(path); err != nil {
		fail("SaveRegistry: %v", err)
	}

	fmt.Println("SAVE PROCESS: OK")
	fmt.Println("Pending stake:", stake)
	fmt.Println("State file:", path)
}

func loadState(path string) {
	registry, err := pos.LoadRegistry(path)
	if err != nil {
		fail("LoadRegistry: %v", err)
	}

	record, err := registry.Get(validatorID)
	if err != nil {
		fail("Get validator: %v", err)
	}

	expectedStake := uint64(1000) * pos.AtomicUnitsPerPQC
	expectedBalance := uint64(4000) * pos.AtomicUnitsPerPQC

	if record.PendingStake != expectedStake {
		fail("PendingStake mismatch: got %d, want %d",
			record.PendingStake, expectedStake)
	}

	if record.AvailableBalance != expectedBalance {
		fail("AvailableBalance mismatch: got %d, want %d",
			record.AvailableBalance, expectedBalance)
	}

	fmt.Println("RESTORE CHECK: OK")
	fmt.Println("Pending stake:", record.PendingStake)
	fmt.Println("Available balance:", record.AvailableBalance)

	if err := registry.Register(
		accountID,
		[]byte("recovery-test-account-public-key"),
	); err != nil {
		fail("Register restored account: %v", err)
	}

	account, err := registry.Get(accountID)
	if err != nil {
		fail("Get restored account: %v", err)
	}

	expectedAccountBalance := uint64(2500) * pos.AtomicUnitsPerPQC

	if account.AvailableBalance != expectedAccountBalance {
		fail("Account balance mismatch: got %d, want %d",
			account.AvailableBalance, expectedAccountBalance)
	}

	fmt.Println("UNREGISTERED BALANCE RESTORE: OK")

	if err := registry.BeginEpoch(1, time.Unix(1800000000, 0)); err != nil {
		fail("BeginEpoch: %v", err)
	}

	activated, err := registry.Get(validatorID)
	if err != nil {
		fail("Get activated validator: %v", err)
	}

	if activated.Validator.Stake != expectedStake {
		fail("Activated stake mismatch: got %d, want %d",
			activated.Validator.Stake, expectedStake)
	}

	if !activated.Validator.Active {
		fail("Validator was not activated")
	}

	fmt.Println("EPOCH ACTIVATION: OK")
	fmt.Println("Active stake:", activated.Validator.Stake)
	fmt.Println("Validator active:", activated.Validator.Active)
	fmt.Println("RECOVERY TEST PASSED")
}

func main() {
	if len(os.Args) != 3 {
		fmt.Println("Usage:")
		fmt.Println("  pos-recovery-test save <state-file>")
		fmt.Println("  pos-recovery-test load <state-file>")
		os.Exit(2)
	}

	switch os.Args[1] {
	case "save":
		saveState(os.Args[2])
	case "load":
		loadState(os.Args[2])
	default:
		fail("Unknown mode: %s", os.Args[1])
	}
}
