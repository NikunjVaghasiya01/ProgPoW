package progpow

import (
	"encoding/hex"
	"fmt"
	"testing"
)

// ----------------------------------------------------------------------------
// Helpers
// ----------------------------------------------------------------------------

func makeStubDAG(numRows int) []uint32 {
	size := numRows * progpowLanes * progpowDAGLoads
	dag := make([]uint32, size)
	for i := range dag {
		dag[i] = uint32(i) * 0x9e3779b9
	}
	return dag
}

func fullHash(header [32]byte, nonce uint64, blockNum uint64) (seed, mixHash, finalHash [8]uint32) {
	period := blockNum / progpowPeriod
	seed = keccakF800Short(header, nonce)
	dag := makeStubDAG(256)
	cache := BuildL1Cache(seed)
	dagSize := uint64(len(dag)) * 4
	mixHash = progpowLoop(seed, 0, dag, cache, dagSize, period)
	finalHash = keccakF800Long(header, nonce, mixHash)
	return
}

// ----------------------------------------------------------------------------
// keccak_f800
// ----------------------------------------------------------------------------

func TestKeccakF800Determinism(t *testing.T) {
	var h [32]byte
	if keccakF800Short(h, 0) != keccakF800Short(h, 0) {
		t.Fatal("not deterministic")
	}
}

func TestKeccakF800NonZero(t *testing.T) {
	var h [32]byte
	seed := keccakF800Short(h, 0)
	for _, w := range seed {
		if w != 0 {
			t.Logf("seed = %08x %08x %08x %08x ...", seed[0], seed[1], seed[2], seed[3])
			return
		}
	}
	t.Fatal("all-zero output")
}

func TestKeccakF800NonceSensitivity(t *testing.T) {
	var h [32]byte
	if keccakF800Short(h, 0) == keccakF800Short(h, 1) {
		t.Fatal("nonce change had no effect")
	}
}

func TestKeccakF800HeaderSensitivity(t *testing.T) {
	var h1, h2 [32]byte
	h2[0] = 1
	if keccakF800Short(h1, 0) == keccakF800Short(h2, 0) {
		t.Fatal("header change had no effect")
	}
}

func TestKeccakF800LongDiffersFromShort(t *testing.T) {
	var h [32]byte
	var zeroMix [8]uint32
	s := keccakF800Short(h, 0)
	l := keccakF800Long(h, 0, zeroMix)
	if s == l {
		t.Fatal("short and long should differ")
	}
}

// ----------------------------------------------------------------------------
// KISS99
// ----------------------------------------------------------------------------

func TestKISS99Determinism(t *testing.T) {
	r1 := kiss99State{1, 2, 3, 4}
	r2 := kiss99State{1, 2, 3, 4}
	for i := 0; i < 200; i++ {
		if r1.next() != r2.next() {
			t.Fatalf("diverged at step %d", i)
		}
	}
}

func TestKISS99Variance(t *testing.T) {
	r := kiss99State{0xdeadbeef, 0xcafebabe, 0x12345678, 0xabcdef01}
	seen := make(map[uint32]bool)
	for i := 0; i < 100; i++ {
		seen[r.next()] = true
	}
	if len(seen) < 95 {
		t.Fatalf("too many repeated values: only %d unique in 100 draws", len(seen))
	}
}

// ----------------------------------------------------------------------------
// Math ops
// ----------------------------------------------------------------------------

func TestMathOpAllSelectors(t *testing.T) {
	a, b := uint32(0xdeadbeef), uint32(0x12345678)
	for s := uint32(0); s < 11; s++ {
		r := mathOp(a, b, s)
		t.Logf("mathOp(a,b,%d) = %08x", s, r)
	}
}

func TestMergeAllSelectors(t *testing.T) {
	for s := uint32(0); s < 4; s++ {
		r := merge(0xdeadbeef, 0x12345678, s)
		t.Logf("merge(%d) = %08x", s, r)
	}
}

// ----------------------------------------------------------------------------
// buildProgram
// ----------------------------------------------------------------------------

func TestBuildProgramDeterminism(t *testing.T) {
	var seed [8]uint32
	seed[0] = 0xaabbccdd
	r1 := seedRNG(seed, 0)
	r2 := seedRNG(seed, 0)
	p1 := buildProgram(&r1)
	p2 := buildProgram(&r2)
	if p1 != p2 {
		t.Fatal("buildProgram not deterministic")
	}
}

func TestBuildProgramRegBounds(t *testing.T) {
	var seed [8]uint32
	rng := seedRNG(seed, 0)
	p := buildProgram(&rng)
	for i, d := range p.dstReg {
		if d >= progpowRegs {
			t.Errorf("dstReg[%d]=%d out of range", i, d)
		}
	}
	for i, s := range p.srcReg {
		if s >= progpowRegs {
			t.Errorf("srcReg[%d]=%d out of range", i, s)
		}
	}
}

func TestBuildProgramPeriodChangesProgram(t *testing.T) {
	var seed [8]uint32
	r0 := seedRNG(seed, 0)
	r1 := seedRNG(seed, 1)
	p0 := buildProgram(&r0)
	p1 := buildProgram(&r1)
	if p0 == p1 {
		t.Fatal("different periods produced identical programs")
	}
}

// ----------------------------------------------------------------------------
// progpowLoop
// ----------------------------------------------------------------------------

func TestProgpowLoopDeterminism(t *testing.T) {
	var h [32]byte
	seed := keccakF800Short(h, 42)
	dag := makeStubDAG(256)
	cache := BuildL1Cache(seed)
	dagSize := uint64(len(dag)) * 4
	m1 := progpowLoop(seed, 0, dag, cache, dagSize, 0)
	m2 := progpowLoop(seed, 0, dag, cache, dagSize, 0)
	if m1 != m2 {
		t.Fatal("not deterministic")
	}
}

