import { authorizedRequest, request } from './client'

/** The signed result the host sends to the pool contract's settlePool. */
export type Settlement = {
  pool_id: string
  winners: string[]
  /** Decimal strings, so big numbers never lose precision. */
  scores: string[]
  deadline: number
  signature: string
  contract: string
  chain_id: number
}

type WalletResponse = { wallet_address: string }

/** Links the wallet that staked to this player. The signature proves the wallet is yours. */
export async function linkWallet(
  presentationId: string,
  playerId: string,
  body: { player_token: string; wallet_address: string; signature: string },
) {
  const res = await request<WalletResponse>(`/presentations/${presentationId}/players/${playerId}/wallet`, {
    method: 'POST',
    body,
  })
  return res.wallet_address
}

/** The wallet linked to a player, or null when none is linked yet. */
export async function getLinkedWallet(presentationId: string, playerId: string) {
  try {
    const res = await request<WalletResponse>(`/presentations/${presentationId}/players/${playerId}/wallet`)
    return res.wallet_address
  } catch (e) {
    if ((e as { status?: number }).status === 404) return null
    throw e
  }
}

/** Host only: the signed result of a finished presentation. */
export function getSettlement(presentationId: string) {
  return authorizedRequest<Settlement>(`/presentations/${presentationId}/settlement`)
}
