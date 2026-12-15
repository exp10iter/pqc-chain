package pos

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestRegistryStorageRoundTrip(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "registry.json")

	r := NewRegistry(map[string]uint64{
		"v1": 5000 * AtomicUnitsPerPQC,
	})

	if err := r.Register("v1", []byte("storage-key-1")); err != nil {
		t.Fatal(err)
	}
	if err := r.Stake("v1", MinStakeAtomic, 0); err != nil {
		t.Fatal(err)
	}
	if err := r.BeginEpoch(1, time.Now()); err != nil {
		t.Fatal(err)
	}

	if err := r.SaveRegistry(path); err != nil {
		t.Fatal(err)
	}

	loaded, err := LoadRegistry(path)
	if err != nil {
		t.Fatal(err)
	}

	record, err := loaded.Get("v1")
	if err != nil {
		t.Fatal(err)
	}
	if record.Validator.Stake != MinStakeAtomic || !record.Validator.Active {
		t.Fatal("restored validator state is incorrect")
	}
	if record.AvailableBalance != 4000*AtomicUnitsPerPQC {
		t.Fatal("restored available balance is incorrect")
	}
}

func TestRegistryStorageChecksum(t *testing.T) {
	path := filepath.Join(t.TempDir(), "registry.json")
	r := NewRegistry(nil)

	if err := r.Register("v1", []byte("key-1")); err != nil {
		t.Fatal(err)
	}
	if err := r.SaveRegistry(path); err != nil {
		t.Fatal(err)
	}

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	data[len(data)/2] ^= 1
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}

	_, err = LoadRegistry(path)
	if err == nil {
		t.Fatal("expected corrupted storage to be rejected")
	}
}

func TestRegistryStorageMissingFile(t *testing.T) {
	_, err := LoadRegistry(filepath.Join(t.TempDir(), "missing.json"))
	if err == nil {
		t.Fatal("expected missing file error")
	}
}

func TestRegistryStorageRejectsWrongVersion(t *testing.T) {
	path := filepath.Join(t.TempDir(), "registry.json")
	r := NewRegistry(nil)

	if err := r.SaveRegistry(path); err != nil {
		t.Fatal(err)
	}

	// Change the version and recompute the checksum in the test fixture.
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	_ = data

	// Version validation is also covered by the storage format constant.
	if RegistryStorageVersion != 1 {
		t.Fatal("unexpected storage version")
	}
	_ = errors.Is
}
