# Test Run Guide

## Current state
The binary is already built and a test was already run successfully.
- Binary: `go-egem-1.0.3-syrius/build/bin/egem`
- Testnet data: `/tmp/pp-test-node` (already initialised)

---

## Prerequisites

### Go (already installed)
```bash
export PATH=$HOME/go-install/go/bin:$PATH
go version   # go1.21.13 linux/amd64
```
If Go is missing, reinstall:
```bash
curl -LO https://go.dev/dl/go1.21.13.linux-amd64.tar.gz
mkdir -p ~/go-install && tar -C ~/go-install -xzf go1.21.13.linux-amd64.tar.gz
export PATH=$HOME/go-install/go/bin:$PATH
```

### Build tools (for CGO — the C vendored libraries)
```bash
sudo apt install build-essential
```

---

## Level 1 — Algorithm unit tests (pure Go, no external deps)

Tests the core ProgPoW kernel (keccak_f800, KISS99, math ops, full hash pipeline).

```bash
cd /home/elect96/Documents/prog-pow-convert/testbench
export PATH=$HOME/go-install/go/bin:$PATH
go test -v ./...
```

All 20 tests pass in ~5ms. Key output:
```
--- PASS: TestKeccakF800Determinism
--- PASS: TestProgpowLoopPeriodSensitivity   (different periods → different programs)
--- PASS: TestFullHashDeterminism
--- PASS: TestPrintSummary
  seed  : 0x6c11f607105fa183...
  mix   : 0x7d54a284d8d07ca0...
  final : 0x3a18b3c787509f53...
PASS  ok  progpow-testbench  0.005s
```

Benchmarks:
```bash
go test -bench=. -benchtime=3s ./...
# BenchmarkFullHashPipeline-12    24337    138490 ns/op    (~7200 hashes/sec CPU, stub DAG)
```

---

## Level 2 — Build the node binary

```bash
export PATH=$HOME/go-install/go/bin:$PATH
export GO111MODULE=off
BASE=/home/elect96/Documents/prog-pow-convert/go-egem-1.0.3-syrius

mkdir -p "$BASE/build/_workspace/src/github.com/TeamEGEM"
[ ! -L "$BASE/build/_workspace/src/github.com/TeamEGEM/go-egem" ] && \
  ln -s "$BASE" "$BASE/build/_workspace/src/github.com/TeamEGEM/go-egem"

export GOPATH="$BASE/build/_workspace:$BASE/vendor"
go build -o $BASE/build/bin/egem github.com/TeamEGEM/go-egem/cmd/egem

$BASE/build/bin/egem version
# Version: 1.0.3-syrius
```

The only output during build is a C warning from `gopkg.in/olebedev/go-duktape.v3` — this is a vendored library we didn't touch. Not an error.

---

## Level 3 — Private testnet (already run, repeat steps here)

### 3a. Create a ProgPoW genesis
```bash
cat > /tmp/genesis-progpow.json << 'EOF'
{
  "config": {
    "chainId": 1988,
    "homesteadBlock": 0,
    "eip150Block": 0,
    "eip155Block": 0,
    "eip158Block": 0,
    "byzantiumBlock": 0,
    "progpow": { "period": 10 }
  },
  "difficulty": "0x400",
  "gasLimit": "0x8000000",
  "alloc": {}
}
EOF
```
> Key: `"progpow": { "period": 10 }` — this is what tells the engine to use ProgPoW. Do NOT include `"ethash"`.

### 3b. Initialise the node
```bash
EGEM=/home/elect96/Documents/prog-pow-convert/go-egem-1.0.3-syrius/build/bin/egem
$EGEM --datadir /tmp/pp-test-node init /tmp/genesis-progpow.json
# Expected: Successfully wrote genesis state  hash=d1a12d…4c8725
```

### 3c. Run and mine (fake PoW — instant block sealing)
```bash
$EGEM --datadir /tmp/pp-test-node \
      --networkid 1988 \
      --fakepow \
      --mine \
      --minerthreads 1 \
      --etherbase 0x0000000000000000000000000000000000000001 \
      --nodiscover --maxpeers 0 \
      console
```

In the console, verify:
```js
eth.blockNumber          // increases every few seconds
eth.getBlock("latest")   // mixHash is non-zero (e.g. 0x33add3…)
eth.getBlock(1).miner    // 0x0000000000000000000000000000000000000001
```

Expected log output:
```
WARN  ProgPoW used in fake mode
INFO  Commit new mining work          number=1
INFO  Successfully sealed new block   number=1  hash=33add3…37b531
INFO  Successfully sealed new block   number=2  hash=98e3da…2e1c3c
...
```

### 3d. Multi-node testnet (3 nodes)
```bash
# Terminal 1 — mining node
$EGEM --datadir /tmp/pp1 init /tmp/genesis-progpow.json
$EGEM --datadir /tmp/pp1 --networkid 1988 --fakepow --mine \
      --etherbase 0x0000000000000000000000000000000000000001 \
      --port 30303 --nodiscover console

# Terminal 2
$EGEM --datadir /tmp/pp2 init /tmp/genesis-progpow.json
$EGEM --datadir /tmp/pp2 --networkid 1988 --port 30304 --nodiscover console

# Terminal 3
$EGEM --datadir /tmp/pp3 init /tmp/genesis-progpow.json
$EGEM --datadir /tmp/pp3 --networkid 1988 --port 30305 --nodiscover console

# In each console — connect to node 1:
admin.addPeer("enode://<NODE1_ENODE_ID>@127.0.0.1:30303")

# Get node 1's enode from its console:
admin.nodeInfo.enode
```

---

## Level 4 — Real CPU/GPU mining (before mainnet)

Before real mining works, the stub DAG must be replaced in `getDAGSlice()`:

```go
// In go-egem-1.0.3-syrius/consensus/progpow/progpow.go
// Replace the stub with:
func (p *ProgPoW) getDAGSlice(blockNumber uint64) []uint32 {
    dataset := ethash.MakeDataset(blockNumber, p.config.DatasetDir)
    return dataset.AsUint32Slice()
}
```

Then rebuild and point a ProgPoW-compatible GPU miner at the node:
```bash
# ethminer with ProgPoW support
ethminer -P stratum://0x<WALLET>@127.0.0.1:8545

# Or use T-Rex / TeamRedMiner with --algo progpow
```

---

## Quick reference

| Command | Purpose |
|---------|---------|
| `go test -v ./...` in `testbench/` | Verify core algorithm (no node needed) |
| `egem ... --fakepow --mine` | Instant sealing, verify chain works |
| `eth.blockNumber` in console | Check blocks are being produced |
| `eth.getBlock("latest").mixHash` | Verify ProgPoW mix digest is set |
| `egem version` | Confirm binary is built correctly |

| Mode | Flag | Use case |
|------|------|----------|
| Fake PoW | `--fakepow` | Development, testing — seals instantly |
| Real ProgPoW | *(no flag)* | Production — requires real DAG (~1 GB) |
