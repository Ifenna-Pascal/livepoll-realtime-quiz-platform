import { useCallback, useEffect, useState } from 'react'
import { CheckCircle2, Coins, Wallet } from 'lucide-react'
import { formatEther } from 'ethers'
import {
  claimStakePrize,
  claimStakeRefund,
  connectSepoliaWallet,
  getClaimablePrize,
  getStakePool,
  hasClaimedRefund,
  isSepoliaContractConfigured,
  PoolState,
} from '../../api/staking'
import { getLinkedWallet } from '../../api/wallets'
import { Button } from '../ui/Button'
import { Card } from '../ui/Card'

type Props = { presentationId: string; playerId: string }

type Claim =
  | { kind: 'none' }
  | { kind: 'prize'; wallet: string; wei: bigint }
  | { kind: 'refund'; wallet: string; wei: bigint }

/**
 * What a player can still pull out of the pool: a prize once the pool is
 * settled, or their stake back if the pool was cancelled (or nobody scored).
 * Renders nothing when there is nothing to claim.
 */
export function StakeClaim({ presentationId, playerId }: Props) {
  const [claim, setClaim] = useState<Claim>({ kind: 'none' })
  const [done, setDone] = useState('')
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')

  const refresh = useCallback(async () => {
    if (!isSepoliaContractConfigured()) return
    try {
      const pool = await getStakePool(presentationId)
      const wallet = await getLinkedWallet(presentationId, playerId)
      if (!pool || !wallet) return setClaim({ kind: 'none' })
      if (pool.state === PoolState.Completed) {
        const wei = await getClaimablePrize(presentationId, wallet)
        setClaim(wei > 0n ? { kind: 'prize', wallet, wei } : { kind: 'none' })
      } else if (pool.state === PoolState.Cancelled) {
        const refunded = await hasClaimedRefund(presentationId, wallet)
        setClaim(refunded ? { kind: 'none' } : { kind: 'refund', wallet, wei: pool.stakeWei })
      } else {
        setClaim({ kind: 'none' })
      }
    } catch (e) {
      setError((e as Error).message)
    }
  }, [playerId, presentationId])

  useEffect(() => {
    void refresh()
    const timer = setInterval(() => void refresh(), 5000)
    return () => clearInterval(timer)
  }, [refresh])

  async function collect() {
    if (claim.kind === 'none') return
    setBusy(true)
    setError('')
    try {
      // Only the wallet that staked can collect, so check the connected one.
      const connected = await connectSepoliaWallet()
      if (connected.toLowerCase() !== claim.wallet.toLowerCase()) {
        throw new Error(`Switch your wallet to ${claim.wallet.slice(0, 6)}…${claim.wallet.slice(-4)}, the one you staked with.`)
      }
      if (claim.kind === 'prize') await claimStakePrize(presentationId)
      else await claimStakeRefund(presentationId)
      setDone(claim.kind === 'prize' ? 'Your prize is in your wallet.' : 'Your stake is back in your wallet.')
      await refresh()
    } catch (e) {
      setError((e as Error).message)
    } finally {
      setBusy(false)
    }
  }

  if (done) {
    return (
      <Card className="mt-6 flex items-center justify-center gap-2 border-emerald-500/20 p-4 text-sm text-emerald-300">
        <CheckCircle2 className="size-4" /> {done}
      </Card>
    )
  }
  if (claim.kind === 'none') return null

  return (
    <Card className="mt-6 border-violet-400/20 p-5 text-left">
      <div className="flex items-start gap-3">
        <Coins className="mt-1 size-5 shrink-0 text-violet-300" />
        <div className="flex-1">
          <p className="font-medium text-ink-100">
            {claim.kind === 'prize' ? `You won ${formatEther(claim.wei)} test ETH` : `${formatEther(claim.wei)} test ETH is waiting for you`}
          </p>
          <p className="mt-1 text-sm text-ink-300">
            {claim.kind === 'prize'
              ? 'Claim it with the wallet you staked from. It is sent straight to that wallet.'
              : 'The pool was cancelled, so your stake can be refunded to the wallet you staked from.'}
          </p>
        </div>
      </div>
      <Button className="mt-4" onClick={() => void collect()} loading={busy}>
        <Wallet className="size-4" /> {claim.kind === 'prize' ? 'Claim prize' : 'Claim refund'}
      </Button>
      {error && <p role="alert" className="mt-3 text-sm text-red-300">{error}</p>}
    </Card>
  )
}
