package pos

import (
	"bytes"
	"errors"
	"fmt"
	"testing"
)

func testSeed() []byte {
	return bytes.Repeat([]byte{0x42}, 32)
}

func testValidators(n int) []Validator {
	result := make([]Validator, n)
	for i := range result {
		result[i] = Validator{
			ID:     fmtID(i),
			Stake:  MinStakeAtomic,
			Active: true,
		}
	}
	return result
}

func fmtID(i int) string {
	return fmt.Sprintf("validator-%03d", i)
}
func TestCommitteeSelectionDeterministic(t *testing.T) {
	candidates := testValidators(120)

	a, err := SelectCommittee(candidates, CommitteeSize, testSeed(), 1)
	if err != nil {
		t.Fatal(err)
	}

	b, err := SelectCommittee(candidates, CommitteeSize, testSeed(), 1)
	if err != nil {
		t.Fatal(err)
	}

	if len(a.Validators) != CommitteeSize {
		t.Fatalf("expected %d validators, got %d", CommitteeSize, len(a.Validators))
	}

	for i := range a.Validators {
		if a.Validators[i].ID != b.Validators[i].ID {
			t.Fatal("selection is not deterministic")
		}
	}
}

func TestCommitteeHasNoDuplicates(t *testing.T) {
	c, err := SelectCommittee(testValidators(120), CommitteeSize, testSeed(), 1)
	if err != nil {
		t.Fatal(err)
	}

	seen := make(map[string]bool)
	for _, v := range c.Validators {
		if seen[v.ID] {
			t.Fatalf("duplicate validator: %s", v.ID)
		}
		seen[v.ID] = true
	}
}

func TestCommitteeInputOrderIndependent(t *testing.T) {
	a := testValidators(120)
	b := testValidators(120)

	for i, j := 0, len(b)-1; i < j; i, j = i+1, j-1 {
		b[i], b[j] = b[j], b[i]
	}

	c1, err := SelectCommittee(a, CommitteeSize, testSeed(), 1)
	if err != nil {
		t.Fatal(err)
	}

	c2, err := SelectCommittee(b, CommitteeSize, testSeed(), 1)
	if err != nil {
		t.Fatal(err)
	}

	for i := range c1.Validators {
		if c1.Validators[i].ID != c2.Validators[i].ID {
			t.Fatal("selection depends on candidate input order")
		}
	}
}

func TestInsufficientValidators(t *testing.T) {
	_, err := SelectCommittee(testValidators(50), CommitteeSize, testSeed(), 1)
	if !errors.Is(err, ErrInsufficientValidators) {
		t.Fatalf("expected insufficient validators error, got %v", err)
	}
}

func TestInactiveAndLowStakeExcluded(t *testing.T) {
	candidates := testValidators(101)
	candidates[0].Active = false
	candidates[1].Stake = MinStakeAtomic - 1

	_, err := SelectCommittee(candidates, CommitteeSize, testSeed(), 1)
	if !errors.Is(err, ErrInsufficientValidators) {
		t.Fatalf("expected insufficient eligible validators, got %v", err)
	}
}

func TestRotation(t *testing.T) {
	c := Committee{Validators: testValidators(100)}

	first, err := LeaderForSlot(c, 0)
	if err != nil {
		t.Fatal(err)
	}

	second, err := LeaderForSlot(c, 1)
	if err != nil {
		t.Fatal(err)
	}

	again, err := LeaderForSlot(c, 100)
	if err != nil {
		t.Fatal(err)
	}

	if first.ID == second.ID {
		t.Fatal("consecutive slots have the same producer")
	}
	if first.ID != again.ID {
		t.Fatal("rotation did not return to first validator")
	}
}

func TestAssignmentsPerEpoch(t *testing.T) {
	var total uint64
	minimum := uint64(EpochSlots)
	maximum := uint64(0)

	for i := 0; i < CommitteeSize; i++ {
		count, err := AssignmentCount(CommitteeSize, i)
		if err != nil {
			t.Fatal(err)
		}
		total += count

		if count < minimum {
			minimum = count
		}
		if count > maximum {
			maximum = count
		}
	}

	if total != EpochSlots {
		t.Fatalf("expected %d assignments, got %d", EpochSlots, total)
	}
	if minimum != 100 || maximum != 101 {
		t.Fatalf("expected 100 or 101 assignments, got min=%d max=%d", minimum, maximum)
	}
}

func TestMissThreshold(t *testing.T) {
	valid := Participation{Assigned: 100, Missed: 10}
	if err := ValidateParticipation(valid); err != nil {
		t.Fatalf("10%% misses should be allowed: %v", err)
	}

	invalid := Participation{Assigned: 100, Missed: 11}
	if err := ValidateParticipation(invalid); err == nil {
		t.Fatal("11%% misses should be rejected")
	}
}

func TestInvalidMissCount(t *testing.T) {
	p := Participation{Assigned: 10, Missed: 11}
	if err := ValidateParticipation(p); err == nil {
		t.Fatal("missed count greater than assigned should fail")
	}
}
