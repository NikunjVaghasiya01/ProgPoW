# Testing & Build Guidelines

---

## Part 1 — Build

### Prerequisites

| Requirement | Version | Install |
|-------------|---------|---------|
| Go | 1.21.13 | See below |
| GCC + build tools | any modern | `sudo apt install build-essential` |
| Git | any | `sudo apt install git` |

GCC is required because the project vendors a C library (`gopkg.in/olebedev/go-duktape.v3`).

#### Install Go (no root required)
```bash
curl -LO https://go.dev/dl/go1.21.13.linux-amd64.tar.gz
mkdir -p ~/go-install
tar -C ~/go-install -xzf go1.21.13.linux-amd64.tar.gz

# Add to PATH — put this in ~/.bashrc to make it permanent
export PATH=$HOME/go-install/go/bin:$PATH

go version
# go version go1.21.13 linux/amd64
```

---

### Why the project uses GOPATH mode (not Go modules)

`go-egem-1.0.3-syrius` predates Go modules. It uses:
- A `vendor/` directory for all third-party dependencies
- A workspace symlink at `build/_workspace/src/github.com/TeamEGEM/go-egem → (repo root)`
- `GO111MODULE=off` to force legacy GOPATH mode

The `build/env.sh` script in the repo sets this up automatically. We replicate it manually below.

---

### One-time workspace setup

Run this **once** after cloning/extracting the source:

```bash
BASE=/home/elect96/Documents/prog-pow-convert/go-egem-1.0.3-syrius

mkdir -p "$BASE/build/_workspace/src/github.com/TeamEGEM"

# Create symlink so Go can find the package as github.com/TeamEGEM/go-egem
ln -s "$BASE" "$BASE/build/_workspace/src/github.com/TeamEGEM/go-egem"
```

Verify:
```bash
ls -la $BASE/build/_workspace/src/github.com/TeamEGEM/
# lrwxrwxrwx  go-egem -> /home/elect96/Documents/prog-pow-convert/go-egem-1.0.3-syrius
```

---

### Build the node binary

```bash
export PATH=$HOME/go-install/go/bin:$PATH
export GO111MODULE=off
BASE=/home/elect96/Documents/prog-pow-convert/go-egem-1.0.3-syrius
export GOPATH="$BASE/build/_workspace:$BASE/vendor"

go build -o $BASE/build/bin/egem github.com/TeamEGEM/go-egem/cmd/egem
```

**Output:** a 30 MB binary at `build/bin/egem`. The only output during build is a C `sprintf` warning from the vendored duktape library — this is not an error and does not affect the binary.

**Build times:**
| Scenario | Time |
|----------|------|
| Clean (no cache) | ~21 seconds |
| Incremental (packages unchanged) | ~0.1 seconds |

Verify:
```bash
$BASE/build/bin/egem version
# Egem
# Version: 1.0.3-syrius
# Architecture: amd64
# Protocol Versions: [63 62]
# Network Id: 1987
# Go Version: go1.21.13
```

---

### Build just the ProgPoW package (fast check after edits)

```bash
export PATH=$HOME/go-install/go/bin:$PATH
export GO111MODULE=off
BASE=/home/elect96/Documents/prog-pow-convert/go-egem-1.0.3-syrius
export GOPATH="$BASE/build/_workspace:$BASE/vendor"

go build github.com/TeamEGEM/go-egem/consensus/progpow
# No output = success
```

---

### Build other tools (optional)

Same GOPATH setup, just change the package path:

```bash
go build -o $BASE/build/bin/bootnode  github.com/TeamEGEM/go-egem/cmd/bootnode
go build -o $BASE/build/bin/evm       github.com/TeamEGEM/go-egem/cmd/evm
go build -o $BASE/build/bin/abigen    github.com/TeamEGEM/go-egem/cmd/abigen
```

---

## Part 2 — Testing

There are three levels of testing, from fastest to most complete.

---

### Level 1 — Algorithm unit tests (pure Go, ~5ms, no node required)

**What it tests:** every component of the ProgPoW kernel in isolation — keccak_f800, KISS99 PRNG, all 11 math ops, 4 merge ops, program generation, the full DAG loop, and the complete hash pipeline.

**Location:** `testbench/` — a standalone Go module with zero external dependencies.

**Run:**
```bash
export PATH=$HOME/go-install/go/bin:$PATH
cd /home/elect96/Documents/prog-pow-convert/testbench

go test -v ./...
```

