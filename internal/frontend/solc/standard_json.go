package solc

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
)

// PreparedSources holds the virtual source map prepared for an external standard-json
// solc compiler (such as solc-js running in a browser Web Worker).
type PreparedSources struct {
	TargetFiles    []string          `json:"target_files"`
	Sources        map[string]string `json:"sources"`
	ShimmedImports []string          `json:"shimmed_imports"`
	RelaxedPragmas map[string]string `json:"relaxed_pragmas"`
}

// BuildStandardJSONRequest prepares an in-memory standard-json solc request from a single
// Solidity source string, resolving built-in OpenZeppelin / PRBMath shims and optionally
// relaxing pinned 0.8.x pragmas so any 0.8.x solc-js build can parse the AST.
func BuildStandardJSONRequest(filename, source string, useShims, relaxPragma bool) ([]byte, *PreparedSources, error) {
	if strings.TrimSpace(filename) == "" {
		filename = "Contract.sol"
	}
	sources := map[string]string{filename: source}
	relaxed := make(map[string]string)
	if relaxPragma {
		if updated, orig, ok := relaxPinnedPragma(source); ok {
			sources[filename] = updated
			relaxed[filename] = orig
		}
	}

	var shimmed []string
	if useShims {
		seen := map[string]bool{filename: true}
		queue := []string{filename}
		for len(queue) > 0 {
			curr := queue[0]
			queue = queue[1:]
			matches := importPattern.FindAllStringSubmatch(sources[curr], -1)
			for _, m := range matches {
				imp := m[1]
				if seen[imp] {
					continue
				}
				if shimSrc, ok := BuiltinShims[imp]; ok {
					seen[imp] = true
					sources[imp] = shimSrc
					shimmed = append(shimmed, imp)
					queue = append(queue, imp)
				}
			}
		}
	}
	slices.Sort(shimmed)

	in := standardJSONInput{
		Language: "Solidity",
		Sources:  make(map[string]standardJSONSrc, len(sources)),
		Settings: standardJSONSettings{
			OutputSelection: map[string]map[string][]string{
				"*": {"": {"ast"}},
			},
		},
	}
	for k, v := range sources {
		in.Sources[k] = standardJSONSrc{Content: v}
	}

	raw, err := json.Marshal(in)
	if err != nil {
		return nil, nil, fmt.Errorf("marshaling standard-json input: %w", err)
	}
	return raw, &PreparedSources{
		TargetFiles:    []string{filename},
		Sources:        sources,
		ShimmedImports: shimmed,
		RelaxedPragmas: relaxed,
	}, nil
}

// ParseStandardJSONResult decodes raw standard-json output from solc/solc-js into a CompileResult.
func ParseStandardJSONResult(outputJSON []byte, meta *PreparedSources, compilerLabel string) (*CompileResult, error) {
	var out standardJSONOutput
	if err := json.Unmarshal(outputJSON, &out); err != nil {
		return nil, fmt.Errorf("parsing solc standard-json output: %w", err)
	}

	var fatal []string
	for _, d := range out.Errors {
		if d.Severity == "error" {
			msg := strings.TrimSpace(d.FormattedMessage)
			if msg == "" {
				msg = d.Message
			}
			fatal = append(fatal, msg)
		}
	}
	if len(fatal) > 0 {
		return nil, fmt.Errorf("solc compilation errors:\n%s", strings.Join(fatal, "\n"))
	}

	if compilerLabel == "" {
		compilerLabel = "solc-js (browser)"
	}

	isShim := make(map[string]bool)
	var targets, shimmed []string
	var relaxed map[string]string
	srcMap := make(map[string]string)
	if meta != nil {
		targets = slices.Clone(meta.TargetFiles)
		shimmed = slices.Clone(meta.ShimmedImports)
		relaxed = meta.RelaxedPragmas
		srcMap = meta.Sources
		for _, s := range meta.ShimmedImports {
			isShim[s] = true
		}
	}
	if len(targets) == 0 {
		for k := range out.Sources {
			if !isShim[k] {
				targets = append(targets, k)
			}
		}
		slices.Sort(targets)
	}

	res := &CompileResult{
		CompilerBinary: compilerLabel,
		TargetFiles:    targets,
		Sources:        make(map[string]*SourceOutput, len(out.Sources)),
		Errors:         out.Errors,
		ShimmedImports: shimmed,
		RelaxedPragmas: relaxed,
	}
	for name, srcOut := range out.Sources {
		res.Sources[name] = &SourceOutput{
			ID:      srcOut.ID,
			Path:    name,
			Content: srcMap[name],
			AST:     srcOut.AST,
			IsShim:  isShim[name],
		}
	}
	return res, nil
}
