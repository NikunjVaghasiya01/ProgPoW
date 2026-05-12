# ProgPoW Source Mapping

Maps every component from the reference C++ implementation at
https://github.com/ifdefelse/ProgPOW to the Go files created in
`go-egem-1.0.3-syrius/consensus/progpow/`.

---

## Reference repository layout (ifdefelse/ProgPOW)

```
ProgPOW/
  libethash-cuda/
    CUDAMiner.cpp / .h         GPU mining driver
    ProgPoW.cu / .cuh          CUDA kernel (single source of truth for the algorithm)
  libethash/
    ethash.hpp / .cpp          Ethash DAG build + Keccak wrappers
    keccak.hpp / .cpp          keccak_f800_prng / keccak_f800_methyl  ← Short/Long
    managed.hpp                Dataset helpers
  test/
    ProgPoWTest.cpp            Reference test vectors
  CMakeLists.txt
```

The algorithm lives almost entirely in `ProgPoW.cu` / `ProgPoW.cuh`.

---

## File-by-file mapping

### 1. `ProgPoW.cuh` → `consensus/progpow/progpow_params.go`

| C++ (`ProgPoW.cuh`) | Go (`progpow_params.go`) | Notes |
|---------------------|--------------------------|-------|
| `PROGPOW_PERIOD 10` | `progpowPeriod = 10` | Blocks per random-program epoch |
| `PROGPOW_LANES 16` | `progpowLanes = 16` | Parallel execution lanes |
| `PROGPOW_REGS 32` | `progpowRegs = 32` | Registers per lane |
| `PROGPOW_DAG_LOADS 4` | `progpowDAGLoads = 4` | uint32 words loaded per DAG access |
| `PROGPOW_CACHE_BYTES 16*1024` | `progpowCacheBytes = 16*1024` | L1 cache size |
| `PROGPOW_CNT_DAG 64` | `progpowCntDAG = 64` | DAG iterations per loop |
| `PROGPOW_CNT_CACHE 12` | `progpowCntCache = 12` | Cache reads per iteration per lane |
| `PROGPOW_CNT_MATH 20` | `progpowCntMath = 20` | Math ops per iteration per lane |
| `FNV_PRIME 0x1000193` | literal in `fnv1a()` | FNV-1a prime |
| `FNV_OFFSET_BASIS 0x811c9dc5` | `fnvOffsetBasis = 0x811c9dc5` | FNV-1a offset basis |

---

### 2. `libethash/keccak.hpp` + `keccak.cpp` → `consensus/progpow/progpow_kernel.go`

#### keccak_f800 permutation

| C++ | Go | Notes |
|-----|----|-------|
| `keccak_f800_round(st, r)` with inline Theta/Rho/Pi/Chi/Iota | `keccakF800(st *[25]uint32)` | 22-round loop, same RC table, same piLane/rhoOffset arrays |
| RC constants `{0x00000001, 0x00008082, …}` (22 values) | `keccakf800RC [22]uint32` | Identical values |
| Pi lane indices `{10,7,11,17,18,3,5,16,8,21,24,4,15,23,19,13,12,2,20,14,22,9,6,1}` | `piLane [24]int` | Identical |
| Rho offsets `(i+1)*(i+2)/2 mod 32` | `rhoOffset [24]int{1,3,6,10,15,21,28,4,13,23,2,14,27,9,24,8,25,11,30,18,7,29,20,12}` | Pre-computed; corrected from a wrong initial array during implementation |

#### keccak_f800_prng (Short)

| C++ (`keccak.hpp`) | Go (`progpow_kernel.go`) | Notes |
|--------------------|--------------------------|-------|
| `keccak_f800_prng(header, seed, result)` | `keccakF800Short(headerHash [32]byte, nonce uint64) [8]uint32` | Builds state as: header[0..7], nonce[8..9], padding `0x1` at st[10], `0x80008081` at st[18] |
| Returns seed for the RNG | Returns `[8]uint32` used as RNG seed + L1 cache seed | Same semantics |

#### keccak_f800_methyl (Long)

