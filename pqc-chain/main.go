package main

import (
	"bytes"
	"crypto/mldsa"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"time"

	"golang.org/x/crypto/sha3"
	"pqc-chain/wallet"
)

const (
	chainFile = "chain.json"
	keyFile   = "node.key"
	pubFile   = "node.pub"
	contextID = "PQC-CHAIN-v1"
)

type Block struct {
	Index     uint64 `json:"index"`
	Timestamp int64  `json:"timestamp"`
	Data      string `json:"data"`
	PrevHash  string `json:"prev_hash"`
	Hash      string `json:"hash"`
	PublicKey []byte `json:"public_key"`
	Signature []byte `json:"signature"`
}

type Payload struct {
	Index     uint64 `json:"index"`
	Timestamp int64  `json:"timestamp"`
	Data      string `json:"data"`
	PrevHash  string `json:"prev_hash"`
}

func hash(data []byte) string {
	sum := sha3.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func payload(b Block) []byte {
	p := Payload{
		Index:     b.Index,
		Timestamp: b.Timestamp,
		Data:      b.Data,
		PrevHash:  b.PrevHash,
	}
	raw, _ := json.Marshal(p)
	return raw
}

func loadKey() (*mldsa.PrivateKey, error) {
	seed, err := os.ReadFile(keyFile)
	if err != nil {
		return nil, err
	}
	return mldsa.NewPrivateKey(mldsa.MLDSA65(), seed)
}

func initNode() error {
	// Never replace an existing ledger with a new genesis block.
	if _, err := os.Stat(chainFile); err == nil {
		return fmt.Errorf("chain.json already exists; refusing to overwrite existing ledger")
	} else if !os.IsNotExist(err) {
		return err
	}
	if _, err := os.Stat(keyFile); err == nil {
		return fmt.Errorf("node key already exists; refusing overwrite")
	} else if !os.IsNotExist(err) {
		return err
	}

	key, err := mldsa.GenerateKey(mldsa.MLDSA65())
	if err != nil {
		return err
	}

	if err := os.WriteFile(keyFile, key.Bytes(), 0600); err != nil {
		return err
	}

	if err := os.WriteFile(pubFile, key.PublicKey().Bytes(), 0644); err != nil {
		return err
	}

	genesis, err := createBlock(0, "PQC-CHAIN GENESIS", "000000")
	if err != nil {
		return err
	}

	return saveChain([]Block{genesis})
}

func createBlock(index uint64, data, previous string) (Block, error) {
	key, err := loadKey()
	if err != nil {
		return Block{}, err
	}

	b := Block{
		Index:     index,
		Timestamp: time.Now().Unix(),
		Data:      data,
		PrevHash:  previous,
		PublicKey: key.PublicKey().Bytes(),
	}

	raw := payload(b)
	b.Hash = hash(raw)

	sig, err := key.Sign(nil, []byte(b.Hash),
		&mldsa.Options{Context: contextID})
	if err != nil {
		return Block{}, err
	}

	b.Signature = sig
	return b, nil
}

func saveChain(chain []Block) error {
	raw, err := json.MarshalIndent(chain, "", "  ")
	if err != nil {
		return err
	}
	tmp := chainFile + ".tmp"
	if err := os.WriteFile(tmp, raw, 0600); err != nil {
		return err
	}
	if err := os.Rename(tmp, chainFile); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

func readChain() ([]Block, error) {
	raw, err := os.ReadFile(chainFile)
	if err != nil {
		return nil, err
	}

	var chain []Block
	err = json.Unmarshal(raw, &chain)
	return chain, err
}

//func addBlock(data string) error {
//	chain, err := readChain()
//	if err := requireAuthorizedValidator(); err != nil {
//		return fmt.Errorf("BLOCK REJECTED: %w", err)
//	}
//
//	chain, err := readChain()
//	if err != nil {
//		return err
//	}
//
//	last := chain[len(chain)-1]
//
//	b, err := createBlock(
//		last.Index+1,
//		data,
//		last.Hash,
//	)
//	if err != nil {
//		return err
//	}
//
//	chain = append(chain, b)
//
//	if err := saveChain(chain); err != nil {
//		return err
//	}
//
//	fmt.Println("BLOCK ADDED")
//	fmt.Println("Index:", b.Index)
//	fmt.Println("Hash:", b.Hash)
//	fmt.Println("init | authorize-validator CERT.pem ROOT.pem | add TEXT | register-cert CERT.pem INTERMEDIATE.pem ROOT.pem | verify | print")
//
//	return nil
//
//}

func addBlock(data string) error {
	if err := requireAuthorizedValidator(); err != nil {
		return fmt.Errorf("BLOCK REJECTED: %w", err)
	}

	chain, err := readChain()
	if err != nil {
		return err
	}

	if len(chain) == 0 {
		return fmt.Errorf("empty chain")
	}

	last := chain[len(chain)-1]

	b, err := createBlock(
		last.Index+1,
		data,
		last.Hash,
	)
	if err != nil {
		return err
	}

	chain = append(chain, b)

	if err := saveChain(chain); err != nil {
		return err
	}

	fmt.Println("BLOCK ADDED")
	fmt.Println("Index:", b.Index)
	fmt.Println("Hash:", b.Hash)

	return nil
}

func verifyBlock(b Block) error {
	expected := hash(payload(b))
	if expected != b.Hash {
		return fmt.Errorf("invalid block hash")
	}

	pub, err := mldsa.NewPublicKey(
		mldsa.MLDSA65(),
		b.PublicKey,
	)
	if err != nil {
		return err
	}

	return mldsa.Verify(
		pub,
		[]byte(b.Hash),
		b.Signature,
		&mldsa.Options{Context: contextID},
	)
}

//func verifyChain() error {
//	chain, err := readChain()
//	if err != nil {
//		return err
//	}
//
//	if len(chain) == 0 {
//		return fmt.Errorf("empty chain")
//	}
//
//	for i, b := range chain {
//		if b.Index != uint64(i) {
//			return fmt.Errorf("invalid block index: %d", i)
//		}
//
//		if err := verifyBlock(b); err != nil {
//			return fmt.Errorf("block %d: %w", i, err)
//		}
//
//		if i > 0 && b.PrevHash != chain[i-1].Hash {
//			return fmt.Errorf("broken chain at block %d", i)
//		}
//	}
//
//	fmt.Println("CHAIN INTEGRITY VALID")
//	fmt.Println("Blocks:", len(chain))
//	fmt.Println("Algorithm: ML-DSA-65")
//	fmt.Println("WARNING: block signatures are checked against keys embedded in blocks.")
//	fmt.Println("Validator authorization is NOT established by this check.")
//	return nil
//}

func verifyChain() error {
	chain, err := readChain()
	if err != nil {
		return err
	}

	if len(chain) == 0 {
		return fmt.Errorf("empty chain")
	}

	// Сначала проверяем целостность и подписи всех блоков.
	for i, b := range chain {
		if b.Index != uint64(i) {
			return fmt.Errorf("invalid block index: %d", i)
		}

		if err := verifyBlock(b); err != nil {
			return fmt.Errorf("block %d: %w", i, err)
		}

		if i > 0 && b.PrevHash != chain[i-1].Hash {
			return fmt.Errorf("broken chain at block %d", i)
		}
	}

	// Повторно проигрываем все транзакции кошельков.
	// До появления проверенного Genesis-распределения начальные
	// балансы пусты: транзакции не могут создавать деньги.
	blockData := make([]string, len(chain))
	for i, b := range chain {
		blockData[i] = b.Data
	}

	ledger, err := wallet.ReplayBlockData(
		blockData,
		map[string]uint64{},
		21_000_000*100_000_000,
	)
	if err != nil {
		return fmt.Errorf("wallet state verification failed: %w", err)
	}

	fmt.Println("WALLET TRANSACTIONS: VALID")
	fmt.Println("Wallet supply:", ledger.TotalSupply())

	// Ищем Root-авторизацию валидатора.
	cert, authIndex, err := validatorAuthorizationFromChain(chain)
	if err != nil {
		fmt.Println("CHAIN INTEGRITY VALID")
		fmt.Println("Blocks:", len(chain))
		fmt.Println("WARNING: historical signatures are valid,")
		fmt.Println("but validator authorization is not established.")
		return nil
	}

	// Получаем публичный ключ из сертификата.
	certPub, err := x509.MarshalPKIXPublicKey(cert.PublicKey)
	if err != nil {
		return err
	}

	// Авторизация и все последующие блоки должны
	// быть подписаны одним и тем же ключом валидатора.
	for i := authIndex; i < len(chain); i++ {
		blockPub, err := mldsa.NewPublicKey(
			mldsa.MLDSA65(),
			chain[i].PublicKey,
		)
		if err != nil {
			return fmt.Errorf("block %d: invalid public key: %w", i, err)
		}

		blockPubDER, err := x509.MarshalPKIXPublicKey(blockPub)
		if err != nil {
			return err
		}

		if !bytes.Equal(certPub, blockPubDER) {
			return fmt.Errorf(
				"block %d: signer is not the authorized validator",
				i,
			)
		}
	}

	fmt.Println("CHAIN INTEGRITY VALID")
	fmt.Println("Blocks:", len(chain))
	fmt.Println("Algorithm: ML-DSA-65")
	fmt.Println("Validator authorization: VALID")
	fmt.Println("Validator: validator-001")
	fmt.Println("Authorized from block:", authIndex)

	return nil
}

func printChain() error {
	chain, err := readChain()
	if err != nil {
		return err
	}

	for _, b := range chain {
		fmt.Printf(
			"\nBlock %d\nData: %s\nHash: %s\n",
			b.Index, b.Data, b.Hash,
		)
	}
	return nil
}

func main() {
	if len(os.Args) < 2 {
		fmt.Println("PQC-CHAIN PUBLIC")
		fmt.Println("init | add TEXT | verify | print")
		return
	}

	var err error

	switch os.Args[1] {
	case "web":
		err = startWebServer()
	case "register-cert":
		if len(os.Args) != 5 {
			fmt.Println("Usage: pqc-chain register-cert CERT.pem INTERMEDIATE.pem ROOT.pem")
			return
		}
		err = registerCertificate(os.Args[2], os.Args[3], os.Args[4])
	case "authorize-validator":
		if len(os.Args) != 4 {
			fmt.Println("Usage: pqc-chain authorize-validator CERT.pem ROOT.pem")
			return
		}
		err = authorizeValidator(os.Args[2], os.Args[3])
	case "init":
		err = initNode()
	case "add":
		if len(os.Args) < 3 {
			fmt.Println("Usage: pqc-chain add TEXT")
			return
		}
		err = addBlock(strings.Join(os.Args[2:], " "))
	case "verify":
		err = verifyChain()
	case "print":
		err = printChain()
	default:
		fmt.Println("Unknown command")
		return
	}

	if err != nil {
		fmt.Println("ERROR:", err)
		os.Exit(1)
	}
}
