// Package wallet links a quiz player to the Ethereum wallet that paid into the
// presentation's pool, and builds the signed result the contract pays out from.
//
// Why this exists: the contract only knows wallet addresses, while the quiz
// knows player names and secret tokens. A player proves both halves at once:
//   - the player token proves "I am this quiz player";
//   - a signed message proves "I own this wallet";
//   - the chain proves "this wallet paid into this presentation's pool".
//
// The package uses only the standard library plus the sepolia digest helpers.
// Everything that touches the database, the chain or a private key is behind
// a small interface, so it is tested with fakes.
package wallet

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"math/big"
	"strings"
	"time"

	"github.com/ifenna-pascal/interactive-presentation/internal/chain/sepolia"
)

// Errors this package returns. The HTTP layer maps each to a status code.
var (
	ErrInvalidWallet   = errors.New("not a valid wallet address")
	ErrInvalidPlayer   = errors.New("player id or token is invalid")
	ErrBadSignature    = errors.New("signature does not prove ownership of this wallet")
	ErrNotJoined       = errors.New("this wallet has not paid into the presentation's pool")
	ErrWalletTaken     = errors.New("this wallet is already linked to another player")
	ErrWalletLinked    = errors.New("this player is already linked to a different wallet")
	ErrNoWallet        = errors.New("no wallet is linked to this player")
	ErrNoPool          = errors.New("this presentation has no staking pool")
	ErrNotFinished     = errors.New("the presentation has not finished")
	ErrSettlementOff   = errors.New("settlement signing is not configured on this server")
	ErrSignatureFormat = errors.New("signature must be 65 bytes of hex")
)

// MissingWalletsError means a paid player never linked a wallet, so their
// prize cannot be sent. Signing a result without them would give their share
// to other winners, so the settlement is refused instead.
type MissingWalletsError struct{ Names []string }

func (e MissingWalletsError) Error() string {
	return "these winners have not linked a wallet: " + strings.Join(e.Names, ", ")
}

// Standing is one paid leaderboard entry (rank 1 to 3 with a score above 0).
type Standing struct {
	PlayerID string
	Name     string
	Score    int32
}

// PoolInfo is what settlement needs to know about a presentation.
type PoolInfo struct {
	Staked   bool // the presentation was created with a staking pool
	Finished bool // the host has finished the quiz
}

// Repo stores the player-to-wallet links.
type Repo interface {
	// Link saves the link. It returns ErrWalletTaken if another player of the
	// same presentation already uses the wallet, and ErrWalletLinked if this
	// player is already linked to a different wallet. Linking the same wallet
	// twice is not an error.
	Link(ctx context.Context, presentationID, playerID, wallet string) error
	// Get returns the player's wallet, or ErrNoWallet.
	Get(ctx context.Context, presentationID, playerID string) (string, error)
	// ByPlayer returns playerID -> wallet for the whole presentation.
	ByPlayer(ctx context.Context, presentationID string) (map[string]string, error)
}

// Source reads quiz data.
type Source interface {
	// PlayerSecretHash returns the stored hash of the player's token, or ErrInvalidPlayer.
	PlayerSecretHash(ctx context.Context, presentationID, playerID string) (string, error)
	// OwnedPool checks that userID owns the presentation and reports its pool state.
	// Ownership failures are returned as the app's usual not-found / forbidden errors.
	OwnedPool(ctx context.Context, userID, presentationID string) (PoolInfo, error)
	// PaidStandings returns the players who share the prize, best rank first.
	PaidStandings(ctx context.Context, presentationID string) ([]Standing, error)
}

// Chain reads the pool contract.
type Chain interface {
	HasJoined(ctx context.Context, presentationID, wallet string) (bool, error)
}

// Signer signs a 32-byte digest and returns r||s||v (65 bytes, v = 27 or 28).
type Signer interface {
	SignDigest(digest []byte) ([]byte, error)
}

// Recoverer returns the lowercase 0x address that signed hash.
// signature is r||s||v (65 bytes, v = 27 or 28).
type Recoverer func(hash, signature []byte) (string, error)

// Config holds the settings the service needs.
type Config struct {
	ChainID  uint64
	Contract string        // the QuizPoolManager address
	Validity time.Duration // how long a signed result stays valid
	// SecretMatches compares a player token with its stored hash in constant time.
	SecretMatches func(secret, hash string) bool
	// Now is the clock; nil means time.Now.
	Now func() time.Time
}

// Service is the wallet use case.
type Service struct {
	repo    Repo
	src     Source
	chain   Chain
	signer  Signer // nil disables settlement
	recover Recoverer
	cfg     Config
}

// New builds the service. signer may be nil, which turns Settlement off.
func New(repo Repo, src Source, chain Chain, signer Signer, recover Recoverer, cfg Config) *Service {
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	if cfg.Validity <= 0 {
		cfg.Validity = 24 * time.Hour
	}
	return &Service{repo: repo, src: src, chain: chain, signer: signer, recover: recover, cfg: cfg}
}

// LinkMessage is the exact text the player's wallet signs. The web app builds
// the same string, so change both together.
func LinkMessage(presentationID, playerID string) string {
	return "LivePoll wallet link\n" +
		"Presentation: " + presentationID + "\n" +
		"Player: " + playerID + "\n" +
		"Signing proves you own this wallet. It costs nothing and moves no funds."
}

