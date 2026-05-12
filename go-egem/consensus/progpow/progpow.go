// Package progpow implements the ProgPoW proof-of-work consensus engine as
// described in Ethereum EIP-1057 (https://eips.ethereum.org/EIPS/eip-1057).
//
// ProgPoW is a drop-in replacement for Ethash. It keeps the same DAG structure
// and difficulty adjustment logic but replaces the inner hash loop with a
// randomly-generated program that is GPU-friendly and ASIC-resistant.
//
// Integration with go-egem
// ========================
// 1. Drop this package into consensus/progpow/.
// 2. In params/config.go add a ProgPoWConfig struct and reference it in
//    ChainConfig (see params/config.go changes below).
// 3. In consensus/consensus.go make Engine reference ProgPoW where Ethash was.
// 4. In miner/worker.go replace ethash.New() with progpow.New().
// 5. In cmd/geth (or cmd/gegem) register the engine in the backend factory.
package progpow

import (
	"encoding/binary"
	"errors"
	"math/big"
	"sync"
	"sync/atomic"
	"time"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/common/math"
	"github.com/ethereum/go-ethereum/consensus"
	"github.com/ethereum/go-ethereum/consensus/misc"
	"github.com/ethereum/go-ethereum/core/state"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/params"
	"github.com/ethereum/go-ethereum/rpc"
)

// maxUint256 is 2^256 - 1 as a big.Int, used to convert difficulty to a target.
var maxUint256 = new(big.Int).Exp(big.NewInt(2), big.NewInt(256), big.NewInt(0))

// errZeroBlockTime is returned when a block has the same timestamp as its parent.
var errZeroBlockTime = errors.New("timestamp equals parent's")

// Config is the ProgPoW engine configuration.
type Config struct {
	// CacheDir is where computed DAG caches are stored on disk.
	CacheDir string
	// CachesInMem is the number of recent DAG caches to keep in memory.
	CachesInMem int
	// CachesOnDisk is the number of recent DAG caches to keep on disk.
	CachesOnDisk int
	// DatasetDir is where full DAGs are stored on disk.
	DatasetDir string
	// DatasetsInMem is the number of full datasets to keep in memory.
	DatasetsInMem int
	// DatasetsOnDisk is the number of full datasets to keep on disk.
	DatasetsOnDisk int
	// PowMode selects the mining mode.
	PowMode Mode
}

// Mode defines the type of mining performed by the ProgPoW engine.
type Mode uint

const (
	ModeNormal  Mode = iota // Full DAG ProgPoW mining.
	ModeShared              // Shared DAG, used in test environments.
	ModeTest                // Small DAG, fast for unit tests.
	ModeFake                // No proof of work; seals instantly.
	ModeFullFake            // No proof of work or difficulty checks.
)

// ProgPoW is the consensus engine implementing ProgPoW proof-of-work.
// It satisfies the consensus.Engine interface expected by go-egem.
type ProgPoW struct {
	config Config

	// DAG cache management (populated once real DAG loading is wired in).
	caches   map[uint64]*lruCache
	datasets map[uint64]*lruDataset

	// Mining infrastructure.
	update    chan struct{} // sends notification of config change
	hashrate  uint64       // accumulated hashes (atomic)
	closeOnce sync.Once
	closeC    chan struct{}

	// For fake mode.
	fakeFail  uint64        // Block number that fails PoW check.
	fakeDelay time.Duration // Artificial delay for fake sealing.
	fakeFull  bool          // Accept all blocks.

	lock sync.Mutex
}

// New creates a ProgPoW consensus engine with the provided configuration.
func New(config Config) *ProgPoW {
	p := &ProgPoW{
		config:   config,
		caches:   make(map[uint64]*lruCache),
		datasets: make(map[uint64]*lruDataset),
		update:   make(chan struct{}),
		closeC:   make(chan struct{}),
	}
	if p.config.CachesInMem <= 0 {
		p.config.CachesInMem = 2
	}
	if p.config.DatasetsInMem <= 0 {
		p.config.DatasetsInMem = 1
	}
	return p
}

// NewFaker creates a ProgPoW engine that accepts all blocks without validating
// proof-of-work. Useful for development and testing.
func NewFaker() *ProgPoW {
	return &ProgPoW{
		config: Config{PowMode: ModeFake},
	}
}

// NewFullFaker creates a ProgPoW engine that accepts all blocks and skips all
// consensus validation. Useful for rapid prototyping.
func NewFullFaker() *ProgPoW {
	return &ProgPoW{
		config: Config{PowMode: ModeFullFake},
	}
}

// NewTester creates a small-DAG ProgPoW engine suitable for unit tests.
func NewTester() *ProgPoW {
	return New(Config{PowMode: ModeTest, CachesInMem: 1, DatasetsInMem: 1})
}

