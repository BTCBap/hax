# Changelog

This is a lightweight project changelog, not a strict release ledger.

## [Unreleased]

## [1.6.0] - 2026-12-19

### Added
- Connection setup lists recent servers only for the wallet's network, confirms before removing one, keeps the previous server on a failed switch, routes changed server keys to the dashboard re-trust prompt, and clears cached server data after a switch.
- Switch wallets with L to lock the current wallet and choose another from the unlock screen.
- A pending chip shows after broadcast and the Dashboard header shows how many transactions are pending.
- Settings descriptor export can switch between accounts and save every account's descriptor in one file; the descriptor QR now matches the chosen account.
- Large PSBTs export as an animated multi-part UR QR, and multi-part UR PSBTs can be pasted back in.
- Send's fee step shows which server the estimates came from and how old they are.
- Addresses: s signs a message with the selected address (BIP322 simple, native SegWit and Taproot, seed wallets).
- Settings: x shows connection diagnostics (server, version, block height, last sync, latency, certificate pin).
- Receive warns when the shown address was already used and points to a fresh one.
- Fees screen shows a mempool fee histogram from your Electrum server on taller terminals.
- UTXO screen: / searches coins by address, label or transaction id.
- Send shows the amount you type with thousands separators, and pasted amounts may include separators.
- Coins can be frozen with f while choosing coins in Send.
- Multisig signing shows who needs to sign next, and the cosigner list keeps a fixed height.
- `explorer_url` config setting to use your own block explorer or turn explorer links off.
- Send review shows a privacy check: linked addresses, address reuse, round amounts, mixed address types and unconfirmed coins.
- Bitcoin Core connections can use the node's cookie file (cookie_file) instead of a username and password.
- BIP329 export and import include input records, and transaction details show which labeled coin each input spent.

