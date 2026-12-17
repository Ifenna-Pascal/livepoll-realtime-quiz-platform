import {
  BrowserProvider,
  Contract,
  JsonRpcProvider,
  keccak256,
  toUtf8Bytes,
  type TransactionReceipt,
} from 'ethers'
import type { Settlement } from './wallets'

const SEPOLIA_CHAIN_ID = 11155111
const rpcUrl = import.meta.env.VITE_SEPOLIA_RPC_URL || 'https://ethereum-sepolia-rpc.publicnode.com'
const contractAddress = import.meta.env.VITE_SEPOLIA_ESCROW_CONTRACT || ''
const ADDRESS = /^0x[0-9a-fA-F]{40}$/

/**
 * The pool id on-chain. The backend computes the same value
 * (sepolia.PoolID), so both sides agree without storing anything.
 */
export const poolIdHash = (presentationId: string) => keccak256(toUtf8Bytes(presentationId))

/** Pool states, in the order the QuizPoolManager contract numbers them. */
export const PoolState = { None: 0, Open: 1, Funded: 2, Started: 3, Completed: 4, Cancelled: 5 } as const

const ABI = [
  'function createPool(bytes32 poolId,uint256 entryFee,uint256 maxPlayers)',
  'function joinPool(bytes32 poolId) payable',
  'function startPool(bytes32 poolId)',
  'function settlePool(bytes32 poolId,(bytes32 poolId,address[] winners,uint256[] scores,uint256 deadline) request,bytes signature)',
  'function claimPrize(bytes32 poolId)',
  'function cancelPool(bytes32 poolId)',
  'function claimRefund(bytes32 poolId)',
  'function getPoolStatus(bytes32 poolId) view returns (uint8 state,uint256 stakeWei,uint32 maxPlayers,uint32 playerCount,address owner)',
  'function hasJoined(bytes32 poolId,address player) view returns (bool)',
  'function prizeOf(bytes32 poolId,address player) view returns (uint256)',
  'function hasRefunded(bytes32 poolId,address player) view returns (bool)',
]

export type StakePoolStatus = {
  state: number
  stakeWei: bigint
  maxPlayers: number
  playerCount: number
  owner: string
}

/**
 * The exact text a player's wallet signs to prove it is theirs. The backend
 * builds the same string (wallet.LinkMessage in Go), so change both together.
 */
export function linkMessage(presentationId: string, playerId: string) {
  return (
    'LivePoll wallet link\n' +
    `Presentation: ${presentationId}\n` +
    `Player: ${playerId}\n` +
    'Signing proves you own this wallet. It costs nothing and moves no funds.'
  )
}

/** Turns the backend's settlement into the arguments of settlePool. */
export function settlementArgs(settlement: Settlement) {
  return {
    request: {
      poolId: settlement.pool_id,
      winners: settlement.winners,
      scores: settlement.scores.map((score) => BigInt(score)),
      deadline: BigInt(settlement.deadline),
    },
    signature: settlement.signature,
  }
}

export function isSepoliaContractConfigured() {
  return ADDRESS.test(contractAddress)
}

function requireContract() {
  if (!ADDRESS.test(contractAddress)) {
    throw new Error('The Sepolia pool contract has not been configured yet.')
  }
  return contractAddress
}

async function walletProvider() {
  if (!window.ethereum) throw new Error('Install MetaMask (or another Ethereum wallet) to use the Sepolia pool.')
  const provider = new BrowserProvider(window.ethereum)
  const network = await provider.getNetwork()
  if (network.chainId !== BigInt(SEPOLIA_CHAIN_ID)) {
    throw new Error('Switch your wallet to the Sepolia test network first.')
  }
  await provider.send('eth_requestAccounts', [])
  return provider
}

async function walletContract() {
  const provider = await walletProvider()
  return new Contract(requireContract(), ABI, await provider.getSigner())
}

function publicContract() {
  return new Contract(requireContract(), ABI, new JsonRpcProvider(rpcUrl, SEPOLIA_CHAIN_ID))
}

