#!/usr/bin/env bash
# Interactive deployment script for Smelt on the Gno.land Onyx Testnet (onyx-1).
# Runs gnokey interactively so you enter your own passphrase locally.
# Idempotent: skips username/packages that are already on-chain.
#
# Usage:
#   ./scripts/deploy-onyx.sh [key-name]
#
# Defaults:
#   KEY_NAME=smelt-deployer
#   NAMESPACE=nym-smelt001

set -euo pipefail

KEY_NAME="${1:-smelt-deployer}"
NAMESPACE="${SMELT_NAMESPACE:-nym-smelt001}"
CHAIN_ID="onyx-1"
REMOTE="https://rpc.onyx.testnets.gno.land:443"
GNOKEY="${GNOKEY_BIN:-$(command -v gnokey || echo "$HOME/go/bin/gnokey")}"
ROOT_DIR="$(cd "$(dirname "$0")/.." && pwd)"

CALL_GAS_FEE="1000000ugnot"
CALL_GAS_WANTED="60000000"
ADDPKG_GAS_FEE="1000000ugnot"
ADDPKG_GAS_WANTED="150000000"

if [ ! -x "$GNOKEY" ]; then
    echo "ERROR: gnokey not found (checked PATH and ~/go/bin/gnokey)" >&2
    exit 1
fi

pkg_exists() {
    "$GNOKEY" query vm/qfile -data "$1" -remote "$REMOTE" 2>/dev/null | grep -q "gnomod.toml"
}

echo "=== Smelt Onyx Testnet Deployment ==="
echo "  Key       : $KEY_NAME"
echo "  Namespace : $NAMESPACE"
echo "  Chain ID  : $CHAIN_ID"
echo "  Remote    : $REMOTE"
echo ""

echo "[1/6] Registering username '$NAMESPACE' on gno.land/r/sys/namereg/v0..."
if "$GNOKEY" query vm/qeval -data "gno.land/r/sys/users.IsNameTaken(\"$NAMESPACE\")" -remote "$REMOTE" 2>/dev/null | grep -q "(true bool)"; then
    echo "      -> '$NAMESPACE' is already registered; skipping."
else
    "$GNOKEY" maketx call \
        -pkgpath "gno.land/r/sys/namereg/v0" \
        -func "Register" \
        -args "$NAMESPACE" \
        -gas-fee "$CALL_GAS_FEE" \
        -gas-wanted "$CALL_GAS_WANTED" \
        -max-deposit "5000000ugnot" \
        -chainid "$CHAIN_ID" \
        -remote "$REMOTE" \
        -broadcast=true \
        "$KEY_NAME"
fi

echo ""
echo "[2/6] Deploying shared runtime package: gno.land/p/${NAMESPACE}/solrt ..."
if pkg_exists "gno.land/p/${NAMESPACE}/solrt"; then
    echo "      -> already deployed; skipping."
else
    "$GNOKEY" maketx addpkg \
        -pkgpath "gno.land/p/${NAMESPACE}/solrt" \
        -pkgdir "${ROOT_DIR}/gno/p/solrt" \
        -gas-fee "$ADDPKG_GAS_FEE" \
        -gas-wanted "$ADDPKG_GAS_WANTED" \
        -max-deposit "20000000ugnot" \
        -chainid "$CHAIN_ID" \
        -remote "$REMOTE" \
        -broadcast=true \
        "$KEY_NAME"
fi

echo ""
echo "[3/6] Deploying core realm: gno.land/r/${NAMESPACE}/portbook ..."
if pkg_exists "gno.land/r/${NAMESPACE}/portbook"; then
    echo "      -> already deployed; skipping."
else
    "$GNOKEY" maketx addpkg \
        -pkgpath "gno.land/r/${NAMESPACE}/portbook" \
        -pkgdir "${ROOT_DIR}/gno/r/portbook" \
        -gas-fee "$ADDPKG_GAS_FEE" \
        -gas-wanted "$ADDPKG_GAS_WANTED" \
        -max-deposit "20000000ugnot" \
        -chainid "$CHAIN_ID" \
        -remote "$REMOTE" \
        -broadcast=true \
        "$KEY_NAME"
fi

echo ""
echo "[4/6] Deploying transpiled utility realm: gno.land/r/${NAMESPACE}/disperse ..."
if pkg_exists "gno.land/r/${NAMESPACE}/disperse"; then
    echo "      -> already deployed; skipping."
else
    "$GNOKEY" maketx addpkg \
        -pkgpath "gno.land/r/${NAMESPACE}/disperse" \
        -pkgdir "${ROOT_DIR}/gno/r/disperse" \
        -gas-fee "$ADDPKG_GAS_FEE" \
        -gas-wanted "$ADDPKG_GAS_WANTED" \
        -max-deposit "20000000ugnot" \
        -chainid "$CHAIN_ID" \
        -remote "$REMOTE" \
        -broadcast=true \
        "$KEY_NAME"
fi

echo ""
echo "[5/6] Deploying idiomatic GRC-20 showcase realm: gno.land/r/${NAMESPACE}/demo_grc20 ..."
if pkg_exists "gno.land/r/${NAMESPACE}/demo_grc20"; then
    echo "      -> already deployed; skipping."