func TestProgpowLoopNonZero(t *testing.T) {
	var h [32]byte
	seed := keccakF800Short(h, 0)
	dag := makeStubDAG(256)
	cache := BuildL1Cache(seed)
	mix := progpowLoop(seed, 0, dag, cache, uint64(len(dag))*4, 0)
	for _, w := range mix {
		if w != 0 {
			return
		}
	}
	t.Fatal("mix is all zeros")
}

func TestProgpowLoopNonceSensitivity(t *testing.T) {
	var h [32]byte
	s0 := keccakF800Short(h, 0)
	s1 := keccakF800Short(h, 1)
	dag := makeStubDAG(256)
	c0 := BuildL1Cache(s0)
	c1 := BuildL1Cache(s1)
	dagSize := uint64(len(dag)) * 4
	if progpowLoop(s0, 0, dag, c0, dagSize, 0) == progpowLoop(s1, 0, dag, c1, dagSize, 0) {
		t.Fatal("different nonces produced identical mix")
	}
}

func TestProgpowLoopPeriodSensitivity(t *testing.T) {
	var h [32]byte
	seed := keccakF800Short(h, 0)
	dag := makeStubDAG(256)
	cache := BuildL1Cache(seed)
	dagSize := uint64(len(dag)) * 4
	if progpowLoop(seed, 0, dag, cache, dagSize, 0) == progpowLoop(seed, 0, dag, cache, dagSize, 1) {
		t.Fatal("different periods produced identical mix")
	}
}

// ----------------------------------------------------------------------------
// Full hash pipeline
// ----------------------------------------------------------------------------

func TestFullHashDeterminism(t *testing.T) {
	var h [32]byte
	_, _, f1 := fullHash(h, 99999, 0)
	_, _, f2 := fullHash(h, 99999, 0)
	if f1 != f2 {
		t.Fatal("full hash not deterministic")
	}
}

func TestFullHashNonceSensitivity(t *testing.T) {
	var h [32]byte
	_, _, f0 := fullHash(h, 0, 0)
	_, _, f1 := fullHash(h, 1, 0)
	if f0 == f1 {
		t.Fatal("nonce change had no effect on final hash")
	}
}

func TestFullHashBlockSensitivity(t *testing.T) {
	var h [32]byte
	// Blocks 0 and 10 are in different periods (period = block/10).
	_, _, f0 := fullHash(h, 0, 0)
	_, _, f1 := fullHash(h, 0, 10)
	if f0 == f1 {
		t.Fatal("different periods (block 0 vs 10) produced identical hash")
	}
}

func TestFullHashNonZero(t *testing.T) {
	var h [32]byte
	_, _, final := fullHash(h, 0, 0)
	for _, w := range final {
		if w != 0 {
			return
		}
	}
	t.Fatal("final hash is all zeros")
}

// ----------------------------------------------------------------------------
// Summary print (always passes — shows the hash values for inspection)
// ----------------------------------------------------------------------------

func TestPrintSummary(t *testing.T) {
	cases := []struct {
		label  string
		header [32]byte
		nonce  uint64
		block  uint64
	}{
		{"block=0, nonce=0", [32]byte{}, 0, 0},
		{"block=0, nonce=1", [32]byte{}, 1, 0},
		{"block=10, nonce=0", [32]byte{}, 0, 10}, // new period
	}

	fmt.Println()
	fmt.Println("=== ProgPoW Hash Summary (stub DAG — not mainnet values) ===")
	for _, c := range cases {
		seed, mix, final := fullHash(c.header, c.nonce, c.block)

		seedB := wordsToBytes(seed[:], false)
		mixB := wordsToBytes(mix[:], false)
		finB := wordsToBytes(final[:], true) // big-endian for final

		fmt.Printf("\n  %s\n", c.label)
		fmt.Printf("    seed  : 0x%s\n", hex.EncodeToString(seedB))
		fmt.Printf("    mix   : 0x%s\n", hex.EncodeToString(mixB))
		fmt.Printf("    final : 0x%s\n", hex.EncodeToString(finB))
	}
	fmt.Println()
}

func wordsToBytes(words []uint32, bigEndian bool) []byte {
	b := make([]byte, len(words)*4)
	for i, w := range words {
		if bigEndian {
			b[i*4] = byte(w >> 24)
			b[i*4+1] = byte(w >> 16)
			b[i*4+2] = byte(w >> 8)
			b[i*4+3] = byte(w)
		} else {
			b[i*4] = byte(w)
			b[i*4+1] = byte(w >> 8)
			b[i*4+2] = byte(w >> 16)
			b[i*4+3] = byte(w >> 24)
		}
	}
	return b
}

// ----------------------------------------------------------------------------
// Benchmarks
// ----------------------------------------------------------------------------

func BenchmarkFullHashPipeline(b *testing.B) {
	var h [32]byte
	seed := keccakF800Short(h, 0)
	dag := makeStubDAG(1024)
	cache := BuildL1Cache(seed)
	dagSize := uint64(len(dag)) * 4
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		mix := progpowLoop(seed, uint32(i), dag, cache, dagSize, 0)
		keccakF800Long(h, uint64(i), mix)
	}
}

func BenchmarkKeccakF800Short(b *testing.B) {
	var h [32]byte
	for i := 0; i < b.N; i++ {
		keccakF800Short(h, uint64(i))
	}
}

func BenchmarkProgpowLoop(b *testing.B) {
	var h [32]byte
	seed := keccakF800Short(h, 0)
	dag := makeStubDAG(1024)
	cache := BuildL1Cache(seed)
	dagSize := uint64(len(dag)) * 4
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		progpowLoop(seed, uint32(i), dag, cache, dagSize, 0)
	}
}