| C++ (`keccak.hpp`) | Go (`progpow_kernel.go`) | Notes |
|--------------------|--------------------------|-------|
| `keccak_f800_methyl(header, seed, digest, result)` | `keccakF800Long(headerHash [32]byte, nonce uint64, mixHash [8]uint32) [8]uint32` | State: header[0..7], nonce[8..9], mixHash[10..17], padding `0x1` at st[18], `0x80008081` at st[24] |
| Returns 256-bit final hash | Returns `[8]uint32`; caller converts to `[]byte` for difficulty comparison | Same semantics |

---

### 3. `ProgPoW.cu` — algorithm core → `consensus/progpow/progpow_kernel.go`

#### KISS99 PRNG

| C++ | Go | Notes |
|-----|----|-------|
| `typedef struct { uint32_t z,w,jsr,jcong; } kiss99_t;` | `type kiss99State struct { z, w, jsr, jcong uint32 }` | Direct struct translation |
| `uint32_t kiss99(kiss99_t &st)` with MWC + XOR-shift + CONG | `func (k *kiss99State) next() uint32` | Identical arithmetic |

#### Math operations

| C++ (`prog_math` in `ProgPoW.cu`) | Go (`mathOp`) | Selector |
|-----------------------------------|---------------|----------|
| `a + b` | `a + b` | 0 |
| `a * b` | `a * b` | 1 |
| `__umulhi(a,b)` | `uint32((uint64(a)*uint64(b))>>32)` | 2 |
| `min(a,b)` | inline `if a < b` | 3 |
| `ROTL32(a,b)` | `bits.RotateLeft32(a, int(b))` | 4 |
| `ROTR32(a,b)` | `bits.RotateLeft32(a, -int(b))` | 5 |
| `a & b` | `a & b` | 6 |
| `a \| b` | `a \| b` | 7 |
| `a ^ b` | `a ^ b` | 8 |
| `clz(a)+clz(b)` | `bits.LeadingZeros32(a)+bits.LeadingZeros32(b)` | 9 |
| `popcount(a)+popcount(b)` | `bits.OnesCount32(a)+bits.OnesCount32(b)` | 10 |

#### Merge function

| C++ | Go | Selector |
|-----|----|----------|
| `a*33 + b` | `a*33 + b` | 0 |
| `(a^b)*33` | `(a^b)*33` | 1 |
| `ROTL32(a, ((b>>16)&31)+1) ^ b` | `bits.RotateLeft32(a, int(((b>>16)&31)+1)) ^ b` | 2 |
| `ROTR32(a, ((b>>16)&31)+1) ^ b` | `bits.RotateLeft32(a, -(int((b>>16)&31)+1)) ^ b` | 3 |

#### FNV-1a

| C++ | Go |
|-----|----|
| `fnv1a(uint32_t h, uint32_t d)` = `(h ^ d) * FNV_PRIME` | `fnv1a(h, data uint32) uint32` = `(h ^ data) * 0x1000193` |

#### Program generation

| C++ (`progPowLoop` setup block) | Go (`buildProgram`) | Notes |
|---------------------------------|---------------------|-------|
| `kiss99_t prog_rng = progPowInit(seed, period)` | `rng := seedRNG(seed, period)` | Advances RNG by `period` iterations |
| Per-period register selection loop building `dst[]`, `src[]`, `sel_a[]`, `sel_b[]` | `progpowProg` struct + `buildProgram(*kiss99State)` | Same "used-register" deduplication logic |
| Cache src/sel arrays | `cacheSrc[]`, `cacheSel[]` fields of `progpowProg` | Identical |
| `dag_entry = kiss99(prog_rng) % PROGPOW_LANES` | `prog.dagSrc` | Lane that drives DAG address |

#### Core loop

