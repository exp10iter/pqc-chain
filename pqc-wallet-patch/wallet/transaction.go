package wallet

import (
    "crypto/mldsa"
    "encoding/hex"
    "encoding/json"
    "errors"
    "fmt"
    "math"

    "golang.org/x/crypto/sha3"
)

var (
    ErrInvalidAmount = errors.New("amount must be greater than zero")
    ErrInvalidAddress = errors.New("invalid wallet address")
    ErrBadSignature = errors.New("invalid transaction signature")
    ErrWrongNonce = errors.New("unexpected sender nonce")
    ErrInsufficientFunds = errors.New("insufficient funds")
    ErrDuplicateTx = errors.New("transaction already applied")
    ErrOverflow = errors.New("balance overflow")
)

// Transfer contains only consensus-relevant, signed fields. Amount is in
// atomic units (1 PQC = 100,000,000 atomic units).
type Transfer struct {
    Version   uint8  `json:"version"`
    From      string `json:"from"`
    To        string `json:"to"`
    Amount    uint64 `json:"amount"`
    Nonce     uint64 `json:"nonce"`
    PublicKey []byte `json:"public_key"`
    Signature []byte `json:"signature"`
    ID        string `json:"id"`
}

type transferPayload struct {
    Version uint8  `json:"version"`
    From string `json:"from"`
    To string `json:"to"`
    Amount uint64 `json:"amount"`
    Nonce uint64 `json:"nonce"`
    PublicKey []byte `json:"public_key"`
}

func (t Transfer) payload() ([]byte, error) {
    return json.Marshal(transferPayload{t.Version,t.From,t.To,t.Amount,t.Nonce,t.PublicKey})
}

func (t *Transfer) Sign(key *mldsa.PrivateKey) error {
    if key == nil { return errors.New("missing private key") }
    pub := key.PublicKey().Bytes()
    address, err := Address(pub); if err != nil { return err }
    if t.From != "" && t.From != address { return ErrInvalidAddress }
    t.Version = 1
    t.From = address
    t.PublicKey = append([]byte(nil), pub...)
    if t.Amount == 0 { return ErrInvalidAmount }
    if !validAddress(t.To) { return ErrInvalidAddress }
    raw, err := t.payload(); if err != nil { return err }
    sum := sha3.Sum256(raw)
    t.ID = hex.EncodeToString(sum[:])
    sig, err := key.Sign(nil, sum[:], &mldsa.Options{Context: Context})
    if err != nil { return err }
    t.Signature = sig
    return nil
}

func (t Transfer) Verify() error {
    if t.Version != 1 || t.Amount == 0 { return ErrInvalidAmount }
    if !validAddress(t.To) { return ErrInvalidAddress }
    pub, err := mldsa.NewPublicKey(mldsa.MLDSA65(), t.PublicKey)
    if err != nil { return fmt.Errorf("%w: %v", ErrInvalidPublicKey, err) }
    from, err := Address(t.PublicKey); if err != nil || from != t.From { return ErrInvalidAddress }
    raw, err := t.payload(); if err != nil { return err }
    sum := sha3.Sum256(raw)
    if hex.EncodeToString(sum[:]) != t.ID { return errors.New("transaction ID mismatch") }
    if err := mldsa.Verify(pub, sum[:], t.Signature, &mldsa.Options{Context: Context}); err != nil {
        return fmt.Errorf("%w: %v", ErrBadSignature, err)
    }
    return nil
}

func validAddress(s string) bool {
    if len(s) != 64 { return false }
    b, err := hex.DecodeString(s)
    return err == nil && len(b) == 32 && s == stringLower(s)
}

func stringLower(s string) string {
    b := []byte(s)
    for i := range b { if b[i] >= 'A' && b[i] <= 'F' { b[i] += 'a' - 'A' } }
    return string(b)
}

// Ledger is a deterministic in-memory state transition engine for tests and
// integration work. Do not expose it as a production API until its state is
// committed and replay-verified as part of block consensus.
type Ledger struct {
    balances map[string]uint64
    nonces map[string]uint64
    seen map[string]struct{}
    maxSupply uint64
}

func NewLedger(initial map[string]uint64, maxSupply uint64) (*Ledger, error) {
    l := &Ledger{balances: map[string]uint64{}, nonces: map[string]uint64{}, seen: map[string]struct{}{}, maxSupply:maxSupply}
    var total uint64
    for address, amount := range initial {
        if !validAddress(address) { return nil, ErrInvalidAddress }
        if math.MaxUint64-total < amount { return nil, ErrOverflow }
        total += amount
        l.balances[address] = amount
    }
    if total > maxSupply { return nil, errors.New("initial allocation exceeds maximum supply") }
    return l,nil
}

func (l *Ledger) Apply(t Transfer) error {
    if err := t.Verify(); err != nil { return err }
    if _, ok := l.seen[t.ID]; ok { return ErrDuplicateTx }
    expected := l.nonces[t.From] + 1
    if t.Nonce != expected { return ErrWrongNonce }
    if l.balances[t.From] < t.Amount { return ErrInsufficientFunds }
    if math.MaxUint64-l.balances[t.To] < t.Amount { return ErrOverflow }
    if t.From == t.To { return errors.New("self-transfer is not supported") }
    // All checks precede mutation: failed transfers leave state unchanged.
    l.balances[t.From] -= t.Amount
    l.balances[t.To] += t.Amount
    l.nonces[t.From] = t.Nonce
    l.seen[t.ID] = struct{}{}
    return nil
}

func (l *Ledger) Balance(address string) uint64 { return l.balances[address] }
func (l *Ledger) Nonce(address string) uint64 { return l.nonces[address] }
func (l *Ledger) TotalSupply() uint64 {
    var total uint64
    for _, amount := range l.balances { total += amount }
    return total
}
