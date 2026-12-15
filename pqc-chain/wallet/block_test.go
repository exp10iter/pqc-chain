package wallet

import (
	"strings"
	"testing"
)

func TestTransferBlockEncodingAndReplay(t *testing.T) {
	sender, from, err := Generate()
	if err != nil {
		t.Fatal(err)
	}
	_, to, err := Generate()
	if err != nil {
		t.Fatal(err)
	}

	tx := Transfer{
		From:   from,
		To:     to,
		Amount: 250,
		Nonce:  1,
	}
	if err := tx.Sign(sender); err != nil {
		t.Fatal(err)
	}

	data, err := EncodeTransferBlockData(tx)
	if err != nil {
		t.Fatal(err)
	}

	decoded, ok, err := DecodeTransferBlockData(data)
	if err != nil || !ok {
		t.Fatalf("decode failed: ok=%v err=%v", ok, err)
	}
	if decoded.ID != tx.ID {
		t.Fatal("transaction ID changed")
	}
}

func TestReplayRejectsUnfundedTransfer(t *testing.T) {
	sender, from, err := Generate()
	if err != nil {
		t.Fatal(err)
	}
	_, to, err := Generate()
	if err != nil {
		t.Fatal(err)
	}

	tx := Transfer{From: from, To: to, Amount: 100, Nonce: 1}
	if err := tx.Sign(sender); err != nil {
		t.Fatal(err)
	}

	data, err := EncodeTransferBlockData(tx)
	if err != nil {
		t.Fatal(err)
	}

	_, err = ReplayBlockData(
		[]string{data},
		map[string]uint64{},
		21_000_000*100_000_000,
	)
	if err == nil {
		t.Fatal("unfunded transfer was accepted")
	}
}

func TestDecodeRejectsTrailingData(t *testing.T) {
	_, from, err := Generate()
	if err != nil {
		t.Fatal(err)
	}
	_, to, err := Generate()
	if err != nil {
		t.Fatal(err)
	}

	_ = from
	_ = to

	_, _, err = DecodeTransferBlockData(TransferBlockPrefix + "e30=garbage")
	if err == nil {
		t.Fatal("invalid encoded payload was accepted")
	}
}

func TestOrdinaryBlockDataIsIgnored(t *testing.T) {
	ledger, err := ReplayBlockData(
		[]string{"PQC-CHAIN GENESIS", "обычный текст"},
		map[string]uint64{},
		21_000_000*100_000_000,
	)
	if err != nil {
		t.Fatal(err)
	}
	if ledger.TotalSupply() != 0 {
		t.Fatal("unexpected supply")
	}
	if strings.HasPrefix("обычный текст", TransferBlockPrefix) {
		t.Fatal("unexpected transfer prefix")
	}
}
