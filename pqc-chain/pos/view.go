package pos

import "sort"

// View возвращает копии записей реестра и состояние эпохи.
func (r *Registry) View() ([]RegistryRecord, uint64, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	ids := make([]string, 0, len(r.records))
	for id := range r.records {
		ids = append(ids, id)
	}
	sort.Strings(ids)

	result := make([]RegistryRecord, 0, len(ids))
	for _, id := range ids {
		v := r.records[id]
		record := *v
		record.Validator.PublicKey = append([]byte(nil), v.Validator.PublicKey...)
		record.Unbonding = append([]UnbondingTranche(nil), v.Unbonding...)
		result = append(result, record)
	}
	return result, r.epoch, r.hasEpoch
}
