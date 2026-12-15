package pos

import (
	"crypto/sha3"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"math/big"
	"sort"
)

type hashStream struct {
	seed  []byte
	count uint64
}

func (s *hashStream) next() []byte {
	input := make([]byte, 0, len(s.seed)+8)
	input = append(input, s.seed...)

	var counter [8]byte
	binary.BigEndian.PutUint64(counter[:], s.count)
	input = append(input, counter[:]...)
	s.count++

	sum := sha3.Sum256(input)
	return sum[:]
}

// uniformBelow returns a deterministic unbiased integer in [0, limit).
func (s *hashStream) uniformBelow(limit *big.Int) (*big.Int, error) {
	if limit.Sign() <= 0 {
		return nil, fmt.Errorf("invalid random range")
	}

	space := new(big.Int).Lsh(big.NewInt(1), 256)
	maxAccepted := new(big.Int).Mod(
		new(big.Int).Set(space),
		limit,
	)
	maxAccepted.Sub(space, maxAccepted)

	for {
		value := new(big.Int).SetBytes(s.next())
		if value.Cmp(maxAccepted) >= 0 {
			continue
		}
		return value.Mod(value, limit), nil
	}
}

// SelectCommittee selects unique validators using weighted sampling
// without replacement. The same candidates and seed produce the same result.
//
// The seed must come from a protocol-approved randomness beacon.
// A caller must not use an ordinary participant-controlled seed in production.
func SelectCommittee(
	candidates []Validator,
	size int,
	seed []byte,
	epoch uint64,
) (Committee, error) {
	if len(seed) < 32 {
		return Committee{}, ErrInvalidSeed
	}
	if size <= 0 {
		return Committee{}, fmt.Errorf("committee size must be positive")
	}

	eligible := make([]Validator, 0, len(candidates))
	seen := make(map[string]bool)

	for _, v := range candidates {
		if v.ID == "" || seen[v.ID] {
			return Committee{}, fmt.Errorf("%w: empty or duplicate ID", ErrInvalidValidator)
		}
		seen[v.ID] = true

		if !v.Active {
			continue
		}
		if v.Stake < MinStakeAtomic {
			continue
		}
		eligible = append(eligible, v)
	}

	if len(eligible) < size {
		return Committee{}, ErrInsufficientValidators
	}

	// Stable ordering makes selection independent of input order.
	sort.Slice(eligible, func(i, j int) bool {
		return eligible[i].ID < eligible[j].ID
	})

	stream := hashStream{seed: append([]byte(nil), seed...)}
	selected := make([]Validator, 0, size)

	for len(selected) < size {
		total := new(big.Int)

		for _, v := range eligible {
			total.Add(total, new(big.Int).SetUint64(v.Stake))
		}

		draw, err := stream.uniformBelow(total)
		if err != nil {
			return Committee{}, err
		}

		var chosen int
		for i, v := range eligible {
			weight := new(big.Int).SetUint64(v.Stake)

			if draw.Cmp(weight) < 0 {
				chosen = i
				break
			}
			draw.Sub(draw, weight)
		}

		selected = append(selected, eligible[chosen])
		eligible = append(eligible[:chosen], eligible[chosen+1:]...)
	}

	seedHash := sha3.Sum256(seed)

	return Committee{
		Epoch:      epoch,
		Validators: selected,
		SeedHash:   hex.EncodeToString(seedHash[:]),
	}, nil
}
