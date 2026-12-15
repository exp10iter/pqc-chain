package crypto

import (
	"crypto/mldsa"
	"testing"

	"pqc-network/core"
)

func TestMLDSA65SignAndVerify(t *testing.T) {
	const networkID = "PQC-TEST-v1"

	sk, err := mldsa.GenerateKey(mldsa.MLDSA65())
	if err != nil {
		t.Fatal(err)
	}

	tx := core.Transaction{
		Inputs: []core.TxInput{
			{
				Previous: core.OutPoint{
					TxID:  "test-previous-output",
					Index: 0,
				},
			},
		},
		Outputs: []core.TxOutput{
			{Address: "pqc1recipient", Amount: 500},
		},
	}

	if err := SignInput(networkID, &tx, 0, sk); err != nil {
		t.Fatal(err)
	}

	address := AddressFromPublicKey(sk.PublicKey())

	if err := VerifyInput(networkID, tx, 0, address); err != nil {
		t.Fatalf("signature verification failed: %v", err)
	}
}

func TestMLDSA65RejectsWrongAddress(t *testing.T) {
	sk, err := mldsa.GenerateKey(mldsa.MLDSA65())
	if err != nil {
		t.Fatal(err)
	}

	tx := core.Transaction{
		Inputs: []core.TxInput{
			{Previous: core.OutPoint{TxID: "previous", Index: 0}},
		},
		Outputs: []core.TxOutput{
			{Address: "pqc1recipient", Amount: 10},
		},
	}

	if err := SignInput("PQC-TEST-v1", &tx, 0, sk); err != nil {
		t.Fatal(err)
	}

	if err := VerifyInput("PQC-TEST-v1", tx, 0, "pqc1wrong"); err == nil {
		t.Fatal("wrong address was accepted")
	}
}

func TestMLDSA65PublicKeyEncoding(t *testing.T) {
	sk, err := mldsa.GenerateKey(mldsa.MLDSA65())
	if err != nil {
		t.Fatal(err)
	}

	encoded := sk.PublicKey().Bytes()

	restored, err := mldsa.NewPublicKey(mldsa.MLDSA65(), encoded)
	if err != nil {
		t.Fatal(err)
	}

	if !sk.PublicKey().Equal(restored) {
		t.Fatal("restored public key differs from original")
	}
}
