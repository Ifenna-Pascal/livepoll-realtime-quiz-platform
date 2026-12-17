// SPDX-License-Identifier: MIT
pragma solidity ^0.8.24;

/// @notice Lifecycle of a quiz pool.
/// @dev `None` must stay at index 0: a pool that has never been created reads back
///      from storage as all zeros, so `state == None` is how we detect "does not exist".
///      The numbers are also read by the API and web app (1 = Open ... 5 = Cancelled),
///      so don't reorder them.
enum PoolState {
    None,
    Open,
    Funded,
    Started,
    Completed,
    Cancelled
}

/// @notice On-chain record of a single pool.
/// @dev Fields are ordered so the struct packs into 2 storage slots:
///      slot 0: owner (20 bytes) + stakeAmount (12 bytes)
///      slot 1: maxPlayers (4) + playerCount (4) + state (1)
struct Pool {
    address owner;        // host who created the pool
    uint96 stakeAmount;   // entry fee each player pays, in wei
    uint32 maxPlayers;    // player cap for this pool
    uint32 playerCount;   // players who have joined so far (0 at creation)
    PoolState state;      // current lifecycle state
}
