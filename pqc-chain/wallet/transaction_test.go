package wallet

import (
    "errors"
    "testing"
)

func TestSignedTransferAndReplayProtection(t *testing.T) {
    sender, from, err := Generate(); if err != nil { t.Fatal(err) }
    _, to, err := Generate(); if err != nil { t.Fatal(err) }
    tx := Transfer{From:from, To:to, Amount:250, Nonce:1}
    if err := tx.Sign(sender); err != nil { t.Fatal(err) }
    if err := tx.Verify(); err != nil { t.Fatal(err) }
    ledger, err := NewLedger(map[string]uint64{from:1000}, 21_000_000*100_000_000)
    if err != nil { t.Fatal(err) }
    if err := ledger.Apply(tx); err != nil { t.Fatal(err) }
    if ledger.Balance(from)!=750 || ledger.Balance(to)!=250 { t.Fatal("incorrect balances") }
    if err := ledger.Apply(tx); !errors.Is(err, ErrDuplicateTx) { t.Fatalf("expected replay rejection, got %v",err) }
}

func TestInsufficientFundsDoesNotMutate(t *testing.T) {
    sender, from, err := Generate(); if err != nil { t.Fatal(err) }
    _, to, err := Generate(); if err != nil { t.Fatal(err) }
    tx := Transfer{From:from, To:to, Amount:999, Nonce:1}
    if err := tx.Sign(sender); err != nil { t.Fatal(err) }
    ledger, err := NewLedger(map[string]uint64{from:10}, 21_000_000*100_000_000)
    if err != nil { t.Fatal(err) }
    if err := ledger.Apply(tx); !errors.Is(err, ErrInsufficientFunds) { t.Fatalf("expected insufficient funds, got %v",err) }
    if ledger.Balance(from)!=10 || ledger.Balance(to)!=0 || ledger.Nonce(from)!=0 { t.Fatal("failed transfer mutated ledger") }
}
