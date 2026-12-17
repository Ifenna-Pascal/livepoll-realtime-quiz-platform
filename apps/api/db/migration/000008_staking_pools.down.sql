ALTER TABLE presentations
    DROP CONSTRAINT presentations_stake_pool_config_check,
    DROP COLUMN stakeWei,
    DROP COLUMN poolMaxPlayers;