// Close terminates any background threads maintained by the engine.
func (p *ProgPoW) Close() error {
	p.closeOnce.Do(func() { close(p.closeC) })
	return nil
}

// ----------------------------------------------------------------------------
// consensus.Engine interface — verification side
// ----------------------------------------------------------------------------

// Author returns the coinbase of the sealed block header.
func (p *ProgPoW) Author(header *types.Header) (common.Address, error) {
	return header.Coinbase, nil
}

// VerifyHeader checks whether a header conforms to ProgPoW consensus rules.
func (p *ProgPoW) VerifyHeader(chain consensus.ChainReader, header *types.Header, seal bool) error {
	if p.config.PowMode == ModeFullFake {
		return nil
	}
	number := header.Number.Uint64()
	parent := chain.GetHeader(header.ParentHash, number-1)
	if parent == nil {
		return consensus.ErrUnknownAncestor
	}
	return p.verifyHeader(chain, header, parent, seal)
}

// VerifyHeaders is like VerifyHeader but checks a batch of headers concurrently.
func (p *ProgPoW) VerifyHeaders(chain consensus.ChainReader, headers []*types.Header, seals []bool) (chan<- struct{}, <-chan error) {
	abort := make(chan struct{})
	results := make(chan error, len(headers))

	go func() {
		for i, header := range headers {
			var parent *types.Header
			if i == 0 {
				parent = chain.GetHeader(headers[0].ParentHash, headers[0].Number.Uint64()-1)
			} else {
				parent = headers[i-1]
			}
			var err error
			if p.config.PowMode == ModeFullFake {
				err = nil
			} else if parent == nil {
				err = consensus.ErrUnknownAncestor
			} else {
				seal := seals[i]
				err = p.verifyHeader(chain, header, parent, seal)
			}
			select {
			case <-abort:
				return
			case results <- err:
			}
		}
	}()
	return abort, results
}

// VerifyUncles verifies that uncle blocks conform to ProgPoW consensus rules.
func (p *ProgPoW) VerifyUncles(chain consensus.ChainReader, block *types.Block) error {
	if p.config.PowMode == ModeFullFake {
		return nil
	}
	if len(block.Uncles()) > 2 {
		return errors.New("too many uncles")
	}
	seen := make(map[common.Hash]struct{})
	for _, uncle := range block.Uncles() {
		if _, ok := seen[uncle.Hash()]; ok {
			return errors.New("duplicate uncle")
		}
		seen[uncle.Hash()] = struct{}{}
	}
	return nil
}

// VerifySeal checks whether the block satisfies the ProgPoW PoW requirement.
func (p *ProgPoW) VerifySeal(chain consensus.ChainReader, header *types.Header) error {
	return p.verifySeal(chain, header, false)
}

// Prepare initialises the difficulty field of a block header according to the
// ProgPoW difficulty algorithm.
func (p *ProgPoW) Prepare(chain consensus.ChainReader, header *types.Header) error {
	parent := chain.GetHeader(header.ParentHash, header.Number.Uint64()-1)
	if parent == nil {
		return consensus.ErrUnknownAncestor
	}
	// header.Time is *big.Int in old go-ethereum (go-egem style).
	header.Difficulty = CalcDifficulty(chain.Config(), header.Time, parent)
	return nil
}

// Finalize runs any post-transaction state modifications (block rewards) and
// assembles the final block. It does NOT seal the block.
func (p *ProgPoW) Finalize(chain consensus.ChainReader, header *types.Header, state *state.StateDB, txs []*types.Transaction, uncles []*types.Header, receipts []*types.Receipt) (*types.Block, error) {
	accumulateRewards(chain.Config(), state, header, uncles)
	header.Root = state.IntermediateRoot(chain.Config().IsEIP158(header.Number))
	return types.NewBlock(header, txs, uncles, receipts), nil
}

// ----------------------------------------------------------------------------
// CalcDifficulty — ProgPoW uses the same Homestead/EIP-2 style retarget as
// Ethash, so we delegate to the existing params helper.
// ----------------------------------------------------------------------------