// BindInput is a request to link a wallet to a player.
type BindInput struct {
	PresentationID string
	PlayerID       string
	PlayerToken    string
	Wallet         string
	Signature      string // 0x-prefixed hex, 65 bytes
}

// BindWallet links the wallet to the player and returns the wallet (lowercase).
// Checks run cheapest first, and the chain is asked last.
func (s *Service) BindWallet(ctx context.Context, in BindInput) (string, error) {
	wallet, err := sepolia.NormalizeAddress(in.Wallet)
	if err != nil {
		return "", ErrInvalidWallet
	}

	// 1. Who is the player? The token must match the hash saved at registration.
	storedHash, err := s.src.PlayerSecretHash(ctx, in.PresentationID, in.PlayerID)
	if err != nil {
		return "", err
	}
	if !s.cfg.SecretMatches(in.PlayerToken, storedHash) {
		return "", ErrInvalidPlayer
	}

	// 2. Does the signer own the wallet? Recover the signer from the signed message.
	signature, err := decodeSignature(in.Signature)
	if err != nil {
		return "", err
	}
	signer, err := s.recover(sepolia.PersonalMessageHash(LinkMessage(in.PresentationID, in.PlayerID)), signature)
	if err != nil || signer != wallet {
		return "", ErrBadSignature
	}

	// 3. Did that wallet really pay into this presentation's pool?
	joined, err := s.chain.HasJoined(ctx, in.PresentationID, wallet)
	if err != nil {
		return "", err
	}
	if !joined {
		return "", ErrNotJoined
	}

	if err := s.repo.Link(ctx, in.PresentationID, in.PlayerID, wallet); err != nil {
		return "", err
	}
	return wallet, nil
}

// WalletOf returns the player's linked wallet, or ErrNoWallet.
func (s *Service) WalletOf(ctx context.Context, presentationID, playerID string) (string, error) {
	return s.repo.Get(ctx, presentationID, playerID)
}

// Settlement is the signed result the host sends to the contract's settlePool.
// Numbers are decimal strings so JavaScript never loses precision.
type Settlement struct {
	PoolID    string   `json:"pool_id"`   // bytes32, 0x-prefixed
	Winners   []string `json:"winners"`   // wallets, best rank first
	Scores    []string `json:"scores"`    // same order as winners
	Deadline  uint64   `json:"deadline"`  // unix seconds
	Signature string   `json:"signature"` // 0x-prefixed, 65 bytes
	Contract  string   `json:"contract"`
	ChainID   uint64   `json:"chain_id"`
}

// Settlement builds and signs the result of a finished presentation.
// An empty winners list is valid: the contract then cancels the pool and
// refunds everyone, which is what should happen when nobody scored.
func (s *Service) Settlement(ctx context.Context, userID, presentationID string) (Settlement, error) {
	if s.signer == nil {
		return Settlement{}, ErrSettlementOff
	}
	info, err := s.src.OwnedPool(ctx, userID, presentationID)
	if err != nil {
		return Settlement{}, err
	}
	if !info.Staked {
		return Settlement{}, ErrNoPool
	}
	if !info.Finished {
		return Settlement{}, ErrNotFinished
	}

	standings, err := s.src.PaidStandings(ctx, presentationID)
	if err != nil {
		return Settlement{}, err
	}
	wallets, err := s.repo.ByPlayer(ctx, presentationID)
	if err != nil {
		return Settlement{}, err
	}

	winners := make([]string, 0, len(standings))
	scores := make([]*big.Int, 0, len(standings))
	var missing []string
	for _, st := range standings {
		w, ok := wallets[st.PlayerID]
		if !ok {
			missing = append(missing, st.Name)
			continue
		}
		winners = append(winners, w)
		scores = append(scores, big.NewInt(int64(st.Score)))
	}
	if len(missing) > 0 {
		return Settlement{}, MissingWalletsError{Names: missing}
	}

	req := sepolia.SettlementRequest{
		PoolID:   sepolia.PoolID(presentationID),
		Winners:  winners,
		Scores:   scores,
		Deadline: uint64(s.cfg.Now().Add(s.cfg.Validity).Unix()),
	}
	digest, err := sepolia.SettlementDigest(s.cfg.ChainID, s.cfg.Contract, req)
	if err != nil {
		return Settlement{}, fmt.Errorf("build settlement digest: %w", err)
	}
	signature, err := s.signer.SignDigest(digest)
	if err != nil {
		return Settlement{}, fmt.Errorf("sign settlement: %w", err)
	}

	scoreStrings := make([]string, len(scores))
	for i, sc := range scores {
		scoreStrings[i] = sc.String()
	}
	return Settlement{
		PoolID:    "0x" + hex.EncodeToString(req.PoolID[:]),
		Winners:   winners,
		Scores:    scoreStrings,
		Deadline:  req.Deadline,
		Signature: "0x" + hex.EncodeToString(signature),
		Contract:  s.cfg.Contract,
		ChainID:   s.cfg.ChainID,
	}, nil
}

// decodeSignature parses a 0x-hex signature of exactly 65 bytes and accepts
// both v = 27/28 and v = 0/1, because wallets differ.
func decodeSignature(value string) ([]byte, error) {
	raw, err := hex.DecodeString(strings.TrimPrefix(strings.TrimSpace(value), "0x"))
	if err != nil || len(raw) != 65 {
		return nil, ErrSignatureFormat
	}
	if raw[64] < 27 {
		raw[64] += 27
	}
	return raw, nil
}
