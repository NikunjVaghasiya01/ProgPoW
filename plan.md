Okay, the plan is as follows: we will not use Autolykos2 because the implementation will be long and difficult. Instead, we will take a more straightforward approach.

*A little side story:* we will still work on an Ethereum-based project, but this one will be proof of work, not proof of stake.

*So, the story goes:* before Ethereum switched to the proof of stake algorithm, there was a governance vote to decide whether they should change their proof of work algorithm to another proof of work algorithm called ProgPoW (which was more decentralized and ASIC-resistant, meaning only people with home computers could mine) or switch entirely to proof of stake, allowing anyone to run a node as a server but not requiring GPUs.

After some time, the decision was made to move to proof of stake, so Ethash was replaced by proof of stake. However, during the voting process, the Ethereum community had already developed the ProgPoW algorithm and even tested it on the network. Initially, they wanted to replace Ethash with ProgPoW to keep proof of work, but they never changed it out. So, the ProgPoW algorithm just stayed in development without implementation. But since they did test cases and run test scenarios, they essentially developed ProgPoW to match the Ethereum network and to inject and exchange the Ethash algorithm with ProgPoW.

This is why changing Ethash with ProgPoW will be much more straightforward and simpler than using Autolykos2.

Now, the catch is that the project we need to fork is an Ethereum-based project using Ethash, which is written in Go, and the ProgPoW algorithm, which we need to replace Ethash with, is written in C++. This means we will need to use wrappers to make them compatible.

**Short info on how to make it work properly:**

We need to fork the following project:
https://git.egem.io/team/go-egem
(This is the project we will fork, as it’s already an Ethereum clone using proof of work with Ethash, so we will work on this.)

This project is an old Ethereum-style project with Ethash implemented completely in Go, making it much easier to work with.

Next steps: We need to take the algorithm, which is already prepared to replace Ethash with:
https://github.com/ifdefelse/ProgPOW
(That’s where the hashing algorithm lives.)

You can find all the hashing algorithms there.

**Important references to understand how it works:**

1. Ethereum EIP 1057
https://github.com/ethereum/EIPs/blob/master/EIPS/eip-1057.md – This is the main reference where you get the idea about how it works, why it works, and includes other references.

2. Secondary reference (if needed later, only if u need might cause confusion):
   **Ethereum Classic ECIP 1070 (attempted adoption)**
   This shows how ProgPoW was proposed for ETC and can be useful for seeing integration steps into a chain config.
   https://github.com/ethereumclassic/ECIPs/issues/172

**In short, here’s what we need to do:** 
( You only need to worry about 1-5)

1. **Fork the EGEM codebase**

   * Clone the `go-egem` repository (EGEM’s Go Ethereum fork).
   * Set up your own Git repo for the new chain.

2. **Add ProgPoW consensus engine**

   * Create a new folder: `consensus/progpow/`.
   * Copy in the reference implementation from `ifdefelse/ProgPoW`.
   * Include files like:

     * `progpow.go`
     * `progpow_kernel.go`
     * `progpow_params.go`

3. **Wire ProgPoW into the chain config**

   * Open `params/config.go`.
   * Define a new consensus type for your chain (e.g., ProgPoW).
   * Set it as the active consensus from block 0 (or from a chosen fork block if you want a transition).
   * Example: Replace Ethash references with ProgPoW in your chain’s config struct.

4. **Update miner integration**

   * In `miner/worker.go`, replace Ethash calls with ProgPoW functions.
   * Ensure the mining loop uses ProgPoW kernels for hashing.
   * Add ProgPoW difficulty calculation logic.

5. **Adjust difficulty and block parameters**

   * Tune block time (e.g., 13–15 seconds).
   * Implement difficulty retargeting rules compatible with ProgPoW.
   * Test with different GPU setups to ensure stability.

6. **Define genesis block** (Don't worry too much about this for now, Nikunj can handle it)

   * Create a new `genesis.json` for your chain:

     * Chain ID
     * Block reward
     * Emission schedule
     * Consensus = ProgPoW
   * This ensures your chain starts with ProgPoW from block 0.

7. **Miner software** (Nikunj can handle this for now)

   * Use ethminer forks that support ProgPoW (already available from Ethereum’s testnet days).
   * Compile with CUDA/OpenCL support.
   * Point miners to your new chain’s bootnodes.

8. **Testnet deployment** (Nikunj can handle this for now)

   * Launch a private testnet with a few nodes.
   * Validate block production, difficulty adjustment, and smart contract execution.
   * Run EIP 1057 test vectors to confirm correctness.

9. **Mainnet launch** (Nikunj can handle this for now)

   * Once stable, launch your chain publicly.
   * Provide miners with binaries and genesis config.
   * Market it as EVM + ProgPoW + GPU friendly + ASIC resistant.

**Summary:**

* EGEM is the easiest base because it’s a lightweight EVM fork.
* You’ll import ProgPoW from `ifdefelse/ProgPoW`, wire it into EGEM’s consensus, and configure the genesis block.
* The heavy lifting involves miner integration and difficulty tuning, but all the building blocks already exist.