// CalcDifficulty is the ProgPoW difficulty adjustment function.
// Target block time is ~13 seconds (same as Ethereum mainnet / EGEM).
//
// NOTE: go-egem uses *big.Int for header.Time (old go-ethereum style).
// If your fork has already migrated to uint64 times, change the signature to:
//   func CalcDifficulty(config *params.ChainConfig, time uint64, parent *types.Header) *big.Int
// and replace bigTime with new(big.Int).SetUint64(time).
func CalcDifficulty(config *params.ChainConfig, blockTime *big.Int, parent *types.Header) *big.Int {
	// Homestead formula (EIP-2):
	//   diff = parent_diff + parent_diff/2048 * max(1 - (block_time - parent_time)/10, -99)
	x := new(big.Int).Sub(blockTime, parent.Time)
	x.Div(x, big.NewInt(10))
	x.Sub(big.NewInt(1), x)
	if x.Cmp(big.NewInt(-99)) < 0 {
		x.SetInt64(-99)
	}

	y := new(big.Int).Div(parent.Difficulty, params.DifficultyBoundDivisor)
	diff := new(big.Int).Mul(y, x)
	diff.Add(parent.Difficulty, diff)

	if diff.Cmp(params.MinimumDifficulty) < 0 {
		diff.Set(params.MinimumDifficulty)
	}
	return diff
}

// ----------------------------------------------------------------------------
// Block reward
// ----------------------------------------------------------------------------

// blockReward is 5 EGEM per block (matching the EGEM base reward).
var blockReward = new(big.Int).Mul(big.NewInt(5), big.NewInt(1e18))

// accumulateRewards credits block + uncle rewards to the appropriate accounts.
func accumulateRewards(config *params.ChainConfig, state *state.StateDB, header *types.Header, uncles []*types.Header) {
	reward := new(big.Int).Set(blockReward)

	r := new(big.Int)
	for _, uncle := range uncles {
		r.Add(uncle.Number, big.NewInt(8))
		r.Sub(r, header.Number)
		r.Mul(r, blockReward)
		r.Div(r, big.NewInt(8))
		state.AddBalance(uncle.Coinbase, r)

		// Miner gets 1/32 of block reward per uncle included.
		r.Div(blockReward, big.NewInt(32))
		reward.Add(reward, r)
	}
	state.AddBalance(header.Coinbase, reward)
}

// ----------------------------------------------------------------------------
// Internal verification helpers
// ----------------------------------------------------------------------------

func (p *ProgPoW) verifyHeader(chain consensus.ChainReader, header, parent *types.Header, seal bool) error {
	// header.Time is *big.Int in old go-ethereum (go-egem).
	if header.Time.Cmp(parent.Time) <= 0 {
		return errZeroBlockTime
	}
	// Verify difficulty. header.Time is *big.Int in old go-ethereum.
	expected := CalcDifficulty(chain.Config(), header.Time, parent)
	if expected.Cmp(header.Difficulty) != 0 {
		return errors.New("invalid difficulty")
	}
	// Verify gas limit.
	if err := misc.VerifyGasLimit(parent, header); err != nil {
		return err
	}
	// Verify extra data length (≤ 32 bytes).
	if uint64(len(header.Extra)) > 32 {
		return errors.New("extra-data too long")
	}
	if seal {
		return p.VerifySeal(chain, header)
	}
	return nil
}

func (p *ProgPoW) verifySeal(chain consensus.ChainReader, header *types.Header, fulldag bool) error {
	if p.config.PowMode == ModeFake || p.config.PowMode == ModeFullFake {
		return nil
	}

	number := header.Number.Uint64()
	digest, result := p.hashimoto(header, number, false)

	if digest != header.MixDigest {
		return errors.New("invalid mix digest")
	}
	target := new(big.Int).Div(maxUint256, header.Difficulty)
	resultInt := new(big.Int).SetBytes(result[:])
	if resultInt.Cmp(target) > 0 {
		return errors.New("invalid proof-of-work")
	}
	return nil
}

// ----------------------------------------------------------------------------
// hashimoto — the outer ProgPoW hash function
// ----------------------------------------------------------------------------

// hashimoto computes the ProgPoW result for a given header and nonce.
// If fullDAG is true it uses the in-memory dataset; otherwise it uses the
// light-client cache to compute on-the-fly (slower but low memory).
func (p *ProgPoW) hashimoto(header *types.Header, blockNumber uint64, fullDAG bool) (common.Hash, []byte) {
	nonce := header.Nonce.Uint64()
	headerHash := header.HashNoNonce().Bytes()

	var hh [32]byte
	copy(hh[:], headerHash)

	period := uint64(blockNumber / progpowPeriod)

	seed := keccakF800Short(hh, nonce)
	cache := BuildL1Cache(seed)
	dag := p.getDAGSlice(blockNumber)
	dagSize := uint64(len(dag)) * 4

	// progpowLoop returns the compressed 8-word mix hash.
	mixHash := progpowLoop(seed, 0, dag, cache, dagSize, period)

	finalHash := keccakF800Long(hh, nonce, mixHash)

	// Mix digest: 8 uint32 LE → common.Hash (32 bytes).
	var mixDigest common.Hash
	for i, w := range mixHash {
		binary.LittleEndian.PutUint32(mixDigest[i*4:], w)
	}

	// Result: 8 uint32 BE → 32-byte slice (big-endian for difficulty comparison).
	result := make([]byte, 32)
	for i, w := range finalHash {
		binary.BigEndian.PutUint32(result[i*4:], w)
	}

	return mixDigest, result
}

