package pos

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"sort"
)

const RegistryStorageVersion = 1

const maxRegistryFileSize = 16 << 20

var (
	ErrStorageChecksum = errors.New("registry checksum mismatch")
	ErrStorageVersion  = errors.New("unsupported registry storage version")
	ErrStorageInvalid  = errors.New("invalid registry storage data")
)

type registryDiskState struct {
	Version  int               `json:"version"`
	Epoch    uint64            `json:"epoch"`
	HasEpoch bool              `json:"has_epoch"`
	Records  []RegistryRecord  `json:"records"`
	Balances map[string]uint64 `json:"balances"`
}

type registryDiskEnvelope struct {
	State    []byte `json:"state"`
	Checksum string `json:"checksum"`
}

func (r *Registry) diskStateLocked() registryDiskState {
	state := registryDiskState{
		Version:  RegistryStorageVersion,
		Epoch:    r.epoch,
		HasEpoch: r.hasEpoch,
		Records:  make([]RegistryRecord, 0, len(r.records)),
		Balances: make(map[string]uint64, len(r.balances)),
	}

	ids := make([]string, 0, len(r.records))

	for id := range r.records {
		ids = append(ids, id)
	}

	sort.Strings(ids)

	for _, id := range ids {
		record := *r.records[id]

		record.Validator.PublicKey = append(
			[]byte(nil),
			record.Validator.PublicKey...,
		)

		record.Unbonding = append(
			[]UnbondingTranche(nil),
			record.Unbonding...,
		)

		state.Records = append(state.Records, record)
	}

	for id, amount := range r.balances {
		state.Balances[id] = amount
	}

	return state
}

// SaveRegistry atomically saves the registry.
func (r *Registry) SaveRegistry(path string) error {
	if path == "" {
		return fmt.Errorf("%w: empty path", ErrStorageInvalid)
	}

	r.mu.RLock()
	state := r.diskStateLocked()
	r.mu.RUnlock()

	stateBytes, err := json.Marshal(state)
	if err != nil {
		return fmt.Errorf("marshal registry: %w", err)
	}

	sum := sha256.Sum256(stateBytes)

	envelope := registryDiskEnvelope{
		State:    stateBytes,
		Checksum: hex.EncodeToString(sum[:]),
	}

	data, err := json.MarshalIndent(envelope, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal envelope: %w", err)
	}

	data = append(data, '\n')

	dir := filepath.Dir(path)

	tmp, err := os.CreateTemp(dir, ".registry-*.tmp")
	if err != nil {
		return fmt.Errorf("create temporary file: %w", err)
	}

	tmpName := tmp.Name()
	defer os.Remove(tmpName)

	if err := tmp.Chmod(0600); err != nil {
		tmp.Close()
		return err
	}

	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}

	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}

	if err := tmp.Close(); err != nil {
		return err
	}

	if err := os.Rename(tmpName, path); err != nil {
		return fmt.Errorf("atomic rename: %w", err)
	}

	if d, err := os.Open(dir); err == nil {
		_ = d.Sync()
		_ = d.Close()
	}

	return nil
}

// LoadRegistry loads and validates the registry.
func LoadRegistry(path string) (*Registry, error) {
	if path == "" {
		return nil, fmt.Errorf("%w: empty path", ErrStorageInvalid)
	}

	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	data, err := io.ReadAll(io.LimitReader(file, maxRegistryFileSize+1))
	if err != nil {
		return nil, err
	}

	if len(data) > maxRegistryFileSize {
		return nil, fmt.Errorf("%w: file too large", ErrStorageInvalid)
	}

	var envelope registryDiskEnvelope

	envelopeDecoder := json.NewDecoder(bytes.NewReader(data))
	envelopeDecoder.DisallowUnknownFields()

	if err := envelopeDecoder.Decode(&envelope); err != nil {
		return nil, fmt.Errorf("%w: envelope: %v", ErrStorageInvalid, err)
	}

	if err := ensureJSONEOF(envelopeDecoder); err != nil {
		return nil, err
	}

	if len(envelope.State) == 0 {
		return nil, fmt.Errorf("%w: empty state", ErrStorageInvalid)
	}

	sum := sha256.Sum256(envelope.State)
	expected := hex.EncodeToString(sum[:])

	if envelope.Checksum != expected {
		return nil, ErrStorageChecksum
	}

	var state registryDiskState

	stateDecoder := json.NewDecoder(bytes.NewReader(envelope.State))
	stateDecoder.DisallowUnknownFields()

	if err := stateDecoder.Decode(&state); err != nil {
		return nil, fmt.Errorf("%w: state: %v", ErrStorageInvalid, err)
	}

	if err := ensureJSONEOF(stateDecoder); err != nil {
		return nil, err
	}

	if state.Version != RegistryStorageVersion {
		return nil, ErrStorageVersion
	}

	if state.HasEpoch == false && state.Epoch != 0 {
		return nil, fmt.Errorf("%w: epoch without initialized state", ErrStorageInvalid)
	}

	r := &Registry{
		records:    make(map[string]*RegistryRecord),
		publicKeys: make(map[string]string),
		balances:   make(map[string]uint64),
		epoch:      state.Epoch,
		hasEpoch:   state.HasEpoch,
	}

	for id, amount := range state.Balances {
		if id == "" {
			return nil, fmt.Errorf("%w: empty balance account", ErrStorageInvalid)
		}

		r.balances[id] = amount
	}

	for i := range state.Records {
		record := state.Records[i]

		if err := validateStoredRecord(record, state); err != nil {
			return nil, err
		}

		id := record.Validator.ID
		key := string(record.Validator.PublicKey)

		if _, exists := r.records[id]; exists {
			return nil, fmt.Errorf("%w: duplicate validator ID", ErrStorageInvalid)
		}

		if _, exists := r.publicKeys[key]; exists {
			return nil, fmt.Errorf("%w: duplicate public key", ErrStorageInvalid)
		}

		if _, exists := r.balances[id]; exists {
			return nil, fmt.Errorf("%w: registered ID also has initial balance", ErrStorageInvalid)
		}

		copyRecord := record
		copyRecord.Validator.PublicKey = append([]byte(nil), record.Validator.PublicKey...)
		copyRecord.Unbonding = append([]UnbondingTranche(nil), record.Unbonding...)

		r.records[id] = &copyRecord
		r.publicKeys[key] = id
	}

	return r, nil
}

