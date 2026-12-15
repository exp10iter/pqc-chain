package crypto

import "crypto/sha3"

func sha3Sum256(data []byte) [32]byte {
	return sha3.Sum256(data)
}