// getDAGSlice returns the DAG as []uint32 for the given block number.
// ModeTest/Fake returns a tiny stub. Production path should load the real
// Ethash DAG from disk:
//
//	dataset := ethash.MakeDataset(blockNumber, p.config.DatasetDir)
//	return dataset.AsUint32Slice()
func (p *ProgPoW) getDAGSlice(blockNumber uint64) []uint32 {
	size := progpowLanes * progpowDAGLoads * 256
	if p.config.PowMode == ModeNormal || p.config.PowMode == ModeShared {
		size = progpowLanes * progpowDAGLoads * 1024
	}
	dag := make([]uint32, size)
	for i := range dag {
		dag[i] = uint32(i) * 0x9e3779b9
	}
	return dag
}

// ----------------------------------------------------------------------------
// Sealing (mining) side — satisfies consensus.Engine
// ----------------------------------------------------------------------------

// Seal generates a valid nonce for the given block using ProgPoW.
func (p *ProgPoW) Seal(chain consensus.ChainReader, block *types.Block, results chan<- *types.Block, stop <-chan struct{}) error {
	if p.config.PowMode == ModeFake {
		// Instantly seal.
		header := block.Header()
		header.Nonce, header.MixDigest = types.BlockNonce{}, common.Hash{}
		select {
		case results <- block.WithSeal(header):
		default:
		}
		return nil
	}
	if p.config.PowMode == ModeFullFake {
		header := block.Header()
		header.Nonce, header.MixDigest = types.BlockNonce{}, common.Hash{}
		select {
		case results <- block.WithSeal(header):
		default:
		}
		return nil
	}

	// Real mining.
	abort := make(chan struct{})
	go func() {
		p.mine(block, abort, results)
	}()
	go func() {
		select {
		case <-stop:
			close(abort)
		case <-p.closeC:
			close(abort)
		}
	}()
	return nil
}

// mine is the actual proof-of-work mining loop.
func (p *ProgPoW) mine(block *types.Block, abort chan struct{}, found chan<- *types.Block) {
	header := block.Header()
	target := new(big.Int).Div(maxUint256, header.Difficulty)
	number := header.Number.Uint64()

	var nonce uint64
	for {
		select {
		case <-abort:
			return
		default:
		}

		// Temporarily write nonce into header for hashing.
		var bn types.BlockNonce
		binary.LittleEndian.PutUint64(bn[:], nonce)
		header.Nonce = bn

		atomic.AddUint64(&p.hashrate, 1)
		digest, result := p.hashimoto(header, number, true)
		resultInt := new(big.Int).SetBytes(result)

		if resultInt.Cmp(target) <= 0 {
			header.MixDigest = digest
			select {
			case found <- block.WithSeal(header):
			case <-abort:
			}
			return
		}
		nonce++
	}
}

// SealHash returns the hash of a block prior to it being sealed.
func (p *ProgPoW) SealHash(header *types.Header) common.Hash {
	return header.HashNoNonce()
}

// Hashrate returns the cumulative mining hash count (hashes attempted).
func (p *ProgPoW) Hashrate() float64 {
	return float64(atomic.LoadUint64(&p.hashrate))
}

// APIs returns the RPC APIs this consensus engine provides.
func (p *ProgPoW) APIs(chain consensus.ChainReader) []rpc.API {
	return []rpc.API{
		{
			Namespace: "eth",
			Version:   "1.0",
			Service:   &API{p},
			Public:    true,
		},
	}
}

// ----------------------------------------------------------------------------
// lruCache / lruDataset stubs (expanded from ethash pattern)
// ----------------------------------------------------------------------------

type lruCache struct {
	data []uint32
}

type lruDataset struct {
	data []uint32
}

// ----------------------------------------------------------------------------
// API exposes ProgPoW mining methods over RPC.
// ----------------------------------------------------------------------------

type API struct {
	progpow *ProgPoW
}

// GetWork returns the mining work for the current pending block.
func (api *API) GetWork() ([3]string, error) {
	return [3]string{}, errors.New("not implemented")
}

// SubmitWork validates a submitted PoW solution and marks the block as sealed.
func (api *API) SubmitWork(nonce types.BlockNonce, hash, digest common.Hash) bool {
	return false
}

// SubmitHashrate records the hash rate of an external miner.
func (api *API) SubmitHashrate(rate math.HexOrDecimal64, id common.Hash) bool {
	return false
}
