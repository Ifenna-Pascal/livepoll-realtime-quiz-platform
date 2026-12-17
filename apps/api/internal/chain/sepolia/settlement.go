package sepolia

import (
	"encoding/hex"
	"errors"
	"fmt"
	"math/big"
	"strconv"
	"strings"

	"golang.org/x/crypto/sha3"
)

// This file builds the exact bytes the QuizPoolManager contract checks in
// settlePool: an EIP-712 typed-data digest over a SettlementRequest. The
// contract recomputes the same digest and recovers the signer from it, so a
// single wrong byte here makes every settlement fail with InvalidSignature.
// It needs only x/crypto for keccak, so it can be unit-tested against vectors
// produced by an independent implementation (ethers).

const (
	settlementType = "SettlementRequest(bytes32 poolId,address[] winners,uint256[] scores,uint256 deadline)"
	domainType     = "EIP712Domain(string name,string version,uint256 chainId,address verifyingContract)"

	// These two must match EIP712("QuizPoolManager", "1") in the contract.
	domainName    = "QuizPoolManager"
	domainVersion = "1"
)

// SettlementRequest mirrors the Solidity struct of the same name.
type SettlementRequest struct {
	// PoolID is keccak256 of the presentation id string (see PoolID).
	PoolID [32]byte
	// Winners are paid wallets (0x...), same order as Scores.
	Winners []string
	// Scores are each winner's score; the contract shares the prize by them.
	Scores []*big.Int
	// Deadline is a unix time after which the contract refuses the result.
	Deadline uint64
}

// Keccak256 hashes the concatenation of its arguments.
func Keccak256(parts ...[]byte) []byte {
	h := sha3.NewLegacyKeccak256()
	for _, part := range parts {
		_, _ = h.Write(part)
	}
	return h.Sum(nil)
}

// PoolID is how the app turns a presentation id into the contract's bytes32
// pool id. The web app does the same with keccak256(toUtf8Bytes(id)).
func PoolID(presentationID string) [32]byte {
	var id [32]byte
	copy(id[:], Keccak256([]byte(presentationID)))
	return id
}

// SettlementDigest returns the 32-byte hash the resolver signs.
func SettlementDigest(chainID uint64, contract string, req SettlementRequest) ([]byte, error) {
	if len(req.Winners) != len(req.Scores) {
		return nil, errors.New("winners and scores must have the same length")
	}
	contractWord, err := addressWord(contract)
	if err != nil {
		return nil, fmt.Errorf("contract address: %w", err)
	}

	// Arrays are hashed as keccak256 of their elements, each padded to 32 bytes.
	winners := make([]byte, 0, 32*len(req.Winners))
	for _, w := range req.Winners {
		word, err := addressWord(w)
		if err != nil {
			return nil, fmt.Errorf("winner %q: %w", w, err)
		}
		winners = append(winners, word...)
	}
	scores := make([]byte, 0, 32*len(req.Scores))
	for _, s := range req.Scores {
		word, err := uintWord(s)
		if err != nil {
			return nil, err
		}
		scores = append(scores, word...)
	}
	deadline, err := uintWord(new(big.Int).SetUint64(req.Deadline))
	if err != nil {
		return nil, err
	}

	structHash := Keccak256(
		Keccak256([]byte(settlementType)),
		req.PoolID[:],
		Keccak256(winners),
		Keccak256(scores),
		deadline,
	)

	chain, err := uintWord(new(big.Int).SetUint64(chainID))
	if err != nil {
		return nil, err
	}
	domainSeparator := Keccak256(
		Keccak256([]byte(domainType)),
		Keccak256([]byte(domainName)),
		Keccak256([]byte(domainVersion)),
		chain,
		contractWord,
	)

	return Keccak256([]byte{0x19, 0x01}, domainSeparator, structHash), nil
}

// PersonalMessageHash is the hash a wallet signs for signMessage / personal_sign.
func PersonalMessageHash(message string) []byte {
	return Keccak256([]byte("\x19Ethereum Signed Message:\n" + strconv.Itoa(len(message)) + message))
}

// NormalizeAddress lowercases a 0x address and rejects anything that is not 20 bytes of hex.
func NormalizeAddress(address string) (string, error) {
	if !validAddress(address) {
		return "", errors.New("not a valid 0x wallet address")
	}
	return strings.ToLower(address), nil
}

func addressWord(address string) ([]byte, error) {
	normalized, err := NormalizeAddress(address)
	if err != nil {
		return nil, err
	}
	raw, err := hex.DecodeString(normalized[2:])
	if err != nil {
		return nil, err
	}
	word := make([]byte, 32)
	copy(word[12:], raw)
	return word, nil
}

func uintWord(n *big.Int) ([]byte, error) {
	if n == nil || n.Sign() < 0 || n.BitLen() > 256 {
		return nil, errors.New("value does not fit in uint256")
	}
	word := make([]byte, 32)
	n.FillBytes(word)
	return word, nil
}