async function waitForTransaction(tx: { wait: () => Promise<TransactionReceipt | null> }) {
  const receipt = await tx.wait()
  if (!receipt || receipt.status !== 1) throw new Error('The Sepolia transaction did not complete successfully.')
  return receipt
}

/** Asks the wallet to connect and returns its (checksummed) address. */
export async function connectSepoliaWallet() {
  const provider = await walletProvider()
  return (await provider.getSigner()).getAddress()
}

export async function getStakePool(presentationId: string): Promise<StakePoolStatus | null> {
  if (!isSepoliaContractConfigured()) return null
  const result = await publicContract().getPoolStatus(poolIdHash(presentationId))
  const state = Number(result.state)
  if (state === PoolState.None) return null
  return {
    state,
    stakeWei: BigInt(result.stakeWei),
    maxPlayers: Number(result.maxPlayers),
    playerCount: Number(result.playerCount),
    owner: String(result.owner),
  }
}

/** Whether this wallet has paid into the pool. */
export async function hasStaked(presentationId: string, wallet: string) {
  if (!isSepoliaContractConfigured()) return false
  return Boolean(await publicContract().hasJoined(poolIdHash(presentationId), wallet))
}

/** The prize this wallet can still claim, in wei (0 when none or already claimed). */
export async function getClaimablePrize(presentationId: string, wallet: string) {
  if (!isSepoliaContractConfigured()) return 0n
  return BigInt(await publicContract().prizeOf(poolIdHash(presentationId), wallet))
}

export async function hasClaimedRefund(presentationId: string, wallet: string) {
  if (!isSepoliaContractConfigured()) return false
  return Boolean(await publicContract().hasRefunded(poolIdHash(presentationId), wallet))
}

export async function createStakePool(presentationId: string, stakeWei: string, maxPlayers: number) {
  const contract = await walletContract()
  const tx = await contract.createPool(poolIdHash(presentationId), stakeWei, maxPlayers)
  return waitForTransaction(tx)
}

/** Pays the stake from the connected wallet. The contract needs exactly the entry fee. */
export async function stakeIntoPool(presentationId: string, stakeWei: bigint) {
  const contract = await walletContract()
  const tx = await contract.joinPool(poolIdHash(presentationId), { value: stakeWei })
  return waitForTransaction(tx)
}

/**
 * Asks the connected wallet to sign the link message. Returns the wallet's
 * address and the signature, which the backend verifies.
 */
export async function signLinkMessage(presentationId: string, playerId: string) {
  const provider = await walletProvider()
  const signer = await provider.getSigner()
  return {
    wallet: await signer.getAddress(),
    signature: await signer.signMessage(linkMessage(presentationId, playerId)),
  }
}

export async function startStakePool(presentationId: string) {
  const contract = await walletContract()
  const tx = await contract.startPool(poolIdHash(presentationId))
  return waitForTransaction(tx)
}

/** Submits the backend-signed result. The contract works out each prize itself. */
export async function settleStakePool(presentationId: string, settlement: Settlement) {
  if (settlement.pool_id.toLowerCase() !== poolIdHash(presentationId).toLowerCase()) {
    throw new Error('The signed result belongs to a different pool.')
  }
  const { request, signature } = settlementArgs(settlement)
  const contract = await walletContract()
  const tx = await contract.settlePool(poolIdHash(presentationId), request, signature)
  return waitForTransaction(tx)
}

export async function cancelStakePool(presentationId: string) {
  const contract = await walletContract()
  const tx = await contract.cancelPool(poolIdHash(presentationId))
  return waitForTransaction(tx)
}

/** Winners pull their prize with the wallet they staked from. */
export async function claimStakePrize(presentationId: string) {
  const contract = await walletContract()
  const tx = await contract.claimPrize(poolIdHash(presentationId))
  return waitForTransaction(tx)
}

export async function claimStakeRefund(presentationId: string) {
  const contract = await walletContract()
  const tx = await contract.claimRefund(poolIdHash(presentationId))
  return waitForTransaction(tx)
}