else
    "$GNOKEY" maketx addpkg \
        -pkgpath "gno.land/r/${NAMESPACE}/demo_grc20" \
        -pkgdir "${ROOT_DIR}/gno/r/demo_grc20" \
        -gas-fee "$ADDPKG_GAS_FEE" \
        -gas-wanted "$ADDPKG_GAS_WANTED" \
        -max-deposit "20000000ugnot" \
        -chainid "$CHAIN_ID" \
        -remote "$REMOTE" \
        -broadcast=true \
        "$KEY_NAME"
fi

echo ""
echo "[6/6] Seeding PortBook with live deployments and initial community port requests..."
"$GNOKEY" maketx call \
    -pkgpath "gno.land/r/${NAMESPACE}/portbook" \
    -func "RegisterPort" \
    -args "BatchDisperse" \
    -args "Utility" \
    -args "https://github.com/aber-dev-crypto/smelt/blob/main/example-sol/cryptobatch.disperse.sol" \
    -args "7de85c322b00382df617472cd92dbc25f5b05849af8a3bb38db504a9186ad17f" \
    -args "gno.land/r/${NAMESPACE}/disperse" \
    -args "ai-assisted" \
    -args "5" \
    -args "5" \
    -args "2" \
    -args "0" \
    -args "Atomic multi-recipient ugnot sender transpiled from BatchDisperse.sol and importing shared p/${NAMESPACE}/solrt." \
    -gas-fee "$CALL_GAS_FEE" \
    -gas-wanted "$CALL_GAS_WANTED" \
    -max-deposit "5000000ugnot" \
    -chainid "$CHAIN_ID" \
    -remote "$REMOTE" \
    -broadcast=true \
    "$KEY_NAME"

"$GNOKEY" maketx call \
    -pkgpath "gno.land/r/${NAMESPACE}/portbook" \
    -func "RegisterPort" \
    -args "SimpleERC20 (Native GRC-20)" \
    -args "Token" \
    -args "https://github.com/aber-dev-crypto/smelt/blob/main/testdata/contracts/SimpleERC20.sol" \
    -args "3d7d00ba75894bb05929d2297e5e3606c1f42d84478a91ac78e06cc872ef0775" \
    -args "gno.land/r/${NAMESPACE}/demo_grc20" \
    -args "idiomatic" \
    -args "7" \
    -args "7" \
    -args "1" \
    -args "0" \
    -args "ERC-20 transpiled idiomatically to native p/nt/grc20/v0 + p/nt/ownable/v0 with an interactive testnet Faucet." \
    -gas-fee "$CALL_GAS_FEE" \
    -gas-wanted "$CALL_GAS_WANTED" \
    -max-deposit "5000000ugnot" \
    -chainid "$CHAIN_ID" \
    -remote "$REMOTE" \
    -broadcast=true \
    "$KEY_NAME"

"$GNOKEY" maketx call \
    -pkgpath "gno.land/r/${NAMESPACE}/portbook" \
    -func "RequestPort" \
    -args "WETH9" \
    -args "DeFi" \
    -args "https://etherscan.io/address/0xc02aaa39b223fe8d0a0e5c4f27ead9083c756cc2" \
    -args "Canonical wrapped native token pattern for DeFi realms." \
    -gas-fee "$CALL_GAS_FEE" \
    -gas-wanted "$CALL_GAS_WANTED" \
    -max-deposit "5000000ugnot" \
    -chainid "$CHAIN_ID" \
    -remote "$REMOTE" \
    -broadcast=true \
    "$KEY_NAME"

"$GNOKEY" maketx call \
    -pkgpath "gno.land/r/${NAMESPACE}/portbook" \
    -func "RequestPort" \
    -args "Multicall3" \
    -args "Utility" \
    -args "https://github.com/mds1/multicall" \
    -args "Aggregate read/write calls into a single Gno realm helper." \
    -gas-fee "$CALL_GAS_FEE" \
    -gas-wanted "$CALL_GAS_WANTED" \
    -max-deposit "5000000ugnot" \
    -chainid "$CHAIN_ID" \
    -remote "$REMOTE" \
    -broadcast=true \
    "$KEY_NAME"

"$GNOKEY" maketx call \
    -pkgpath "gno.land/r/${NAMESPACE}/portbook" \
    -func "RequestPort" \
    -args "UniswapV2Pair" \
    -args "DeFi" \
    -args "https://github.com/Uniswap/v2-core/blob/master/contracts/UniswapV2Pair.sol" \
    -args "Constant-product AMM pair using solrt.U256 and MulDiv." \
    -gas-fee "$CALL_GAS_FEE" \
    -gas-wanted "$CALL_GAS_WANTED" \
    -max-deposit "5000000ugnot" \
    -chainid "$CHAIN_ID" \
    -remote "$REMOTE" \
    -broadcast=true \
    "$KEY_NAME"

echo ""
echo "=== DONE! Live Onyx Testnet URLs ==="
echo "  solrt      : https://onyx.testnets.gno.land/p/${NAMESPACE}/solrt"
echo "  portbook   : https://onyx.testnets.gno.land/r/${NAMESPACE}/portbook"
echo "  disperse   : https://onyx.testnets.gno.land/r/${NAMESPACE}/disperse"
echo "  demo_grc20 : https://onyx.testnets.gno.land/r/${NAMESPACE}/demo_grc20"
