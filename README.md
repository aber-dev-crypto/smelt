<p align="center">
  <a href="https://www.loom.com/share/82fe19c6c9694400bde94379bc867e42">
    <img src="web/wwwroot/og.png" alt="Smelt — Refine Solidity into native Gno (Watch Demo Video)" width="760">
  </a>
</p>

# Smelt

**Refine Solidity into native Gno.**

`smelt` compiles Solidity `0.8.x` contracts into native [gno.land](https://gno.land) realms and packages — and ships with a **live in-browser WASM compiler (`solc-js` + `smelt.wasm`)**, an on-chain pure-Gno runtime (`solrt`), an interactive on-chain **PortBook** migration registry, and live transpiled showcase realms running on the **Gno.land Onyx Testnet (`onyx-1`)**.

No emulated EVM, no bytecode wrapper — plain, readable Gno (Go 1.17 + Gno v1.8 stdlib) that you can audit, test with `gno test`, and compose on-chain. Same input → same output, byte for byte.

> *Smelt is an independent community-built developer tool and on-chain suite for Gno.land. It is not officially affiliated with or endorsed by Gno.land.*

**Live WASM Playground:** [smeltcli.xyz](https://smeltcli.xyz) · **Demo Video (1:29):** [Watch on Loom ↗](https://www.loom.com/share/82fe19c6c9694400bde94379bc867e42) · **Repo:** [github.com/aber-dev-crypto/smelt](https://github.com/aber-dev-crypto/smelt)

---

## Live on Gno.land Mainnet (`gnoland-1`)

The Gno components are deployed on **Gno.land mainnet** and interactive in `gnoweb` (connect **Adena Wallet** to vote, register ports, claim from the faucet, or batch-send `ugnot`):

| Component | Package / Realm Path | Live `gnoweb` Link | Description |
| :--- | :--- | :--- | :--- |
| **PortBook (Core Realm)** | `gno.land/r/nym-smelt001/portbook` | [Open PortBook ↗](https://gno.land/r/nym-smelt001/portbook) | On-chain Solidity → Gno migration registry & community port request/vote board with 1-click Adena `txlink`s |
| **Shared Runtime (`solrt`)** | `gno.land/p/nym-smelt001/solrt` | [Inspect `solrt` ↗](https://gno.land/p/nym-smelt001/solrt) | Reusable pure-Gno EVM runtime (`U256`, 512-bit `MulDiv`, exact-width checked math, AVL `OrderedMap`, ERC-20 adapter) |
| **BatchDisperse (Transpiled)** | `gno.land/r/nym-smelt001/disperse` | [Try Disperse ↗](https://gno.land/r/nym-smelt001/disperse) | Atomic multi-recipient `ugnot` sender transpiled from `BatchDisperse.sol` and importing on-chain `p/nym-smelt001/solrt` (*pending [GPAS](https://gpas.gno.land/?path=gno.land/r/nym-smelt001/disperse) approval on mainnet*) |
| **Demo GRC-20 (`$SMLT`)** | `gno.land/r/nym-smelt001/demo_grc20` | [Try `$SMLT` Faucet ↗](https://gno.land/r/nym-smelt001/demo_grc20) | `SimpleERC20.sol` transpiled via `--idiomatic` to native `p/nt/grc20/v0` + `p/nt/ownable/v0` with a 1-click demo Faucet |

The same suite also runs on the Onyx testnet (`onyx-1`): [PortBook on Onyx ↗](https://onyx.testnets.gno.land/r/nym-smelt001/portbook).

--- | :--- | :--- | :--- |
| **PortBook (Core Realm)** | `gno.land/r/nym-smelt001/portbook` | [Open PortBook ↗](https://onyx.testnets.gno.land/r/nym-smelt001/portbook) | On-chain Solidity → Gno migration registry & community port request/vote board with 1-click Adena `txlink`s |
| **Shared Runtime (`solrt`)** | `gno.land/p/nym-smelt001/solrt` | [Inspect `solrt` ↗](https://onyx.testnets.gno.land/p/nym-smelt001/solrt) | Reusable pure-Gno EVM runtime (`U256`, 512-bit `MulDiv`, exact-width checked math, AVL `OrderedMap`, ERC-20 adapter) |
| **BatchDisperse (Transpiled)** | `gno.land/r/nym-smelt001/disperse` | [Try Disperse ↗](https://onyx.testnets.gno.land/r/nym-smelt001/disperse) | Atomic multi-recipient `ugnot` sender transpiled from `BatchDisperse.sol` and importing on-chain `p/nym-smelt001/solrt` |
| **Demo GRC-20 (`$SMLT`)** | `gno.land/r/nym-smelt001/demo_grc20` | [Try `$SMLT` Faucet ↗](https://onyx.testnets.gno.land/r/nym-smelt001/demo_grc20) | `SimpleERC20.sol` transpiled via `--idiomatic` to native `p/nt/grc20/v0` + `p/nt/ownable/v0` with an interactive testnet Faucet |

---

## [00] // install

**Linux / macOS:**

```sh
curl -sSfL https://smeltcli.xyz/install.sh | sh
```

**Windows (PowerShell):**

```powershell
irm https://smeltcli.xyz/install.ps1 | iex
```

**Build from source (requires Go 1.27+):**

```sh
git clone https://github.com/aber-dev-crypto/smelt
cd smelt
go build -o smelt ./cmd/smelt
```

### Toolchain requirements

`smelt` shells out to the official compilers rather than reimplementing them:

- **`solc` or `solcjs` (`0.8.x`)** on your `PATH` (for AST & type resolution).
  Quick setup if you don't have native `solc`: `npm i -g solc` or `bun add -g solc`.
- **`gno` & `gnokey` (`v1.8.0`)** on your `PATH` (needed for `smelt verify`, `smelt deploy`, and `--ai=assist`):
  ```sh
  git clone --depth=1 --branch v1.8.0 https://github.com/gnolang/gno ~/.gno/src
  cd ~/.gno/src && make install_gno install_gnokey
  export GNOROOT="$HOME/.gno/src"
  export PATH="$HOME/go/bin:$PATH"
  ```

---

## [01] // cli (60-second quickstart)

Four commands: `analyze`, `convert`, `verify`, and `deploy`. Flags work before or after the path.

### 1. Audit a Solidity project before touching code

```sh
smelt analyze ./testdata/contracts/SimpleERC20.sol
smelt analyze --json ./testdata/contracts
```

Walks the `solc` AST and prints what translates deterministically, what needs attention (`Warn`: hardcoded `0x...` addresses, `payable`, dynamic `IERC20(addr)` casts, constructors with args), and what has no 1:1 equivalent (`Hole`: `assembly`/Yul, `delegatecall`, `try/catch`, `int256`).

Foundry projects (`foundry.toml` + `remappings.txt`) are picked up automatically. Standalone files importing common `@openzeppelin/*` or `@prb/math/*` contracts also work out of the box via built-in shims (disable with `--no-shims`).

### 2. Transpile deterministically

```sh
# 1:1 deterministic mode (default, zero network calls)
smelt convert ./testdata/contracts/Counter.sol -o ./out/counter

# Idiomatic gno.land mode: ERC-20 -> native GRC-20 + Ownable, live Markdown Render()
smelt convert --idiomatic ./testdata/contracts/SimpleERC20.sol -o ./out/erc20

# Link against the live shared on-chain solrt package instead of embedding solrt_gen.gno
smelt convert ./testdata/contracts/Counter.sol -o ./out/counter \
  --runtime-import=gno.land/p/nym-smelt001/solrt

# Convert and immediately run `gno test`
smelt convert ./testdata/contracts/TokenVault.sol -o ./out/vault --verify
```

### 3. Verify generated realms on GnoVM

```sh
smelt verify ./out/counter
```

### 4. Deploy to Onyx Testnet (`onyx-1`), Mainnet, or local `gnodev`

```sh
# Dry run: auto-reads gnomod.toml and prints the exact gnokey command + gnoweb URL
smelt deploy ./out/counter --network onyx --key smelt-deployer

# Broadcast interactively with gnokey
smelt deploy ./out/counter --network onyx --key smelt-deployer --broadcast
```

### Optional surgical AI (`--ai=assist`)

By default (`--ai=off`), `smelt` makes **zero network calls** and emits explicit `panic("TODO(smelt): ...")` stubs wherever a `Hole` appears.

If you want to resolve isolated holes (like inline `assembly` blocks) using your own OpenAI-compatible server (Ollama, LM Studio, llama.cpp, vLLM, OpenRouter, OpenAI, or any self-hosted `/v1/chat/completions` endpoint):

```sh
# Local server (e.g. Ollama)
smelt convert ./testdata/contracts/BatchDisperse.sol -o ./out/disperse \
  --ai=assist \
  --ai-endpoint=http://localhost:11434/v1 \
  --ai-model=qwen2.5-coder:7b

# Custom / self-hosted OpenAI-compatible server with API key
export SMELT_AI_ENDPOINT="https://your-llm.example.com/v1"
export SMELT_AI_MODEL="your-model-name"
export SMELT_AI_API_KEY="your-api-key"

smelt convert ./testdata/contracts/BatchDisperse.sol -o ./out/disperse --ai=assist
```

How `--ai=assist` stays predictable and auditable:
- **Only isolated `Hole` nodes** are sent to the model — never the whole contract.
- **`gno test` verification is mandatory** in `--ai=assist` mode. If compilation fails, `smelt` retries up to `--max-retries` (default `2`) with the compiler error. If it still fails, it reverts cleanly to safe `TODO(smelt)` stubs.
- Verified resolutions are pinned by hole hash in `smelt.lock` and wrapped with `// BEGIN smelt-ai` / `// END smelt-ai` markers. Subsequent runs (and CI) reuse the lockfile with zero LLM calls.

---

## [02] // architecture & pipeline

```text
.sol ──► solc (--standard-json)
     ──► analyzer (auto / warn / hole)
     ──► ir lowering
     ──► passes: c3flatten → modifiers → crossing → naming [→ standards]
     ──► codegen (strict Go 1.17 + Gno v1.8 stdlib)
     ──► verify (gno test)
     ──► deploy (gnokey maketx addpkg → Onyx / Mainnet)
```

Key engineering choices:
- **Host vs target split:** `smelt` is written in Go 1.27, while emitted code strictly targets **Gno (Go 1.17)** — no generics, no `min`/`max`/`clear`, no goroutines or channels.
- **Exact-width checked arithmetic (`solrt`):** `uint8`/`16`/`32`/`64` and `int8`/`16`/`32`/`64` use width-exact overflow checks; `uint72`..`uint248` (`uint96`, `uint128`, etc.) enforce `.CheckBits(N)` so overflows revert at $2^N$ instead of $2^{256}$; `uint256` uses 256-bit `U256` with 512-bit `MulDiv`.
- **Inheritance & base constructors:** C3 linearization flattens `virtual`/`override`/`super` and chains base constructors in Solidity's base-to-derived order.
- **Anti-front-running `Init`:** parameterized Solidity constructors become `Init(cur realm, ...)` guarded fail-closed by `deployer` captured in `func init(cur realm)` during deployment.
- **Deterministic state maps:** Solidity `mapping`s compile to a pure-Gno AVL `OrderedMap` with zero-value defaults and collision-free `KeyJoin` for nested mappings.
- **Composable on-chain runtime:** `solrt` is embedded into `solrt_gen.gno` for instant offline `gno test`, or imported directly on-chain via `--runtime-import=gno.land/p/nym-smelt001/solrt`.

---

## [03] // repository map

Don't trust a transpiler blindly — read it:

- `cmd/smelt/` — CLI entrypoint (`analyze`, `convert`, `verify`, `deploy`, `version`).
- `gno/p/solrt/` — Pure-Gno runtime (`U256`, `MulDiv`, exact-width checked math, `OrderedMap`, `ERC20Token` adapter) deployed at `gno.land/p/nym-smelt001/solrt`.
- `gno/r/portbook/` — On-chain Migration Registry & Community Port Board deployed at `gno.land/r/nym-smelt001/portbook`.
- `gno/r/disperse/` — Transpiled atomic batch-sender importing on-chain `solrt`, deployed at `gno.land/r/nym-smelt001/disperse`.
- `gno/r/demo_grc20/` — Idiomatic ERC-20 → GRC-20 showcase with demo Faucet, deployed at `gno.land/r/nym-smelt001/demo_grc20`.
- `internal/frontend/solc/` — `solc`/`solcjs` standard-json runner, Foundry remappings, built-in library shims, typed AST.
- `internal/analyzer/` — Migrability scanner, standard detection, CLI/JSON reports.
- `internal/ir/` & `internal/passes/` — IR lowering and deterministic passes (`c3flatten`, `modifiers`, `crossing`, `naming`, `standards`).
- `internal/codegen/gno/` — Go 1.17 / Gno emitter, idiomatic GRC-20 & Markdown `Render()` generator.
- `internal/ai/` — Optional surgical hole resolver & `smelt.lock` (off unless `--ai=assist`).
- `testdata/` — Contract corpus and 7 full behavioral lifecycle suites executed on real GnoVM `v1.8.0`.
- `scripts/deploy-onyx.sh` — Idempotent Onyx testnet deployment & PortBook seeding script.
- `scripts/deploy-mainnet.sh` — Idempotent, GPAS-aware mainnet deployment & PortBook seeding script.
- `scripts/check-mainnet.sh` — Read-only GPAS / on-chain / gnoweb status of the mainnet packages.

Run the full Go + Gno test suites:

```sh
# Go compiler & GnoVM functional lifecycle tests
go test -v ./...

# On-chain Gno packages & realms (solrt, portbook, disperse, demo_grc20)
cd gno && gno test -v ./...
```

---

## [04] // known limitations (beta)

`smelt` never silently alters contract semantics. Unsupported constructs are explicitly flagged by `smelt analyze` and emitted as safe `Hole` stubs:

- **Wide signed integers (`int72`..`int256`):** flagged as `UNSUPPORTED_WIDE_SIGNED_INT` until `solrt.I256` is added (never silently truncated to `int64`).
- **Low-level EVM constructs:** inline `assembly` (Yul), `delegatecall` / EVM proxies, `create`/`create2`, `selfdestruct`, `try/catch` partial rollbacks, and `fallback()`/`receive()` become explicit `Hole` nodes.
- **ABI encoding & hashing:** `keccak256`, `abi.encode*`, and packed `bytes32` helpers are planned for `v0.6`.
- **Arbitrary cross-contract calls:** `IERC20` / `SafeERC20` calls wire through `solrt.ERC20Token`; arbitrary external contract interfaces need Gno package/registry wiring.

---

## [05] // license

[MIT](LICENSE) — Copyright (c) 2026 Aber DEV ([smeltcli.xyz](https://smeltcli.xyz)).
