# Usage

hax is a terminal application. Start it with:

```bash
hax
```

## First run

On first run, hax asks you to pick a network (mainnet or testnet4) and a backend (Electrum or Bitcoin Core RPC). Then you can create or restore a wallet:

1. Create a wallet, write the seed phrase down on paper. Never store it digitally.
2. Choose an address type. Native SegWit is the default.
3. Pick mainnet or testnet4. For testnet4 coins, use a faucet such as [mempool.space/testnet4/faucet](https://mempool.space/testnet4/faucet).
4. Use `r` to receive, `s` to send, `h` for history, `u` for UTXOs, `t` for settings, and `?` for all key bindings.

Try testnet4 first.

## Key bindings

| Key | Screen |
|---|---|
| `r` | Receive |
| `s` | Send |
| `h` | History |
| `u` | UTXOs |
| `t` | Settings |
| `?` | Help and all key bindings |

## Backends

hax can use an Electrum server over TLS, with optional Tor SOCKS5, or your own Bitcoin Core node over JSON-RPC. Full history from Bitcoin Core needs `-blockfilterindex=1`.

You choose the backend on first run and can change it in Settings.

Bitcoin Core connections can use the node's cookie file instead of a username and password. Enter the path in the Cookie file field, or set `rpc.cookie_file` in `~/.hax/config.json`; it takes precedence over `rpc.username` and `rpc.password`. `~/` expands to your home directory. Common default locations are `~/.bitcoin/.cookie` for mainnet, `~/.bitcoin/testnet4/.cookie` for testnet4, and `~/Library/Application Support/Bitcoin/.cookie` on macOS. hax reads the cookie on connect and re-reads it if Core restarts and the credentials change.

## Configuration

All state lives in `~/.hax/`:

| Path | Contents |
|---|---|
| `~/.hax/<name>.wallet` | Encrypted wallet (seed, optional passphrase, accounts, labels, cache) |
| `~/.hax/known_servers.json` | Trusted Electrum server keys |
| `~/.hax/config.json` | Backend selection, display unit, gap limit, recent servers |
| `~/.hax/*_labels_bip329.jsonl`, `~/.hax/*_koinly.csv` | Exports (`0600`) |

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
