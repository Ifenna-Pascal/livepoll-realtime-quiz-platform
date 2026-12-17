# QuizPoolManager Contract Development Steps

## 1. `IQuizPoolManager.sol` (Interface)
- Defines the public interface of the main contract
- Includes function signatures for all external functions
- Used to generate the ABI for the Go API and React app

Functions to include:
- `createPool(bytes32 poolId, address token, uint256 entryFee, uint256 maxPlayers)`
- `joinPool(bytes32 poolId)`
- `startPool(bytes32 poolId)`
- `settlePool(bytes32 poolId, SettlementRequest calldata request, bytes calldata signature)`
- `claimPrize(bytes32 poolId)`
- `cancelPool(bytes32 poolId)`
- `claimRefund(bytes32 poolId)`
- Getter functions for pool parameters and state

## 2. `QuizPoolManager.sol` (Implementation)
Implements the pool management logic as defined in the interface.

State variables:
- `mapping(bytes32 => Pool) private pools`: stores pool structs by their poolId
- `uint256 public platformFeeBps`: platform fee percentage in basis points
- `uint256 public maxHostFeeBps`: maximum host fee percentage 
- `uint256 public minPlayerCount`: minimum players for pool to start
- `address public resolver`: trusted results signer
- `address public treasury`: platform fee recipient

Functions:

### `createPool`
- Called by host to create a new pool
- Checks pool doesn't already exist
- Validates parameters (entry fee > 0, max players within limit)
- Creates a new `Pool` struct and saves to `pools` mapping
- Emits `PoolCreated` event

### `joinPool`
- Called by player to join a pool
- Checks pool is in `Open` state and player limit not reached
- Transfers `entryFee` of `token` from caller to contract
- If player limit reached, moves pool to `Filled` state
- Emits `PlayerJoined` event

### `startPool`
- Called by host to start a filled pool
- Checks caller is pool host and pool is `Filled`
- Moves pool to `Live` state
- Emits `PoolStarted` event

### `settlePool`
- Called by anyone to settle a completed pool
- Checks pool is `Live`
- Verifies `settleRequest` is signed by `resolver`
- Calculates payouts based on `settleRequest` and pool parameters
- Transfers prizes to winners
- Moves pool to `Settled` state
- Emits `PoolSettled` event

### `claimPrize`
- Called by winner to claim their prize
- Checks caller is a winner and prize not already claimed
- Transfers token to winner

### `cancelPool`
- Called by host to cancel an open or filled pool
- Checks caller is host and pool not `Live` or `Settled`
- Moves pool to `Cancelled` state
- Emits `PoolCancelled` event

### `claimRefund`
- Called by player to reclaim their stake from a cancelled pool
- Checks pool is `Cancelled` and caller joined the pool
- Transfers `entryFee` back to caller
- Emits `RefundClaimed` event

Getter functions:
- `getPoolDetails(bytes32 poolId)`: returns core pool parameters
- `getPoolState(bytes32 poolId)`: returns current `PoolState` 
- `getPlayerCount(bytes32 poolId)`: returns number of joined players
- `hasJoined(bytes32 poolId, address player)`: whether an address paid the entry fee
- `isPaidOut(bytes32 poolId, address player)`: whether a player claimed their prize/refund

## 3. `SettlementLib.sol` (Library)