// SPDX-License-Identifier: MIT
pragma solidity ^0.8.24;

import {ReentrancyGuard} from "@openzeppelin/contracts/utils/ReentrancyGuard.sol";
import {ECDSA} from "@openzeppelin/contracts/utils/cryptography/ECDSA.sol";
import {EIP712} from "@openzeppelin/contracts/utils/cryptography/EIP712.sol";
import {IQuizPoolManager} from "./IQuizPoolManager.sol";
import {Pool, PoolState} from "./IPoolLib.sol";
import {SettlementRequest} from "./ISettlementLib.sol";

/// @title QuizPoolManager
/// @notice Holds quiz entry fees in ETH and pays prizes out of them.
///         Lifecycle: createPool -> joinPool (xN) -> startPool -> settlePool -> claimPrize (xN).
///         A pool that has not started can instead be cancelled and refunded.
contract QuizPoolManager is IQuizPoolManager, ReentrancyGuard, EIP712 {
    /// @dev Smallest pool that makes sense for a competition.
    uint256 public constant MIN_PLAYERS = 2;

    /// @dev Fees are in basis points: 10_000 bps = 100%.
    uint256 private constant BPS_DENOMINATOR = 10_000;

    /// @dev Shape of the message the resolver signs (EIP-712). Must match SettlementRequest exactly.
    bytes32 private constant SETTLEMENT_TYPEHASH =
        keccak256("SettlementRequest(bytes32 poolId,address[] winners,uint256[] scores,uint256 deadline)");

    mapping(bytes32 => Pool) private pools;

    /// @dev poolId => player => has this wallet already joined that pool?
    mapping(bytes32 => mapping(address => bool)) private joined;

    /// @dev poolId => winner => prize still waiting to be claimed (0 after claiming).
    mapping(bytes32 => mapping(address => uint256)) private prizes;

    /// @dev poolId => wallet => already counted as a winner in this pool's settlement?
    ///      Needed because a prize can round down to 0, so `prizes` alone can't spot repeats.
    mapping(bytes32 => mapping(address => bool)) private listed;

    /// @dev poolId => player => has this wallet already taken its refund?
    mapping(bytes32 => mapping(address => bool)) private refunded;

    /// @notice Platform fees from settled pools (in wei), waiting for the treasury.
    uint256 public treasuryFees;

    uint256 public platformFeeBps;
    uint256 public maxHostFeeBps;
    uint256 public maxPlayerCount;
    address public resolver;
    address public treasury;

    /// @dev Constructor params are prefixed with `_`. When they shared the state variables'
    ///      names, `maxPlayerCount = maxPlayerCount` assigned the param to itself and left
    ///      the state variable at 0, which made every createPool call revert.
    constructor(
        uint256 _platformFeeBps,
        uint256 _maxHostFeeBps,
        uint256 _maxPlayerCount,
        address _resolver,
        address _treasury
    ) EIP712("QuizPoolManager", "1") {
        // A fee above 100% would make settlePool underflow, and a zero resolver would let
        // anyone "sign" results (a bad signature recovers to address(0)). Fail at deploy time.
        if (
            _platformFeeBps > BPS_DENOMINATOR || _maxHostFeeBps > BPS_DENOMINATOR || _resolver == address(0)
                || _treasury == address(0)
        ) revert InvalidConfig();

        platformFeeBps = _platformFeeBps;
        maxHostFeeBps = _maxHostFeeBps;
        maxPlayerCount = _maxPlayerCount;
        resolver = _resolver;
        treasury = _treasury;
    }

    // ==================================================================
    // createPool
    // ==================================================================

    /// @inheritdoc IQuizPoolManager
    function createPool(bytes32 poolId, uint256 entryFee, uint256 maxPlayers) external {
        // A zero id is what an unset bytes32 looks like off-chain, so reject it to avoid mix-ups.
        if (poolId == bytes32(0)) revert InvalidPoolId();

        // Mappings return a zeroed struct for unknown keys, so a pool exists when its
        // state is anything other than None. (A struct can't be used as a boolean.)
        if (pools[poolId].state != PoolState.None) revert PoolAlreadyExists();

        // The entry fee must be non-zero and fit in the uint96 struct field
        // (max is about 7.9e10 ETH, far above any real amount).
        if (entryFee == 0 || entryFee > type(uint96).max) revert InvalidEntryFee();

        // At least 2 players to compete, and no more than the platform-wide cap.
        // The uint32 bound keeps the cast below safe even if maxPlayerCount is set very high.
        if (maxPlayers < MIN_PLAYERS || maxPlayers > maxPlayerCount || maxPlayers > type(uint32).max) {
            revert InvalidMaxPlayers();
        }

        // Save the pool. The caller becomes the host; it starts Open with no players.
        pools[poolId] = Pool({
            owner: msg.sender,
            stakeAmount: uint96(entryFee),
            maxPlayers: uint32(maxPlayers),
            playerCount: 0,
            state: PoolState.Open
        });

        emit PoolCreated(poolId, msg.sender, entryFee, maxPlayers);
    }

    // ==================================================================
    // joinPool
    // ==================================================================

    /// @inheritdoc IQuizPoolManager
    /// @dev The entry fee arrives with the call (`msg.value`), so there is no token transfer
    ///      to do and nothing external to call: all state is final when the function ends.
    function joinPool(bytes32 poolId) external payable {
        // Load the pool once; every check and update below uses this reference.
        Pool storage pool = pools[poolId];

        // --- Checks ---

        // Open means: it exists (state is not None) and it is still accepting players.
        // This one check also rejects a zero or unknown id and pools that are full
        // (Funded), started, completed or cancelled. A full pool is always marked Funded
        // below, so a separate "playerCount < maxPlayers" check would never fire.
        if (pool.state != PoolState.Open) revert PoolNotOpen();

        // Hosts run the quiz, so they can't also be players.
        if (msg.sender == pool.owner) revert HostCannotJoin();

        // One entry per wallet per pool.
        if (joined[poolId][msg.sender]) revert AlreadyJoined();

        // Exactly the entry fee: too little breaks the prize pool, too much would be stuck
        // in the contract with no way to get it back.
        if (msg.value != pool.stakeAmount) revert WrongPayment();

        // --- Effects ---

        joined[poolId][msg.sender] = true;

        // Cache the new count in memory: we use it twice below and it saves a storage read.
        uint32 newCount = pool.playerCount + 1;
        pool.playerCount = newCount;

        // The last seat just got taken, so close the pool and mark it ready to start.
        if (newCount == pool.maxPlayers) {
            pool.state = PoolState.Funded;
        }

        emit PlayerJoined(poolId, msg.sender, newCount);
    }

    // ==================================================================
    // startPool
    // ==================================================================

    /// @inheritdoc IQuizPoolManager
    function startPool(bytes32 poolId) external {
        Pool storage pool = pools[poolId];

        // --- Checks ---

        // Only the host can start their own pool. For an unknown pool id, owner is address(0),
        // which no caller can match, so this also rejects pools that don't exist.
        if (msg.sender != pool.owner) revert NotPoolOwner();

        // Funded means every seat is taken and nothing has happened yet. This rejects pools
        // that are still Open, already Started, Completed or Cancelled.
        if (pool.state != PoolState.Funded) revert PoolNotFunded();

        // --- Effects ---

        // No ETH moves here. From now on nobody can join, and the pool waits for settlePool.
        pool.state = PoolState.Started;

        emit PoolStarted(poolId);
    }

    // ==================================================================
    // settlePool
    // ==================================================================

    /// @inheritdoc IQuizPoolManager
    /// @dev No ETH leaves the contract here. Prizes are written to `prizes` and winners pull
    ///      them with claimPrize, so one winner who can't receive ETH can't block the rest.
    function settlePool(bytes32 poolId, SettlementRequest calldata request, bytes calldata signature)
        external
        nonReentrant
    {
        Pool storage pool = pools[poolId];

        // --- Checks ---

        // Only a started pool can be settled. This also blocks settling twice (the state
        // becomes Completed or Cancelled below) and unknown pools (state None).
        if (pool.state != PoolState.Started) revert PoolNotStarted();

        // The signed result must be about this pool, so a result for pool A can't pay out pool B.
        if (request.poolId != poolId) revert PoolMismatch();

        // A signed result stops working after its deadline.
        if (block.timestamp > request.deadline) revert RequestExpired();

        // Verify the resolver signed exactly this request (see _verifySignature).
        _verifySignature(request, signature);

        // One score per winner.
        if (request.winners.length != request.scores.length) revert InvalidWinners();

        // Nobody scored: cancel the pool so every player can take their entry fee back.
        // No platform fee is charged on a game that paid nothing out.
        if (request.winners.length == 0) {
            pool.state = PoolState.Cancelled;
            emit PoolCancelled(poolId);
            return;
        }

        // --- Money math ---

        // Everyone paid the same entry fee, so the pot is fee x players.
        uint256 pot = uint256(pool.stakeAmount) * pool.playerCount;
        uint256 platformFee = (pot * platformFeeBps) / BPS_DENOMINATOR;
        uint256 distributable = pot - platformFee;

        // --- Share the pot between the winners by score (see _recordPrizes) ---
        // The shares are computed from `distributable`, so they can never add up to more
        // than the pot holds after the platform fee.

        uint256 totalPrizes = _recordPrizes(poolId, request, distributable);

        // --- Effects ---

        // Close the pool so it can never be settled again.
        pool.state = PoolState.Completed;

        // Whatever the winners didn't take (rounding dust or an unawarded share) goes to the
        // platform, so no ETH is left stuck in the contract with no owner.
        platformFee += distributable - totalPrizes;
        treasuryFees += platformFee;

        emit PoolSettled(poolId, totalPrizes, platformFee);
    }

    /// @dev Reverts unless `signature` is the resolver's EIP-712 signature over `request`.
    ///      `_hashTypedDataV4` mixes in this contract's address and the chain id, so a signature
    ///      can't be replayed on another contract or network. Arrays are hashed as keccak256 of
    ///      their packed 32-byte elements, as EIP-712 requires.
    function _verifySignature(SettlementRequest calldata request, bytes calldata signature) private view {
        bytes32 digest = _hashTypedDataV4(
            keccak256(
                abi.encode(
                    SETTLEMENT_TYPEHASH,
                    request.poolId,
                    keccak256(abi.encodePacked(request.winners)),
                    keccak256(abi.encodePacked(request.scores)),
                    request.deadline
                )
            )
        );

        // tryRecover returns address(0) on a malformed signature instead of reverting with a
        // generic error. The constructor guarantees resolver is never address(0).
        (address signer,,) = ECDSA.tryRecover(digest, signature);
        if (signer != resolver) revert InvalidSignature();
    }

    /// @dev Splits `distributable` between the winners and returns the total handed out.
    ///      Same rule as SplitPrize in the API:
    ///        - each winner gets distributable x score / total score, rounded down;
    ///        - rounding leftovers go to the leader, but only when exactly one winner has the
    ///          top score. With a tie for first, leftovers are not paid to anyone, so tied
    ///          players always receive equal amounts (the leftovers go to the platform).
    function _recordPrizes(bytes32 poolId, SettlementRequest calldata request, uint256 distributable)
        private
        returns (uint256 paid)
    {
        // Pass 1: validate every winner and gather what we need for the maths.
        (uint256 totalScore, uint256 topScore, uint256 topCount) = _validateWinners(poolId, request);

        // Pass 2: pay each winner their share of the pot.
        uint256 leaderIndex;
        for (uint256 i; i < request.winners.length; ++i) {
            uint256 score = request.scores[i];
            uint256 prize = (distributable * score) / totalScore;
            prizes[poolId][request.winners[i]] = prize;
            paid += prize;

            // Remember who holds the top score; only used if that is exactly one winner.
            if (score == topScore) leaderIndex = i;
        }

        // A single clear leader also gets whatever rounding left behind.
        if (topCount == 1) {
            uint256 leftover = distributable - paid;
            prizes[poolId][request.winners[leaderIndex]] += leftover;
            paid += leftover;
        }
    }

    /// @dev Checks every winner and returns the sum of scores, the top score, and how many
    ///      winners share the top score.
    function _validateWinners(bytes32 poolId, SettlementRequest calldata request)
        private
        returns (uint256 totalScore, uint256 topScore, uint256 topCount)
    {
        for (uint256 i; i < request.winners.length; ++i) {
            address winner = request.winners[i];
            uint256 score = request.scores[i];

            // Only players who scored are paid. A zero score would also make the maths pointless.
            if (score == 0) revert InvalidPayout();

            // You can't win a pool you didn't join.
            if (!joined[poolId][winner]) revert WinnerNotInPool();

            // Seeing the same wallet twice would count its score twice.
            if (listed[poolId][winner]) revert DuplicateWinner();
            listed[poolId][winner] = true;

            totalScore += score;
            if (score > topScore) {
                topScore = score;
                topCount = 1;
            } else if (score == topScore) {
                topCount++;
            }
        }
    }

    // ==================================================================
    // claimPrize
    // ==================================================================

    /// @inheritdoc IQuizPoolManager
    function claimPrize(bytes32 poolId) external nonReentrant {
        // Prizes only exist once the pool has been settled.
        if (pools[poolId].state != PoolState.Completed) revert PoolNotSettled();

        // Zero means: not a winner, or already claimed.
        uint256 amount = prizes[poolId][msg.sender];
        if (amount == 0) revert NothingToClaim();

        // Zero the prize BEFORE sending, so a re-entering call finds nothing left to take.
        prizes[poolId][msg.sender] = 0;

        _sendEth(msg.sender, amount);

        emit PrizeClaimed(poolId, msg.sender, amount);
    }

    // ==================================================================
    // cancelPool
    // ==================================================================

    /// @inheritdoc IQuizPoolManager
    /// @dev Only Open or Funded pools can be cancelled, as in the spec. A Started pool must
    ///      be settled (a signed "nobody scored" result also cancels it). Cancelling does not
    ///      move ETH; players pull refunds with claimRefund.
    function cancelPool(bytes32 poolId) external {
        Pool storage pool = pools[poolId];

        // Only the host can cancel. Unknown pools have owner address(0), so they fail here too.
        if (msg.sender != pool.owner) revert NotPoolOwner();

        // Not Started (play has begun), not Completed (already paid out), not already Cancelled.
        if (pool.state != PoolState.Open && pool.state != PoolState.Funded) revert PoolNotCancellable();

        pool.state = PoolState.Cancelled;

        emit PoolCancelled(poolId);
    }

    // ==================================================================
    // claimRefund
    // ==================================================================

    /// @inheritdoc IQuizPoolManager
    function claimRefund(bytes32 poolId) external nonReentrant {
        Pool storage pool = pools[poolId];

        // Refunds exist only for cancelled pools.
        if (pool.state != PoolState.Cancelled) revert PoolNotCancelled();

        // Only wallets that actually paid in can get money back.
        if (!joined[poolId][msg.sender]) revert NotAContributor();

        // Once per wallet.
        if (refunded[poolId][msg.sender]) revert AlreadyRefunded();

        // Mark as refunded BEFORE sending, so a re-entering call is rejected above.
        refunded[poolId][msg.sender] = true;

        uint256 amount = pool.stakeAmount;
        _sendEth(msg.sender, amount);

        emit RefundClaimed(poolId, msg.sender, amount);
    }

    // ==================================================================
    // withdrawFees
    // ==================================================================

    /// @inheritdoc IQuizPoolManager
    function withdrawFees() external nonReentrant {
        uint256 amount = treasuryFees;
        if (amount == 0) revert NothingToClaim();

        // Zero the balance before sending. The money can only go to `treasury`, so letting
        // anyone trigger this is harmless.
        treasuryFees = 0;
        _sendEth(treasury, amount);

        emit FeesWithdrawn(treasury, amount);
    }

    /// @dev Sends ETH and reverts if the receiver refuses it. Uses `call` (not `transfer`)
    ///      so wallets that need more than 2300 gas, such as smart-contract wallets, can receive.
    function _sendEth(address to, uint256 amount) private {
        (bool ok,) = to.call{value: amount}("");
        if (!ok) revert TransferFailed();
    }

    // ==================================================================
    // Views
    // ==================================================================

    /// @inheritdoc IQuizPoolManager
    /// @dev Same name and return shape as the older TriviaPoolEscrow, so the API's
    ///      "is the pool started?" check keeps working unchanged.
    function getPoolStatus(bytes32 poolId)
        external
        view
        returns (uint8 state, uint256 stakeWei, uint32 maxPlayers, uint32 playerCount, address owner)
    {
        Pool storage pool = pools[poolId];
        return (uint8(pool.state), pool.stakeAmount, pool.maxPlayers, pool.playerCount, pool.owner);
    }

    /// @inheritdoc IQuizPoolManager
    function hasJoined(bytes32 poolId, address player) external view returns (bool) {
        return joined[poolId][player];
    }

    /// @inheritdoc IQuizPoolManager
    function prizeOf(bytes32 poolId, address player) external view returns (uint256) {
        return prizes[poolId][player];
    }

    /// @inheritdoc IQuizPoolManager
    function hasRefunded(bytes32 poolId, address player) external view returns (bool) {
        return refunded[poolId][player];
    }
}
