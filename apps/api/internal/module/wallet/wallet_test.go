package wallet

import (
	"bytes"
	"context"
	"encoding/hex"
	"errors"
	"math/big"
	"strings"
	"testing"
	"time"

	"github.com/ifenna-pascal/interactive-presentation/internal/chain/sepolia"
)

const (
	presID   = "7c9e6679-7425-40de-944b-e07fc1f90ae7"
	player1  = "11111111-1111-1111-1111-111111111111"
	player2  = "22222222-2222-2222-2222-222222222222"
	wallet1  = "0x70997970c51812dc3a010c7d01b50e0d17dc79c8"
	wallet2  = "0x3c44cdddb6a900fa2b585dd299e03d12fa4293bc"
	contract = "0x5FbDB2315678afecb367f032d93F642f64180aa3"
)

// ---- fakes ----------------------------------------------------------------

type fakeRepo struct {
	links     map[string]string // playerID -> wallet
	linkErr   error
	linkCalls int
}

func (r *fakeRepo) Link(_ context.Context, _, playerID, wallet string) error {
	r.linkCalls++
	if r.linkErr != nil {
		return r.linkErr
	}
	r.links[playerID] = wallet
	return nil
}

func (r *fakeRepo) Get(_ context.Context, _, playerID string) (string, error) {
	if w, ok := r.links[playerID]; ok {
		return w, nil
	}
	return "", ErrNoWallet
}

func (r *fakeRepo) ByPlayer(context.Context, string) (map[string]string, error) { return r.links, nil }

type fakeSource struct {
	hash      string
	hashErr   error
	pool      PoolInfo
	poolErr   error
	standings []Standing
}

func (s fakeSource) PlayerSecretHash(context.Context, string, string) (string, error) {
	return s.hash, s.hashErr
}
func (s fakeSource) OwnedPool(context.Context, string, string) (PoolInfo, error) {
	return s.pool, s.poolErr
}
func (s fakeSource) PaidStandings(context.Context, string) ([]Standing, error) {
	return s.standings, nil
}

type fakeChain struct {
	joined bool
	err    error
	asked  string
}

func (c *fakeChain) HasJoined(_ context.Context, _, wallet string) (bool, error) {
	c.asked = wallet
	return c.joined, c.err
}

type fakeSigner struct{ digest []byte }

func (s *fakeSigner) SignDigest(d []byte) ([]byte, error) {
	s.digest = d
	sig := make([]byte, 65)
	sig[0], sig[64] = 0xAB, 27
	return sig, nil
}

// recoverAs pretends the signature was made by `addr`.
func recoverAs(addr string) Recoverer {
	return func(_, _ []byte) (string, error) { return addr, nil }
}

func goodSig() string { return "0x" + strings.Repeat("11", 64) + "1b" }

func newService(repo *fakeRepo, src fakeSource, chain *fakeChain, signer Signer, rec Recoverer) *Service {
	return New(repo, src, chain, signer, rec, Config{
		ChainID:       11155111,
		Contract:      contract,
		Validity:      time.Hour,
		SecretMatches: func(secret, hash string) bool { return "hash:"+secret == hash },
		Now:           func() time.Time { return time.Unix(1_800_000_000, 0) },
	})
}

func bind(wallet, token, sig string) BindInput {
	return BindInput{PresentationID: presID, PlayerID: player1, PlayerToken: token, Wallet: wallet, Signature: sig}
}

// ---- BindWallet -------------------------------------------------------------

func TestBindWalletLinksAfterAllThreeProofs(t *testing.T) {
	repo := &fakeRepo{links: map[string]string{}}
	chain := &fakeChain{joined: true}
	svc := newService(repo, fakeSource{hash: "hash:tok"}, chain, nil, recoverAs(wallet1))

	// A checksummed (mixed-case) address is accepted and stored lowercase.
	got, err := svc.BindWallet(context.Background(), bind("0x70997970C51812dc3A010C7d01b50e0d17dc79C8", "tok", goodSig()))
	if err != nil || got != wallet1 {
		t.Fatalf("got %q, %v", got, err)
	}
	if repo.links[player1] != wallet1 {
		t.Fatalf("link not saved: %v", repo.links)
	}
	if chain.asked != wallet1 {
		t.Fatalf("chain asked about %q", chain.asked)
	}
}

