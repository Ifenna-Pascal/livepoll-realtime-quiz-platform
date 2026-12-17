/// <reference types="vite/client" />

import type { Eip1193Provider } from 'ethers'

// The import above makes this file a module, so the declarations must be
// wrapped in `declare global` to apply to the whole app.
declare global {
  interface ImportMetaEnv {
    readonly VITE_SEPOLIA_RPC_URL?: string
    readonly VITE_SEPOLIA_ESCROW_CONTRACT?: string
  }

  interface Window {
    ethereum?: Eip1193Provider
  }
}
