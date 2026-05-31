# eth-pow

A toy Proof-of-Work blockchain written in Go, modelled after a simplified Ethereum. Built for learning purposes — the full stack from cryptography to P2P networking is implemented from scratch.

## Features

- **Three node types** — Miner (produces blocks), Full Node (validates the complete chain), Light Node (headers + Merkle proofs only)
- **SHA-256 PoW consensus** — difficulty = number of leading hex `0`s required in the block hash
- **Account model** — balance + nonce per address, similar to Ethereum
- **Ed25519 signatures** — every transaction is signed and verified
- **Merkle trees** — transaction root and account state root
- **LevelDB persistence** — atomic batch writes; state survives restarts
- **JSON-based P2P protocol** — length-prefixed TCP framing, peer discovery via gossip
- **JSON-RPC 2.0 HTTP interface** — standard `eth_*` methods

## Architecture

```
eth-pow/
├── cmd/
│   ├── fullnode/   ← Full node entry point
│   ├── miner/      ← Miner entry point
│   └── lightnode/  ← Light node entry point
├── core/           ← Block, transaction, state, blockchain logic
├── consensus/      ← PoW mining, difficulty adjustment
├── p2p/            ← TCP server, peer management, wire protocol
├── node/           ← Node orchestration (Full / Miner / Light)
├── rpc/            ← JSON-RPC HTTP server
├── mempool/        ← Pending transaction pool
├── storage/        ← LevelDB wrapper
├── crypto/         ← SHA-256 hashing, Ed25519 keys
├── merkle/         ← Merkle tree construction and proof verification
└── config/         ← Environment variable configuration
```

## Quick Start

### Requirements

- Go 1.21+
- Docker + Docker Compose

### Run locally

```bash
go mod tidy
go test ./...
go build ./cmd/miner
go build ./cmd/fullnode
go build ./cmd/lightnode
```

### Run the full network with Docker

```bash
docker compose build
docker compose up -d

# Follow logs
docker compose logs -f

# Check block heights on each node (ports 8545–8548)
make status

# Stop
docker compose down
```

### Network topology

| Node | RPC Port | P2P Port | Role |
|------|----------|----------|------|
| miner | 8545 | 30303 | Mines blocks continuously |
| fullnode1 | 8546 | 30304 | Syncs from miner, validates everything |
| fullnode2 | 8547 | 30305 | Syncs from miner, validates everything |
| lightnode | 8548 | 30306 | Stores headers only, verifies via Merkle proofs |

## Configuration

All settings are read from environment variables.

| Variable | Description | Default |
|----------|-------------|---------|
| `NODE_TYPE` | `full` / `miner` / `light` | — |
| `DATA_DIR` | LevelDB storage path | — |
| `P2P_PORT` | P2P listen port | — |
| `RPC_PORT` | RPC listen port | — |
| `BOOT_PEERS` | Comma-separated seed peers (e.g. `miner:30303`) | — |
| `DIFFICULTY` | PoW difficulty (number of leading zero hex chars) | `4` |

## RPC API

Send JSON-RPC 2.0 requests to `http://localhost:<RPC_PORT>/rpc`.

```bash
# Get current block height
curl -X POST http://localhost:8545/rpc \
  -H "Content-Type: application/json" \
  -d '{"jsonrpc":"2.0","method":"eth_blockNumber","params":[],"id":1}'

# Get account balance
curl -X POST http://localhost:8545/rpc \
  -H "Content-Type: application/json" \
  -d '{"jsonrpc":"2.0","method":"eth_getBalance","params":["<hex-address>"],"id":1}'

# Get block by number
curl -X POST http://localhost:8545/rpc \
  -H "Content-Type: application/json" \
  -d '{"jsonrpc":"2.0","method":"eth_getBlockByNumber","params":[1],"id":1}'
```

| Method | Description |
|--------|-------------|
| `eth_blockNumber` | Current chain head height |
| `eth_getBalance` | Account balance |
| `eth_sendTransaction` | Submit a signed transaction |
| `eth_getBlockByNumber` | Fetch a block by number |
| `eth_getTransactionByHash` | Fetch a transaction by hash |

## Known Limitations

This is a learning project — it deliberately omits production concerns.

| Limitation | Notes |
|------------|-------|
| No uncle blocks | Orphaned blocks are discarded; no uncle rewards |
| No gas / fees | Mempool has no spam protection |
| No chain reorg | Fork resolution is minimal |
| Unencrypted P2P | No TLS; vulnerable to MITM on untrusted networks |
| No peer scoring | Misbehaving peers are not penalised |
| No persistent mempool | Pending transactions are lost on restart |
| Fixed genesis allocation | Only genesis accounts have initial balances |

## License

MIT
