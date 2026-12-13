package hashchain

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
)

// ErrWrongChain is what an Entry.Err should wrap when the record names
// another chain than the one being verified.
var ErrWrongChain = errors.New("hashchain: record belongs to another chain")

// HashHex is the lowercase hex SHA-256 of b.
func HashHex(b []byte) string {
	s := sha256.Sum256(b)
	return hex.EncodeToString(s[:])
}

// Genesis is the prev_hash of the first record of a chain:
// hex(SHA-256(prefix || chainID)). The prefix is a wire constant of the
// application.
func Genesis(prefix, chainID string) string {
	return HashHex([]byte(prefix + chainID))
}

// HashRecord returns HashHex(Canonical(record)).
func HashRecord(record any) (string, error) {
	c, err := Canonical(record)
	if err != nil {
		return "", err
	}
	return HashHex(c), nil
}

// Entry is one stored row of a chain, in seq order.
type Entry struct {
	Seq      int64
	PrevHash string
	Hash     string
	// Record is the value that was hashed (rebuilt from the row).
	Record any
	// Err is set when the row could not be turned into a record
	// (wrap ErrWrongChain for a record of another chain).
	Err error
}

// Head is the stored pointer to the last record of a chain.
type Head struct {
	Seq  int64
	Hash string
}

// Result is the outcome of a verification. The failure reasons are stable strings:
// "sequence gap", "prev_hash mismatch", "unreadable event", "wrong chain",
// "hash mismatch", "head missing", "head does not match".
type Result struct {
	Chain    string
	OK       bool
	Count    int64
	HeadHash string
	FailSeq  int64
	Reason   string
}

// Line is a one-line summary: "OK <chain> <count> <head hash>" or
// "FAIL <chain> seq=<n> <reason>".
func (r Result) Line() string {
	if r.OK {
		return fmt.Sprintf("OK %s %d %s", r.Chain, r.Count, r.HeadHash)
	}
	return fmt.Sprintf("FAIL %s seq=%d %s", r.Chain, r.FailSeq, r.Reason)
}

// Verifier checks entries one at a time, so a caller can stream rows from
// a database without loading a whole chain.
type Verifier struct {
	chain    string
	prev     string
	expected int64
	count    int64
	failed   *Result
}

// NewVerifier starts a chain whose first prev_hash must be genesis.
// Sequence numbers start at 1.
func NewVerifier(chainID, genesis string) *Verifier {
	return &Verifier{chain: chainID, prev: genesis, expected: 1}
}

func (v *Verifier) fail(seq int64, reason string) bool {
	v.failed = &Result{Chain: v.chain, Count: v.count, HeadHash: v.prev, FailSeq: seq, Reason: reason}
	return false
}

// Add checks the next entry. It returns false once the chain has failed;
// later calls are ignored.
func (v *Verifier) Add(e Entry) bool {
	if v.failed != nil {
		return false
	}
	if e.Seq != v.expected {
		return v.fail(v.expected, "sequence gap")
	}
	if e.PrevHash != v.prev {
		return v.fail(e.Seq, "prev_hash mismatch")
	}
	if e.Err != nil {
		if errors.Is(e.Err, ErrWrongChain) {
			return v.fail(e.Seq, "wrong chain")
		}
		return v.fail(e.Seq, "unreadable event")
	}
	h, err := HashRecord(e.Record)
	if err != nil {
		return v.fail(e.Seq, "unreadable event")
	}
	if h != e.Hash {
		return v.fail(e.Seq, "hash mismatch")
	}
	v.prev = e.Hash
	v.expected++
	v.count++
	return true
}

// Finish compares the chain with its stored head (nil when there is none).
func (v *Verifier) Finish(head *Head) Result {
	if v.failed != nil {
		return *v.failed
	}
	if head == nil {
		if v.count > 0 {
			v.fail(v.count, "head missing")
			return *v.failed
		}
	} else if head.Seq != v.count || head.Hash != v.prev {
		v.fail(head.Seq, "head does not match")
		return *v.failed
	}
	return Result{Chain: v.chain, OK: true, Count: v.count, HeadHash: v.prev}
}
