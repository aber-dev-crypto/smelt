#!/usr/bin/env bash
# Interactive deployment of the Smelt suite to Gno.land MAINNET (gnoland-1).
# gnokey runs interactively so you type your passphrase locally.
# Idempotent: skips the username, packages and seed data already on-chain,
# so it is safe to re-run after a failed step.
#
# Usage:
#   ./scripts/deploy-mainnet.sh [key-name]
#
# Defaults:
#   KEY_NAME=smelt-deployer
#   NAMESPACE=nym-smelt001

set -euo pipefail

KEY_NAME="${1:-smelt-deployer}"
NAMESPACE="${SMELT_NAMESPACE:-nym-smelt001}"
CHAIN_ID="gnoland-1"
REMOTE="https://rpc.gno.land:443"
GNOWEB="https://gno.land"
GNOKEY="${GNOKEY_BIN:-$(command -v gnokey || echo "$HOME/go/bin/gnokey")}"
ROOT_DIR="$(cd "$(dirname "$0")/.." && pwd)"

# Min gas price on mainnet is 1ugnot per 1000 gas; fees below leave ~3x margin.
# gnokey simulates every tx before broadcasting, so a failing tx costs nothing.
CALL_GAS_WANTED="80000000"
CALL_GAS_FEE="250000ugnot"
ADDPKG_GAS_WANTED="250000000"
ADDPKG_GAS_FEE="750000ugnot"
ADDPKG_MAX_DEPOSIT="10000000ugnot"   # storage deposit cap per package (100ugnot/byte)
CALL_MAX_DEPOSIT="2000000ugnot"

q() { "$GNOKEY" query "$@" -remote "$REMOTE" 2>/dev/null; }
pkg_exists() { q vm/qfile -data "$1" | grep -q "gnomod.toml"; }
# Mainnet parks every new package until GPAS (https://gpas.gno.land) approves it,
# so a submitted package is "inert" for a while: treat it as already deployed.
GPAS="https://gpas.gno.land"
gpas_status() { curl -sL -m 20 "${GPAS}/?path=$1" | grep -A3 -F ">$1<" | grep -oE '(passed[^<]*|in review queue|rejected[^<]*|failed[^<]*)' | head -1 || true; }

if [ ! -x "$GNOKEY" ]; then
    echo "ERROR: gnokey not found (checked PATH and ~/go/bin/gnokey)" >&2
    exit 1
fi

ADDR="$("$GNOKEY" list | grep -E "^[0-9]+\. ${KEY_NAME} " | grep -oE 'g1[0-9a-z]{38}' | head -1 || true)"
if [ -z "$ADDR" ]; then
    echo "ERROR: key '$KEY_NAME' not found in gnokey" >&2
    exit 1
fi
BALANCE="$(q bank/balances/"$ADDR" | sed -n 's/^data: "\(.*\)"$/\1/p')"

echo "=== Smelt MAINNET Deployment ==="
echo "  Key       : $KEY_NAME ($ADDR)"
echo "  Balance   : ${BALANCE:-unknown}"
echo "  Namespace : $NAMESPACE"
echo "  Chain ID  : $CHAIN_ID"
echo "  Remote    : $REMOTE"
echo ""
echo "This spends real GNOT (~25 GNOT in fees and storage deposits)."
read -r -p "Type 'mainnet' to continue: " CONFIRM
[ "$CONFIRM" = "mainnet" ] || { echo "Aborted."; exit 1; }

call() { # call <func> [args...]
    local fn="$1"; shift
    local a=()
    for x in "$@"; do a+=(-args "$x"); done
    "$GNOKEY" maketx call \
        -pkgpath "gno.land/r/${NAMESPACE}/portbook" \
        -func "$fn" "${a[@]}" \
        -gas-fee "$CALL_GAS_FEE" -gas-wanted "$CALL_GAS_WANTED" \
        -max-deposit "$CALL_MAX_DEPOSIT" \
        -chainid "$CHAIN_ID" -remote "$REMOTE" -broadcast=true \
        "$KEY_NAME"
}

addpkg() { # addpkg <pkgpath> <dir>
    if pkg_exists "$1"; then
        echo "      -> already deployed; skipping."
        return
    fi
    local st; st="$(gpas_status "$1")"
    if [ -n "$st" ]; then
        echo "      -> already submitted, GPAS status: $st; skipping."
        return
    fi
    "$GNOKEY" maketx addpkg \
        -pkgpath "$1" -pkgdir "$2" \
        -gas-fee "$ADDPKG_GAS_FEE" -gas-wanted "$ADDPKG_GAS_WANTED" \
        -max-deposit "$ADDPKG_MAX_DEPOSIT" \
        -chainid "$CHAIN_ID" -remote "$REMOTE" -broadcast=true \
        "$KEY_NAME"
}

echo ""
echo "[1/6] Registering username '$NAMESPACE' on gno.land/r/sys/namereg/v0 ..."
OWNER="$(q vm/qeval -data "gno.land/r/sys/users.ResolveName(\"$NAMESPACE\")" | grep -oE 'g1[0-9a-z]{38}' | head -1 || true)"
if [ "$OWNER" = "$ADDR" ]; then
    echo "      -> already registered to $ADDR; skipping."
elif [ -n "$OWNER" ]; then
    echo "ERROR: '$NAMESPACE' is registered to $OWNER, not $ADDR" >&2
    exit 1
