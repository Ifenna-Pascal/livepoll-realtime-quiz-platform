import { useCallback, useEffect, useState } from 'react'
import { AlertCircle, CheckCircle2, Coins, LoaderCircle, Wallet } from 'lucide-react'
import { formatEther } from 'ethers'
import {
  cancelStakePool,
  createStakePool,
  getStakePool,
  hasStaked,
  isSepoliaContractConfigured,
  PoolState,
  signLinkMessage,
  stakeIntoPool,
  startStakePool,
  type StakePoolStatus,
} from '../../api/staking'
import { getLinkedWallet, linkWallet } from '../../api/wallets'
import { Card } from '../ui/Card'
import { StakeClaim } from './StakeClaim'
import { Button } from '../ui/Button'
import { cn } from '../../utils/cn'

type Props = {
  presentationId: string
  stakeWei?: string | null
  maxPlayers?: number | null
  playerId?: string
  /** The player's secret, sent with the wallet signature to link the wallet. */
  playerToken?: string
  isHost: boolean
  onStatus?: (status: StakePoolStatus | null) => void
}

const STATE_LABELS: Record<number, string> = {
  1: 'Collecting stakes',
  2: 'Pool full',
  3: 'Quiz can start',
  4: 'Pool settled — winners can claim',
  5: 'Pool cancelled — refunds available',
}

