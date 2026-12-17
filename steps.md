# QuizPoolManager Contract Development Steps

## 1. Interfaces
### `IQuizPoolManager.sol`
- Defines the public interface of the main contract
- Includes function signatures for all external functions
- Used to generate the ABI for the Go API and React app

### `IPoolLib.sol`
- Defines the `Pool` struct and `PoolState` enum
- Declares getter functions for `Pool` fields

### `ISettlementLib.sol`
- Defines the `SettlementRequest` struct
- Declares the `calcPayouts` function

## 2. Libraries
### `PoolLib.sol`
- Implements the `Pool` struct and `PoolState` enum
- Defines getter functions for `Pool` fields
- Inherits from `IPoolLib`

### `SettlementLib.sol`
- Implements the payout calculation logic
- Defines the `calcPayouts` function
- Inherits from `ISettlementLib`

## 3. Main Contracts
### `QuizPoolManager.sol`
- Implements the pool management logic as defined in `IQuizPoolManager`
- Uses `PoolLib` for `Pool` struct and `PoolState` enum
- Calls `SettlementLib.calcPayouts` for payout calculation

### `QuizPoolFactory.sol` (Optional)
- A factory contract to deploy new instances of `QuizPoolManager`
- Allows creating pools with different configurations (entry fee, max players, host fee, etc.)
- Keeps a registry of deployed pool contracts

## 4. Token Contracts (For Testing)
### `MockUSDC.sol`
- A mintable ERC20 contract that mimics USDC
- Used for local testing and development
- Preprocessed out of production builds

### `MockToken.sol`
- A more generic mintable ERC20 contract
- Can be used to test pools with different token configurations

## 5. Deploy Scripts
### `script/Deploy.s.sol`
- Deploys `QuizPoolManager` with appropriate constructor parameters
- Grants ownership to a multisig wallet
- Sets initial config (resolver address, treasury address, fee percentages)

### `script/DeployTest.s.sol`
- Deploys the contract and sets up a test pool locally
- Useful for frontend testing

## 6. Foundry Tests
`test/unit/`:
- Core functionality: creating pools, joining, starting, settling, cancelling
- Edge cases: invalid parameters, unauthorized calls, duplicate actions
- Libraries: payout calculation

`test/fork/`:
- Interactions with real ERC20 tokens on a forked testnet

`test/invariant/`:
- Properties that should always hold true:
  - Pool balance == sum of unclaimed prizes and refundable stakes
  - Players can't join the same pool twice
  - Host can't take more than the configured max fee percentage
  - Settled pools can't be reused
- Invariant tests call `joinPool`, `startPool`, `settlePool`, `cancelPool`, `claimPrize`, `claimRefund` in random sequences

## Additional Considerations
- Use `SafeERC20` for all token transfers
- Use `EnumerableSet` to track player addresses
- Consider using `Ownable` or `AccessControl` from OpenZeppelin for permissioned functions
- Inherit `ReentrancyGuard` to prevent reentrancy attacks
- Use `ECDSA.recover` to verify `resolver` signatures on `SettlementRequest`s