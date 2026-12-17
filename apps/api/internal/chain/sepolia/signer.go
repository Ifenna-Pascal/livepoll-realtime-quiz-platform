package sepolia

import (
	"encoding/hex"
	"errors"
	"strings"

	"github.com/decred/dcrd/dcrec/secp256k1/v4"
	"github.com/decred/dcrd/dcrec/secp256k1/v4/ecdsa"
)

// Signer holds the resolver key: the one wallet the QuizPoolManager contract
// trusts to announce quiz results. Whoever holds this key decides who gets
// paid, so it must live only in the server's secret environment.
type Signer struct {
	key     *secp256k1.PrivateKey
	address string
}

// NewSigner reads a 32-byte hex private key (with or without 0x).
func NewSigner(privateKeyHex string) (*Signer, error) {
	raw, err := hex.DecodeString(strings.TrimPrefix(strings.TrimSpace(privateKeyHex), "0x"))
	if err != nil || len(raw) != 32 {
		return nil, errors.New("RESOLVER_PRIVATE_KEY must be 32 bytes of hex")
	}
	key := secp256k1.PrivKeyFromBytes(raw)
	if key.Key.IsZero() {
		return nil, errors.New("RESOLVER_PRIVATE_KEY is not a valid key")
	}
	return &Signer{key: key, address: addressOf(key.PubKey())}, nil
}

// Address is the resolver's lowercase 0x address. The contract must have been
// deployed with this exact address as its resolver.
func (s *Signer) Address() string { return s.address }

// SignDigest signs a 32-byte digest and returns r||s||v with v = 27 or 28,
// the layout OpenZeppelin's ECDSA.tryRecover expects. S is always the low
// value, which the contract also requires.
func (s *Signer) SignDigest(digest []byte) ([]byte, error) {
	if len(digest) != 32 {
		return nil, errors.New("digest must be 32 bytes")
	}
	compact := ecdsa.SignCompact(s.key, digest, false) // [v][r][s], v = 27 + recovery id
	out := make([]byte, 65)
	copy(out[:64], compact[1:])
	out[64] = compact[0]
	return out, nil
}

// RecoverSigner returns the lowercase 0x address that produced signature
// (r||s||v, v = 27 or 28) over hash.
func RecoverSigner(hash, signature []byte) (string, error) {
	if len(hash) != 32 || len(signature) != 65 {
		return "", errors.New("need a 32-byte hash and a 65-byte signature")
	}
	if signature[64] != 27 && signature[64] != 28 {
		return "", errors.New("signature v must be 27 or 28")
	}
	compact := make([]byte, 65)
	compact[0] = signature[64]
	copy(compact[1:], signature[:64])
	pub, _, err := ecdsa.RecoverCompact(compact, hash)
	if err != nil {
		return "", err
	}
	return addressOf(pub), nil
}

func addressOf(pub *secp256k1.PublicKey) string {
	uncompressed := pub.SerializeUncompressed() // 0x04 || X || Y
	sum := Keccak256(uncompressed[1:])
	return "0x" + hex.EncodeToString(sum[12:])
}
