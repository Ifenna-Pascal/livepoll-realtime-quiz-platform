ALTER TABLE presentations
    ADD COLUMN stakeWei TEXT,
    ADD COLUMN poolMaxPlayers INTEGER,
    ADD CONSTRAINT presentations_stake_pool_config_check CHECK (
        (stakeWei IS NULL AND poolMaxPlayers IS NULL)
        OR (
            stakeWei ~ '^[1-9][0-9]{0,76}$'
            AND poolMaxPlayers BETWEEN 2 AND 100
        )
    );
