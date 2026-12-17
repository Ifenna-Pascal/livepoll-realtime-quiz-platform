// SPDX-License-Identifier: MIT
pragma solidity ^0.8.24;

import {QuizPoolManager} from "../src/QuizPoolManager.sol";
import {IQuizPoolManager as I} from "../src/IQuizPoolManager.sol";
import {SettlementRequest} from "../src/ISettlementLib.sol";

/// @dev Minimal slice of Foundry's cheatcodes, so the tests need no forge-std install.
interface Vm {
    function expectRevert(bytes4) external;
    function expectRevert() external;
    function prank(address) external;
    function deal(address, uint256) external;
    function sign(uint256, bytes32) external returns (uint8, bytes32, bytes32);
    function addr(uint256) external returns (address);
    function warp(uint256) external;
    function expectEmit(bool, bool, bool, bool) external;
}

/// @dev A winner that tries to claim twice from inside the payout (re-entrancy attack).
contract Reentrant {
    QuizPoolManager public m;
    bytes32 public pid;
    uint256 public attempts;
    bool public reentrySucceeded;

    constructor(QuizPoolManager _m, bytes32 _pid) {
        m = _m;
        pid = _pid;
    }

    function join() external payable {
        m.joinPool{value: msg.value}(pid);
    }

    function claim() external {
        m.claimPrize(pid);
    }

    function refund() external {
        m.claimRefund(pid);
    }

    receive() external payable {
        attempts++;
        if (attempts == 1) {
            try m.claimPrize(pid) {
                reentrySucceeded = true;
            } catch {}
            try m.claimRefund(pid) {
                reentrySucceeded = true;
            } catch {}
        }
    }
}

/// @dev A winner whose wallet rejects incoming ETH.
contract Refuser {
    function join(QuizPoolManager m, bytes32 pid) external payable {
        m.joinPool{value: msg.value}(pid);
    }

    function claim(QuizPoolManager m, bytes32 pid) external {
        m.claimPrize(pid);
    }

    receive() external payable {
        revert("no thanks");
    }
}