func TestBindWalletRejections(t *testing.T) {
	tests := []struct {
		name  string
		src   fakeSource
		chain *fakeChain
		rec   Recoverer
		in    BindInput
		repo  *fakeRepo
		want  error
	}{
		{"bad address", fakeSource{hash: "hash:tok"}, &fakeChain{joined: true}, recoverAs(wallet1),
			bind("0x1234", "tok", goodSig()), &fakeRepo{links: map[string]string{}}, ErrInvalidWallet},
		{"wrong token", fakeSource{hash: "hash:tok"}, &fakeChain{joined: true}, recoverAs(wallet1),
			bind(wallet1, "nope", goodSig()), &fakeRepo{links: map[string]string{}}, ErrInvalidPlayer},
		{"unknown player", fakeSource{hashErr: ErrInvalidPlayer}, &fakeChain{joined: true}, recoverAs(wallet1),
			bind(wallet1, "tok", goodSig()), &fakeRepo{links: map[string]string{}}, ErrInvalidPlayer},
		{"signature from a different wallet", fakeSource{hash: "hash:tok"}, &fakeChain{joined: true}, recoverAs(wallet2),
			bind(wallet1, "tok", goodSig()), &fakeRepo{links: map[string]string{}}, ErrBadSignature},
		{"unrecoverable signature", fakeSource{hash: "hash:tok"}, &fakeChain{joined: true},
			func(_, _ []byte) (string, error) { return "", errors.New("bad") },
			bind(wallet1, "tok", goodSig()), &fakeRepo{links: map[string]string{}}, ErrBadSignature},
		{"signature too short", fakeSource{hash: "hash:tok"}, &fakeChain{joined: true}, recoverAs(wallet1),
			bind(wallet1, "tok", "0x1234"), &fakeRepo{links: map[string]string{}}, ErrSignatureFormat},
		{"wallet never paid", fakeSource{hash: "hash:tok"}, &fakeChain{joined: false}, recoverAs(wallet1),
			bind(wallet1, "tok", goodSig()), &fakeRepo{links: map[string]string{}}, ErrNotJoined},
		{"wallet used by another player", fakeSource{hash: "hash:tok"}, &fakeChain{joined: true}, recoverAs(wallet1),
			bind(wallet1, "tok", goodSig()), &fakeRepo{links: map[string]string{}, linkErr: ErrWalletTaken}, ErrWalletTaken},
		{"player already has another wallet", fakeSource{hash: "hash:tok"}, &fakeChain{joined: true}, recoverAs(wallet1),
			bind(wallet1, "tok", goodSig()), &fakeRepo{links: map[string]string{}, linkErr: ErrWalletLinked}, ErrWalletLinked},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := newService(tt.repo, tt.src, tt.chain, nil, tt.rec)
			_, err := svc.BindWallet(context.Background(), tt.in)
			if !errors.Is(err, tt.want) {
				t.Fatalf("err = %v, want %v", err, tt.want)
			}
			if len(tt.repo.links) != 0 {
				t.Fatalf("nothing may be saved on failure: %v", tt.repo.links)
			}
		})
	}
}

func TestBindWalletDoesNotAskTheChainBeforeLocalChecksPass(t *testing.T) {
	chain := &fakeChain{joined: true}
	svc := newService(&fakeRepo{links: map[string]string{}}, fakeSource{hash: "hash:tok"}, chain, nil, recoverAs(wallet2))
	_, _ = svc.BindWallet(context.Background(), bind(wallet1, "tok", goodSig()))
	if chain.asked != "" {
		t.Fatal("a bad signature must not cost an RPC call")
	}
}

func TestBindWalletAcceptsV0And1Signatures(t *testing.T) {
	var seen byte
	rec := func(_, sig []byte) (string, error) { seen = sig[64]; return wallet1, nil }
	svc := newService(&fakeRepo{links: map[string]string{}}, fakeSource{hash: "hash:tok"}, &fakeChain{joined: true}, nil, rec)
	if _, err := svc.BindWallet(context.Background(), bind(wallet1, "tok", "0x"+strings.Repeat("11", 64)+"01")); err != nil {
		t.Fatal(err)
	}
	if seen != 28 {
		t.Fatalf("v should be normalised to 28, got %d", seen)
	}
}

func TestSignedMessageIsTheOneTheWebAppBuilds(t *testing.T) {
	want := "LivePoll wallet link\nPresentation: p\nPlayer: q\nSigning proves you own this wallet. It costs nothing and moves no funds."
	if got := LinkMessage("p", "q"); got != want {
		t.Fatalf("message changed:\n%q\nweb app must match:\n%q", got, want)
	}
}