export function StakePoolCard({ presentationId, stakeWei, maxPlayers, playerId, playerToken, isHost, onStatus }: Props) {
  const [status, setStatus] = useState<StakePoolStatus | null>(null)
  const [contributed, setContributed] = useState(false)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')

  const refresh = useCallback(async () => {
    try {
      const pool = await getStakePool(presentationId)
      setStatus(pool)
      onStatus?.(pool)
      // A player counts as staked once their wallet is linked: the backend
      // only links a wallet after checking that it paid into the pool.
      setContributed(playerId ? (await getLinkedWallet(presentationId, playerId)) !== null : false)
      setError('')
    } catch (e) {
      setError((e as Error).message)
    }
  }, [onStatus, playerId, presentationId])

  useEffect(() => {
    void refresh()
    const timer = setInterval(() => void refresh(), 5000)
    return () => clearInterval(timer)
  }, [refresh])

  if (!stakeWei || !maxPlayers) return null

  const run = async (action: () => Promise<unknown>) => {
    setBusy(true)
    setError('')
    try {
      await action()
      await refresh()
    } catch (e) {
      setError((e as Error).message)
    } finally {
      setBusy(false)
    }
  }

  // Stake (if this wallet has not yet), then sign to prove the wallet is yours.
  // Safe to run again after a failure: a wallet that already paid skips the
  // payment and only finishes the link.
  const stakeAndLink = async (pool: StakePoolStatus) => {
    if (!playerId || !playerToken) throw new Error('Rejoin the quiz, then try again.')
    const { wallet, signature } = await signLinkMessage(presentationId, playerId)
    if (!(await hasStaked(presentationId, wallet))) {
      await stakeIntoPool(presentationId, pool.stakeWei)
    }
    await linkWallet(presentationId, playerId, {
      player_token: playerToken,
      wallet_address: wallet,
      signature,
    })
  }

  const amount = formatEther(BigInt(stakeWei))
  const total = status ? formatEther(status.stakeWei * BigInt(status.playerCount)) : '0'
  const configured = isSepoliaContractConfigured()

  return (
    <Card className="mt-4 border-violet-400/20 p-5 sm:p-6">
      <div className="flex items-start gap-3">
        <span className="grid size-10 shrink-0 place-items-center rounded-xl bg-violet-400/15 text-violet-300 ring-1 ring-violet-400/30">
          <Coins className="size-5" />
        </span>
        <div className="min-w-0 flex-1">
          <p className="font-medium text-ink-100">Sepolia test ETH pool</p>
          <p className="mt-1 text-sm text-ink-300">
            {amount} ETH per player · {maxPlayers} players needed · {total} ETH collected
          </p>
          <p className="mt-1 text-xs text-ink-400">Test network coins only — no real-world cash value.</p>
        </div>
        {status && (
          <span className="rounded-full bg-ink-700 px-3 py-1 text-xs font-medium text-ink-200">
            {STATE_LABELS[status.state] ?? 'Checking pool'}
          </span>
        )}
      </div>

      {status && (
        <div className="mt-4">
          <div className="h-2 overflow-hidden rounded-full bg-ink-700">
            <div
              className="h-full rounded-full bg-violet-400 transition-all"
              style={{ width: `${Math.min(100, (status.playerCount / status.maxPlayers) * 100)}%` }}
            />
          </div>
          <p className="mt-1.5 text-right text-xs text-ink-400">
            {status.playerCount} / {status.maxPlayers} stakes confirmed
          </p>
        </div>
      )}

      {!configured ? (
        <p className="mt-4 flex gap-2 text-sm text-amber-200">
          <AlertCircle className="mt-0.5 size-4 shrink-0" />
          The Sepolia escrow contract is not configured. Ask the app administrator to deploy it and set the contract address.
        </p>
      ) : !status && isHost ? (
        <Button className="mt-4" onClick={() => void run(() => createStakePool(presentationId, stakeWei, maxPlayers))} loading={busy}>
          <Wallet className="size-4" /> Create pool with wallet
        </Button>
      ) : !status ? (
        <p className="mt-4 text-sm text-ink-300">The host is setting up the pool. Check back in a moment.</p>
      ) : status.state === PoolState.Open && playerId && !contributed ? (
        <>
          <Button className="mt-4" onClick={() => void run(() => stakeAndLink(status))} loading={busy}>
            <Wallet className="size-4" /> Connect wallet and stake {amount} test ETH
          </Button>
          <p className="mt-2 text-xs text-ink-400">
            Your wallet asks you to sign a free message first (it proves the wallet is yours), then to send the stake.
          </p>
        </>
      ) : status.state === 1 && playerId && contributed ? (
        <p className="mt-4 flex items-center gap-2 text-sm text-emerald-300">
          <CheckCircle2 className="size-4" /> Your stake is confirmed. Waiting for the other players.
        </p>
      ) : status.state === 2 && isHost ? (
        <div className="mt-4 flex flex-wrap gap-2">
          <Button onClick={() => void run(() => startStakePool(presentationId))} loading={busy}>
            <CheckCircle2 className="size-4" /> Confirm full pool
          </Button>
          <Button variant="secondary" onClick={() => void run(() => cancelStakePool(presentationId))} loading={busy}>
            Cancel and refund
          </Button>
        </div>
      ) : status.state === 2 && playerId && !contributed ? (
        <p className="mt-4 text-sm text-amber-200">This pool is full. The host can confirm it and start the quiz.</p>
      ) : status.state === 2 && playerId && contributed ? (
        <p className="mt-4 text-sm text-ink-300">The pool is full. Waiting for the host to confirm the start.</p>
      ) : status.state === PoolState.Cancelled && playerId && contributed ? (
        <StakeClaim presentationId={presentationId} playerId={playerId} />
      ) : status.state === 3 ? (
        <p className="mt-4 flex items-center gap-2 text-sm text-emerald-300">
          <CheckCircle2 className="size-4" /> The pool is full and ready for the host to start the quiz.
        </p>
      ) : (
        <p className="mt-4 flex items-center gap-2 text-sm text-ink-300">
          <LoaderCircle className={cn('size-4', busy && 'animate-spin')} />
          Waiting for the pool to update.
        </p>
      )}

      {error && <p role="alert" className="mt-3 text-sm text-red-300">{error}</p>}
      {!isHost && !playerId && status?.state === 1 && <p className="mt-3 text-sm text-ink-400">Join the quiz before staking.</p>}
    </Card>
  )
}
