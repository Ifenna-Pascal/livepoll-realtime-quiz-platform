// SPDX-License-Identifier: MIT
pragma solidity ^0.8.24;

import {QuizPoolManager} from "../src/QuizPoolManager.sol";

/// @dev Minimal slice of Foundry's cheatcodes (no forge-std install needed).
interface Vm {
    function startBroadcast() external;
    function stopBroadcast() external;
    function envAddress(string calldata name) external returns (address);
    function envOr(string calldata name, uint256 defaultValue) external returns (uint256);
}

/// @notice Deploys QuizPoolManager.
///
/// Required environment variables:
///   RESOLVER_ADDRESS  the address of the key the API signs results with (NOT the deployer key)
///   TREASURY_ADDRESS  where platform fees are sent
/// Optional:
///   PLATFORM_FEE_BPS  default 500 (5%)
///   MAX_HOST_FEE_BPS  default 1000 (10%, reserved for later)
///   MAX_PLAYER_COUNT  default 100 (the app's limit)
///
/// Run (the deployer key goes on your own command line, never into a file in the repo):
///   forge script script/Deploy.s.sol --rpc-url $SEPOLIA_RPC_URL --private-key $DEPLOYER_PRIVATE_KEY --broadcast
contract Deploy {
    Vm private constant vm = Vm(address(uint160(uint256(keccak256("hevm cheat code")))));

    function run() external returns (QuizPoolManager manager) {
        address resolver = vm.envAddress("RESOLVER_ADDRESS");
        address treasury = vm.envAddress("TREASURY_ADDRESS");
        uint256 platformFeeBps = vm.envOr("PLATFORM_FEE_BPS", uint256(500));
        uint256 maxHostFeeBps = vm.envOr("MAX_HOST_FEE_BPS", uint256(1000));
        uint256 maxPlayerCount = vm.envOr("MAX_PLAYER_COUNT", uint256(100));

        vm.startBroadcast();
        manager = new QuizPoolManager(platformFeeBps, maxHostFeeBps, maxPlayerCount, resolver, treasury);
        vm.stopBroadcast();
    }
}
