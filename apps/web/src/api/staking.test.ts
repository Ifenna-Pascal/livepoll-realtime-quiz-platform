import { describe, expect, it } from 'vitest'
import { keccak256, toUtf8Bytes } from 'ethers'
import { linkMessage, poolIdHash, settlementArgs } from './staking'

describe('staking helpers', () => {
  it('builds the same pool id the backend and contract use', () => {
    // Same vector as the Go test TestPoolIDMatchesWebApp.
    expect(poolIdHash('7c9e6679-7425-40de-944b-e07fc1f90ae7')).toBe(
      '0xfee02bae110cf0942cb681f0d45830d017337bffec8454a2eb7fb0ce539c4671',
    )
    expect(poolIdHash('x')).toBe(keccak256(toUtf8Bytes('x')))
  })

  it('signs the exact message the backend verifies', () => {
    // Same string as the Go test TestSignedMessageIsTheOneTheWebAppBuilds.
    expect(linkMessage('p', 'q')).toBe(
      'LivePoll wallet link\nPresentation: p\nPlayer: q\nSigning proves you own this wallet. It costs nothing and moves no funds.',
    )
  })

  it('turns the signed settlement into settlePool arguments without losing precision', () => {
    const { request, signature } = settlementArgs({
      pool_id: '0xabc',
      winners: ['0x1', '0x2'],
      scores: ['3', '123456789012345678901234567890'],
      deadline: 1800000000,
      signature: '0xsig',
      contract: '0xc',
      chain_id: 11155111,
    })
    expect(request.poolId).toBe('0xabc')
    expect(request.winners).toEqual(['0x1', '0x2'])
    expect(request.scores).toEqual([3n, 123456789012345678901234567890n])
    expect(request.deadline).toBe(1800000000n)
    expect(signature).toBe('0xsig')
  })
})
