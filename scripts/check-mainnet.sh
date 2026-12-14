#!/usr/bin/env bash
# Read-only status of the Smelt packages on Gno.land mainnet:
# GPAS approval, whether the chain serves them, and gnoweb.
#
# Usage: ./scripts/check-mainnet.sh

NAMESPACE="${SMELT_NAMESPACE:-nym-smelt001}"
REMOTE="https://rpc.gno.land:443"
GPAS="https://gpas.gno.land"
GNOKEY="${GNOKEY_BIN:-$(command -v gnokey || echo "$HOME/go/bin/gnokey")}"

printf '%-36s %-32s %-8s %s\n' "PACKAGE" "GPAS" "CHAIN" "GNOWEB"
for p in "p/${NAMESPACE}/solrt" "r/${NAMESPACE}/portbook" "r/${NAMESPACE}/disperse" "r/${NAMESPACE}/demo_grc20"; do
    path="gno.land/$p"
    st="$(curl -sL -m 20 "${GPAS}/?path=${path}" | grep -A3 -F ">${path}<" | grep -oE '(passed[^<]*|in review queue|rejected[^<]*|failed[^<]*)' | head -1)"
    if "$GNOKEY" query vm/qfile -data "$path" -remote "$REMOTE" 2>/dev/null | grep -q gnomod.toml; then chain="live"; else chain="inert"; fi
    web="$(curl -s -o /dev/null -w '%{http_code}' "https://gno.land/$p")"
    printf '%-36s %-32s %-8s %s\n' "$p" "${st:-not submitted}" "$chain" "$web"
done

echo ""
echo "PortBook Stats (ports, requests, open, votes, contributors):"
"$GNOKEY" query vm/qeval -data "gno.land/r/${NAMESPACE}/portbook.Stats()" -remote "$REMOTE" 2>/dev/null | sed -n '2,6p' | tr '\n' ' '
echo ""
