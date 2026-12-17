// Package walletapp connects the wallet use case to the real world: Postgres,
// the quiz store, the leaderboard and the Sepolia contract.
//
// Keeping this wiring out of package wallet lets that package stay free of
// third-party imports, so its rules are tested with plain fakes.
package walletapp

import (
	"context"
	"database/sql"
	"errors"

	"github.com/google/uuid"
	"github.com/ifenna-pascal/interactive-presentation/internal/constant/model"
	"github.com/ifenna-pascal/interactive-presentation/internal/module/vote"
	"github.com/ifenna-pascal/interactive-presentation/internal/module/wallet"
	db "github.com/ifenna-pascal/interactive-presentation/internal/storage/persistence"
	"github.com/lib/pq"
)

const (
	uniqueViolation     = "23505"
	foreignKeyViolation = "23503"
	primaryKeyName      = "player_wallets_pkey"
)

// Repo stores player-to-wallet links in the player_wallets table.
type Repo struct{ DB *sql.DB }

var _ wallet.Repo = Repo{}

// Link saves the link, or returns the reason it cannot be saved.
func (r Repo) Link(ctx context.Context, presentationID, playerID, address string) error {
	var existing string
	err := r.DB.QueryRowContext(ctx, `SELECT walletAddress FROM player_wallets WHERE playerID = $1`, playerID).Scan(&existing)
	switch {
	case err == nil:
		if existing == address {
			return nil // linking the same wallet twice is fine
		}
		return wallet.ErrWalletLinked
	case !errors.Is(err, sql.ErrNoRows):
		return err
	}

	_, err = r.DB.ExecContext(ctx,
		`INSERT INTO player_wallets (playerID, presentationID, walletAddress) VALUES ($1, $2, $3)`,
		playerID, presentationID, address)
	var pqErr *pq.Error
	if errors.As(err, &pqErr) {
		switch {
		case pqErr.Code == uniqueViolation && pqErr.Constraint == primaryKeyName:
			// Two requests raced for the same player; the second one loses
			// unless it carried the same wallet.
			return r.Link(ctx, presentationID, playerID, address)
		case pqErr.Code == uniqueViolation:
			return wallet.ErrWalletTaken
		case pqErr.Code == foreignKeyViolation:
			return wallet.ErrInvalidPlayer
		}
	}
	return err
}

// Get returns the player's wallet, or wallet.ErrNoWallet.
func (r Repo) Get(ctx context.Context, presentationID, playerID string) (string, error) {
	var address string
	err := r.DB.QueryRowContext(ctx,
		`SELECT walletAddress FROM player_wallets WHERE presentationID = $1 AND playerID = $2`,
		presentationID, playerID).Scan(&address)
	if errors.Is(err, sql.ErrNoRows) {
		return "", wallet.ErrNoWallet
	}
	return address, err
}

// ByPlayer returns playerID -> wallet for a whole presentation.
func (r Repo) ByPlayer(ctx context.Context, presentationID string) (map[string]string, error) {
	rows, err := r.DB.QueryContext(ctx,
		`SELECT playerID, walletAddress FROM player_wallets WHERE presentationID = $1`, presentationID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	links := map[string]string{}
	for rows.Next() {
		var playerID, address string
		if err := rows.Scan(&playerID, &address); err != nil {
			return nil, err
		}
		links[playerID] = address
	}
	return links, rows.Err()
}

// Lookup adapts Repo to sepolia.WalletLookup, so every vote can be checked
// against the wallet the player linked. It returns "" when none is linked.
func (r Repo) Lookup(ctx context.Context, presentationID, playerID uuid.UUID) (string, error) {
	address, err := r.Get(ctx, presentationID.String(), playerID.String())
	if errors.Is(err, wallet.ErrNoWallet) {
		return "", nil
	}
	return address, err
}

// Leaderboard is the part of the vote use case that settlement needs.
type Leaderboard interface {
	GetLeaderboard(ctx context.Context, presentationID uuid.UUID) (model.LeaderboardResponse, error)
}

// Source reads quiz data from the store and the leaderboard.
type Source struct {
	Store       db.Store
	Leaderboard Leaderboard
}

var _ wallet.Source = Source{}

// PlayerSecretHash returns the stored hash of the player's token.
func (s Source) PlayerSecretHash(ctx context.Context, presentationID, playerID string) (string, error) {
	pres, err := uuid.Parse(presentationID)
	if err != nil {
		return "", wallet.ErrInvalidPlayer
	}
	player, err := uuid.Parse(playerID)
	if err != nil {
		return "", wallet.ErrInvalidPlayer
	}
	row, err := s.Store.GetPlayerInPresentation(ctx, db.GetPlayerInPresentationParams{PlayerID: player, PresentationID: pres})
	if errors.Is(err, sql.ErrNoRows) {
		return "", wallet.ErrInvalidPlayer
	}
	if err != nil {
		return "", err
	}
	return row.Secrethash.String, nil
}

// OwnedPool checks ownership and reports whether the pool exists and the quiz is over.
func (s Source) OwnedPool(ctx context.Context, userID, presentationID string) (wallet.PoolInfo, error) {
	user, err := uuid.Parse(userID)
	if err != nil {
		return wallet.PoolInfo{}, model.ErrForbidden
	}
	pres, err := uuid.Parse(presentationID)
	if err != nil {
		return wallet.PoolInfo{}, model.ErrNotFound
	}
	owned, err := s.Store.GetOwnedPresentation(ctx, user, pres)
	if err != nil {
		return wallet.PoolInfo{}, err
	}
	return wallet.PoolInfo{Staked: owned.Stakewei.Valid, Finished: owned.Hasfinished}, nil
}

// PaidStandings returns the players who share the prize, using the same
// ranking rules as the leaderboard the players see.
func (s Source) PaidStandings(ctx context.Context, presentationID string) ([]wallet.Standing, error) {
	pres, err := uuid.Parse(presentationID)
	if err != nil {
		return nil, model.ErrNotFound
	}
	board, err := s.Leaderboard.GetLeaderboard(ctx, pres)
	if err != nil {
		return nil, err
	}
	paid := vote.PaidEntries(board.Entries)
	standings := make([]wallet.Standing, len(paid))
	for i, e := range paid {
		standings[i] = wallet.Standing{PlayerID: e.PlayerID, Name: e.PlayerName, Score: e.Score}
	}
	return standings, nil
}
