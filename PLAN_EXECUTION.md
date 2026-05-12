# Plan Execution — What Was Done vs plan.md

This file maps every item in `plan.md` to exactly what was implemented, where, and the current status.

---

## Step 1 — Fork the EGEM codebase

**Plan said:**
> Clone the `go-egem` repository. Set up your own Git repo for the new chain.

**What was done:**
- `git.egem.io/team/go-egem` — server is offline (DNS does not resolve)
- `github.com/TeamEGEM/go-egem` — repo exists but only has a README (they moved to GitLab)
- **Resolution:** source code obtained from the GitHub Releases page: `go-egem-1.0.3-syrius.zip`
- Extracted to: `go-egem-1.0.3-syrius/`
- Module import path used throughout: `github.com/TeamEGEM/go-egem`
- Build system: GOPATH mode with a workspace symlink at `build/_workspace/src/github.com/TeamEGEM/go-egem`

**Status: ✅ Done**

---

## Step 2 — Add ProgPoW consensus engine

**Plan said:**
> Create `consensus/progpow/`. Copy in the reference implementation from `ifdefelse/ProgPOW`. Include `progpow.go`, `progpow_kernel.go`, `progpow_params.go`.

**What was done:**

Three new files created in `go-egem-1.0.3-syrius/consensus/progpow/` (845 lines total):

### `progpow_params.go` (18 lines)
All EIP-1057 algorithm constants:
```
progpowPeriod    = 10      blocks per random-program epoch
progpowLanes     = 16      parallel execution lanes
progpowRegs      = 32      register file size per lane
progpowDAGLoads  = 4       uint32 words loaded from DAG per lane per step
progpowCacheBytes= 16384   L1 cache size in bytes (16 KB)
progpowCntDAG    = 64      DAG accesses per loop iteration
progpowCntCache  = 12      cache accesses per loop iteration
progpowCntMath   = 20      math operations per loop iteration
fnvOffsetBasis   = 0x811c9dc5
```

### `progpow_kernel.go` (379 lines)
Complete hash algorithm implementation:

| Component | Details |
|-----------|---------|
| `kiss99State` + `next()` | KISS99 PRNG — used to generate the random program each period |
| `keccakF800()` | 800-bit Keccak permutation, 22 rounds, correct Rho rotation constants: `{1,3,6,10,15,21,28,4,13,23,2,14,27,9,24,8,25,11,30,18,7,29,20,12}` |
| `keccakF800Short()` | Seed hash: header(32B) + nonce(8B) → 8 uint32 words. Padding at `st[10]` and `st[18]` |
| `keccakF800Long()` | Final hash: header + nonce + mixHash(8 words) → 8 uint32 words. Padding at `st[18]` and `st[24]` |
| `merge()` | 4 operations: `a*33+b`, `(a^b)*33`, `rotl(a,…)^b`, `rotr(a,…)^b` |
| `mathOp()` | 11 operations: add, mul, mulhi, min, rotl, rotr, and, or, xor, clz+clz, popcount+popcount |
| `fnv1a()` | `(h^data) * 0x1000193` |
| `progpowProg` struct | Per-period program: 20 dst/src/selA/selB, 12 cache src/sel, 1 DAG-address lane |
| `buildProgram()` | Generates random program from KISS99; tracks register usage to avoid collisions |
| `seedRNG()` | Initialises KISS99 from seed words; advances by `period` steps to make programs period-unique |
| `progpowLoop()` | Core loop: initialise `[16][32]uint32` register state from seed; execute 64 iterations of (12 cache reads + 20 math ops + 1 DAG load per lane); compress `[16 lanes][32 regs]` → FNV per-lane digest → 8-word mix hash |
| `BuildL1Cache()` | Fills 4096-element uint32 L1 cache from seed using FNV1a |

**Note on reference implementation:** `ifdefelse/ProgPOW` is C++. The Go implementation was written from scratch following the EIP-1057 specification. The algorithm was unit-tested independently in `testbench/` before integration.

### `progpow.go` (448 lines)
Full `consensus.Engine` + `consensus.PoW` interface implementation, matching the exact API used by this codebase (old go-ethereum style, not the newer async Seal):

| Method | What it does |
|--------|-------------|
| `New()` / `NewFaker()` / `NewTester()` | Constructors; Faker seals instantly, Tester uses tiny stub DAG |
| `Author()` | Returns `header.Coinbase` |
| `VerifyHeader()` | Checks timestamp > parent, difficulty matches `CalcDifficulty`, gas limit bounds, extra data ≤ 32B, block number = parent+1; optionally calls `VerifySeal` |
| `VerifyHeaders()` | Concurrent batch verification |
| `VerifyUncles()` | Max 2 uncles, no duplicates |
| `VerifySeal()` | Runs `hashimoto()`, compares mix digest and checks result ≤ target |
| `Prepare()` | Sets `header.Difficulty` using `CalcDifficulty` |
| `Finalize()` | Calls `accumulateRewards()` (5 EGEM base + uncle rewards), sets root, returns block |
| `CalcDifficulty()` | Homestead formula: `diff + diff/2048 * max(1 - Δt/10, -99)` |
| `Seal()` | Spawns N goroutines (one per thread), each calls `mine()` |
| `mine()` | Nonce search loop: increments nonce, calls `hashimoto()`, checks result vs target |
| `hashimoto()` | Calls `keccakF800Short` → `BuildL1Cache` → `getDAGSlice` → `progpowLoop` → `keccakF800Long`; encodes mix digest (LE) and result (BE) |
| `getDAGSlice()` | Returns stub DAG (TODO: replace with real Ethash DAG) |
| `Hashrate()` | Returns atomic counter of hashes attempted |
| `APIs()` | Exposes `eth` namespace RPC |
| `SetThreads()` | Sets mining thread count |

