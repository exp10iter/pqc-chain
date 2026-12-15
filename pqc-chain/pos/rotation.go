package pos

import (
	"fmt"
)

// LeaderForSlot returns the producer assigned to a slot within an epoch.
// Slot numbering starts at zero for each epoch.
func LeaderForSlot(c Committee, slot uint64) (Validator, error) {
	if len(c.Validators) == 0 {
		return Validator{}, fmt.Errorf("empty committee")
	}
	if slot >= EpochSlots {
		return Validator{}, fmt.Errorf("slot outside epoch")
	}

	index := slot % uint64(len(c.Validators))
	return c.Validators[index], nil
}

// AssignmentCount returns how many producer slots a committee member
// receives during one complete epoch.
func AssignmentCount(committeeSize int, memberIndex int) (uint64, error) {
	if committeeSize <= 0 || memberIndex < 0 || memberIndex >= committeeSize {
		return 0, fmt.Errorf("invalid committee position")
	}

	var count uint64
	for slot := uint64(memberIndex); slot < EpochSlots; slot += uint64(committeeSize) {
		count++
	}
	return count, nil
}

// ValidateParticipation checks that missed slots do not exceed 10%
// of the validator's assigned slots.
func ValidateParticipation(p Participation) error {
	if p.Missed > p.Assigned {
		return fmt.Errorf("missed slots exceed assigned slots")
	}
	if p.ExceedsMissThreshold() {
		return fmt.Errorf("validator exceeded 10%% missed-slot threshold")
	}
	return nil
}
