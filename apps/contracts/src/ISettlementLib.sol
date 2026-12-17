// SPDX-License-Identifier: MIT
pragma solidity ^0.8.24;

/// @notice The "result note" the resolver (referee) signs when a pool's quiz is over.
/// @dev The signature covers every field, so none of them can be changed after signing.
///      The resolver sends scores, not money amounts: the contract works out each prize itself
///      (same rule as SplitPrize in the API: prizes are proportional to score).
///      An empty `winners` list means "nobody scored": the pool is cancelled and every
///      player can take their entry fee back.
struct SettlementRequest {
    bytes32 poolId;          // pool this result belongs to
    address[] winners;       // paid players only: ranked 1st to 3rd with a score above 0
    uint256[] scores;        // each winner's final score, same order as `winners`
    uint256 deadline;        // unix time after which this signed result is no longer accepted
}