contract QuizPoolManagerTest {
    Vm constant vm = Vm(address(uint160(uint256(keccak256("hevm cheat code")))));

    QuizPoolManager m;
    uint256 constant RK = 0xBEEF; // the resolver's private key (test only)
    address host = address(0xA0);
    address a = address(0xA1);
    address b = address(0xA2);
    address c = address(0xA3);
    address outsider = address(0xF0);
    address treasury = address(0x77);
    bytes32 constant P = "p1";
    uint256 constant FEE = 1 ether;

    event PoolCreated(bytes32 indexed poolId, address indexed owner, uint256 entryFee, uint256 maxPlayers);
    event PlayerJoined(bytes32 indexed poolId, address indexed player, uint256 playerCount);
    event PoolStarted(bytes32 indexed poolId);

    receive() external payable {}

    function setUp() public {
        // 5% platform fee, max 100 players, like the app's limits.
        m = new QuizPoolManager(500, 1000, 100, vm.addr(RK), treasury);
        vm.prank(host);
        m.createPool(P, FEE, 3);
        address[5] memory ps = [a, b, c, outsider, host];
        for (uint256 i; i < 5; i++) {
            vm.deal(ps[i], 10 ether);
        }
    }

    // ---------------------------------------------------------------- helpers

    function join(address who) internal {
        vm.prank(who);
        m.joinPool{value: FEE}(P);
    }

    function fillStart() internal {
        join(a);
        join(b);
        join(c);
        vm.prank(host);
        m.startPool(P);
    }

    function state() internal view returns (uint8 s) {
        (s,,,,) = m.getPoolStatus(P);
    }

    function req(address[] memory w, uint256[] memory sc, uint256 dl) internal pure returns (SettlementRequest memory r) {
        r = SettlementRequest(P, w, sc, dl);
    }

    function sig(SettlementRequest memory r, uint256 key) internal returns (bytes memory) {
        bytes32 th = keccak256("SettlementRequest(bytes32 poolId,address[] winners,uint256[] scores,uint256 deadline)");
        bytes32 sh = keccak256(
            abi.encode(
                th, r.poolId, keccak256(abi.encodePacked(r.winners)), keccak256(abi.encodePacked(r.scores)), r.deadline
            )
        );
        bytes32 dom = keccak256(
            abi.encode(
                keccak256("EIP712Domain(string name,string version,uint256 chainId,address verifyingContract)"),
                keccak256("QuizPoolManager"),
                keccak256("1"),
                block.chainid,
                address(m)
            )
        );
        (uint8 v, bytes32 rr, bytes32 s) = vm.sign(key, keccak256(abi.encodePacked("\x19\x01", dom, sh)));
        return abi.encodePacked(rr, s, v);
    }

    function w2(address x, address y) internal pure returns (address[] memory w) {
        w = new address[](2);
        w[0] = x;
        w[1] = y;
    }

    function s2(uint256 x, uint256 y) internal pure returns (uint256[] memory w) {
        w = new uint256[](2);
        w[0] = x;
        w[1] = y;
    }

    // ------------------------------------------------------- constructor / create

    function test_ctorBad() public {
        vm.expectRevert(I.InvalidConfig.selector);
        new QuizPoolManager(10001, 0, 5, address(1), address(2));
        vm.expectRevert(I.InvalidConfig.selector);
        new QuizPoolManager(1, 0, 5, address(0), address(2));
        vm.expectRevert(I.InvalidConfig.selector);
        new QuizPoolManager(1, 0, 5, address(1), address(0));
    }

    function test_createStoresPool() public view {
        (uint8 s, uint256 stake, uint32 maxP, uint32 count, address owner) = m.getPoolStatus(P);
        require(s == 1 && stake == FEE && maxP == 3 && count == 0 && owner == host, "pool fields");
    }

    function test_createEmitsEvent() public {
        vm.expectEmit(true, true, false, true);
        emit PoolCreated("p2", host, 2 ether, 5);
        vm.prank(host);
        m.createPool("p2", 2 ether, 5);
    }

    function test_createRules() public {
        vm.expectRevert(I.InvalidPoolId.selector);
        m.createPool(bytes32(0), FEE, 3);
        vm.expectRevert(I.PoolAlreadyExists.selector);
        m.createPool(P, FEE, 3);
        vm.expectRevert(I.InvalidEntryFee.selector);
        m.createPool("x", 0, 3);
        vm.expectRevert(I.InvalidEntryFee.selector);
        m.createPool("x", uint256(type(uint96).max) + 1, 3);
        vm.expectRevert(I.InvalidMaxPlayers.selector);
        m.createPool("x", FEE, 1);
        vm.expectRevert(I.InvalidMaxPlayers.selector);
        m.createPool("x", FEE, 101);
        m.createPool("x", FEE, 100); // exactly at the cap is fine
    }

    // ------------------------------------------------------------------- joinPool

    function test_join() public {
        vm.expectEmit(true, true, false, true);
        emit PlayerJoined(P, a, 1);
        join(a);
        require(address(m).balance == FEE && a.balance == 9 ether, "money moved");
        (uint8 s,,, uint32 n,) = m.getPoolStatus(P);
        require(s == 1 && n == 1 && m.hasJoined(P, a) && !m.hasJoined(P, b), "state");
    }

    function test_lastJoinMarksFunded() public {
        join(a);
        join(b);
        require(state() == 1, "still open");
        join(c);
        require(state() == 2, "funded");
    }

    function test_joinRejections() public {
        join(a);
        vm.expectRevert(I.AlreadyJoined.selector);
        vm.prank(a);
        m.joinPool{value: FEE}(P);
        vm.expectRevert(I.HostCannotJoin.selector);
        vm.prank(host);
        m.joinPool{value: FEE}(P);
        vm.expectRevert(I.PoolNotOpen.selector);
        vm.prank(b);
        m.joinPool{value: FEE}("nope");
        vm.expectRevert(I.PoolNotOpen.selector);
        vm.prank(b);
        m.joinPool{value: FEE}(bytes32(0));
    }

    function test_joinWrongPayment() public {
        vm.expectRevert(I.WrongPayment.selector);
        vm.prank(a);
        m.joinPool{value: FEE - 1}(P);
        vm.expectRevert(I.WrongPayment.selector);
        vm.prank(a);
        m.joinPool{value: FEE + 1}(P);
        vm.expectRevert(I.WrongPayment.selector);
        vm.prank(a);
        m.joinPool(P);
        require(!m.hasJoined(P, a) && address(m).balance == 0, "nothing recorded");
    }

    function test_cannotJoinFullPool() public {
        join(a);
        join(b);
        join(c);
        vm.expectRevert(I.PoolNotOpen.selector);
        vm.prank(outsider);
        m.joinPool{value: FEE}(P);
    }

    function test_directEthRejected() public {
        (bool ok,) = address(m).call{value: 1 ether}("");
        require(!ok, "contract must not accept stray ETH");
    }

    // ------------------------------------------------------------------ startPool

    function test_start() public {
        join(a);
        join(b);
        join(c);
        vm.expectEmit(true, false, false, true);
        emit PoolStarted(P);
        vm.prank(host);
        m.startPool(P);
        require(state() == 3, "started");
        require(address(m).balance == 3 * FEE, "funds kept");
    }

    function test_startRules() public {
        join(a);
        vm.expectRevert(I.PoolNotFunded.selector);
        vm.prank(host);
        m.startPool(P);
        join(b);
        join(c);
        vm.expectRevert(I.NotPoolOwner.selector);
        vm.prank(a);
        m.startPool(P);
        vm.prank(host);
        m.startPool(P);
        vm.expectRevert(I.PoolNotFunded.selector);
        vm.prank(host);
        m.startPool(P);
        vm.expectRevert(I.NotPoolOwner.selector);
        vm.prank(host);
        m.startPool("nope");
    }

    function test_noJoinAfterStart() public {
        fillStart();
        vm.expectRevert(I.PoolNotOpen.selector);
        vm.prank(outsider);
        m.joinPool{value: FEE}(P);
    }

    // ----------------------------------------------------------------- settlePool

    // pot 3 ETH, fee 5% = 0.15 ETH, distributable 2.85 ETH.
    // Scores 3:1 -> a = 2.85*3/4 = 2.1375, b = 0.7125 (exact in wei, no leftover).
    function test_fullFlow() public {
        fillStart();
        SettlementRequest memory r = req(w2(a, b), s2(3, 1), block.timestamp + 1 hours);
        vm.prank(outsider); // anyone can submit a genuine result
        m.settlePool(P, r, sig(r, RK));

        require(state() == 4, "completed");
        require(m.prizeOf(P, a) == 2.1375 ether && m.prizeOf(P, b) == 0.7125 ether, "prizes");
        require(m.treasuryFees() == 0.15 ether, "fee");
        require(address(m).balance == 3 ether, "settle moves no ETH");

        uint256 aBefore = a.balance;
        vm.prank(a);
        m.claimPrize(P);
        vm.prank(b);
        m.claimPrize(P);
        require(a.balance == aBefore + 2.1375 ether, "a paid");
        require(m.prizeOf(P, a) == 0, "prize cleared");

        vm.expectRevert(I.NothingToClaim.selector);
        vm.prank(a);
        m.claimPrize(P);
        vm.expectRevert(I.NothingToClaim.selector);
        vm.prank(c); // played but didn't win
        m.claimPrize(P);

        uint256 tBefore = treasury.balance;
        vm.prank(outsider);
        m.withdrawFees();
        require(treasury.balance == tBefore + 0.15 ether, "treasury paid");
        require(address(m).balance == 0, "nothing left behind");
        vm.expectRevert(I.NothingToClaim.selector);
        m.withdrawFees();

        vm.expectRevert(I.PoolNotStarted.selector);
        m.settlePool(P, r, sig(r, RK)); // can't settle twice
    }

    // Scores 3:1 with a pot that doesn't divide evenly: the rounding leftover goes to the leader.
    function test_rounding_leaderGetsLeftover() public {
        // 3 players at 100 wei -> pot 300, fee 15, distributable 285 -> a 213 + 1 leftover = 214, b 71.
        QuizPoolManager m2 = new QuizPoolManager(500, 1000, 100, vm.addr(RK), treasury);
        vm.prank(host);
        m2.createPool(P, 100, 3);
        address[3] memory ps = [a, b, c];
        for (uint256 i; i < 3; i++) {
            vm.prank(ps[i]);
            m2.joinPool{value: 100}(P);
        }
        vm.prank(host);
        m2.startPool(P);
        // sign against m2's domain
        SettlementRequest memory r = req(w2(a, b), s2(3, 1), block.timestamp + 1);
        m = m2;
        m2.settlePool(P, r, sig(r, RK));
        require(m2.prizeOf(P, a) == 214 && m2.prizeOf(P, b) == 71 && m2.treasuryFees() == 15, "214/71/15");
    }

    // Tie for first: 142 each, the 1 wei left over is NOT given to either, it goes to the platform.
    function test_tie_leftoverToTreasury() public {
        QuizPoolManager m2 = new QuizPoolManager(500, 1000, 100, vm.addr(RK), treasury);
        vm.prank(host);
        m2.createPool(P, 100, 3);
        address[3] memory ps = [a, b, c];
        for (uint256 i; i < 3; i++) {
            vm.prank(ps[i]);
            m2.joinPool{value: 100}(P);
        }
        vm.prank(host);
        m2.startPool(P);
        SettlementRequest memory r = req(w2(a, b), s2(7, 7), block.timestamp + 1);
        m = m2;
        m2.settlePool(P, r, sig(r, RK));
        require(m2.prizeOf(P, a) == 142 && m2.prizeOf(P, b) == 142 && m2.treasuryFees() == 16, "142/142/16");
    }

    function test_threeWinnersProportional() public {
        fillStart();
        address[] memory w = new address[](3);
        w[0] = a;
        w[1] = b;
        w[2] = c;
        uint256[] memory sc = new uint256[](3);
        sc[0] = 3;
        sc[1] = 1;
        sc[2] = 1;
        SettlementRequest memory r = req(w, sc, block.timestamp + 1);
        m.settlePool(P, r, sig(r, RK));
        // distributable 2.85 ETH split 3:1:1
        require(m.prizeOf(P, a) == 1.71 ether && m.prizeOf(P, b) == 0.57 ether && m.prizeOf(P, c) == 0.57 ether, "3:1:1");
    }

    function test_singleWinnerTakesAll() public {
        fillStart();
        address[] memory w = new address[](1);
        w[0] = b;
        uint256[] memory sc = new uint256[](1);
        sc[0] = 9;
        SettlementRequest memory r = req(w, sc, block.timestamp + 1);
        m.settlePool(P, r, sig(r, RK));
        require(m.prizeOf(P, b) == 2.85 ether && m.treasuryFees() == 0.15 ether, "all to b");
    }

    function test_settleRejections() public {
        // not started yet
        join(a);
        SettlementRequest memory r0 = req(w2(a, b), s2(1, 1), block.timestamp + 1);
        bytes memory s0 = sig(r0, RK);
        vm.expectRevert(I.PoolNotStarted.selector);
        m.settlePool(P, r0, s0);
    }

    function test_badSignatures() public {
        fillStart();
        SettlementRequest memory r = req(w2(a, b), s2(1, 1), block.timestamp + 1);

        bytes memory wrongKey = sig(r, 0xBAD);
        vm.expectRevert(I.InvalidSignature.selector);
        m.settlePool(P, r, wrongKey);

        vm.expectRevert(I.InvalidSignature.selector);
        m.settlePool(P, r, hex"1234");

        bytes memory good = sig(r, RK);
        r.scores[0] = 250; // changed after signing
        vm.expectRevert(I.InvalidSignature.selector);
        m.settlePool(P, r, good);
    }

    function test_expired() public {
        fillStart();
        SettlementRequest memory r = req(w2(a, b), s2(1, 1), block.timestamp + 10);
        bytes memory s = sig(r, RK);
        vm.warp(block.timestamp + 11);
        vm.expectRevert(I.RequestExpired.selector);
        m.settlePool(P, r, s);
    }

    function test_wrongPoolId() public {
        fillStart();
        SettlementRequest memory r = req(w2(a, b), s2(1, 1), block.timestamp + 10);
        r.poolId = "other";
        bytes memory s = sig(r, RK);
        vm.expectRevert(I.PoolMismatch.selector);
        m.settlePool(P, r, s);
    }

    function test_winnerListRules() public {
        fillStart();
        SettlementRequest memory r;
        bytes memory s;

        r = req(w2(a, b), new uint256[](1), block.timestamp + 10); // length mismatch
        r.scores[0] = 1;
        s = sig(r, RK);
        vm.expectRevert(I.InvalidWinners.selector);
        m.settlePool(P, r, s);

        r = req(w2(a, b), s2(0, 5), block.timestamp + 10); // zero score
        s = sig(r, RK);
        vm.expectRevert(I.InvalidPayout.selector);
        m.settlePool(P, r, s);

        r = req(w2(a, outsider), s2(5, 5), block.timestamp + 10); // never joined
        s = sig(r, RK);
        vm.expectRevert(I.WinnerNotInPool.selector);
        m.settlePool(P, r, s);

        r = req(w2(a, a), s2(1, 1), block.timestamp + 10); // same wallet twice
        s = sig(r, RK);
        vm.expectRevert(I.DuplicateWinner.selector);
        m.settlePool(P, r, s);

        require(state() == 3, "failed settles change nothing");
        require(m.prizeOf(P, a) == 0, "no half-written prizes");
    }

    function test_claimBeforeSettle() public {
        fillStart();
        vm.expectRevert(I.PoolNotSettled.selector);
        vm.prank(a);
        m.claimPrize(P);
    }

    // Nobody scored: a signed empty result cancels the pool and everyone is refunded in full.
    function test_nobodyScored_refundsEveryone() public {
        fillStart();
        SettlementRequest memory r = req(new address[](0), new uint256[](0), block.timestamp + 1);
        m.settlePool(P, r, sig(r, RK));
        require(state() == 5, "cancelled");
        require(m.treasuryFees() == 0, "no fee on a game that paid nothing");

        address[3] memory ps = [a, b, c];
        for (uint256 i; i < 3; i++) {
            vm.prank(ps[i]);
            m.claimRefund(P);
            require(ps[i].balance == 10 ether, "made whole");
        }
        require(address(m).balance == 0, "empty");
    }

    function test_emptyResultStillNeedsSignature() public {
        fillStart();
        SettlementRequest memory r = req(new address[](0), new uint256[](0), block.timestamp + 1);
        bytes memory bad = sig(r, 0xBAD);
        vm.expectRevert(I.InvalidSignature.selector);
        m.settlePool(P, r, bad);
    }

    // ------------------------------------------------------------ cancel / refund

    function test_cancelOpenAndRefund() public {
        join(a);
        join(b);
        vm.expectRevert(I.NotPoolOwner.selector);
        vm.prank(a);
        m.cancelPool(P);
        vm.prank(host);
        m.cancelPool(P);
        require(state() == 5, "cancelled");

        vm.prank(a);
        m.claimRefund(P);
        require(a.balance == 10 ether && m.hasRefunded(P, a), "a refunded");
        vm.expectRevert(I.AlreadyRefunded.selector);
        vm.prank(a);
        m.claimRefund(P);
        vm.expectRevert(I.NotAContributor.selector);
        vm.prank(c);
        m.claimRefund(P);
        vm.prank(b);
        m.claimRefund(P);
        require(address(m).balance == 0, "all refunded");

        vm.expectRevert(I.PoolNotOpen.selector);
        vm.prank(c);
        m.joinPool{value: FEE}(P);
    }

    function test_cancelFunded() public {
        join(a);
        join(b);
        join(c);
        vm.prank(host);
        m.cancelPool(P);
        vm.prank(c);
        m.claimRefund(P);
        require(c.balance == 10 ether, "refunded");
    }

    function test_cancelRules() public {
        fillStart();
        vm.expectRevert(I.PoolNotCancellable.selector);
        vm.prank(host);
        m.cancelPool(P); // already started
        vm.expectRevert(I.NotPoolOwner.selector);
        vm.prank(host);
        m.cancelPool("nope");
    }

    function test_cancelTwice() public {
        vm.prank(host);
        m.cancelPool(P);
        vm.expectRevert(I.PoolNotCancellable.selector);
        vm.prank(host);
        m.cancelPool(P);
    }

    function test_refundOnlyWhenCancelled() public {
        join(a);
        vm.expectRevert(I.PoolNotCancelled.selector);
        vm.prank(a);
        m.claimRefund(P);
    }

    // ---------------------------------------------------------------- attack tests

    function test_reentrancy_claimPrize() public {
        // The attacker is one of the three players and the sole winner.
        Reentrant atk = new Reentrant(m, P);
        atk.join{value: FEE}();
        join(a);
        join(b);
        vm.prank(host);
        m.startPool(P);

        address[] memory w = new address[](1);
        w[0] = address(atk);
        uint256[] memory sc = new uint256[](1);
        sc[0] = 1;
        SettlementRequest memory r = req(w, sc, block.timestamp + 1);
        m.settlePool(P, r, sig(r, RK));

        atk.claim();
        require(address(atk).balance == 2.85 ether, "paid exactly once");
        require(!atk.reentrySucceeded(), "re-entry was blocked");
        require(address(m).balance == 0.15 ether, "only the fee remains");
    }

    function test_reentrancy_claimRefund() public {
        Reentrant atk = new Reentrant(m, P);
        atk.join{value: FEE}();
        vm.prank(host);
        m.cancelPool(P);
        atk.refund();
        require(address(atk).balance == FEE && !atk.reentrySucceeded(), "refunded once");
        require(address(m).balance == 0, "no extra drained");
    }

    function test_winnerThatRejectsEth_doesNotBlockOthers() public {
        Refuser bad = new Refuser();
        vm.deal(address(bad), FEE);
        bad.join{value: FEE}(m, P);
        join(a);
        join(b);
        vm.prank(host);
        m.startPool(P);

        SettlementRequest memory r = req(w2(address(bad), a), s2(1, 1), block.timestamp + 1);
        m.settlePool(P, r, sig(r, RK)); // settling still works

        vm.expectRevert(I.TransferFailed.selector);
        bad.claim(m, P); // the refuser can't take its prize...
        require(m.prizeOf(P, address(bad)) > 0, "...and it stays recorded");

        uint256 before = a.balance;
        vm.prank(a);
        m.claimPrize(P); // ...but a can still claim
        require(a.balance > before, "a paid");
    }

    function test_signatureNotValidOnAnotherContract() public {
        fillStart();
        // a second deployment has a different address, so the same signature must fail there
        QuizPoolManager other = new QuizPoolManager(500, 1000, 100, vm.addr(RK), treasury);
        vm.prank(host);
        other.createPool(P, FEE, 3);
        vm.prank(a);
        other.joinPool{value: FEE}(P);
        vm.prank(b);
        other.joinPool{value: FEE}(P);
        vm.prank(c);
        other.joinPool{value: FEE}(P);
        vm.prank(host);
        other.startPool(P);

        SettlementRequest memory r = req(w2(a, b), s2(1, 1), block.timestamp + 1);
        bytes memory forThisContract = sig(r, RK);
        vm.expectRevert(I.InvalidSignature.selector);
        other.settlePool(P, r, forThisContract);
    }
}
