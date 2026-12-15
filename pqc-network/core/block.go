package core

import (
	"bytes"
	"crypto/sha3"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
)

type Block struct {
	Index        uint64        `json:"index"`
	Timestamp    int64         `json:"timestamp"`
	PrevHash     string        `json:"prev_hash"`
	Data         string        `json:"data"`
	Transactions []Transaction `json:"transactions"`
	Nonce        uint64        `json:"nonce"`
	Difficulty   uint8         `json:"difficulty"`
	Hash         string        `json:"hash"`
}

func (b Block) header(networkID string) []byte {
	var buf bytes.Buffer
	writeBytes := func(v []byte) {
		_ = binary.Write(&buf, binary.BigEndian, uint32(len(v)))
		_, _ = buf.Write(v)
	}

	writeBytes([]byte(networkID))
	_ = binary.Write(&buf, binary.BigEndian, b.Index)
	_ = binary.Write(&buf, binary.BigEndian, b.Timestamp)
	writeBytes([]byte(b.PrevHash))
	writeBytes([]byte(b.Data))

	txData, _ := json.Marshal(b.Transactions)
	writeBytes(txData)

	_ = binary.Write(&buf, binary.BigEndian, b.Nonce)
	_ = binary.Write(&buf, binary.BigEndian, b.Difficulty)
	return buf.Bytes()
}

func (b Block) CalculateHash(networkID string) string {
	sum := sha3.Sum256(b.header(networkID))
	return hex.EncodeToString(sum[:])
}

func HasValidProof(hashHex string, difficulty uint8) bool {
	raw, err := hex.DecodeString(hashHex)
	if err != nil || len(raw) != 32 || difficulty > 32 {
		return false
	}

	fullBytes := int(difficulty / 8)
	remainingBits := difficulty % 8

	for i := 0; i < fullBytes; i++ {
		if raw[i] != 0 {
			return false
		}
	}
	if remainingBits > 0 {
		mask := byte(0xFF << (8 - remainingBits))
		if raw[fullBytes]&mask != 0 {
			return false
		}
	}
	return true
}

func MineBlock(index uint64, timestamp int64, prevHash, data string, p Params) (Block, error) {
	return MineBlockWithTransactions(index, timestamp, prevHash, data, nil, p)
}

func MineBlockWithTransactions(index uint64, timestamp int64, prevHash, data string, transactions []Transaction, p Params) (Block, error) {
	if err := p.Validate(); err != nil {
		return Block{}, err
	}

	b := Block{
		Index:        index,
		Timestamp:    timestamp,
		PrevHash:     prevHash,
		Data:         data,
		Transactions: transactions,
		Difficulty:   p.DifficultyBits,
	}

	for nonce := uint64(0); ; nonce++ {
		b.Nonce = nonce
		b.Hash = b.CalculateHash(p.NetworkID)
		if HasValidProof(b.Hash, b.Difficulty) {
			return b, nil
		}
		if nonce == ^uint64(0) {
			return Block{}, fmt.Errorf("nonce space exhausted")
		}
	}
}