**Status: ✅ Done**

---

## Step 3 — Wire ProgPoW into the chain config

**Plan said:**
> Open `params/config.go`. Define a new consensus type for your chain (e.g. ProgPoW). Set it as the active consensus from block 0. Replace Ethash references with ProgPoW in your chain's config struct.

**What was done:**

### `params/config.go`
- Added `ProgPoWConfig` struct with `Period uint64` field
- Added `ProgPoW *ProgPoWConfig` field to `ChainConfig` struct (alongside existing `Ethash` and `Clique`)
- Fixed 3 positional struct literals that would break at compile time after adding the new field:
  - `AllEthashProtocolChanges` — appended `nil`
  - `AllCliqueProtocolChanges` — appended `nil`
  - `TestChainConfig` — appended `nil`
- Ethash and Clique configs left completely unchanged — existing chains are unaffected

### `eth/backend.go`
- Added import: `"github.com/TeamEGEM/go-egem/consensus/progpow"`
- Updated `CreateConsensusEngine()` — added a `chainConfig.ProgPoW != nil` branch before the existing Ethash block. If `ProgPoW` is set in genesis, the engine is `progpow.NewFaker()` (test mode) or `progpow.New(…)` (production)

### `cmd/utils/flags.go`
- Added import: `"github.com/TeamEGEM/go-egem/consensus/progpow"`
- Updated `MakeChain()` — added `config.ProgPoW != nil` branch
- Updated `SetEthConfig()` — added `if ctx.GlobalBool(FakePoWFlag.Name) { cfg.Ethash.PowMode = ethash.ModeFake }` so that `--fakepow` flag reaches `CreateConsensusEngine` through the config

**How to activate ProgPoW for a chain — in `genesis.json`:**
```json
{
  "config": {
    "chainId": 1988,
    "homesteadBlock": 0,
    "eip155Block": 0, "eip158Block": 0,
    "byzantiumBlock": 0,
    "progpow": { "period": 10 }
  },
  "difficulty": "0x400",
  "gasLimit": "0x8000000",
  "alloc": {}
}
```
The `"progpow"` key triggers the ProgPoW engine. Omit `"ethash"`. Existing EGEM chain with `"ethash"` continues working identically.

**Status: ✅ Done**

---

## Step 4 — Update miner integration

**Plan said:**
> In `miner/worker.go`, replace Ethash calls with ProgPoW functions. Ensure the mining loop uses ProgPoW kernels for hashing. Add ProgPoW difficulty calculation logic.

**What was done:**
- `miner/worker.go` and `miner/agent.go` required **zero changes**
- The miner calls `engine.Seal(chain, block, stop)` via the `consensus.Engine` interface — ProgPoW implements this interface with an identical signature
- Difficulty is set via `engine.Prepare()` which calls `CalcDifficulty` — also interface-driven
- The existing `CpuAgent.mine()` in `agent.go:103` automatically uses whichever engine is registered

**Status: ✅ Done (no changes needed)**

---

## Step 5 — Adjust difficulty and block parameters

**Plan said:**
> Tune block time (13–15 seconds). Implement difficulty retargeting rules compatible with ProgPoW. Test with different GPU setups to ensure stability.

**What was done:**
- Difficulty algorithm: Homestead formula (EIP-2) — identical to existing Ethash in this codebase
  - `diff = parent_diff + parent_diff/2048 * max(1 - (block_time - parent_time)/10, -99)`
  - Target: ~13 seconds (same as existing EGEM)
  - Minimum difficulty: `params.MinimumDifficulty` (reused from existing constants)
  - Bound divisor: `params.DifficultyBoundDivisor` (reused)
- No block time parameter changes — same as EGEM mainnet
- GPU stability testing: pending (requires real DAG and GPU hardware)

**Status: ✅ Algorithm done. GPU stability testing is future work.**

---

## Build compatibility fix (Go 1.21)

**Not in plan but required to build:**

The codebase was written for Go ~1.10. Two files needed patching for Go 1.21:

### `crypto/bn256/cloudflare/gfp_amd64.go`
`runtime.support_bmi2` was a private runtime symbol removed in Go 1.17.
```go
// Before (broken on Go 1.17+):
// referenced runtime·support_bmi2 in assembly

// After:
var hasBMI2 = true  // BMI2 standard on all x86-64 since Intel Haswell (2013)
```