### Changed
- Empty Dashboard and UTXO screens say what to do next, and searches with no matches say so.
- Descriptor import uses a full parser: multipath <0;1>/*, h-style hardened steps and precise error positions.
- Importing a descriptor checks its network before asking for a name and password, and the review shows the derivation path and first address to compare with your other wallet.
- Connection setup form rows use the shared FixedWidth style, including the Cookie file row.
- Automatic coin selection uses confirmed coins first and only spends unconfirmed coins when confirmed ones are not enough.
- History search, the Dashboard and the UTXOs screen are faster on large wallets, with the History search keystroke ~17x faster, the Dashboard view ~2.6x faster and the UTXO view ~1.4x faster with 61% fewer allocations.

### Fixed
- Settings exports and copies use the wallet's active account instead of whichever account is listed first.
- Koinly CSV export quotes labels properly, so commas, quotes and line breaks survive, and labels that look like spreadsheet formulas are neutralized; amounts are exact.
- Cookie file reads clean the resolved path, the cookie read is annotated for gosec, and its home-expansion test runs hermetically on Windows.
- Settings shows the correct coin type (0' on mainnet) in account derivation paths.

## [1.5.0] - 2026-10-31

### Added
- One-line installers for macOS and Linux (`install.sh`) and Windows (`install.ps1`), with SHA-256 verification, optional cosign verification of the checksum manifest, PATH setup, and uninstall (#52).
- `Hax.app` launcher in macOS release archives, `.deb` and `.rpm` packages for Linux, and an optional Start Menu shortcut on Windows (#52).
- Windows builds wait for Enter after an error when started from Explorer, so the error stays visible.
- Send accepts a pasted PSBT, including at the address step, and imports it directly instead of treating it as an address or file path.
- A typed PSBT file path can be entered manually in Send, not only chosen in the file browser.

### Changed
- Upgraded to Bubble Tea, Bubbles and Lip Gloss v2.
- v1.5 design pass: composite alerts and trays, a Sankey-style transaction flow diagram, a hardware wallet picker, a centered Settings descriptor, adaptive light and dark colors, OSC52 copy, and a terminal progress bar (#49, including the visual design and transaction flow work from #50).
- README install instructions now cover the one-line installers, package downloads, and the unsigned macOS app.
- The macOS and Linux installer now asks for your password when `/usr/local/bin` needs administrator rights and a terminal is available, and falls back to `~/.local/bin` when sudo is unavailable or declined. `--no-sudo` skips the prompt, and sudo calls no longer hang when there is no terminal.
- Updated `btcec` to v2.5.1 (#51).

### Fixed
- Receive address navigation uses the arrow keys and stops at the gap limit. The `n` key no longer generates a new address (#48).

## [1.4.0] - 2026-10-30

### Added
- Transaction flow view (`v` from send Review, the PSBT inspector and History) showing inputs, the fee and outputs with change and your own addresses marked.
- On-device address verification panel for hardware wallets in Receive and Addresses (`v`), highlighting any differing characters.
- Speed-up tray on pending outgoing History rows (`b`), with preset targets and a custom rate; signing still goes through review.
- Stealth mode (`z`) that hides amounts on overview screens; review and signing screens always show real values.
- Passphrase badge on the Dashboard.
- BIP329 label import and a unified backup export (descriptors, xpubs and labels, no private keys) in Settings.
- Fees screen (`F` from the Dashboard) with estimates from the selected server only.

### Changed
- UTXO screen: summary line with mempool and frozen totals, age, confirmations, address columns and sorting.
- Confirmation steps use two-stage trays; the send hint changes from "continue" to "confirm & sign" on the final step.
- Helper text now sits to the right of the selected item in all menus; hardware device rows always show PIN, passphrase and error status.

### Fixed
- Setup progress percentages follow completed steps, never show 100% early and never go backwards.

## [1.3.0] - 2026-10-30

### Security
- Wallet files now use Argon2id instead of PBKDF2, making stolen files much harder to crack offline. Existing wallet files still open normally and are re-encrypted with the stronger settings after the first successful unlock.
- Fee estimates from Electrum and Bitcoin Core are capped. An absurd estimate is treated as unavailable, and a high fee needs the same typed confirmation as a custom rate. Transaction building also refuses invalid, overflowing, and excessive rates.
- Imported PSBTs are checked before signing: legacy inputs must include their full previous transaction, mismatched amounts are rejected, and a PSBT with unverified inputs or outputs worth more than its inputs cannot be signed. A dangerous imported PSBT asks for a second keypress on the existing review screen.
- Multisig descriptors that use `multi(...)` keep the supplied key order; only `sortedmulti(...)` sorts keys. A checksum mismatch or missing checksum is now an error.
- Electrum responses are size-limited, returned transactions and broadcast txids are checked against their hashes, clearnet connections require TLS 1.2 or newer, and plain TCP is refused only for public hosts; local-network, loopback, and Tor onion servers may use it. A changed certificate pin fails with a clear error.
- Bitcoin Core RPC uses TLS for public hosts; cleartext HTTP is refused only for public hosts, so local-network nodes work as-is and `allow_plaintext` remains a config opt-in. The host is validated and responses are size-limited.
- Wallet, config, and pin files are written atomically with fsync and owner-only permissions, and looser permissions on existing files are tightened.
- Unlock attempts get a short growing delay after repeated failures. Copied addresses and transaction data are cleared from the clipboard after 60 seconds if hax's value is still there, and on lock or exit.
- Seed, passphrase, and password fields are cleared when setup finishes or a screen is left. Hardware-wallet signing rejects a result that describes a different transaction than the one reviewed.
- Debug and crash logs are redacted, owner-only, rotated, and kept under `~/.hax`. Hardware wallet helper discovery checks the binary path and runs it with a timeout.
- Updated `golang.org/x/net` to v0.62.0, gated releases on a verification job, pinned release tooling, and added SBOM generation.

### Fixed
- Multisig wallets imported from a `multi(...)` descriptor now export `multi(...)` with the original key order (descriptor, unified backup, and UR QR with tag 406) instead of `sortedmulti(...)`, so re-importing gives the same addresses. The Sparrow/Caravan JSON export falls back to the descriptor file for these wallets, and the Coldcard file export explains that it needs `sortedmulti`.

## [1.2.0] - 2026-10-28

### Changed
- Onboarding starts with the network choice (Mainnet preselected, Testnet4 optional); the wallet's network now decides the server, so a mainnet wallet never connects to a testnet server
- The first-run connection screen is gone; the server can still be changed later in Settings (servers listed are for the open wallet's network)
- Menus show the highlighted option's description on the same line, and screens reserve space for errors and hints so content no longer jumps

### Fixed
- First connection could fail with no way forward; hax now connects only to the server for the wallet's network (the one you saved, or that network's default), shows the error if it can't connect, and lets you choose another server for that network from the unlock screen (Ctrl+S on a network mismatch) or Settings
- Wallets whose saved server was for the other network now open on their own network's default server automatically
- The seed backup check no longer shifts as you type or when a wrong word is entered

## [1.1.0] - 2026-10-17

### Added
- Public repo baseline docs: README, SECURITY, CONTRIBUTING, CODE_OF_CONDUCT
- GitHub automation and templates for CI, issues, and pull requests
- Public beta checklist and compatibility tracking docs
- Taproot (P2TR) address support with BIP86 derivation
- Multisig wallet infrastructure (BIP48 derivation, P2SH/P2SH-P2WSH/P2WSH)
- Semantic versioning with build-time injection
- Bitcoin Core backend: live new-block alerts (polled)
- Send: BIP21 `bitcoin:` URIs fill address, amount and label; the review names the chosen fee priority
- Address labels (Addresses screen, BIP-329 export/import), and history search by address or address label
- Automatic reconnect with backoff and a "Reconnecting in Ns" status when the server drops; Electrum subscriptions are replayed and missed blocks or payments are reported
- Hardware wallet end-to-end check against a device emulator and a regtest node (`go test -tags emulator`)
- Speed up a pending transaction from History (`b`): replace it at a higher fee (RBF, BIP125 rules enforced) or spend our output with a child (CPFP) sized to the package feerate
- The Sign & Broadcast screen shows what the PSBT does before signing: each input and output, change proven by the wallet's own keys, fee and feerate, and warnings (inputs or outputs that aren't ours, mismatched amounts, non-default sighash, dust, high or too-low fee)
- Freeze coins from the UTXO screen (`f`): frozen coins stay in the encrypted wallet file, are never picked by coin selection, MAX or fee bumps, and travel in BIP-329 exports as `spendable: false`
- History warns when Bitcoin Core has no block filter index (`-blockfilterindex=1`) and can only show transactions behind unspent coins

### Changed
- Project naming now keeps the repo and module as `hax` while the binary remains `hax`
- Repository TODOs now distinguish public beta work from v1 production gates
- Public launch stance is source-first until release verification is in place

### Fixed
- Hardware wallet descriptor export ended at the account xpub; it now carries `/<0;1>/*`, so Core and Sparrow derive the wallet's receive and change addresses
- Bitcoin Core history missed transactions that spent a coin without paying the same address again
- On-device address verification no longer falls back to another connected device, and no longer reports a match when the device returns no address
- BIP-329 import skipped any line with a non-string value, such as Sparrow's output records
- Multisig address paths showed coin type `1'` on mainnet
- Hardware wallets can sign `hax` PSBTs: inputs now carry the previous transaction (legacy and SegWit v0), Taproot inputs and change carry the BIP371 key origin and internal key, and nested SegWit inputs and change carry their redeem script
- Signing an imported nested SegWit (P2SH-P2WPKH) PSBT produced an invalid signature
- The README release badge showed "invalid"
- A dropped connection mid-sync no longer shows a zero balance as synced; the last good data is kept and the error is shown
- Locking during the initial sync no longer hangs
- Scroll momentum carryover across screen and step transitions

## Pre-GitHub Testnet History (through 2026-01-30)

### Added
- Full HD wallet support (BIP32/39/44/49/84)
- Native SegWit (bech32) addresses by default
- Legacy (P2PKH) and Nested SegWit (P2SH-P2WPKH) support
- Electrum server connectivity with TLS and Tor support
- PSBT (BIP174) support for transaction construction
- Real-time balance and transaction updates via Electrum subscriptions
- Transaction history with sorting and search
- BIP329 label import/export
- Wallet descriptor export (Sparrow-compatible)
- Coin control (UTXO selection)
- Batch transactions (multiple recipients)
- Send All feature
- Custom fee rate support (including sub-1 sat/vB)
- Export formats: Koinly CSV, raw transaction hex
- QR code generation for receive addresses
- Mnemonic phrase backup with security confirmation
- Auto-login for most recent wallet

### Security
- AES-256-GCM encryption for wallet files
- PBKDF2-SHA256 with 100,000 iterations for key derivation
- BIP39 mnemonic phrase generation with cryptographic entropy
- Testnet only (mainnet disabled for safety)

### Technical
- Built with Bubbletea TUI framework (Elm architecture)
- Charmbracelet Lipgloss styling
- Background sync with instant cached display
- Testnet4 network support
