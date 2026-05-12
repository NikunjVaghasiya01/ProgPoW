// worker_progpow.go contains the changes needed in miner/worker.go to wire
// ProgPoW into the EGEM mining loop. Because we can't directly edit the
// upstream worker.go without the full cloned repo, this file documents the
// diff and provides drop-in helpers.
//
// -----------------------------------------------------------------------
// DIFF SUMMARY for miner/worker.go
// -----------------------------------------------------------------------
//
// 1. Replace the import of the ethash engine with progpow:
//
//   REMOVE:
//     "github.com/ethereum/go-ethereum/consensus/ethash"
//
//   ADD:
//     "github.com/egem-network/go-egem/consensus/progpow"
//
// 2. In newWorker() (or wherever the engine is instantiated), replace:
//
//   REMOVE:
//     engine: ethash.New(ethash.Config{...})
//
//   ADD:
//     engine: progpow.New(progpow.Config{
//         CacheDir:       stack.ResolvePath("progpow"),
//         CachesInMem:    2,
//         CachesOnDisk:   3,
//         DatasetDir:     stack.ResolvePath("progpow-dag"),
//         DatasetsInMem:  1,
//         DatasetsOnDisk: 2,
//     })
//
// 3. The mining loop itself (commitWork / resultLoop) does NOT need changes
//    because ProgPoW implements the same consensus.Engine interface as Ethash.
//    The engine.Seal() call goes through the same path.
//
// 4. Difficulty calculation: worker.go calls engine.CalcDifficulty() or
//    consensus.CalcDifficulty() depending on the version. Ensure the call
//    resolves to progpow.CalcDifficulty. If there is a hard-coded call to
//    ethash.CalcDifficulty, replace it:
//
//   REMOVE:
//     header.Difficulty = ethash.CalcDifficulty(chainConfig, header.Time.Uint64(), parent)
//
//   ADD:
//     header.Difficulty = progpow.CalcDifficulty(chainConfig, header.Time.Uint64(), parent)
//
// -----------------------------------------------------------------------
// MINER CONFIGURATION NOTES
// -----------------------------------------------------------------------
//
// ProgPoW DAG size follows the same Ethash epoch schedule (every 30,000 blocks
// the DAG grows). At mainnet launch the DAG is ~1 GB and grows by ~8 MB per
// epoch. GPU miners should have at least 4 GB VRAM.
//
// Target block time: 13–15 seconds (same as EGEM).
// Difficulty algorithm: Homestead formula (same as Ethash, see CalcDifficulty).
//
// -----------------------------------------------------------------------
// HASHRATE REPORTING
// -----------------------------------------------------------------------
//
// ProgPoW reports hashrate the same way as Ethash via the eth_submitHashRate
// JSON-RPC call. The progpow.API struct (in consensus/progpow/progpow.go)
// exposes SubmitHashrate for this purpose.

package miner

import "github.com/egem-network/go-egem/consensus/progpow"

// progpowEngineConfig is the default ProgPoW engine config for the EGEM miner.
// Reference this when constructing the mining backend (e.g. in eth/backend.go).
var progpowEngineConfig = progpow.Config{
	CachesInMem:    2,
	CachesOnDisk:   3,
	DatasetsInMem:  1,
	DatasetsOnDisk: 2,
	PowMode:        progpow.ModeNormal,
}

// NewProgPoWEngine is a convenience constructor for use in the EGEM backend.
// Call this instead of ethash.New() when building the consensus engine.
func NewProgPoWEngine(cacheDir, datasetDir string) *progpow.ProgPoW {
	cfg := progpowEngineConfig
	cfg.CacheDir = cacheDir
	cfg.DatasetDir = datasetDir
	return progpow.New(cfg)
}
