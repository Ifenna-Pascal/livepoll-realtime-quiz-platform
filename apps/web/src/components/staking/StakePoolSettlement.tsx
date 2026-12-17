import { useCallback, useEffect, useState } from 'react'
import { CheckCircle2, Coins, Wallet } from 'lucide-react'
import { formatEther } from 'ethers'
import { getStakePool, isSepoliaContractConfigured, PoolState, settleStakePool } from '../../api/staking'
import { getSettlement } from '../../api/wallets'
import { Button } from '../ui/Button'
import { Card } from '../ui/Card'

type Props = {
  presentationId: string
  stakeWei: string
  maxPlayers: number
}

/**
 * Host-only. The backend works out who won and signs the result; the host's
 * wallet submits it. The contract then splits the pool itself, so neither the
 * browser nor the host can change who gets paid.
 */
export function StakePoolSettlement({ presentationId, stakeWei, maxPlayers }: Props) {
  const [state, setState] = useState<number | null>(null)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')

  const refresh = useCallback(async () => {
    try {
      setState((await getStakePool(presentationId))?.state ?? null)
    } catch (e) {
      setError((e as Error).message)
    }
  }, [presentationId])

  useEffect(() => {
    void refresh()
    const timer = setInterval(() => void refresh(), 5000)
    return () => clearInterval(timer)
  }, [refresh])

  if (!isSepoliaContractConfigured()) return null

  async function settle() {
    setBusy(true)
    setError('')
    try {
      await settleStakePool(presentationId, await getSettlement(presentationId))
      await refresh()
    } catch (e) {
      setError((e as Error).message)
    } finally {
      setBusy(false)
    }
  }

  if (state === PoolState.Completed) {
    return (
      <Card className="mt-6 flex items-center justify-center gap-2 border-emerald-500/20 p-4 text-sm text-emerald-300">
        <CheckCircle2 className="size-4" /> Pool settled. Winners can now claim their test ETH.
      </Card>
    )
  }
  if (state === PoolState.Cancelled) {
    return (
      <Card className="mt-6 flex items-center justify-center gap-2 border-amber-400/20 p-4 text-sm text-amber-200">
        <CheckCircle2 className="size-4" /> Pool closed with no winners. Everyone can claim their stake back.
      </Card>
    )
  }
  if (state !== PoolState.Started) return null

  const total = BigInt(stakeWei) * BigInt(maxPlayers)
  return (
    <Card className="mt-6 border-violet-400/20 p-5 text-left">
      <div className="flex items-start gap-3">
        <Coins className="mt-1 size-5 shrink-0 text-violet-300" />
        <div className="flex-1">
          <p className="font-medium text-ink-100">Settle the Sepolia test ETH pool</p>
          <p className="mt-1 text-sm text-ink-300">
            {formatEther(total)} test ETH is shared among the top 3 ranks by score, after the platform fee. Winners then claim their own
            prize. If nobody scored, everyone can claim their stake back.
          </p>
          <p className="mt-1 text-xs text-ink-400">Every winner must have linked their wallet before you settle.</p>
        </div>
      </div>
      <Button className="mt-4" onClick={() => void settle()} loading={busy}>
        <Wallet className="size-4" /> Settle pool
      </Button>
      {error && <p role="alert" className="mt-3 text-sm text-red-300">{error}</p>}
    </Card>
  )
}
