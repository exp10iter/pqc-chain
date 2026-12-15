package pos

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func writeIntegrityFixture(
	t *testing.T,
	path string,
	state registryDiskState,
) {
	t.Helper()

	stateBytes, err := json.Marshal(state)
	if err != nil {
		t.Fatal(err)
	}

	sum := sha256.Sum256(stateBytes)

	envelope := registryDiskEnvelope{
		State:    stateBytes,
		Checksum: hex.EncodeToString(sum[:]),
	}

	data, err := json.Marshal(envelope)
	if err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
}

func createIntegrityState(t *testing.T) registryDiskState {
	t.Helper()

	r := NewRegistry(nil)

	if err := r.Register("validator-001", []byte("key-001")); err != nil {
		t.Fatal(err)
	}

	if err := r.Register("validator-002", []byte("key-002")); err != nil {
		t.Fatal(err)
	}

	r.mu.RLock()
	state := r.diskStateLocked()
	r.mu.RUnlock()

	return state
}

// Проверка 1: неверная контрольная сумма.
func TestIntegrityRejectsInvalidChecksum(t *testing.T) {
	path := filepath.Join(t.TempDir(), "registry.json")

	r := NewRegistry(nil)

	if err := r.Register("validator-001", []byte("key-001")); err != nil {
		t.Fatal(err)
	}

	if err := r.SaveRegistry(path); err != nil {
		t.Fatal(err)
	}

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	var envelope registryDiskEnvelope

	if err := json.Unmarshal(data, &envelope); err != nil {
		t.Fatal(err)
	}

	envelope.Checksum = "0000000000000000000000000000000000000000000000000000000000000000"

	data, err = json.Marshal(envelope)
	if err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}

	_, err = LoadRegistry(path)

	if !errors.Is(err, ErrStorageChecksum) {
		t.Fatalf("expected ErrStorageChecksum, got: %v", err)
	}
}

// Проверка 2: обрезанный JSON.
func TestIntegrityRejectsTruncatedFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "registry.json")

	r := NewRegistry(nil)

	if err := r.Register("validator-001", []byte("key-001")); err != nil {
		t.Fatal(err)
	}

	if err := r.SaveRegistry(path); err != nil {
		t.Fatal(err)
	}

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	if len(data) < 4 {
		t.Fatal("test fixture is unexpectedly small")
	}

	data = data[:len(data)/2]

	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}

	_, err = LoadRegistry(path)

	if !errors.Is(err, ErrStorageInvalid) {
		t.Fatalf("expected ErrStorageInvalid, got: %v", err)
	}
}

// Проверка 3: неправильная версия с корректной контрольной суммой.
func TestIntegrityRejectsWrongVersion(t *testing.T) {
	path := filepath.Join(t.TempDir(), "registry.json")

	state := createIntegrityState(t)
	state.Version = RegistryStorageVersion + 1

	writeIntegrityFixture(t, path, state)

	_, err := LoadRegistry(path)

	if !errors.Is(err, ErrStorageVersion) {
		t.Fatalf("expected ErrStorageVersion, got: %v", err)
	}
}

// Проверка 4: повторяющиеся ID валидаторов.
func TestIntegrityRejectsDuplicateValidatorID(t *testing.T) {
	path := filepath.Join(t.TempDir(), "registry.json")

	state := createIntegrityState(t)

	if len(state.Records) < 2 {
		t.Fatal("test requires at least two records")
	}

	state.Records[1].Validator.ID = state.Records[0].Validator.ID

	writeIntegrityFixture(t, path, state)

	_, err := LoadRegistry(path)

	if !errors.Is(err, ErrStorageInvalid) {
		t.Fatalf("expected ErrStorageInvalid, got: %v", err)
	}
}

// Проверка 5: неудачная запись не должна повредить исходный файл.
func TestIntegrityFailedSavePreservesOriginal(t *testing.T) {
	dir := t.TempDir()
	originalPath := filepath.Join(dir, "registry.json")

	r := NewRegistry(nil)

	if err := r.Register("validator-001", []byte("key-001")); err != nil {
		t.Fatal(err)
	}

	if err := r.SaveRegistry(originalPath); err != nil {
		t.Fatal(err)
	}

	before, err := os.ReadFile(originalPath)
	if err != nil {
		t.Fatal(err)
	}

	// Родительского каталога нет, поэтому создание временного файла
	// должно завершиться ошибкой до замены исходного файла.
	failedPath := filepath.Join(dir, "missing", "registry.json")

	if err := r.SaveRegistry(failedPath); err == nil {
		t.Fatal("expected save failure")
	}

	after, err := os.ReadFile(originalPath)
	if err != nil {
		t.Fatal(err)
	}

	if !bytes.Equal(before, after) {
		t.Fatal("original registry file was modified")
	}

	// Проверяем, что исходный файл по-прежнему загружается.
	loaded, err := LoadRegistry(originalPath)
	if err != nil {
		t.Fatalf("original registry is no longer readable: %v", err)
	}

	if _, err := loaded.Get("validator-001"); err != nil {
		t.Fatal(err)
	}
}

// Проверка 6: запрет дополнительных данных после JSON.
func TestIntegrityRejectsTrailingData(t *testing.T) {
	path := filepath.Join(t.TempDir(), "registry.json")

	r := NewRegistry(nil)

	if err := r.Register("validator-001", []byte("key-001")); err != nil {
		t.Fatal(err)
	}

	if err := r.SaveRegistry(path); err != nil {
		t.Fatal(err)
	}

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	data = append(data, []byte("\n{}")...)

	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}

	_, err = LoadRegistry(path)

	if !errors.Is(err, ErrStorageInvalid) {
		t.Fatalf("expected ErrStorageInvalid, got: %v", err)
	}
}
