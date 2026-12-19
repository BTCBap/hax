# Usage

hax is a terminal application. Start it with:

```bash
hax
```

## First run

On first run, hax opens wallet setup:

1. Pick a network (mainnet or testnet4). Test-network wallets show a TESTNET4 tag; mainnet wallets show no network badge. For testnet4 coins, use a faucet such as [mempool.space/testnet4/faucet](https://mempool.space/testnet4/faucet).
2. Create or restore a wallet. For a new seed wallet, write the seed phrase down on paper and never store it digitally. Restore accepts a seed phrase, manual multisig xpubs, a descriptor (watch-only or multisig), or an existing `.wallet` file.
3. Choose an address type. Native SegWit is the default.

hax connects to Electrum by default. Try testnet4 first.

## Key bindings

Press `?` on the Dashboard for the full help screen.

| Key | Action |
|---|---|
| `r`, `s`, `h`, `a`, `u`, `F`, `t`, `?` | Receive, Send, History, Addresses, UTXOs, Fees, Settings, Help |
| `↑/↓` or `j/k`, `enter` | Move through the Dashboard menu and open the selected screen |
| `L` | Switch wallet: lock the current wallet and choose another from the unlock screen |
| `z` | Toggle stealth mode (hide amounts on overview screens) |
| `T` | Re-trust a changed server key when the Dashboard prompts |
| `esc` | Go back or cancel |
| `q` | Go back on most screens; quit from the Dashboard |
| `ctrl+c` | Quit |

| Screen | Keys |
|---|---|
| Receive | `←/→` previous/next address (stops at the gap limit); `c` copy; `v` verify on a hardware device. A used address shows a warning and points to a fresh one. |
| History | `/` search; `enter` open in block explorer; `v` transaction flow; `e` edit label; `E` export BIP-329 labels; `K` export Koinly CSV; `c` copy txid; `b` speed up a pending transaction; `1-6` sort; `f`/`x` cycle type/status filters; `[/]` or `←/→` page; `+/-` resize sorted column; `r` refresh |
| Addresses | `tab` receive/change; `↑/↓` navigate; `c` copy; `e` edit label; `s` sign a message with the selected address (BIP322 simple, native SegWit and Taproot seed wallets); `v` verify on a hardware device; `r` refresh |
| UTXOs | `/` search by address, label or txid; `e` edit label; `f` freeze/unfreeze; `c` copy outpoint; `1/2` sort by value/age; `←/→` page; `r` refresh |
| Fees | `r` refresh fee estimates and the mempool fee histogram (Electrum, on taller terminals) |
| Settings | `b` backend and connection; `x` connection diagnostics; `d` descriptor; `l` import BIP-329 labels; `B` export unified backup; `u` display unit; `g` gap limit; `L` switch wallet; `c` copy xpub (single-sig); `m` reveal seed (software seed wallets); `i` cosigners (multisig) or import seed (watch-only); `w` Coldcard multisig config (multisig) |
| Descriptor | `←/→` switch account; `c` copy; `e` export (`.txt`, or `.json` multisig config); `a` export all accounts |

Descriptor import runs during restore: choose Import from Descriptor. hax checks the descriptor's network before asking for a name and password, and the review shows the derivation path and first address to compare with the other wallet.

### Send

Send accepts a BIP21 `bitcoin:` URI or an address at step 1. Amounts accept thousands separators and are shown grouped while typing.

| Step | Keys |
|---|---|
| 1. Address | `ctrl+v` paste address, BIP21 URI or PSBT; `i` import PSBT file; `enter` continue |
| 2. Amount | `tab` toggle BTC/sats; `m` send max |
| 3. Recipients | `↑/↓` select; `a` or `+` add recipient; `d`/`delete`/`backspace` remove |
| 4. Coins | `space`/`enter` toggle coin; `a` select all; `n` clear; `f` freeze selected coin; `tab` continue |
| 5. Fee | `↑/↓` preset; `c` custom sat/vB. Shows the fee source and estimate age. |
| 6. Review | `enter` open Sign & Broadcast; `v` inspect transaction flow. Shows the privacy check. |

Sign & Broadcast:

| Key | Action |
|---|---|
| `s` | Sign with local wallet keys when available |
| `h` | Sign with a hardware wallet through HWI |
| `q` | Show the PSBT as QR: `1` BC-UR (multi-part when needed), `2` BBQr |
| `f` | Save PSBT to file |
| `i` | Import a signed PSBT file |
| `u` | Paste a signed PSBT as base64, hex or multi-part UR |
| `c` | Copy PSBT |
| `b` | Broadcast once fully signed |
| `v` | Inspect transaction flow |

## Backends

hax can use an Electrum server over TLS, with optional Tor SOCKS5, or your own Bitcoin Core node over JSON-RPC. Full history from Bitcoin Core needs `-blockfilterindex=1`.

hax uses Electrum by default. Change the backend or server in Settings (`b`). Connection setup lists recent servers only for the open wallet's network, asks before removing one, and keeps the current server if a switch fails. hax connects only to the server you choose or the network default; it never switches servers or networks automatically. Settings `x` shows connection diagnostics (server, version, block height, last sync, latency and certificate pin).

Bitcoin Core connections can use the node's cookie file instead of a username and password. Enter the path in the Cookie file field, or set `rpc.cookie_file` in `~/.hax/config.json`; it takes precedence over `rpc.username` and `rpc.password`. `~/` expands to your home directory. Common default locations are `~/.bitcoin/.cookie` for mainnet, `~/.bitcoin/testnet4/.cookie` for testnet4, and `~/Library/Application Support/Bitcoin/.cookie` on macOS. hax reads the cookie on connect and re-reads it if Core restarts and the credentials change.

## Configuration

All state lives in `~/.hax/`:

| Path | Contents |
|---|---|
| `~/.hax/<name>.wallet` | Encrypted wallet (seed, optional passphrase, accounts, labels, cache) |
| `~/.hax/known_servers.json` | Trusted Electrum server keys |
| `~/.hax/config.json` | Backend selection, display unit, gap limit, recent servers, `explorer_url`, `auto_lock_minutes`, `stealth_mode` |
| `~/.hax/*` exports | Labels, Koinly CSV, backups and descriptors (`0600`) |

An unlocked wallet auto-locks after 10 idle minutes by default. Set `auto_lock_minutes` in `config.json` to change the timeout, or a negative value to disable it. Stealth mode (`z`) writes `stealth_mode`.

### Block explorer links

By default, hax opens `mempool.space` for a transaction when you press `enter` in History or on the send complete screen. hax never fetches the explorer itself; it only hands the link to your browser.

Set `explorer_url` in `~/.hax/config.json` to use a self-hosted mempool instance:

```json
{
  "explorer_url": "https://mempool.example.com/tx/{txid}"
}
```

The template must start with `https://` or `http://` and contain `{txid}`. Set it to `"off"` to disable explorer links:

```json
{
  "explorer_url": "off"
}
```

## Debug logging

Set `DEBUG=1` to write a debug log. Never share debug logs publicly without reviewing them first.

Wallet storage and encryption details are in [security-model.md](security-model.md). USB hardware wallet setup is covered in [hardware-wallet-compatibility.md](hardware-wallet-compatibility.md).