**Expected output (all 20 tests pass):**
```
--- PASS: TestKeccakF800Determinism          (same input always gives same seed)
--- PASS: TestKeccakF800NonZero              (zero input still produces non-zero output)
--- PASS: TestKeccakF800NonceSensitivity     (different nonces → different seeds)
--- PASS: TestKeccakF800HeaderSensitivity    (different headers → different seeds)
--- PASS: TestKeccakF800LongDiffersFromShort (short and long hash differ)
--- PASS: TestKISS99Determinism              (same seed → same sequence of 200 values)
--- PASS: TestKISS99Variance                 (100 draws produce ≥95 unique values)
--- PASS: TestMathOpAllSelectors             (all 11 math operations execute without panic)
--- PASS: TestMergeAllSelectors              (all 4 merge operations execute without panic)
--- PASS: TestBuildProgramDeterminism        (same period → same program)
--- PASS: TestBuildProgramRegBounds          (all register indices stay within [0, 32))
--- PASS: TestBuildProgramPeriodChangesProgram (period 0 ≠ period 1 program)
--- PASS: TestProgpowLoopDeterminism         (same inputs → same 8-word mix hash)
--- PASS: TestProgpowLoopNonZero             (mix is not all zeros)
--- PASS: TestProgpowLoopNonceSensitivity    (nonce 0 ≠ nonce 1 mix)
--- PASS: TestProgpowLoopPeriodSensitivity   (period 0 ≠ period 1 mix)
--- PASS: TestFullHashDeterminism            (full pipeline is deterministic)
--- PASS: TestFullHashNonceSensitivity       (nonce change affects final hash)
--- PASS: TestFullHashBlockSensitivity       (block 0 ≠ block 10 final hash)
--- PASS: TestFullHashNonZero               (final hash is not all zeros)
--- PASS: TestPrintSummary                  (prints hash values for manual inspection)
PASS
ok    progpow-testbench    0.005s
```

**Hash values printed by TestPrintSummary** (stub DAG, not mainnet values):
```
block=0, nonce=0
  seed  : 0x6c11f607105fa1831b653842f8c3441bb3d846a6e7f730ef5108947055bbe52b
  mix   : 0x7d54a284d8d07ca0e02dcf4f2075a7d2f0b77da553fcb14bd54616b984675ef3
  final : 0x3a18b3c787509f53ad77555e948461de86340b61f5a672ca84a8a1aa9d79cc95

block=10, nonce=0  (new period — different random program, same seed)
  mix   : 0x40f719f560ec90d2e0ad3399aef8273bbe734e2f8fd26d280bde75f39b04d0ee
  final : 0x373e8465fb7da1b8e938ad7f834fe9679328d04145e6357e2c33ee22c3b36fa7
```

**Run benchmarks:**
```bash
go test -bench=. -benchtime=3s -benchmem ./...
```
```
BenchmarkFullHashPipeline-12     24337    138490 ns/op    0 B/op    0 allocs/op
BenchmarkKeccakF800Short-12    1000000      3078 ns/op    0 B/op    0 allocs/op
BenchmarkProgpowLoop-12          25377    135563 ns/op    0 B/op    0 allocs/op
# ~7,200 hashes/sec single-threaded CPU with stub DAG
```

---

### Level 2 — Package compilation tests

**What it tests:** that all modified packages compile cleanly. Catches any import errors, type mismatches, or interface violations immediately.

**Run:**
```bash
export PATH=$HOME/go-install/go/bin:$PATH
export GO111MODULE=off
BASE=/home/elect96/Documents/prog-pow-convert/go-egem-1.0.3-syrius
export GOPATH="$BASE/build/_workspace:$BASE/vendor"

go build github.com/TeamEGEM/go-egem/consensus/progpow   && echo "progpow: OK"
go build github.com/TeamEGEM/go-egem/params               && echo "params:  OK"
go build github.com/TeamEGEM/go-egem/eth                  && echo "eth:     OK"
```

**Expected output:**
```
progpow: OK
params:  OK
eth:     OK
```
(The C warning from `duktape` on the `eth` line is not an error.)

---

### Level 3 — Existing test suite (regression check)

**What it tests:** the existing `ethash` and `params` packages to confirm our additions didn't break anything.

**Run:**
```bash
export PATH=$HOME/go-install/go/bin:$PATH
export GO111MODULE=off
BASE=/home/elect96/Documents/prog-pow-convert/go-egem-1.0.3-syrius
export GOPATH="$BASE/build/_workspace:$BASE/vendor"

go test github.com/TeamEGEM/go-egem/consensus/ethash   # ~6 seconds
go test github.com/TeamEGEM/go-egem/params
```

**Expected output:**
```
ok    github.com/TeamEGEM/go-egem/consensus/ethash    6.229s
ok    github.com/TeamEGEM/go-egem/params              0.001s
```

---

### Level 4 — Node smoke test (single node, fake PoW)

**What it tests:** the full stack — genesis parsing, engine selection, miner loop, block sealing, chain storage. Uses `--fakepow` so no real hashing is done; blocks seal instantly.

#### Step 1 — Create ProgPoW genesis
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

#### Step 2 — Initialise the data directory
```bash
EGEM=/home/elect96/Documents/prog-pow-convert/go-egem-1.0.3-syrius/build/bin/egem

rm -rf /tmp/pp-test-node
$EGEM --datadir /tmp/pp-test-node init /tmp/genesis-progpow.json
```
**Expected:**
```
INFO  Successfully wrote genesis state    hash=d1a12d…4c8725
```

#### Step 3 — Run and mine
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

