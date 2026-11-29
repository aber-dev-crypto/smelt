//go:build js && wasm

package main

import (
	"bytes"
	"encoding/json"
	"strings"
	"syscall/js"

	"github.com/aber-dev-crypto/smelt/internal/analyzer"
	gnogen "github.com/aber-dev-crypto/smelt/internal/codegen/gno"
	"github.com/aber-dev-crypto/smelt/internal/frontend/solc"
	"github.com/aber-dev-crypto/smelt/internal/ir"
	"github.com/aber-dev-crypto/smelt/internal/passes"
)

type prepareResp struct {
	InputJSON string `json:"inputJSON,omitempty"`
	MetaJSON  string `json:"metaJSON,omitempty"`
	Error     string `json:"error,omitempty"`
}

type transpileOpts struct {
	Idiomatic     bool   `json:"idiomatic"`
	SharedRuntime bool   `json:"sharedRuntime"`
	ModulePrefix  string `json:"modulePrefix"`
}

type outFile struct {
	Path    string `json:"path"`
	Content string `json:"content"`
}

type transpileResp struct {
	Report     *analyzer.Report `json:"report,omitempty"`
	ReportText string           `json:"reportText,omitempty"`
	Files      []outFile        `json:"files,omitempty"`
	Error      string           `json:"error,omitempty"`
}

func jsPrepareInput(_ js.Value, args []js.Value) any {
	if len(args) < 2 {
		return marshalJSON(prepareResp{Error: "prepareInput requires (filename, source)"})
	}
	filename := args[0].String()
	source := args[1].String()

	inputJSON, meta, err := solc.BuildStandardJSONRequest(filename, source, true, true)
	if err != nil {
		return marshalJSON(prepareResp{Error: err.Error()})
	}
	metaBytes, err := json.Marshal(meta)
	if err != nil {
		return marshalJSON(prepareResp{Error: err.Error()})
	}
	return marshalJSON(prepareResp{
		InputJSON: string(inputJSON),
		MetaJSON:  string(metaBytes),
	})
}

func jsTranspile(_ js.Value, args []js.Value) any {
	if len(args) < 3 {
		return marshalJSON(transpileResp{Error: "transpile requires (solcOutputJSON, metaJSON, optsJSON)"})
	}
	solcOut := args[0].String()
	metaRaw := args[1].String()
	optsRaw := args[2].String()

	var meta solc.PreparedSources
	if strings.TrimSpace(metaRaw) != "" {
		if err := json.Unmarshal([]byte(metaRaw), &meta); err != nil {
			return marshalJSON(transpileResp{Error: "invalid metaJSON: " + err.Error()})
		}
	}

	var opts transpileOpts
	if strings.TrimSpace(optsRaw) != "" {
		if err := json.Unmarshal([]byte(optsRaw), &opts); err != nil {
			return marshalJSON(transpileResp{Error: "invalid optsJSON: " + err.Error()})
		}
	}

	compiled, err := solc.ParseStandardJSONResult([]byte(solcOut), &meta, "solc-js (browser)")
	if err != nil {
		return marshalJSON(transpileResp{Error: err.Error()})
	}

	rep := analyzer.Analyze(compiled)
	var repBuf bytes.Buffer
	analyzer.FormatText(&repBuf, rep)

	mod := ir.Lower(compiled)
	pipe := passes.DefaultPipeline()
	if opts.Idiomatic {
		pipe = passes.IdiomaticPipeline()
	}
	if err := pipe.Run(mod); err != nil {
		return marshalJSON(transpileResp{
			Report:     rep,
			ReportText: repBuf.String(),
			Error:      err.Error(),
		})
	}

	genOpts := gnogen.DefaultOptions()
	genOpts.Idiomatic = opts.Idiomatic
	if opts.ModulePrefix != "" {
		genOpts.ModulePathPrefix = opts.ModulePrefix
	}
	if opts.SharedRuntime {
		genOpts.EmbedRuntime = false
		genOpts.RuntimeImport = "gno.land/p/nym-smelt001/solrt"
	}

	files, err := gnogen.NewGenerator(genOpts).Generate(mod)
	if err != nil {
		return marshalJSON(transpileResp{
			Report:     rep,
			ReportText: repBuf.String(),
			Error:      err.Error(),
		})
	}

	out := make([]outFile, 0, len(files))
	for _, f := range files {
		out = append(out, outFile{
			Path:    f.RelPath,
			Content: string(f.Content),
		})
	}

	return marshalJSON(transpileResp{
		Report:     rep,
		ReportText: repBuf.String(),
		Files:      out,
	})
}

func marshalJSON(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		return `{"error":"internal json marshal error"}`
	}
	return string(b)
}

func main() {
	api := js.Global().Get("Object").New()
	api.Set("prepareInput", js.FuncOf(jsPrepareInput))
	api.Set("transpile", js.FuncOf(jsTranspile))
	api.Set("version", "0.5.0-wasm")
	js.Global().Set("__smeltWasm", api)

	// Signal readiness if a resolver hook was installed
	if onReady := js.Global().Get("__onSmeltWasmReady"); onReady.Type() == js.TypeFunction {
		onReady.Invoke()
	}

	select {}
}
