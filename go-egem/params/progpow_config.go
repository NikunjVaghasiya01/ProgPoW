package params

// ProgPoWConfig is the consensus engine config for ProgPoW proof-of-work.
// Add this field to ChainConfig in config.go:
//
//   ProgPoW *ProgPoWConfig `json:"progpow,omitempty"` // ProgPoW switch block (nil = disabled)
//
// Then in ChainConfig.Engine() (or wherever Ethash is selected), add:
//
//   if c.ProgPoW != nil {
//       return progpow.New(progpow.Config{...})
//   }
type ProgPoWConfig struct {
	// Period is the number of blocks per ProgPoW epoch (default: 10).
	// Must match progpowPeriod in consensus/progpow/progpow_params.go.
	Period uint64 `json:"period"`
}

// DefaultProgPoWConfig is the ProgPoW config used for a chain that runs
// ProgPoW from genesis (block 0).
var DefaultProgPoWConfig = &ProgPoWConfig{
	Period: 10,
}

// ProgPoWChainConfig is a sample ChainConfig diff showing the changes needed
// in params/config.go to enable ProgPoW on an EGEM-derived chain.
//
// In the existing ChainConfig struct, add:
//
//   Ethash    *EthashConfig    `json:"ethash,omitempty"`    // REMOVE or keep for migration
//   ProgPoW   *ProgPoWConfig   `json:"progpow,omitempty"`   // ADD
//
// And update the Engine() method (or wherever Ethash is instantiated) to:
//
//   func (c *ChainConfig) Engine() consensus.Engine {
//       switch {
//       case c.ProgPoW != nil:
//           return progpow.New(progpow.Config{
//               CacheDir:       node.ResolvePath("progpow"),
//               CachesInMem:    2,
//               CachesOnDisk:   3,
//               DatasetDir:     node.ResolvePath("progpow-dag"),
//               DatasetsInMem:  1,
//               DatasetsOnDisk: 2,
//           })
//       default:
//           return ethash.New(ethash.Config{...}) // existing Ethash fallback
//       }
//   }
//
// For a chain that uses ProgPoW from block 0, your genesis ChainConfig should
// look like:
//
//   var EGEMProgPoWChainConfig = &params.ChainConfig{
//       ChainId:             big.NewInt(1987),
//       HomesteadBlock:      big.NewInt(0),
//       EIP155Block:         big.NewInt(0),
//       EIP158Block:         big.NewInt(0),
//       ByzantiumBlock:      big.NewInt(0),
//       ConstantinopleBlock: nil,
//       ProgPoW:             params.DefaultProgPoWConfig,
//   }
var _ = DefaultProgPoWConfig // prevent unused-import errors
