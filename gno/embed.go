// Package gnoruntime exposes the pure-Gno solrt runtime source files embedded in the smelt binary.
package gnoruntime

import "embed"

// SolrtFS contiene los archivos fuente del runtime solrt en Gno puro (Go 1.17).
//
//go:embed p/solrt/solrt.gno p/solrt/signed.gno p/solrt/u256.gno p/solrt/map.gno p/solrt/erc20.gno
var SolrtFS embed.FS
