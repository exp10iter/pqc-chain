package wallet

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
)

const TransferBlockPrefix = "PQC-TX1:"

// EncodeTransferBlockData формирует содержимое блока с подписанным переводом.
func EncodeTransferBlockData(t Transfer) (string, error) {
	if err := t.Verify(); err != nil {
		return "", err
	}

	raw, err := json.Marshal(t)
	if err != nil {
		return "", err
	}

	return TransferBlockPrefix + base64.RawURLEncoding.EncodeToString(raw), nil
}

// DecodeTransferBlockData распознаёт и проверяет перевод из данных блока.
func DecodeTransferBlockData(data string) (Transfer, bool, error) {
	if !strings.HasPrefix(data, TransferBlockPrefix) {
		return Transfer{}, false, nil
	}

	encoded := strings.TrimPrefix(data, TransferBlockPrefix)
	if encoded == "" {
		return Transfer{}, true, errors.New("empty transfer payload")
	}

	raw, err := base64.RawURLEncoding.DecodeString(encoded)
	if err != nil {
		return Transfer{}, true, fmt.Errorf("invalid transfer encoding: %w", err)
	}

	var tx Transfer
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()

	if err := decoder.Decode(&tx); err != nil {
		return Transfer{}, true, fmt.Errorf("invalid transfer JSON: %w", err)
	}

	if err := decoder.Decode(&struct{}{}); err != io.EOF {
		return Transfer{}, true, errors.New("trailing JSON data")
	}

	if err := tx.Verify(); err != nil {
		return Transfer{}, true, err
	}

	return tx, true, nil
}

// ReplayBlockData восстанавливает состояние переводов в порядке блоков.
// Начальные балансы должны поступать только из проверенного Genesis-состояния.
func ReplayBlockData(blockData []string, initial map[string]uint64, maxSupply uint64) (*Ledger, error) {
	ledger, err := NewLedger(initial, maxSupply)
	if err != nil {
		return nil, fmt.Errorf("invalid initial balances: %w", err)
	}

	for i, data := range blockData {
		tx, isTransfer, err := DecodeTransferBlockData(data)
		if err != nil {
			return nil, fmt.Errorf("block %d: %w", i, err)
		}

		if !isTransfer {
			continue
		}

		if err := ledger.Apply(tx); err != nil {
			return nil, fmt.Errorf("block %d: transfer rejected: %w", i, err)
		}
	}

	return ledger, nil
}