**Expected log output:**
```
WARN  ProgPoW used in fake mode
INFO  Commit new mining work          number=1  txs=0  uncles=0
INFO  Successfully sealed new block   number=1  hash=33add3…37b531
INFO  Successfully sealed new block   number=2  hash=98e3da…2e1c3c
INFO  Successfully sealed new block   number=3  hash=d092ea…318465
...
```

#### Step 4 — Verify in the console
```js
// These commands run inside the egem console (the interactive JS prompt)
eth.blockNumber                      // must be > 0
eth.getBlock("latest").mixHash       // must be non-zero (e.g. 0x33add3…)
eth.getBlock(1).miner                // 0x0000000000000000000000000000000000000001
eth.getBlock(0).hash === eth.getBlock(1).parentHash   // must be true
```

**Pass criteria:**
- `eth.blockNumber` increases over time
- Every block's `mixHash` is non-zero
- Parent hash chain is consistent

---

### Level 5 — Multi-node testnet

**What it tests:** peer discovery, block propagation, chain synchronisation between nodes.

```bash
EGEM=/home/elect96/Documents/prog-pow-convert/go-egem-1.0.3-syrius/build/bin/egem

# Initialise 3 data directories
for i in 1 2 3; do
  rm -rf /tmp/pp$i
  $EGEM --datadir /tmp/pp$i init /tmp/genesis-progpow.json
done

# Terminal 1 — miner (port 30303)
$EGEM --datadir /tmp/pp1 --networkid 1988 --fakepow --mine \
      --etherbase 0x0000000000000000000000000000000000000001 \
      --port 30303 --nodiscover console

# Terminal 2 (port 30304)
$EGEM --datadir /tmp/pp2 --networkid 1988 --port 30304 --nodiscover console

# Terminal 3 (port 30305)
$EGEM --datadir /tmp/pp3 --networkid 1988 --port 30305 --nodiscover console
```

Connect nodes (run in each non-miner console):
```js
// Get miner's enode from Terminal 1:
admin.nodeInfo.enode
// Returns: "enode://abc123...@127.0.0.1:30303"

// In Terminal 2 and 3:
admin.addPeer("enode://abc123...@127.0.0.1:30303")

// After a few seconds, verify sync:
net.peerCount        // should be 1 or 2
eth.blockNumber      // should match Terminal 1
eth.syncing          // should be false when caught up
```

---

### Level 6 — EIP-1057 hash vector validation (future, requires real DAG)

**What it tests:** exact hash output correctness against the official ProgPoW specification.

This test cannot pass yet because `getDAGSlice()` in `consensus/progpow/progpow.go` returns a stub DAG. Once wired to the real Ethash DAG, run the vectors from:
https://github.com/ifdefelse/ProgPOW/blob/master/test-vectors.md

The test would look like:
```go
// In consensus/progpow/progpow_test.go
func TestEIP1057Vectors(t *testing.T) {
    // Block 0, nonce 0x0000000000000000, header 0x0000...0000
    // Expected final hash: (from official test vectors)
    // Expected mix hash:   (from official test vectors)
}
```

---

## Quick reference — all test commands

```bash
# Set up environment (run once per terminal session)
export PATH=$HOME/go-install/go/bin:$PATH
export GO111MODULE=off
BASE=/home/elect96/Documents/prog-pow-convert/go-egem-1.0.3-syrius
export GOPATH="$BASE/build/_workspace:$BASE/vendor"
EGEM=$BASE/build/bin/egem

# L1 — algorithm unit tests (5ms, no node)
cd /home/elect96/Documents/prog-pow-convert/testbench && go test -v ./...

# L1 — benchmarks
cd /home/elect96/Documents/prog-pow-convert/testbench && go test -bench=. -benchtime=3s ./...

# L2 — package compile check
go build github.com/TeamEGEM/go-egem/consensus/progpow && echo OK

# L3 — regression tests
go test github.com/TeamEGEM/go-egem/consensus/ethash
go test github.com/TeamEGEM/go-egem/params

# L4 — build and smoke test
go build -o $BASE/build/bin/egem github.com/TeamEGEM/go-egem/cmd/egem
$EGEM --datadir /tmp/pp-test-node --networkid 1988 --fakepow --mine \
      --minerthreads 1 --etherbase 0x0000000000000000000000000000000000000001 \
      --nodiscover --maxpeers 0 console
```

---

## Common errors and fixes

| Error | Cause | Fix |
|-------|-------|-----|
| `go: command not found` | Go not in PATH | `export PATH=$HOME/go-install/go/bin:$PATH` |
| `no required module provides package` | Module mode active | `export GO111MODULE=off` |
| `cannot find package ... in any of` | Workspace symlink missing | Run one-time workspace setup (Part 1) |
| `undefined reference to runtime.support_bmi2` | Go ≥1.17 with old assembly | Already fixed in `crypto/bn256/cloudflare/gfp_amd64.go` |
| `too few values in struct literal` | Added field to ChainConfig | Already fixed — 3 positional literals updated in `params/config.go` |
| `blocks not being sealed` | `--fakepow` not reaching engine | Already fixed in `cmd/utils/flags.go:SetEthConfig` |
| C `sprintf` warning during build | Vendored duktape library | Not an error — safe to ignore |
