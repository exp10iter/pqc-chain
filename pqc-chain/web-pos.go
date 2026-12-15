package main

import (
	"errors"
	"fmt"
	"math/big"
	"net/http"
	"os"

	"pqc-chain/pos"
)

const posRegistryFile = "pos-registry.json"

func loadWebPOSRegistry() (*pos.Registry, error) {
	registry, err := pos.LoadRegistry(posRegistryFile)
	if err == nil {
		return registry, nil
	}
	if !isNotExist(err) {
		return nil, fmt.Errorf("load PoS registry: %w", err)
	}

	genesis, genesisErr := pos.LoadGenesis(pos.GenesisFile)
	if genesisErr != nil {
		return nil, fmt.Errorf("load required genesis: %w", genesisErr)
	}
	registry = pos.NewRegistry(genesis.AccountBalances())
	if err := registry.SaveRegistry(posRegistryFile); err != nil {
		return nil, fmt.Errorf("initialize PoS registry from genesis: %w", err)
	}
	return registry, nil
}

func isNotExist(err error) bool {
	return err != nil && errors.Is(err, os.ErrNotExist)
}

func formatPQC(amount uint64) string {
	whole := amount / pos.AtomicUnitsPerPQC
	fraction := amount % pos.AtomicUnitsPerPQC
	return fmt.Sprintf("%d.%08d", whole, fraction)
}

func addAmount(total *big.Int, amount uint64) {
	total.Add(total, new(big.Int).SetUint64(amount))
}

func (a *webAPI) posStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		webError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	records, epoch, hasEpoch := a.posRegistry.View()

	var activeCount, pendingCount, registeredCount int
	totalStake := new(big.Int)
	pendingStake := new(big.Int)

	for _, record := range records {
		switch record.Status {
		case pos.StatusActive:
			activeCount++
		case pos.StatusPending:
			pendingCount++
		case pos.StatusRegistered:
			registeredCount++
		}
		addAmount(totalStake, record.Validator.Stake)
		addAmount(pendingStake, record.PendingStake)
	}

	webJSON(w, http.StatusOK, map[string]any{
		"ok":                    true,
		"protocol_version":      pos.ProtocolVersion,
		"epoch_initialized":     hasEpoch,
		"epoch":                 epoch,
		"validators_total":      len(records),
		"validators_active":     activeCount,
		"validators_pending":    pendingCount,
		"validators_registered": registeredCount,
		"active_stake_atomic":   totalStake.String(),
		"active_stake_pqc":      formatBigPQC(totalStake),
		"pending_stake_atomic":  pendingStake.String(),
		"pending_stake_pqc":     formatBigPQC(pendingStake),
		"registry_file":         posRegistryFile,
		"consensus_status":      "not_implemented",
	})
}

func formatBigPQC(amount *big.Int) string {
	base := new(big.Int).SetUint64(pos.AtomicUnitsPerPQC)
	whole, fraction := new(big.Int), new(big.Int)
	whole.QuoRem(amount, base, fraction)
	return fmt.Sprintf("%s.%08d", whole.String(), fraction.Uint64())
}

func (a *webAPI) posValidators(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		webError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	records, epoch, hasEpoch := a.posRegistry.View()
	items := make([]map[string]any, 0, len(records))

	for _, record := range records {
		items = append(items, map[string]any{
			"id":                     record.Validator.ID,
			"status":                 record.Status,
			"active":                 record.Validator.Active,
			"stake_atomic":           record.Validator.Stake,
			"stake_pqc":              formatPQC(record.Validator.Stake),
			"available_atomic":       record.AvailableBalance,
			"available_pqc":          formatPQC(record.AvailableBalance),
			"pending_stake_atomic":   record.PendingStake,
			"pending_stake_pqc":      formatPQC(record.PendingStake),
			"activate_at_epoch":      record.ActivateAtEpoch,
			"pending_unstake_atomic": record.PendingUnstake,
			"pending_unstake_pqc":    formatPQC(record.PendingUnstake),
			"unstake_at_epoch":       record.UnstakeAtEpoch,
			"unbonding_tranches":     len(record.Unbonding),
		})
	}

	webJSON(w, http.StatusOK, map[string]any{
		"ok":                true,
		"epoch":             epoch,
		"epoch_initialized": hasEpoch,
		"validators":        items,
	})
}

func (a *webAPI) posValidator(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		webError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	id := r.URL.Query().Get("id")
	if id == "" {
		webError(w, http.StatusBadRequest, "missing validator id")
		return
	}

	record, err := a.posRegistry.Get(id)
	if err != nil {
		webError(w, http.StatusNotFound, "validator not found")
		return
	}

	tranches := make([]map[string]any, 0, len(record.Unbonding))
	for _, tranche := range record.Unbonding {
		tranches = append(tranches, map[string]any{
			"amount_atomic": tranche.Amount,
			"amount_pqc":    formatPQC(tranche.Amount),
			"unlock_at":     tranche.UnlockAt,
		})
	}

	webJSON(w, http.StatusOK, map[string]any{
		"ok": true,
		"validator": map[string]any{
			"id":                     record.Validator.ID,
			"status":                 record.Status,
			"active":                 record.Validator.Active,
			"stake_atomic":           record.Validator.Stake,
			"stake_pqc":              formatPQC(record.Validator.Stake),
			"available_atomic":       record.AvailableBalance,
			"available_pqc":          formatPQC(record.AvailableBalance),
			"pending_stake_atomic":   record.PendingStake,
			"pending_stake_pqc":      formatPQC(record.PendingStake),
			"activate_at_epoch":      record.ActivateAtEpoch,
			"pending_unstake_atomic": record.PendingUnstake,
			"pending_unstake_pqc":    formatPQC(record.PendingUnstake),
			"unstake_at_epoch":       record.UnstakeAtEpoch,
			"unbonding":              tranches,
		},
	})
}
