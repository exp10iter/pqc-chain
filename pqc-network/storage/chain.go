package storage

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"pqc-network/core"
	"pqc-network/ledger"
)

const maxChainFileSize = 64 << 20

func validateFullChain(chain *core.Chain) error {
	if err := chain.Validate(); err != nil {
		return err
	}
	if _, err := ledger.BuildUTXO(chain); err != nil {
		return fmt.Errorf("UTXO/signature validation failed: %w", err)
	}
	return nil
}

func SaveChain(path string, chain *core.Chain) error {
	if chain == nil {
		return fmt.Errorf("nil chain")
	}
	if err := validateFullChain(chain); err != nil {
		return fmt.Errorf("refusing to save invalid chain: %w", err)
	}

	data, err := json.MarshalIndent(chain, "", "  ")
	if err != nil {
		return fmt.Errorf("encode chain: %w", err)
	}
	if int64(len(data)) > maxChainFileSize {
		return fmt.Errorf("chain file exceeds size limit")
	}

	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return fmt.Errorf("create storage directory: %w", err)
	}
	tmp, err := os.CreateTemp(dir, ".chain-*.tmp")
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
		return fmt.Errorf("write chain: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return fmt.Errorf("sync chain: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close chain: %w", err)
	}
	if err := os.Rename(tmpName, path); err != nil {
		return fmt.Errorf("replace chain file: %w", err)
	}
	if d, err := os.Open(dir); err == nil {
		_ = d.Sync()
		_ = d.Close()
	}
	return nil
}

func LoadChain(path string) (*core.Chain, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, fmt.Errorf("stat chain file: %w", err)
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("chain path is not a regular file")
	}
	if info.Size() > maxChainFileSize {
		return nil, fmt.Errorf("chain file exceeds size limit")
	}

	file, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open chain: %w", err)
	}
	defer file.Close()

	decoder := json.NewDecoder(io.LimitReader(file, maxChainFileSize+1))
	decoder.DisallowUnknownFields()

	var chain core.Chain
	if err := decoder.Decode(&chain); err != nil {
		return nil, fmt.Errorf("decode chain: %w", err)
	}
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		return nil, fmt.Errorf("unexpected trailing data in chain file")
	}
	if err := validateFullChain(&chain); err != nil {
		return nil, fmt.Errorf("chain validation failed: %w", err)
	}
	return &chain, nil
}
