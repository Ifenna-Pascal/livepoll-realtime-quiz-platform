-- Links a quiz player to the Ethereum wallet they paid their stake from.
-- A player proves the link by signing a message with the wallet, and the
-- backend checks on-chain that the wallet really joined the pool (see
-- internal/module/wallet). The prize is paid to this wallet.
CREATE TABLE player_wallets (
    playerID UUID PRIMARY KEY REFERENCES players(id) ON DELETE CASCADE,
    presentationID UUID NOT NULL REFERENCES presentations(id) ON DELETE CASCADE,
    -- Lowercase 0x-prefixed address, so equality checks are simple.
    walletAddress TEXT NOT NULL CHECK (walletAddress ~ '^0x[0-9a-f]{40}$'),
    createdAt TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    -- One wallet is one seat in a pool, so two players cannot share it.
    UNIQUE (presentationID, walletAddress)
);