else
    # Registration price is 0 on mainnet today: Register panics unless the
    # attached amount equals the price exactly, so attach nothing.
    if ! q vm/qrender -data "gno.land/r/sys/namereg/v0:" | grep -q "Registration price: 0.000000 GNOT"; then
        echo "ERROR: registration price is no longer 0; check gno.land/r/sys/namereg/v0 and update this script" >&2
        exit 1
    fi
    "$GNOKEY" maketx call \
        -pkgpath "gno.land/r/sys/namereg/v0" \
        -func "Register" -args "$NAMESPACE" \
        -gas-fee "$CALL_GAS_FEE" -gas-wanted "$CALL_GAS_WANTED" \
        -max-deposit "$CALL_MAX_DEPOSIT" \
        -chainid "$CHAIN_ID" -remote "$REMOTE" -broadcast=true \
        "$KEY_NAME"
fi

echo ""
echo "[2/6] Deploying shared runtime package: gno.land/p/${NAMESPACE}/solrt ..."
addpkg "gno.land/p/${NAMESPACE}/solrt" "${ROOT_DIR}/gno/p/solrt"

echo ""
echo "[3/6] Deploying core realm: gno.land/r/${NAMESPACE}/portbook ..."
addpkg "gno.land/r/${NAMESPACE}/portbook" "${ROOT_DIR}/gno/r/portbook"

echo ""
echo "[4/6] Deploying transpiled utility realm: gno.land/r/${NAMESPACE}/disperse ..."
addpkg "gno.land/r/${NAMESPACE}/disperse" "${ROOT_DIR}/gno/r/disperse"

echo ""
echo "[5/6] Deploying idiomatic GRC-20 showcase realm: gno.land/r/${NAMESPACE}/demo_grc20 ..."
addpkg "gno.land/r/${NAMESPACE}/demo_grc20" "${ROOT_DIR}/gno/r/demo_grc20"

echo ""
echo "[6/6] Seeding PortBook with live deployments and initial port requests ..."
STATS="$(q vm/qeval -data "gno.land/r/${NAMESPACE}/portbook.Stats()" || true)"
if [ -z "$STATS" ]; then
    echo "      -> PortBook is not live yet (GPAS: $(gpas_status "gno.land/r/${NAMESPACE}/portbook"))."
    echo "         Re-run this script once it is enabled to seed it."
else
    # Stats() -> (ports, requests, ...): seed only the entries still missing,
    # so a run interrupted halfway can simply be re-run.
    read -r PORTS REQS < <(echo "$STATS" | grep -oE '\([0-9]+ uint64\)' | tr -dc '0-9 \n' | awk '{print $1}' | head -2 | tr '\n' ' '; echo) || true
    PORTS="${PORTS:-0}"; REQS="${REQS:-0}"
    echo "      -> PortBook has $PORTS ports and $REQS requests."

    [ "$PORTS" -lt 1 ] && call RegisterPort \
        "BatchDisperse" "Utility" \
        "https://github.com/aber-dev-crypto/smelt/blob/main/testdata/contracts/BatchDisperse.sol" \
        "7de85c322b00382df617472cd92dbc25f5b05849af8a3bb38db504a9186ad17f" \
        "gno.land/r/${NAMESPACE}/disperse" "ai-assisted" "5" "5" "2" "0" \
        "Atomic multi-recipient ugnot sender transpiled from BatchDisperse.sol and importing shared p/${NAMESPACE}/solrt."

    [ "$PORTS" -lt 2 ] && call RegisterPort \
        "SimpleERC20 (Native GRC-20)" "Token" \
        "https://github.com/aber-dev-crypto/smelt/blob/main/testdata/contracts/SimpleERC20.sol" \
        "3d7d00ba75894bb05929d2297e5e3606c1f42d84478a91ac78e06cc872ef0775" \
        "gno.land/r/${NAMESPACE}/demo_grc20" "idiomatic" "7" "7" "1" "0" \
        "ERC-20 transpiled idiomatically to native p/nt/grc20/v0 + p/nt/ownable/v0 with a demo Faucet."

    [ "$REQS" -lt 1 ] && call RequestPort "WETH9" "DeFi" \
        "https://etherscan.io/address/0xc02aaa39b223fe8d0a0e5c4f27ead9083c756cc2" \
        "Canonical wrapped native token pattern for DeFi realms."

    [ "$REQS" -lt 2 ] && call RequestPort "Multicall3" "Utility" \
        "https://github.com/mds1/multicall" \
        "Aggregate read/write calls into a single Gno realm helper."

    [ "$REQS" -lt 3 ] && call RequestPort "UniswapV2Pair" "DeFi" \
        "https://github.com/Uniswap/v2-core/blob/master/contracts/UniswapV2Pair.sol" \
        "Constant-product AMM pair using solrt.U256 and MulDiv."
    true
fi

echo ""
echo "=== DONE! Live Mainnet URLs ==="
echo "  solrt      : ${GNOWEB}/p/${NAMESPACE}/solrt"
echo "  portbook   : ${GNOWEB}/r/${NAMESPACE}/portbook"
echo "  disperse   : ${GNOWEB}/r/${NAMESPACE}/disperse"
echo "  demo_grc20 : ${GNOWEB}/r/${NAMESPACE}/demo_grc20"
echo ""
echo "Remaining balance: $(q bank/balances/"$ADDR" | sed -n 's/^data: "\(.*\)"$/\1/p')"