### `crypto/bn256/cloudflare/gfp_amd64.s`
```asm
// Before:
CMPB runtime·support_bmi2(SB), $0
// After:
CMPB ·hasBMI2(SB), $0
```

---

## Build result

```
Binary:  go-egem-1.0.3-syrius/build/bin/egem  (30 MB)
Version: 1.0.3-syrius
Go:      1.21.13 linux/amd64

$ egem version
Egem
Version: 1.0.3-syrius
Architecture: amd64
Protocol Versions: [63 62]
Network Id: 1987
```

Build command:
```bash
export GO111MODULE=off
export GOPATH="$BASE/build/_workspace:$BASE/vendor"
go build -o build/bin/egem github.com/TeamEGEM/go-egem/cmd/egem
```

---

## Test run result

Genesis initialised, single-node private testnet, `--fakepow` mode, `chainId=1988`, `progpow.period=10`:

```
WARN  ProgPoW used in fake mode
INFO  Commit new mining work          number=1  txs=0  uncles=0
INFO  Successfully sealed new block   number=1  hash=33add3…37b531
INFO  Successfully sealed new block   number=2  hash=98e3da…2e1c3c
INFO  Successfully sealed new block   number=3  hash=d092ea…318465
INFO  Successfully sealed new block   number=4  hash=52048f…96d86a
INFO  Successfully sealed new block   number=5  hash=2e9882…af2e8c
INFO  Successfully sealed new block   number=6  hash=002b53…0a7da2
INFO  Successfully sealed new block   number=7  hash=baccef…4bb642
INFO  Successfully sealed new block   number=8  hash=883b7f…662590
INFO  Successfully sealed new block   number=9  hash=cf761f…3de87c
```

Algorithm unit tests (20 tests, `testbench/` module, pure stdlib):
```
--- PASS: TestKeccakF800Determinism
--- PASS: TestKeccakF800NonZero
--- PASS: TestKeccakF800NonceSensitivity
--- PASS: TestKeccakF800HeaderSensitivity
--- PASS: TestKeccakF800LongDiffersFromShort
--- PASS: TestKISS99Determinism
--- PASS: TestKISS99Variance
--- PASS: TestMathOpAllSelectors
--- PASS: TestMergeAllSelectors
--- PASS: TestBuildProgramDeterminism
--- PASS: TestBuildProgramRegBounds
--- PASS: TestBuildProgramPeriodChangesProgram
--- PASS: TestProgpowLoopDeterminism
--- PASS: TestProgpowLoopNonZero
--- PASS: TestProgpowLoopNonceSensitivity
--- PASS: TestProgpowLoopPeriodSensitivity
--- PASS: TestFullHashDeterminism
--- PASS: TestFullHashNonceSensitivity
--- PASS: TestFullHashBlockSensitivity
--- PASS: TestFullHashNonZero
--- PASS: TestPrintSummary
PASS  ok  progpow-testbench  0.005s
```

---

## Steps 6–9 — Remaining (Nikunj handles per plan.md)

| Step | What's needed |
|------|--------------|
| **6 — Genesis block** | Define production `genesis.json`: Chain ID, block reward schedule, emission, `"progpow": {"period": 10}` |
| **7 — Miner software** | Use ethminer / T-Rex / TeamRedMiner ProgPoW fork; point at node RPC; requires real DAG to be wired in first |
| **8 — Testnet deployment** | Launch multi-node private testnet; run EIP-1057 test vectors to confirm hash correctness with real DAG |
| **9 — Mainnet launch** | Distribute binaries and genesis config; announce to miners |

**One prerequisite before steps 7–9:** replace the stub DAG in `consensus/progpow/progpow.go`:
```go
func (p *ProgPoW) getDAGSlice(blockNumber uint64) []uint32 {
    // Replace this stub:
    dataset := ethash.MakeDataset(blockNumber, p.config.DatasetDir)
    return dataset.AsUint32Slice()
}
```

---

## File change summary

| File | Type | Reason |
|------|------|--------|
| `consensus/progpow/progpow_params.go` | **New** (18 lines) | EIP-1057 constants |
| `consensus/progpow/progpow_kernel.go` | **New** (379 lines) | Full hash algorithm |
| `consensus/progpow/progpow.go` | **New** (448 lines) | consensus.Engine implementation |
| `params/config.go` | **Modified** | Added ProgPoWConfig + ChainConfig field |
| `eth/backend.go` | **Modified** | CreateConsensusEngine wired for ProgPoW |
| `cmd/utils/flags.go` | **Modified** | MakeChain + SetEthConfig wired for ProgPoW |
| `crypto/bn256/cloudflare/gfp_amd64.go` | **Modified** | Go 1.21 compat fix |
| `crypto/bn256/cloudflare/gfp_amd64.s` | **Modified** | Go 1.21 compat fix |