func ensureJSONEOF(decoder *json.Decoder) error {
	var extra any

	err := decoder.Decode(&extra)

	if err == io.EOF {
		return nil
	}

	if err == nil {
		return fmt.Errorf("%w: trailing JSON data", ErrStorageInvalid)
	}

	return fmt.Errorf("%w: trailing data: %v", ErrStorageInvalid, err)
}

func validateStoredRecord(v RegistryRecord, state registryDiskState) error {
	if v.Validator.ID == "" || len(v.Validator.PublicKey) == 0 {
		return fmt.Errorf("%w: missing validator identity", ErrStorageInvalid)
	}

	switch v.Status {
	case StatusRegistered, StatusPending, StatusActive, StatusInactive:
	default:
		return fmt.Errorf("%w: unknown validator status", ErrStorageInvalid)
	}

	if v.Validator.Active && v.Validator.Stake < MinStakeAtomic {
		return fmt.Errorf("%w: active validator below minimum", ErrStorageInvalid)
	}

	if !v.Validator.Active && v.Status == StatusActive {
		return fmt.Errorf("%w: active status mismatch", ErrStorageInvalid)
	}

	if v.Validator.Active && v.Status != StatusActive && v.Status != StatusPending {
		return fmt.Errorf("%w: validator status mismatch", ErrStorageInvalid)
	}

	if v.PendingStake == 0 && v.ActivateAtEpoch != 0 {
		return fmt.Errorf("%w: activation epoch without pending stake", ErrStorageInvalid)
	}

	if v.PendingStake > 0 {
		if v.ActivateAtEpoch == 0 {
			return fmt.Errorf("%w: missing activation epoch", ErrStorageInvalid)
		}

		if v.Status != StatusPending {
			return fmt.Errorf("%w: pending stake status mismatch", ErrStorageInvalid)
		}

		if state.HasEpoch && v.ActivateAtEpoch <= state.Epoch {
			return fmt.Errorf("%w: pending stake epoch already passed", ErrStorageInvalid)
		}
	}

	if v.PendingUnstake > v.Validator.Stake {
		return fmt.Errorf("%w: pending unstake exceeds active stake", ErrStorageInvalid)
	}

	if v.PendingUnstake == 0 && v.UnstakeAtEpoch != 0 {
		return fmt.Errorf("%w: unstake epoch without pending unstake", ErrStorageInvalid)
	}

	if v.PendingUnstake > 0 {
		if v.UnstakeAtEpoch == 0 {
			return fmt.Errorf("%w: missing unstake epoch", ErrStorageInvalid)
		}

		if state.HasEpoch && v.UnstakeAtEpoch <= state.Epoch {
			return fmt.Errorf("%w: pending unstake epoch already passed", ErrStorageInvalid)
		}
	}

	if v.PendingStake > 0 && v.PendingUnstake > 0 {
		return fmt.Errorf("%w: conflicting pending operations", ErrStorageInvalid)
	}

	if math.MaxUint64-v.Validator.Stake < v.PendingStake {
		return fmt.Errorf("%w: stake overflow", ErrStorageInvalid)
	}

	var totalUnbonding uint64

	for _, tranche := range v.Unbonding {
		if tranche.Amount == 0 || tranche.UnlockAt.IsZero() {
			return fmt.Errorf("%w: invalid unbonding tranche", ErrStorageInvalid)
		}

		if math.MaxUint64-totalUnbonding < tranche.Amount {
			return fmt.Errorf("%w: unbonding overflow", ErrStorageInvalid)
		}

		totalUnbonding += tranche.Amount
	}

	return nil
}
