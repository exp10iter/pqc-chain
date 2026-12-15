package core

import "testing"

func TestDefaultEmissionParameters(t *testing.T) {
	p := DefaultParams()

	if p.MaxSupply != 21_000_000*Coin {
		t.Fatalf("unexpected maximum supply: %d", p.MaxSupply)
	}
	if p.InitialReward != 50*Coin {
		t.Fatalf("unexpected initial reward: %d", p.InitialReward)
	}
	if p.NetworkID != "PQC-MAIN-DEV-v2" {
		t.Fatalf("unexpected network ID: %s", p.NetworkID)
	}
}

func TestBlockSubsidyHalving(t *testing.T) {
	p := DefaultParams()

	tests := []struct {
		height uint64
		want   uint64
	}{
		{0, 50 * Coin},
		{209_999, 50 * Coin},
		{210_000, 25 * Coin},
		{420_000, 12*Coin + Coin/2},
	}

	for _, test := range tests {
		got, err := BlockSubsidy(test.height, p, 0)
		if err != nil {
			t.Fatal(err)
		}
		if got != test.want {
			t.Errorf("height %d: got %d, want %d", test.height, got, test.want)
		}
	}
}

func TestBlockSubsidyCapsAtMaximumSupply(t *testing.T) {
	p := DefaultParams()
	issued := p.MaxSupply - 7

	got, err := BlockSubsidy(0, p, issued)
	if err != nil {
		t.Fatal(err)
	}
	if got != 7 {
		t.Fatalf("got %d, want 7", got)
	}
}

func TestBlockSubsidyAfterMaximumSupply(t *testing.T) {
	p := DefaultParams()

	got, err := BlockSubsidy(0, p, p.MaxSupply)
	if err != nil {
		t.Fatal(err)
	}
	if got != 0 {
		t.Fatalf("got %d, want 0", got)
	}
}

func TestBlockSubsidyRejectsExcessSupply(t *testing.T) {
	p := DefaultParams()

	if _, err := BlockSubsidy(0, p, p.MaxSupply+1); err == nil {
		t.Fatal("expected excessive supply to be rejected")
	}
}