| C++ (`progPowLoop` in `ProgPoW.cu`) | Go (`progpowLoop`) | Notes |
|-------------------------------------|---------------------|-------|
| `uint32_t mix[PROGPOW_LANES][PROGPOW_REGS]` initialised from seed | `var state [progpowLanes][progpowRegs]uint32` initialised via FNV chain from seed | Same initialisation: seed words, then FNV-1a chain, XOR loop+lane into [0] and [1] |
| Outer loop `for(uint32_t i=0; i<PROGPOW_CNT_DAG; i++)` | `for i := uint32(0); i < progpowCntDAG; i++` | 64 iterations |
| Cache reads: `cache[mix[l][src] % PROGPOW_CACHE_WORDS]` | `cache[(state[l][s] ^ (loop*progpowLanes+l)) % progpowCacheWords]` | XOR with loop+lane added during implementation per EIP-1057 §4 |
| Math ops inner loop | same structure with `mathOp` + `merge` | Identical |
| DAG load: `dag[row*rowWords + l*PROGPOW_DAG_LOADS + d]` | `dag[dagRow*rowWords + uint64(l)*progpowDAGLoads + uint64(d)]` | `baseOffset` split for safe uint64 arithmetic |
| Final compression: FNV reduce 32 regs → 1 per lane → 8 words | Two-pass FNV in `laneDigest[]` then `mixHash[]` | Same algorithm, idiomatic Go |

#### L1 cache builder

| C++ (`ethash::createCache` / ProgPoW variant) | Go (`BuildL1Cache`) |
|-----------------------------------------------|---------------------|
| Fill cache words as `fnv1a(fnv1a(seed[i%8], i), seed[(i+1)%8])` | `cache[i] = fnv1a(fnv1a(seed[i%8], uint32(i)), seed[(i+1)%8])` | Identical |

---

### 4. Engine wiring — no direct C++ equivalent

The reference repository is a library and CUDA kernel; it has no Go node. These
files were written from scratch to match **go-egem's old-style `consensus.Engine`
API** (go-ethereum ~1.8, blocking `Seal`, `*big.Int` timestamps):

| New Go file | Purpose |
|-------------|---------|
| `consensus/progpow/progpow.go` | `consensus.Engine` + `consensus.PoW` implementation: `Seal`, `VerifyHeader`, `VerifySeal`, `CalcDifficulty`, `Finalize`, `mine`, `hashimoto`, block rewards, RPC stubs |
| `params/config.go` (modified) | Added `ProgPoWConfig` struct + `ChainConfig.ProgPoW` field |
| `eth/backend.go` (modified) | `CreateConsensusEngine`: branch for `chainConfig.ProgPoW != nil` |
| `cmd/utils/flags.go` (modified) | `MakeChain` + `SetEthConfig`: ProgPoW engine selection + `--fakepow` mode wiring |
| `crypto/bn256/cloudflare/gfp_amd64.go/.s` (modified) | Go 1.21 compat: replaced `runtime.support_bmi2` (removed in Go 1.17) with `var hasBMI2 = true` |

---

## Algorithm flow (end-to-end)

```
Block header (no nonce)
        │
        ▼
keccakF800Short(headerHash, nonce)          ← keccak.hpp: keccak_f800_prng
        │
        ▼
seed [8]uint32
        ├──────────────────────────────────────────────────────────────┐
        ▼                                                               ▼
BuildL1Cache(seed) → cache []uint32        seedRNG(seed, period)       │
                              │                  │                     │
                              │                  ▼                     │
                              │          buildProgram(rng)             │
                              │                  │                     │
                              │                  ▼                     │
                              └──── progpowLoop(seed, 0, dag, cache, dagSize, period) ────┘
                                        (ProgPoW.cu: progPowLoop)
                                               │
                                               ▼
                                     mixHash [8]uint32
                                               │
                                               ▼
keccakF800Long(headerHash, nonce, mixHash)  ← keccak.hpp: keccak_f800_methyl
                                               │
                                               ▼
                                     finalHash [8]uint32
                                     → compare ≤ target (difficulty check)
```

---

## What was NOT ported (out of scope)

| C++ component | Reason not ported |
|---------------|-------------------|
| CUDA kernel (`ProgPoW.cu` device code) | GPU mining is done by external miner software (ethminer, T-Rex, TeamRedMiner) that connects via GetWork/SubmitWork RPC — no CUDA in the node |
| `ethash::createLightCache` / full DAG build | Reuses go-egem's existing Ethash DAG builder; `getDAGSlice()` is a stub pending wiring to `ethash.MakeDataset()` |
| `ProgPoWTest.cpp` test vectors | Partially covered by `testbench/`; full EIP-1057 vector validation requires the real DAG |