// ---- Settlement -------------------------------------------------------------

func finishedPool() PoolInfo { return PoolInfo{Staked: true, Finished: true} }

func TestSettlementBuildsAndSignsTheResult(t *testing.T) {
	repo := &fakeRepo{links: map[string]string{player1: wallet1, player2: wallet2}}
	src := fakeSource{pool: finishedPool(), standings: []Standing{
		{PlayerID: player1, Name: "Ada", Score: 3},
		{PlayerID: player2, Name: "Tunde", Score: 1},
	}}
	signer := &fakeSigner{}
	svc := newService(repo, src, &fakeChain{}, signer, nil)

	got, err := svc.Settlement(context.Background(), "owner", presID)
	if err != nil {
		t.Fatal(err)
	}

	wantPool := sepolia.PoolID(presID)
	if got.PoolID != "0x"+hex.EncodeToString(wantPool[:]) {
		t.Fatalf("pool id = %s", got.PoolID)
	}
	if strings.Join(got.Winners, ",") != wallet1+","+wallet2 || strings.Join(got.Scores, ",") != "3,1" {
		t.Fatalf("winners/scores = %v %v", got.Winners, got.Scores)
	}
	if got.Deadline != 1_800_000_000+3600 || got.ChainID != 11155111 || got.Contract != contract {
		t.Fatalf("metadata = %+v", got)
	}
	if !strings.HasPrefix(got.Signature, "0xab") || len(got.Signature) != 2+130 {
		t.Fatalf("signature = %s", got.Signature)
	}

	// What got signed is exactly the digest the contract recomputes.
	want, err := sepolia.SettlementDigest(11155111, contract, sepolia.SettlementRequest{
		PoolID: wantPool, Winners: []string{wallet1, wallet2},
		Scores: []*big.Int{big.NewInt(3), big.NewInt(1)}, Deadline: got.Deadline,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(signer.digest, want) {
		t.Fatalf("signed digest %x, contract expects %x", signer.digest, want)
	}
}

func TestSettlementWithNobodyScoredSignsAnEmptyResult(t *testing.T) {
	svc := newService(&fakeRepo{links: map[string]string{}}, fakeSource{pool: finishedPool()}, &fakeChain{}, &fakeSigner{}, nil)
	got, err := svc.Settlement(context.Background(), "owner", presID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Winners == nil || got.Scores == nil || len(got.Winners) != 0 || len(got.Scores) != 0 {
		t.Fatalf("empty result must be empty arrays, not null: %+v", got)
	}
	if got.Signature == "" {
		t.Fatal("an empty result still needs a signature")
	}
}

func TestSettlementRefusesWhenAWinnerHasNoWallet(t *testing.T) {
	repo := &fakeRepo{links: map[string]string{player1: wallet1}}
	src := fakeSource{pool: finishedPool(), standings: []Standing{
		{PlayerID: player1, Name: "Ada", Score: 3},
		{PlayerID: player2, Name: "Tunde", Score: 1},
	}}
	svc := newService(repo, src, &fakeChain{}, &fakeSigner{}, nil)
	_, err := svc.Settlement(context.Background(), "owner", presID)
	var missing MissingWalletsError
	if !errors.As(err, &missing) || len(missing.Names) != 1 || missing.Names[0] != "Tunde" {
		t.Fatalf("err = %v", err)
	}
}

func TestSettlementPreconditions(t *testing.T) {
	notOwner := errors.New("forbidden")
	tests := []struct {
		name   string
		src    fakeSource
		signer Signer
		want   error
	}{
		{"signing not configured", fakeSource{pool: finishedPool()}, nil, ErrSettlementOff},
		{"not the owner", fakeSource{poolErr: notOwner}, &fakeSigner{}, notOwner},
		{"no staking pool", fakeSource{pool: PoolInfo{Finished: true}}, &fakeSigner{}, ErrNoPool},
		{"not finished", fakeSource{pool: PoolInfo{Staked: true}}, &fakeSigner{}, ErrNotFinished},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := newService(&fakeRepo{links: map[string]string{}}, tt.src, &fakeChain{}, tt.signer, nil)
			if _, err := svc.Settlement(context.Background(), "u", presID); !errors.Is(err, tt.want) {
				t.Fatalf("err = %v, want %v", err, tt.want)
			}
		})
	}
}
