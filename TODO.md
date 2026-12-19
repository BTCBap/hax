# hax TODO

## Validation

Manual checks; they need a person, real funds, or real devices.

- [ ] Unfunded [smoke test](docs/smoke-test.md) in a clean environment: create, restore, unlock, receive, navigation, PSBT import/export
- [ ] Funded smoke test: send, sign, broadcast (testnet4 faucet or a local chain)
- [ ] Run the [recovery drill](docs/recovery-drill.md) and record the result
- [ ] Fill in the [hardware wallet and multisig matrix](docs/hardware-wallet-compatibility.md) with real-device results
- [ ] Test release binaries on macOS, Linux, and Windows

## Shipped since v1.5.0

- [x] Privacy check on send review, and confirmed coins preferred in automatic selection
- [x] Freeze coins from Send's coin selection, and search UTXOs by address, label or transaction id
- [x] Mempool fee histogram on the Fees screen, and fee estimate source and age on Send
- [x] Warn when the shown receive address was already used
- [x] Connection diagnostics panel and network-scoped recent servers
- [x] BIP322 message signing for native SegWit and Taproot seed wallets
- [x] BIP329 input records and "spent from" labels in transaction details
- [x] Configurable or disabled block explorer links (`explorer_url`)
- [x] Bitcoin Core cookie file authentication
- [x] Multisig signing shows who needs to sign next
- [x] Grouped amounts while typing, with separator-tolerant paste parsing
- [x] Generic descriptor parser, first-class descriptor import, per-account and all-account export with matching QR
- [x] Multi-part UR QR send and receive for PSBTs
- [x] Pending chips after broadcast and in the header
- [x] Friendly empty states and no-match messages
- [x] Switch wallets without quitting (`L`)
- [x] Faster history search, Dashboard and UTXO views on large wallets

## Next

- [x] Connection resilience: clear status when the server drops, automatic reconnect with backoff, visible "reconnecting" state
- [x] Send: paste a `bitcoin:` (BIP21) URI to fill address, amount and label
- [x] Send: send max / sweep (already there: `m` on the amount step)
- [x] Send: clearer fee choice on review
- [x] Address and transaction labels, with history search and filter
- [x] Hardware signing: PSBTs carry previous transactions, BIP371 Taproot fields and nested SegWit redeem scripts (checked on a Trezor emulator)
- [x] Speed up pending transactions: RBF for our own, CPFP for incoming or stuck ones
- [x] PSBT inspector before signing: inputs, outputs, verified change, fee and warnings, for built and imported PSBTs
- [x] Freeze and unfreeze coins
- [x] Receive address verification on the device (checked on a Trezor emulator)
- [x] Bitcoin Core history: spends found through block filters, and a clear warning without `-blockfilterindex=1`
- [x] Descriptor exports checked against Core's `deriveaddresses` and `importdescriptors`
- [ ] Check descriptor and UR exports by importing them into Sparrow

## Later

- [x] Bitcoin Core backend: live block updates (polled; payments show on the next block or 30s sync)
- [ ] Broader hardware wallet and multisig interoperability (needs real devices and other wallets)
- [x] More tests for disconnect and stale-state behavior
- [ ] Repository topics and starter issues on GitHub (repo settings)

## Someday

- [ ] Miniscript support, policy compiler, and Miniscript-aware PSBT analysis
- [ ] Taproot script-path multisig and MuSig2
- [ ] FROST threshold signatures
- [ ] Transaction flow visualizer
- [ ] Lightning, Ark, and other L2 integrations
