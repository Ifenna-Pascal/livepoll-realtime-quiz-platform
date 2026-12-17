package sepolia

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
)

const startedState = 3

// WalletLookup returns the wallet linked to a player, or "" when the player
// has not linked one. It is how the verifier connects the quiz's player ids
// to the wallet addresses the contract knows.
type WalletLookup func(ctx context.Context, presentationID, playerID uuid.UUID) (string, error)

type PoolVerifier struct {
	rpcURL   string
	contract string
	client   *http.Client
	wallets  WalletLookup
}

func NewPoolVerifier(rpcURL, contract string) *PoolVerifier {
	return &PoolVerifier{
		rpcURL:   rpcURL,
		contract: contract,
		client:   &http.Client{Timeout: 10 * time.Second},
	}
}

// WithWalletLookup sets how a player id is turned into a wallet address.
// IsContributor needs it; without it no player counts as a contributor.
func (v *PoolVerifier) WithWalletLookup(lookup WalletLookup) *PoolVerifier {
	v.wallets = lookup
	return v
}

// IsStarted reports whether the presentation's pool is in the Started state.
// getPoolStatus returns (state, stakeWei, maxPlayers, playerCount, owner);
// only the first word, the state, is read.
func (v *PoolVerifier) IsStarted(ctx context.Context, presentationID uuid.UUID) (bool, error) {
	result, err := v.ethCall(ctx, "getPoolStatus(bytes32)", PoolID(presentationID.String()))
	if err != nil {
		return false, err
	}
	if len(result) < 32 {
		return false, errors.New("Sepolia pool contract returned an invalid status")
	}
	state := new(big.Int).SetBytes(result[:32])
	return state.Cmp(big.NewInt(startedState)) == 0, nil
}

// HasJoined reports whether wallet paid into the presentation's pool.
func (v *PoolVerifier) HasJoined(ctx context.Context, presentationID, wallet string) (bool, error) {
	walletWord, err := addressWord(wallet)
	if err != nil {
		return false, err
	}
	var arg [32]byte
	copy(arg[:], walletWord)
	result, err := v.ethCall(ctx, "hasJoined(bytes32,address)", PoolID(presentationID), arg)
	if err != nil {
		return false, err
	}
	if len(result) < 32 {
		return false, errors.New("Sepolia pool contract returned an invalid answer")
	}
	return new(big.Int).SetBytes(result[:32]).Sign() != 0, nil
}

// IsContributor reports whether the player has linked a wallet that paid into
// the pool. A player who never linked a wallet is simply not a contributor.
func (v *PoolVerifier) IsContributor(ctx context.Context, presentationID, playerID uuid.UUID) (bool, error) {
	if v.wallets == nil {
		return false, errors.New("Sepolia pool verification has no wallet lookup configured")
	}
	wallet, err := v.wallets(ctx, presentationID, playerID)
	if err != nil {
		return false, err
	}
	if wallet == "" {
		return false, nil
	}
	return v.HasJoined(ctx, presentationID.String(), wallet)
}

// ethCall runs a read-only contract call. Every argument is one 32-byte ABI word.
func (v *PoolVerifier) ethCall(ctx context.Context, signature string, words ...[32]byte) ([]byte, error) {
	if v.rpcURL == "" || !validAddress(v.contract) {
		return nil, errors.New("Sepolia pool verification is not configured correctly")
	}

	data := callData(signature, words...)
	payload, err := json.Marshal(map[string]any{
		"jsonrpc": "2.0",
		"id":      1,
		"method":  "eth_call",
		"params":  []any{map[string]string{"to": v.contract, "data": data}, "latest"},
	})
	if err != nil {
		return nil, err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, v.rpcURL, bytes.NewReader(payload))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := v.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("read Sepolia staking pool: %w", err)
	}
	defer res.Body.Close()
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return nil, fmt.Errorf("Sepolia RPC returned HTTP %d", res.StatusCode)
	}

	var response struct {
		Result string `json:"result"`
		Error  *struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&response); err != nil {
		return nil, fmt.Errorf("decode Sepolia RPC response: %w", err)
	}
	if response.Error != nil {
		return nil, fmt.Errorf("Sepolia RPC error: %s", response.Error.Message)
	}
	raw := strings.TrimPrefix(response.Result, "0x")
	decoded, err := hex.DecodeString(raw)
	if err != nil || len(decoded) < 32 {
		return nil, errors.New("Sepolia pool contract returned an invalid response")
	}
	return decoded, nil
}

func callData(signature string, words ...[32]byte) string {
	data := append([]byte{}, Keccak256([]byte(signature))[:4]...)
	for _, word := range words {
		data = append(data, word[:]...)
	}
	return "0x" + hex.EncodeToString(data)
}

func validAddress(address string) bool {
	if len(address) != 42 || !strings.HasPrefix(address, "0x") {
		return false
	}
	_, err := hex.DecodeString(address[2:])
	return err == nil
}
