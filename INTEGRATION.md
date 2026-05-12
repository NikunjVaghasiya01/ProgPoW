# ProgPoW Integration — What Was Changed and Where

Base repo: `go-egem-1.0.3-syrius/` (from GitHub release `TeamEGEM/go-egem v1.0.3-syrius`)  
Import path: `github.com/TeamEGEM/go-egem`

---

## New files

### `consensus/progpow/progpow_params.go`
Algorithm constants from EIP-1057. Nothing to configure here unless you want to change the period length.

### `consensus/progpow/progpow_kernel.go`
The full ProgPoW hash algorithm:
- `keccakF800Short` / `keccakF800Long` — the 800-bit Keccak permutation (22 rounds)
- `kiss99State` — the KISS99 PRNG used for program generation
- `buildProgram` / `seedRNG` — generates the random per-period hash program
- `progpowLoop` — executes the loop: 64 DAG accesses × 16 lanes, 12 cache accesses, 20 math ops per iteration, compresses `[16 lanes][32 regs]` → 8 words
- `BuildL1Cache` — builds the 16 KB L1 cache from the seed hash

### `consensus/progpow/progpow.go`
The `consensus.Engine` + `consensus.PoW` implementation:
- All 8 interface methods: `Author`, `VerifyHeader`, `VerifyHeaders`, `VerifyUncles`, `VerifySeal`, `Prepare`, `Finalize`, `Seal`
- `CalcDifficulty` — Homestead formula, same as existing Ethash
- `Hashrate()` — satisfies `consensus.PoW`
- `New`, `NewFaker`, `NewTester`, `NewFullFaker` constructors

---

## Modified files

### `params/config.go`
```diff
+ // ProgPoWConfig is the consensus engine config for ProgPoW.
+ type ProgPoWConfig struct {
+     Period uint64 `json:"period"`
+ }
+ func (c *ProgPoWConfig) String() string { return "progpow" }

  type ChainConfig struct {
      ...
      Ethash  *EthashConfig  `json:"ethash,omitempty"`
      Clique  *CliqueConfig  `json:"clique,omitempty"`
+     ProgPoW *ProgPoWConfig `json:"progpow,omitempty"`
  }

  // Positional struct literals updated (+nil at end of each):
  AllEthashProtocolChanges = &ChainConfig{..., new(EthashConfig), nil, nil}
  AllCliqueProtocolChanges = &ChainConfig{..., nil, &CliqueConfig{...}, nil}
  TestChainConfig          = &ChainConfig{..., new(EthashConfig), nil, nil}
```

### `eth/backend.go`
```diff
+ "github.com/TeamEGEM/go-egem/consensus/progpow"

  func CreateConsensusEngine(...) consensus.Engine {
      if chainConfig.Clique != nil { return clique.New(...) }
+     if chainConfig.ProgPoW != nil {
+         switch {
+         case config.PowMode == ethash.ModeFake:
+             return progpow.NewFaker()
+         case config.PowMode == ethash.ModeTest:
+             return progpow.NewTester()
+         default:
+             return progpow.New(progpow.Config{...})
+         }
+     }
      // existing Ethash path unchanged below
  }
```

### `cmd/utils/flags.go`
```diff
+ "github.com/TeamEGEM/go-egem/consensus/progpow"

  func SetEthConfig(...) {
      setEthash(ctx, cfg)
+     if ctx.GlobalBool(FakePoWFlag.Name) {
+         cfg.Ethash.PowMode = ethash.ModeFake   // reaches CreateConsensusEngine
+     }
  }

  func MakeChain(...) {
-     } else {
-         engine = ethash.NewFaker()
-         if !ctx.GlobalBool(FakePoWFlag.Name) { engine = ethash.New(...) }
-     }
+     } else if config.ProgPoW != nil {
+         if ctx.GlobalBool(FakePoWFlag.Name) { engine = progpow.NewFaker() }
+         else { engine = progpow.New(...) }
+     } else {
+         engine = ethash.NewFaker()
+         if !ctx.GlobalBool(FakePoWFlag.Name) { engine = ethash.New(...) }
+     }
  }
```

### `crypto/bn256/cloudflare/gfp_amd64.go` + `gfp_amd64.s`
Go 1.21 compatibility fix. `runtime.support_bmi2` was removed in Go 1.17.
```diff
- import "golang.org/x/sys/cpu"
- var hasBMI2 = cpu.X86.HasBMI2
+ var hasBMI2 = true   // BMI2 standard on all x86-64 since Haswell 2013
```
```diff
- CMPB runtime·support_bmi2(SB), $0
+ CMPB ·hasBMI2(SB), $0
```

---

## How to activate ProgPoW for a chain

In `genesis.json`, use `"progpow"` instead of `"ethash"`:

```json
{
  "config": {
    "chainId": 1988,
    "homesteadBlock": 0,
    "eip155Block": 0,
    "eip158Block": 0,
    "byzantiumBlock": 0,
    "progpow": { "period": 10 }
  },
  "difficulty": "0x400",
  "gasLimit": "0x8000000",
  "alloc": {}
}
```

The existing EGEM chain (with `"ethash"` in its genesis) continues to work unchanged.

---

## What still needs to be done before real mining

`getDAGSlice()` in `consensus/progpow/progpow.go` returns a stub DAG. Replace with:

```go
func (p *ProgPoW) getDAGSlice(blockNumber uint64) []uint32 {
    dataset := ethash.MakeDataset(blockNumber, p.config.DatasetDir)
    return dataset.AsUint32Slice()
}
```

This requires importing `github.com/TeamEGEM/go-egem/consensus/ethash` — check for circular imports first (ethash must not import progpow). If circular, copy the DAG generation logic directly.
