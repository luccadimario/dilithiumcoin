# Dilithium

A quantum-safe, peer-to-peer cryptocurrency blockchain implementation in Go with competitive proof-of-work mining.

**Token Symbol:** DLT
**Tagline:** Quantum-Safe. Decentralized. Revolutionary.

## Quantum Safety

Dilithium is one of the first blockchains with **native post-quantum cryptographic signatures**. All transactions are signed using **CRYSTALS-Dilithium Mode3** (round 3 of the scheme NIST standardized as ML-DSA in FIPS 204), at **NIST security level 3**. This means Dilithium wallets and transactions are resistant to attacks from both classical and quantum computers.

| Property | Value |
|----------|-------|
| Algorithm | CRYSTALS-Dilithium Mode3 |
| Security Level | NIST Level 3 (192-bit quantum-safe) |
| Public Key Size | 1,952 bytes |
| Private Key Size | 4,000 bytes |
| Signature Size | 3,293 bytes |
| Library | [Cloudflare CIRCL](https://github.com/cloudflare/circl) |

## Features

- **Post-Quantum Security** - CRYSTALS-Dilithium Mode3 signatures (the scheme behind NIST's ML-DSA)
- **Proof-of-Work Mining** - SHA-256 based mining with configurable difficulty
- **Competitive Mining** - Multiple nodes compete to mine blocks; first valid block wins
- **P2P Networking** - Nodes automatically sync and broadcast transactions/blocks
- **Automatic Mining** - Nodes can auto-mine when transactions are pending
- **Wallet Management** - Quantum-safe Dilithium key pairs for signing transactions
- **REST API** - HTTP endpoints for interacting with the node
- **UPnP Support** - Automatic port forwarding for easier connectivity
- **Cross-Platform** - Builds for Linux, macOS, and Windows (amd64/arm64)

## Launch and Distribution

- **No premine, no ICO, no dev fee.** The genesis block has no transactions; every DLT in existence is a 50 DLT block reward. Supply at any height is exactly 50 DLT x height, which anyone can check from the chain.
- **Launch:** the public network started on **February 13, 2026** (block 1). The genesis block carries a fixed placeholder timestamp (February 1, 2025) from when the protocol was designed; nothing was mined before February 13, 2026.
- **Supply:** 25,000,000 DLT max, 50 DLT per block, halving every 250,000 blocks.
- **Holders:** the full breakdown, including the developer's own address and balance, is at [dilithiumcoin.com/distribution](https://dilithiumcoin.com/distribution).

## Audits and Review

Consensus rules, the full supply history and every block's proof of work have been checked by replaying the entire chain from genesis ([`chainaudit_test.go`](chainaudit_test.go)). Review and bug reports are welcome; see [SECURITY.md](SECURITY.md) for security issues.

## Quick Start

### Download

Get the bundle for your platform from the [latest release](../../releases/latest). It unpacks to a folder with the node, CLI and miners, ready to run:

| Platform | Bundle |
|----------|--------|
| macOS (Apple Silicon) | [`dilithium-macos-arm64.tar.gz`](../../releases/latest/download/dilithium-macos-arm64.tar.gz) |
| macOS (Intel) | [`dilithium-macos-amd64.tar.gz`](../../releases/latest/download/dilithium-macos-amd64.tar.gz) |
| Linux (x64) | [`dilithium-linux-amd64.tar.gz`](../../releases/latest/download/dilithium-linux-amd64.tar.gz) |
| Linux (ARM64, Raspberry Pi) | [`dilithium-linux-arm64.tar.gz`](../../releases/latest/download/dilithium-linux-arm64.tar.gz) |
| Windows (x64) | [`dilithium-windows-amd64.zip`](../../releases/latest/download/dilithium-windows-amd64.zip) |

```bash
tar xzf dilithium-macos-arm64.tar.gz && cd dilithium-macos-arm64
xattr -dr com.apple.quarantine .   # macOS only, once
```

<details>
<summary>Individual binaries</summary>

Every program is also published on its own, for scripts or if you only need one:

| Platform | Node | CLI | Miner | CPU/GPU Miner |
|----------|------|-----|-------|---------------|
| macOS (Apple Silicon) | `dilithium-darwin-arm64` | `dilithium-cli-darwin-arm64` | `dilithium-miner-darwin-arm64` | `dilithium-cpu-gpu-miner-darwin-arm64` |
| macOS (Intel) | `dilithium-darwin-amd64` | `dilithium-cli-darwin-amd64` | `dilithium-miner-darwin-amd64` | `dilithium-cpu-gpu-miner-darwin-amd64` |
| Linux (x64) | `dilithium-linux-amd64` | `dilithium-cli-linux-amd64` | `dilithium-miner-linux-amd64` | `dilithium-cpu-gpu-miner-linux-amd64` |
| Linux (ARM64) | `dilithium-linux-arm64` | `dilithium-cli-linux-arm64` | `dilithium-miner-linux-arm64` | `dilithium-cpu-gpu-miner-linux-arm64` |
| Windows (x64) | `dilithium-windows-amd64.exe` | `dilithium-cli-windows-amd64.exe` | `dilithium-miner-windows-amd64.exe` | `dilithium-cpu-gpu-miner-windows-amd64.exe` |

To use them with the commands below, keep the miner in the same folder as the node and give them the short names:

```bash
chmod +x dilithium-*
for f in dilithium-*-*64; do mv "$f" "${f%-*-*}"; done
xattr -d com.apple.quarantine dilithium*   # macOS only
```

</details>

### Miners

| Miner | Language | Description |
|-------|----------|-------------|
| `cmd/dilithium-miner` | Go | Simple reference CPU miner (about 18x slower than the CPU/GPU miner). |
| `cmd/dilithium-cpu-gpu-miner` | Go | **Recommended.** Fast midstate CPU miner with optional CUDA GPU support. Pre-built binaries run in CPU mode. |
| `cmd/dilithium-gpu-miner` | Rust+CUDA | **Recommended for GPU mining.** Highest performance on NVIDIA GPUs. |

> **GPU Miner (Rust+CUDA)**: Recommended for maximum GPU hashrate. Requires Rust toolchain and CUDA Toolkit — see [GPU Miner docs](cmd/dilithium-gpu-miner/README.md).
>
> **CPU/GPU Miner (Go)**: Pre-built binaries run in CPU mode. For NVIDIA GPU acceleration, build locally with CUDA — see [CPU/GPU Miner docs](cmd/dilithium-cpu-gpu-miner/README.md).

### Build from Source

```bash
git clone https://github.com/luccadimario/dilithiumcoin.git
cd dilithiumcoin
./build.sh
```

Requires Go 1.25 or later.

### Run a Node

```bash
# Start a node with auto-mining
./dilithium --port 1701 --api-port 8001 --auto-mine --miner YOUR_WALLET_ADDRESS

# Connect to an existing node
./dilithium --port 5002 --api-port 8002 --connect PEER_IP:1701 --auto-mine --miner YOUR_WALLET_ADDRESS
```

### Create a Wallet

```bash
./dilithium-cli init      # new wallet; write down the 24 words
```

### Start Mining

```bash
# Recommended: the fast CPU miner. Starts an embedded node by itself.
./dilithium-cpu-gpu-miner --address YOUR_WALLET_ADDRESS --threads 4

# Or connect to your own node
./dilithium-cpu-gpu-miner --no-node --node http://localhost:8001 --address YOUR_WALLET_ADDRESS

# Measure your hashrate
./dilithium-cpu-gpu-miner --benchmark
```

### GPU Mining (NVIDIA)

**Option A: Rust+CUDA miner (recommended)**
```bash
cd cmd/dilithium-gpu-miner
cargo build --release
./target/release/dilithium-gpu-miner --address YOUR_WALLET_ADDRESS
```

**Option B: Go hybrid miner with CUDA**
```bash
cd cmd/dilithium-cpu-gpu-miner
make gpu SM=86    # Set SM for your GPU architecture
./dilithium-cpu-gpu-miner --gpu --address YOUR_WALLET_ADDRESS
```

See [GPU Miner README](cmd/dilithium-gpu-miner/README.md) or [CPU/GPU Miner README](cmd/dilithium-cpu-gpu-miner/README.md) for full docs.

### Send a Transaction

```bash
./dilithium-cli send RECIPIENT_ADDRESS 10
```

## Node Flags

```
dilithium [flags]

Flags:
  --port string       P2P port (default "1701")
  --api-port string   HTTP API port (default "8001")
  --difficulty int    Mining difficulty (default 6)
  --connect string    Peer address to connect to (e.g., "192.168.1.10:1701")
  --miner string      Your wallet address for mining rewards
  --auto-mine         Enable automatic mining
  --data-dir string   Data directory path
  --testnet           Run on testnet
  --no-seeds          Don't connect to seed nodes (for local testing)
  --version           Show version and exit
```

## CLI Commands

```
dilithium-cli wallet create                Create a new wallet
dilithium-cli wallet info                  Display wallet information
dilithium-cli address                      Show wallet address
dilithium-cli balance                      Check wallet balance
dilithium-cli send <addr> <amount>         Send DLT to an address
dilithium-cli tx sign [flags]              Sign a transaction
```

## Miner Flags

```
dilithium-miner [flags]

Flags:
  --miner string      Miner wallet address
  --node string       Node API URL (if not set, an embedded node is started)
  --no-node           Disable embedded node (requires --node)
  --threads int       Number of mining threads (default 1)
  --wallet string     Wallet directory (auto-detect address)
  --version           Show version
```

The miner automatically starts an embedded `dilithium` node if no `--node` URL is provided. Both binaries must be in the same directory (or the node binary must be in your PATH).

## CPU/GPU Miner Flags

```
dilithium-cpu-gpu-miner [flags]

Flags:
  --address string    Mining reward address (auto-detected from wallet if not set)
  --wallet string     Wallet directory (default "~/.dilithium/wallet")
  --node string       Node API URL (if not set, an embedded node is started)
  --no-node           Disable embedded node (requires --node)
  --peer string       Seed peer for embedded node
  --threads int       CPU mining thread count (default: all CPUs)
  --gpu               Enable NVIDIA GPU mining (requires CUDA build)
  --device int        GPU device ID (default 0)
  --batch-size int    Nonces per GPU kernel launch (default 67108864)
  --pool string       Pool address for pool mining (host:port)
  --benchmark         Run hashrate benchmark and exit
  --version           Show version
```

The CPU/GPU miner is self-contained — copy `cmd/dilithium-cpu-gpu-miner/` to any machine and build with `make gpu SM=86` for CUDA support. Pre-built binaries from releases run in CPU mode.

For best GPU performance, use the Rust+CUDA miner instead: `cmd/dilithium-gpu-miner/`.

## API Endpoints

| Method | Endpoint | Description |
|--------|----------|-------------|
| GET | `/chain` | Get the full blockchain |
| GET | `/status` | Node status and statistics |
| GET | `/peers` | List connected peers |
| GET | `/mempool` | View pending transactions |
| POST | `/transaction` | Submit a signed transaction |
| POST | `/mine?miner=ADDRESS` | Manually mine pending transactions |
| POST | `/add-peer?address=IP:PORT` | Connect to a new peer |

### Example API Usage

```bash
# Check blockchain
curl http://localhost:8001/chain

# View node status
curl http://localhost:8001/status

# Submit a transaction
curl -X POST http://localhost:8001/transaction \
  -H "Content-Type: application/json" \
  -d '{
    "from": "abc123...",
    "to": "def456...",
    "amount": 10.0,
    "timestamp": 1234567890,
    "signature": "..."
  }'

# Connect to a peer
curl -X POST "http://localhost:8001/add-peer?address=192.168.1.10:1701"
```

## Running a Network

### Single Machine (Testing)

```bash
# Terminal 1 - First node
./dilithium --port 1701 --api-port 8001 --auto-mine --miner wallet1

# Terminal 2 - Second node (connects and competes)
./dilithium --port 5002 --api-port 8002 --connect localhost:1701 --auto-mine --miner wallet2

# Terminal 3 - Submit transactions
curl -X POST http://localhost:8001/transaction \
  -H "Content-Type: application/json" \
  -d '{"from":"alice","to":"bob","amount":10,"timestamp":1234567890,"signature":"sig1"}'
```

### Multiple Machines

```bash
# Machine A (first node - share your IP with others)
./dilithium --port 1701 --api-port 8001 --auto-mine --miner your_address

# Machine B (connect to Machine A)
./dilithium --port 1701 --api-port 8001 --connect MACHINE_A_IP:1701 --auto-mine --miner your_address
```

## How Mining Works

1. Transactions are submitted to any node and broadcast to all peers
2. Transactions collect in each node's mempool
3. When auto-mining is enabled, nodes continuously attempt to mine blocks
4. Mining involves finding a hash with N leading zeros (proof-of-work)
5. The first node to find a valid hash broadcasts the block
6. Other nodes verify and accept the block, abandoning their mining attempt
7. The winning miner receives a reward (10 DLT by default)
8. All nodes sync to the longest valid chain

## Project Structure

```
dilithiumcoin/
├── main.go           # Node entry point and CLI flags
├── blockchain.go     # Block and blockchain implementation
├── transaction.go    # Transaction structure and validation
├── network.go        # P2P networking and message handling
├── wallet.go         # Wallet and cryptographic signing
├── api.go            # HTTP REST API server
├── config.go         # Node configuration
├── mempool.go        # Transaction mempool
├── message.go        # P2P message types
├── peer.go           # Peer management
├── upnp.go           # UPnP port forwarding
├── build.sh          # Multi-platform build script
├── cmd/
│   ├── dilithium-cli/        # CLI tool
│   ├── dilithium-miner/      # Standalone CPU miner
│   ├── dilithium-cpu-gpu-miner/  # Go hybrid miner (optimized CPU + optional CUDA GPU)
│   └── dilithium-gpu-miner/     # Rust+CUDA GPU miner (recommended)
└── dist/             # Built binaries (see Releases)
```

## Configuration

### Mining Difficulty

The `--difficulty` flag controls how hard it is to mine a block. Each increment roughly doubles the mining time:

| Difficulty | Leading Zeros | Approximate Time |
|------------|---------------|------------------|
| 3 | `000...` | ~1 second |
| 4 | `0000...` | ~10 seconds |
| 5 | `00000...` | ~1-2 minutes |
| 6 | `000000...` | ~10-20 minutes |

### Port Forwarding

For nodes to connect over the internet:

1. **UPnP** - If your router supports UPnP, port forwarding is automatic
2. **Manual** - Forward the P2P port (default 1701) to your machine

## License

MIT License. See [LICENSE](LICENSE).

## Contributing

Contributions are welcome! Please open an issue or submit a pull request.
