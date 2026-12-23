package data

import (
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"math/big"
	"strconv"
	"strings"
	"time"
)

// Contracts on Ethereum are read through the public nodes research reads
// receipts from, receiptNodes, with no key: many reads in one call to
// Multicall3, a contract that makes the calls it is handed and gives each
// one's answer, at the newest block or at an old one, which both nodes
// keep. The free plan of the first takes nodeBatch calls in one ask.

// multicall is Multicall3, at the same address on every chain, and
// readAll its aggregate3, which goes on past a read that fails. clock is
// its getCurrentBlockTimestamp.
const (
	multicall = "0xcA11bde05977b3631167028862bE2a173976CA11"
	readAll   = "82ad56cb"
	clock     = "0f28c97d"
	nodeBatch = 3
)

// A contractRead is one read of a contract: the contract's address and what it is
// asked, in hex.
type contractRead struct{ to, data string }

// readsAt is a call of reads at one block, "latest" or a number in hex.
type readsAt struct {
	block string
	reads []contractRead
}

// word is n as a word of a call to a contract, 32 bytes in hex.
func word(n uint64) string { return fmt.Sprintf("%064x", n) }

// askNode is the body that asks a node for all of asked at once, each a
// call of its reads through Multicall3, by its place in asked.
func askNode(asked []readsAt) ([]byte, error) {
	type call struct {
		Version string `json:"jsonrpc"`
		ID      int    `json:"id"`
		Method  string `json:"method"`
		Params  [2]any `json:"params"`
	}
	calls := make([]call, len(asked))
	for i, a := range asked {
		// aggregate3 takes a list of address, whether it may fail, and
		// what to ask, which stands after the list at the offsets the list
		// begins with.
		var offsets, reads strings.Builder
		at := 32 * len(a.reads)
		for _, r := range a.reads {
			offsets.WriteString(word(uint64(at)))
			padded := r.data + strings.Repeat("0", (64-len(r.data)%64)%64)
			one := strings.Repeat("0", 24) + strings.TrimPrefix(r.to, "0x") + word(1) + word(96) + word(uint64(len(r.data)/2)) + padded
			reads.WriteString(one)
			at += len(one) / 2
		}
		data := "0x" + readAll + word(32) + word(uint64(len(a.reads))) + offsets.String() + reads.String()
		calls[i] = call{"2.0", i, "eth_call", [2]any{map[string]string{"to": multicall, "data": data}, a.block}}
	}
	return json.Marshal(calls)
}

// errNoAnswer is a node's answer that is not what was asked.
var errNoAnswer = errors.New("the node gave no answer the app can read")

// readNode is a node's answer to n calls of askNode: for each, the answer
// of each of its reads, nil for a read that failed.
func readNode(doc []byte, n int) ([][][]byte, error) {
	var replies []struct {
		ID     *int   `json:"id"`
		Result string `json:"result"`
	}
	if err := decode(doc, &replies); err != nil {
		return nil, err
	}
	out := make([][][]byte, n)
	for _, r := range replies {
		if r.ID == nil || *r.ID < 0 || *r.ID >= n {
			return nil, errNoAnswer
		}
		raw, err := hex.DecodeString(strings.TrimPrefix(r.Result, "0x"))
		if err != nil {
			return nil, errNoAnswer
		}
		if out[*r.ID], err = readAnswers(raw); err != nil {
			return nil, err
		}
	}
	for _, o := range out {
		if len(o) == 0 {
			return nil, errNoAnswer
		}
	}
	return out, nil
}

// readAnswers reads what aggregate3 gives: a list, each of whether the
// read went through and its answer.
func readAnswers(raw []byte) ([][]byte, error) {
	list, err := after(raw, 0)
	if err != nil {
		return nil, err
	}
	n, err := number(list, 0)
	// Each of the list is at least its offset, so no more fit.
	if err != nil || n > len(list)/32 {
		return nil, errNoAnswer
	}
	list = list[32:]
	out := make([][]byte, n)
	for i := range out {
		one, err := after(list, i)
		if err != nil {
			return nil, err
		}
		ok, err := number(one, 0)
		if err != nil {
			return nil, err
		}
		answer, err := after(one, 1)
		if err != nil {
			return nil, err
		}
		size, err := number(answer, 0)
		if err != nil || size > len(answer)-32 {
			return nil, errNoAnswer
		}
		if ok == 1 {
			out[i] = answer[32 : 32+size]
		}
	}
	return out, nil
}

// after is raw from the offset its word i gives.
func after(raw []byte, i int) ([]byte, error) {
	at, err := number(raw, i)
	if err != nil || at > len(raw) {
		return nil, errNoAnswer
	}
	return raw[at:], nil
}

// number is the word i of raw as a number small enough to count with.
func number(raw []byte, i int) (int, error) {
	if i < 0 || len(raw) < 32*(i+1) {
		return 0, errNoAnswer
	}
	w := raw[32*i : 32*(i+1)]
	for _, b := range w[:28] {
		if b != 0 {
			return 0, errNoAnswer
		}
	}
	return int(binary.BigEndian.Uint32(w[28:])), nil
}

// ether is the word i of raw, an amount in wei, in ETH.
func ether(raw []byte, i int) (float64, error) {
	if len(raw) < 32*(i+1) {
		return 0, errNoAnswer
	}
	wei, _ := new(big.Float).SetInt(new(big.Int).SetBytes(raw[32*i : 32*(i+1)])).Float64()
	return wei / 1e18, nil
}

// moment is the word i of raw as a time.
func moment(raw []byte, i int) (time.Time, error) {
	n, err := number(raw, i)
	return time.Unix(int64(n), 0).UTC(), err
}

// Block 26,695,419 was made at blockAt, and one has been made every 12
// seconds since the Merge but for the few missed, so blockBefore finds
// one near a time.
const blockNumber = 26_695_419

var blockAt = time.Date(2026, 12, 23, 20, 18, 35, 0, time.UTC)

// blockBefore is a block at about at, in hex, as a node is asked for it.
// Its own time is in its answer, see clock.
func blockBefore(at time.Time) string {
	n := blockNumber + int64(math.Floor(at.Sub(blockAt).Seconds()/12))
	return "0x" + strconv.FormatInt(max(n, 0), 16)
}
