// SPDX-License-Identifier: MIT
pragma solidity ^0.8.24;

contract TriviaPoolEscrow {
    enum PoolState {
        None,
        Open,
        Funded,
        Started,
        Completed,
        Cancelled
    }

    struct Pool {
        address owner;
        uint96 stakeWei;
        uint32 maxPlayers;
        uint32 playerCount;
        PoolState state;
    }

    mapping(bytes32 => Pool) private pools;
    mapping(bytes32 => mapping(bytes32 => address)) private wallets;
    mapping(bytes32 => address[]) private poolWallets;
    mapping(bytes32 => mapping(address => bool)) private contributors;
    mapping(bytes32 => mapping(address => bool)) private refundsClaimed;

    event PoolCreated(bytes32 indexed poolId, address indexed owner, uint256 stakeWei, uint32 maxPlayers);
    event Contribution(bytes32 indexed poolId, bytes32 indexed playerId, address indexed wallet, uint256 amount);
    event PoolStarted(bytes32 indexed poolId);
    event PoolSettled(bytes32 indexed poolId);
    event PoolCancelled(bytes32 indexed poolId);
    event RefundClaimed(bytes32 indexed poolId, address indexed wallet, uint256 amount);

    function createPool(bytes32 poolId, uint96 stakeWei, uint32 maxPlayers) external {
        require(poolId != bytes32(0), "invalid pool id");
        require(pools[poolId].state == PoolState.None, "pool exists");
        require(stakeWei > 0, "stake is zero");
        require(maxPlayers >= 2 && maxPlayers <= 100, "invalid player limit");

        pools[poolId] = Pool({
            owner: msg.sender,
            stakeWei: stakeWei,
            maxPlayers: maxPlayers,
            playerCount: 0,
            state: PoolState.Open
        });
        emit PoolCreated(poolId, msg.sender, stakeWei, maxPlayers);
    }

    function joinPool(bytes32 poolId, bytes32 playerId) external payable {
        Pool storage pool = pools[poolId];
        require(pool.state == PoolState.Open, "pool is not open");
        require(playerId != bytes32(0), "invalid player id");
        require(wallets[poolId][playerId] == address(0), "player already joined");
        require(!contributors[poolId][msg.sender], "wallet already contributed");
        require(msg.value == pool.stakeWei, "incorrect stake");

        wallets[poolId][playerId] = msg.sender;
        poolWallets[poolId].push(msg.sender);
        contributors[poolId][msg.sender] = true;
        pool.playerCount += 1;
        if (pool.playerCount == pool.maxPlayers) {
            pool.state = PoolState.Funded;
        }
        emit Contribution(poolId, playerId, msg.sender, msg.value);
    }

    function startPool(bytes32 poolId) external {
        Pool storage pool = pools[poolId];
        require(msg.sender == pool.owner, "only pool owner");
        require(pool.state == PoolState.Funded, "pool is not full");
        pool.state = PoolState.Started;
        emit PoolStarted(poolId);
    }

    function settlePool(bytes32 poolId, address[] calldata recipients, uint256[] calldata payouts) external {
        Pool storage pool = pools[poolId];
        require(msg.sender == pool.owner, "only pool owner");
        require(pool.state == PoolState.Started, "pool is not started");
        require(recipients.length > 0 && recipients.length == payouts.length, "invalid payouts");

        uint256 total;
        for (uint256 i; i < recipients.length; ++i) {
            require(contributors[poolId][recipients[i]], "winner not in pool");
            total += payouts[i];
        }
        require(total == uint256(pool.stakeWei) * pool.maxPlayers, "payouts must use the full pool");

        pool.state = PoolState.Completed;
        for (uint256 i; i < recipients.length; ++i) {
            if (payouts[i] == 0) continue;
            (bool sent, ) = payable(recipients[i]).call{value: payouts[i]}("");
            require(sent, "payout failed");
        }
        emit PoolSettled(poolId);
    }

    function cancelPool(bytes32 poolId) external {
        Pool storage pool = pools[poolId];
        require(msg.sender == pool.owner, "only pool owner");
        require(
            pool.state == PoolState.Open || pool.state == PoolState.Funded || pool.state == PoolState.Started,
            "pool cannot be cancelled"
        );
        pool.state = PoolState.Cancelled;
        emit PoolCancelled(poolId);
    }

    function claimRefund(bytes32 poolId) external {
        Pool storage pool = pools[poolId];
        require(pool.state == PoolState.Cancelled, "pool is not cancelled");
        require(contributors[poolId][msg.sender], "only contributor");
        require(!refundsClaimed[poolId][msg.sender], "refund already claimed");

        refundsClaimed[poolId][msg.sender] = true;
        (bool sent, ) = payable(msg.sender).call{value: pool.stakeWei}("");
        require(sent, "refund failed");
        emit RefundClaimed(poolId, msg.sender, pool.stakeWei);
    }

    function getPoolStatus(bytes32 poolId)
        external
        view
        returns (uint8 state, uint256 stakeWei, uint32 maxPlayers, uint32 playerCount, address owner)
    {
        Pool storage pool = pools[poolId];
        return (uint8(pool.state), pool.stakeWei, pool.maxPlayers, pool.playerCount, pool.owner);
    }

    function getPlayerWallet(bytes32 poolId, bytes32 playerId) external view returns (address) {
        return wallets[poolId][playerId];
    }

    function getPoolWallets(bytes32 poolId) external view returns (address[] memory) {
        return poolWallets[poolId];
    }
}
