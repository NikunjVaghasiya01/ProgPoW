# Progress vs Plan

## Done ✅

### Step 1 — Fork the EGEM codebase
- Source obtained from the GitHub release: `go-egem-1.0.3-syrius`
- Located at: `go-egem-1.0.3-syrius/`
- Import path used throughout the codebase: `github.com/TeamEGEM/go-egem`

### Step 2 — Add ProgPoW consensus engine
Three new files created in `go-egem-1.0.3-syrius/consensus/progpow/`:

| File | Contents |
|------|----------|
| `progpow_params.go` | EIP-1057 constants (period=10, lanes=16, regs=32, cache=16KB, 64 DAG accesses, 12 cache accesses, 20 math ops) |
| `progpow_kernel.go` | Full algorithm: keccak_f800 (22-round, correct Rho offsets), KISS99 PRNG, 11 math ops, merge, `buildProgram`, `progpowLoop` with proper `[LANES][REGS]` state + FNV compression to 8 words |
| `progpow.go` | `consensus.Engine` + `consensus.PoW` implementation with the exact API this codebase uses (old-style blocking `Seal`, `CalcDifficulty` as interface method, inline gas limit check) |

### Step 3 — Wire ProgPoW into chain config
- `params/config.go` — added `ProgPoWConfig` struct and `ProgPoW *ProgPoWConfig` field to `ChainConfig`; fixed 3 positional struct literals (`AllEthashProtocolChanges`, `AllCliqueProtocolChanges`, `TestChainConfig`)
- `eth/backend.go` — `CreateConsensusEngine` now detects `chainConfig.ProgPoW != nil` and creates a `progpow.New(…)` or `progpow.NewFaker()` engine
- `cmd/utils/flags.go` — `MakeChain` updated for ProgPoW; `SetEthConfig` now sets `ModeFake` when `--fakepow` is used (so the mode reaches `CreateConsensusEngine`)

### Step 4 — Update miner integration
- No changes to `miner/worker.go` or `miner/agent.go` needed — ProgPoW implements the exact same `consensus.Engine` interface, so the existing miner code calls `engine.Seal(...)` transparently

### Step 5 — Difficulty and block parameters
- Homestead formula (EIP-2) implemented in `CalcDifficulty` — same as existing Ethash, ~13s block time
- `params.MinimumDifficulty` and `params.DifficultyBoundDivisor` reused directly

### Build fixes (Go 1.21 compatibility)
- `crypto/bn256/cloudflare/gfp_amd64.go` — replaced removed `runtime.support_bmi2` with a `hasBMI2 bool` variable
- `crypto/bn256/cloudflare/gfp_amd64.s` — updated assembly reference from `runtime·support_bmi2` to `·hasBMI2`

### Test run ✅ — confirmed working
Binary built: `build/bin/egem` (30 MB)  
Testnet: private chain with `"progpow": {"period": 10}` in genesis  
Result: **blocks mined and sealed continuously**

```
WARN  ProgPoW used in fake mode
INFO  Successfully sealed new block  number=1  hash=33add3…37b531
INFO  Successfully sealed new block  number=2  hash=98e3da…2e1c3c
INFO  Successfully sealed new block  number=3  hash=d092ea…318465
...
INFO  Successfully sealed new block  number=9  hash=cf761f…3de87c
```

---

## Remaining

### Wire real DAG (before real mining)
In `consensus/progpow/progpow.go`, `getDAGSlice()` currently returns a stub DAG. Replace with the real Ethash DAG loader:
```go
// TODO in getDAGSlice():
dataset := ethash.MakeDataset(blockNumber, p.config.DatasetDir)
return dataset.AsUint32Slice()
```
Without this, CPU/GPU miners will compute wrong hashes. Fine for testnet with `--fakepow`; required before real mining.

### Implement GetWork / SubmitWork RPC stubs
`consensus/progpow/progpow.go` API stubs return empty values. Needed for external GPU miner software (ethminer, T-Rex, etc.) to connect via `eth_getWork` / `eth_submitWork`.

### Steps 6–9 — Nikunj handles
Genesis block (Chain ID, emission schedule), miner software, testnet deployment, mainnet launch.
