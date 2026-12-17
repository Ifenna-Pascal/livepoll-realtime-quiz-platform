// SPDX-License-Identifier: MIT
pragma solidity ^0.8.24;

import {SettlementRequest} from "./ISettlementLib.sol";

interface IQuizPoolManager {
    // ------------------------------------------------------------------
    // Events
    // ------------------------------------------------------------------

    /// @notice Emitted when a host creates a new pool.
    /// @dev Indexed fields let the Go API / web app filter logs by pool or host.
    event PoolCreated(bytes32 indexed poolId, address indexed owner, uint256 entryFee, uint256 maxPlayers);

    /// @notice Emitted when a player joins a pool and pays the entry fee.
    event PlayerJoined(bytes32 indexed poolId, address indexed player, uint256 playerCount);

    /// @notice Emitted when the host starts a full pool.
    event PoolStarted(bytes32 indexed poolId);

    /// @notice Emitted when a pool is settled. Prizes are recorded here and paid out by claimPrize.
    event PoolSettled(bytes32 indexed poolId, uint256 totalPrizes, uint256 platformFee);

    /// @notice Emitted when a winner withdraws their prize.
    event PrizeClaimed(bytes32 indexed poolId, address indexed player, uint256 amount);

    /// @notice Emitted when a pool is cancelled (by the host before it starts, or by a signed
    ///         "nobody scored" result).
    event PoolCancelled(bytes32 indexed poolId);

    /// @notice Emitted when a player takes their entry fee back from a cancelled pool.
    event RefundClaimed(bytes32 indexed poolId, address indexed player, uint256 amount);

    /// @notice Emitted when collected platform fees are sent to the treasury.
    event FeesWithdrawn(address indexed treasury, uint256 amount);

    // ------------------------------------------------------------------
    // Errors
    // ------------------------------------------------------------------

    error InvalidPoolId();
    error PoolAlreadyExists();
    error InvalidEntryFee();
    error InvalidMaxPlayers();
    error PoolNotOpen();
    error AlreadyJoined();
    error HostCannotJoin();
    error WrongPayment();
    error NotPoolOwner();
    error PoolNotFunded();
    error PoolNotStarted();
    error PoolMismatch();
    error RequestExpired();
    error InvalidSignature();
    error InvalidWinners();
    error InvalidPayout();
    error WinnerNotInPool();
    error DuplicateWinner();
    error PoolNotSettled();
    error NothingToClaim();
    error PoolNotCancellable();
    error PoolNotCancelled();
    error NotAContributor();
    error AlreadyRefunded();
    error TransferFailed();
    error InvalidConfig();

    // ------------------------------------------------------------------
    // Functions
    // ------------------------------------------------------------------

    /// @notice Create a new pool that players can join by paying `entryFee` in ETH.
    /// @param poolId     Unique id for the pool (the API uses keccak256 of the presentation id).
    /// @param entryFee   Amount each player pays, in wei.
    /// @param maxPlayers Player cap; must be between 2 and the contract's maxPlayerCount.
    function createPool(bytes32 poolId, uint256 entryFee, uint256 maxPlayers) external;

    /// @notice Join an open pool. Send exactly the pool's entry fee as the transaction value.
    /// @param poolId The pool to join.
    function joinPool(bytes32 poolId) external payable;

    /// @notice Start a pool once every seat is taken. Only the host can call this.
    /// @param poolId The pool to start.
    function startPool(bytes32 poolId) external;

    /// @notice Settle a started pool using a result signed by the resolver.
    /// @dev Anyone can submit it; the signature is what proves it is genuine.
    ///      The pot (entry fees minus the platform fee) is shared between the winners in
    ///      proportion to their scores. Prizes are recorded, not sent. Each winner then
    ///      calls claimPrize. If the signed result has no winners, the pool is cancelled
    ///      instead and everyone can claim a refund.
    /// @param poolId    The pool to settle.
    /// @param request   The signed result (winners, scores, deadline).
    /// @param signature The resolver's EIP-712 signature over `request`.
    function settlePool(bytes32 poolId, SettlementRequest calldata request, bytes calldata signature) external;

    /// @notice Withdraw your prize from a settled pool.
    /// @param poolId The settled pool.
    function claimPrize(bytes32 poolId) external;

    /// @notice Cancel a pool that has not started yet. Only the host can call this.
    /// @param poolId The pool to cancel.
    function cancelPool(bytes32 poolId) external;

    /// @notice Take back your entry fee from a cancelled pool.
    /// @param poolId The cancelled pool.
    function claimRefund(bytes32 poolId) external;

    /// @notice Send all collected platform fees to the treasury.
    /// @dev Anyone can call it, because the money can only go to the treasury.
    function withdrawFees() external;

    /// @notice Read a pool. `state` is 0 (None) when the pool doesn't exist.
    function getPoolStatus(bytes32 poolId)
        external
        view
        returns (uint8 state, uint256 stakeWei, uint32 maxPlayers, uint32 playerCount, address owner);

    /// @notice Whether `player` has joined `poolId`.
    function hasJoined(bytes32 poolId, address player) external view returns (bool);

    /// @notice Prize `player` can still claim from `poolId`.
    function prizeOf(bytes32 poolId, address player) external view returns (uint256);

    /// @notice Whether `player` already took their refund from `poolId`.
    function hasRefunded(bytes32 poolId, address player) external view returns (bool);
}
