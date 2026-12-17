import { Coins } from 'lucide-react'
import { Card } from '../../components/ui/Card'
import { cn } from '../../utils/cn'
import type { DraftStakePool } from './draft'

type Props = { pool: DraftStakePool; onChange: (next: DraftStakePool) => void; invalid: boolean }

export function StakePoolEditor({ pool, onChange, invalid }: Props) {
  return (
    <Card className={cn('mt-4 p-5 transition-colors', pool.enabled && 'border-violet-400/25')}>
      <div className="flex items-start gap-3">
        <span
          className={cn(
            'grid size-10 shrink-0 place-items-center rounded-xl ring-1',
            pool.enabled ? 'bg-violet-400/15 text-violet-300 ring-violet-400/30' : 'bg-ink-800 text-ink-400 ring-white/5',
          )}
        >
          <Coins className="size-5" />
        </span>
        <div className="min-w-0 flex-1">
          <p className="font-medium text-ink-100">
            Sepolia ETH pool <span className="text-xs font-normal text-ink-400">(test only)</span>
          </p>
          <p className="mt-0.5 text-sm text-ink-300">Players stake test ETH. It has no real-world cash value.</p>
        </div>
        <button
          type="button"
          role="switch"
          aria-checked={pool.enabled}
          aria-label="Enable Sepolia ETH pool"
          onClick={() => onChange({ ...pool, enabled: !pool.enabled })}
          className={cn('relative mt-1 h-6 w-11 shrink-0 rounded-full transition-colors', pool.enabled ? 'bg-violet-400' : 'bg-ink-600')}
        >
          <span
            className={cn(
              'absolute top-0.5 left-0.5 size-5 rounded-full bg-white shadow transition-transform',
              pool.enabled && 'translate-x-5',
            )}
          />
        </button>
      </div>

      {pool.enabled && (
        <div className="mt-5 grid gap-4 sm:grid-cols-2">
          <label className="block">
            <span className="text-sm font-medium text-ink-200">Stake per player (ETH)</span>
            <input
              inputMode="decimal"
              value={pool.stakeEth}
              onChange={(event) => onChange({ ...pool, stakeEth: event.target.value })}
              placeholder="0.00000002"
              aria-label="Stake per player in ETH"
              aria-invalid={invalid}
              className={cn(
                'mt-1.5 h-11 w-full rounded-xl border bg-ink-850 px-3 font-display text-lg font-semibold outline-none focus:border-violet-400',
                invalid ? 'border-red-500/60' : 'border-ink-600',
              )}
            />
          </label>
          <label className="block">
            <span className="text-sm font-medium text-ink-200">Players required to fill the pool</span>
            <input
              type="number"
              min={2}
              max={100}
              step={1}
              value={pool.maxPlayers}
              onChange={(event) => onChange({ ...pool, maxPlayers: event.target.value })}
              aria-label="Maximum pool players"
              aria-invalid={invalid}
              className={cn(
                'mt-1.5 h-11 w-full rounded-xl border bg-ink-850 px-3 font-display text-lg font-semibold outline-none focus:border-violet-400',
                invalid ? 'border-red-500/60' : 'border-ink-600',
              )}
            />
          </label>
          <p className="text-xs leading-relaxed text-ink-400 sm:col-span-2">
            The quiz can start after every seat is funded. The pool is held by a Sepolia smart contract. A connected wallet and Sepolia test ETH are required.
          </p>
          {invalid && <p className="text-xs text-red-300 sm:col-span-2">Enter a stake greater than 0 (up to 1,000 ETH, at most 18 decimals) and a player limit from 2 to 100.</p>}
        </div>
      )}
    </Card>
  )
}
