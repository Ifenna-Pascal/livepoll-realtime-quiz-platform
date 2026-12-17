# Deploying the quiz pool to Sepolia

You do these steps yourself: they involve private keys, and keys should only ever be typed by you.
Use **new test-only wallets** with Sepolia ETH only. Never reuse a wallet that holds real money.

## 0. What each key does

| Key | Purpose | Where it lives |
| --- | --- | --- |
| **Deployer** | Pays gas once to deploy the contract | Your terminal, once. Not stored anywhere. |
| **Resolver** | Signs "who won" results. The contract only accepts results signed by it | The API's secret env (`RESOLVER_PRIVATE_KEY`). Never committed. |
| **Treasury** | Receives the platform fee (default 5%) | Any wallet you own. Only the address is needed. |
| **Host** | Creates and settles pools from the browser | Their normal MetaMask. |
| **Player** | Pays the stake, then claims their prize | Their normal MetaMask. |

The resolver is the one that matters: whoever holds it decides who gets paid. Keep it out of git and out of the browser.

## 1. Install and test the contract

```bash
cd apps/contracts
forge install OpenZeppelin/openzeppelin-contracts   # run from this folder, not the repo root
forge test                                          # 35 tests, all should pass
```

## 2. Create the resolver wallet

```bash
cast wallet new
```

Copy the **address** (needed for the deploy) and the **private key** (needed by the API, step 4).

## 3. Deploy

You need a Sepolia RPC URL (Alchemy/Infura, free) and a funded deployer wallet (get test ETH from a Sepolia faucet).

```bash
export RESOLVER_ADDRESS=0x...        # from step 2
export TREASURY_ADDRESS=0x...        # your own wallet
forge script script/Deploy.s.sol \
  --rpc-url "$SEPOLIA_RPC_URL" \
  --private-key "$DEPLOYER_PRIVATE_KEY" \
  --broadcast
```

The output shows the deployed address (`Contract Address: 0x...`). That is your **pool contract address**.
Optional settings: `PLATFORM_FEE_BPS` (default 500 = 5%), `MAX_PLAYER_COUNT` (default 100).

## 4. Configure the API (`apps/api/app.env`)

```env
SEPOLIA_RPC_URL=https://eth-sepolia.g.alchemy.com/v2/<key>
SEPOLIA_ESCROW_CONTRACT=0x<contract address from step 3>
CHAIN_ID=11155111
RESOLVER_PRIVATE_KEY=<private key from step 2>
```

In production set `RESOLVER_PRIVATE_KEY` as an environment variable on the server instead of writing it in a file.
On startup the API logs the resolver address it derived. It must equal `RESOLVER_ADDRESS` from step 3,
otherwise the contract will reject every settlement (`InvalidSignature`).

One-time Go dependency (secp256k1 signing), then start the API. Migration 000009 creates the wallet table automatically:

```bash
cd apps/api
go get github.com/decred/dcrd/dcrec/secp256k1/v4
go mod tidy
go test ./...
```

## 5. Configure the web app (`apps/web/.env`)

```env
VITE_SEPOLIA_ESCROW_CONTRACT=0x<contract address from step 3>
VITE_SEPOLIA_RPC_URL=https://eth-sepolia.g.alchemy.com/v2/<key>   # optional
```

## 6. The full game, end to end

1. **Host** creates a presentation with "Sepolia ETH pool" on (stake + number of players), opens the lobby and clicks **Create pool with wallet** (`createPool`).
2. **Players** join the quiz, then click **Connect wallet and stake**. Their wallet signs a free message (proves the wallet is theirs) and sends the stake (`joinPool`). The API checks the signature **and** that the wallet really paid on-chain, then links wallet and player.
3. When the pool is full the host clicks **Confirm full pool** (`startPool`), then **Start**. Only linked, paid players can vote.
4. The quiz runs normally.
5. When it finishes the host clicks **Settle pool**. The API signs the result from the same leaderboard players see; the host's wallet submits it (`settlePool`). The contract takes the fee and splits the rest among the top 3 ranks by score.
6. **Winners** click **Claim prize** with the wallet they staked from (`claimPrize`).
7. If nobody scored, or the host cancels, **players** click **Claim refund** (`claimRefund`).
8. Anyone can call `withdrawFees()` on the contract to send the collected platform fees to the treasury.

## Troubleshooting

- *"these winners have not linked a wallet"*: a paid player skipped the stake/sign step. Ask them to link, then settle again.
- *`InvalidSignature` on settle*: the API's `RESOLVER_PRIVATE_KEY` is not the key whose address you deployed with, or `CHAIN_ID` / contract address differ from the deployed one.
- *`RequestExpired`*: the signed result was older than `SETTLEMENT_VALIDITY` (default 24h). Fetch a new one by clicking Settle again.
- *Players can't vote*: they have not linked a wallet. The API requires it for staked quizzes.
