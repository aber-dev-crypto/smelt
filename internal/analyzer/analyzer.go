// Package analyzer evaluates Solidity contracts from the solc AST
// and classifies their deterministic migrability to Gno before generating code.
package analyzer

import (
	"fmt"
	"slices"
	"strings"

	"github.com/aber-dev-crypto/smelt/internal/frontend/solc"
)

// Level clasifica el nivel de soporte determinista de un constructo Solidity.
type Level string

const (
	LevelAuto Level = "auto"
	LevelWarn Level = "warn"
	LevelHole Level = "hole"
)

// Finding documenta un patrón relevante detectado durante el análisis.
type Finding struct {
	Level      Level  `json:"level"`
	Code       string `json:"code"`
	Contract   string `json:"contract,omitempty"`
	Function   string `json:"function,omitempty"`
	Message    string `json:"message"`
	Location   string `json:"location"`
	Suggestion string `json:"suggestion,omitempty"`
}

// ContractSummary resume las métricas de migrabilidad de un contrato concreto.
type ContractSummary struct {
	Name             string   `json:"name"`
	Kind             string   `json:"kind"`
	File             string   `json:"file"`
	Abstract         bool     `json:"abstract,omitempty"`
	Bases            []string `json:"bases,omitempty"`
	StateVars        int      `json:"state_vars"`
	Structs          int      `json:"structs"`
	Enums            int      `json:"enums"`
	Modifiers        int      `json:"modifiers"`
	Events           int      `json:"events"`
	TotalFunctions   int      `json:"total_functions"`
	CleanFunctions   int      `json:"clean_functions"`
	HoleFunctions    int      `json:"hole_functions"`
	WarnCount        int      `json:"warn_count"`
	HoleCount        int      `json:"hole_count"`
	DeterministicPct float64  `json:"deterministic_pct"`
	RecommendedMode  string   `json:"recommended_mode"`
}

// Report resume el resultado global del análisis sobre uno o más archivos Solidity.
type Report struct {
	Compiler          string            `json:"compiler"`
	Files             []string          `json:"files"`
	Contracts         []ContractSummary `json:"contracts"`
	DetectedStandards []string          `json:"detected_standards,omitempty"`
	ShimmedImports    []string          `json:"shimmed_imports,omitempty"`
	TotalFunctions    int               `json:"total_functions"`
	CleanFunctions    int               `json:"clean_functions"`
	HoleFunctions     int               `json:"hole_functions"`
	WarnCount         int               `json:"warn_count"`
	HoleCount         int               `json:"hole_count"`
	DeterministicPct  float64           `json:"deterministic_pct"`
	Findings          []Finding         `json:"findings"`
}

// Analyze recorre los ASTs de los archivos objetivo y genera un Report completo.
func Analyze(res *solc.CompileResult) *Report {
	rep := &Report{
		Compiler:       res.CompilerBinary,
		Files:          slices.Clone(res.TargetFiles),
		ShimmedImports: slices.Clone(res.ShimmedImports),
	}

	standards := make(map[string]struct{})

	// Record compiler-level warnings (relaxed pragmas / shims)
	for _, f := range res.TargetFiles {
		if orig, ok := res.RelaxedPragmas[f]; ok {
			rep.addFinding(Finding{
				Level:      LevelWarn,
				Code:       "PRAGMA_RELAXED",
				Message:    fmt.Sprintf("Pinned pragma (%s) temporarily relaxed to >=0.8.0 for the installed solc", orig),
				Location:   f,
				Suggestion: "Install the exact solc version or pass --strict-pragma to require an exact match.",
			})
		}
	}

	for _, imp := range res.ShimmedImports {
		rep.addFinding(Finding{
			Level:      LevelWarn,
			Code:       "SHIM_IMPORT_USED",
			Message:    fmt.Sprintf("External import resolved via built-in shim: %s", imp),
			Location:   imp,
			Suggestion: "Pass --include-path <node_modules|lib> to resolve the real implementation on disk.",
		})
		detectImportStandard(imp, standards)
	}

	for _, filePath := range res.TargetFiles {
		srcOut, ok := res.Sources[filePath]
		if !ok || srcOut.AST == nil || srcOut.IsShim {
			continue
		}
		analyzeSourceUnit(srcOut, rep, standards)
	}

	for s := range standards {
		rep.DetectedStandards = append(rep.DetectedStandards, s)
	}
	slices.Sort(rep.DetectedStandards)

	for _, c := range rep.Contracts {
		rep.TotalFunctions += c.TotalFunctions
		rep.CleanFunctions += c.CleanFunctions
		rep.HoleFunctions += c.HoleFunctions
	}

	if rep.TotalFunctions > 0 {
		rep.DeterministicPct = (float64(rep.CleanFunctions) / float64(rep.TotalFunctions)) * 100.0
	} else if rep.HoleCount == 0 {
		rep.DeterministicPct = 100.0
	}

	return rep
}

func (r *Report) addFinding(f Finding) {
	r.Findings = append(r.Findings, f)
	switch f.Level {
	case LevelWarn:
		r.WarnCount++
	case LevelHole:
		r.HoleCount++
	}
}

func analyzeSourceUnit(src *solc.SourceOutput, rep *Report, standards map[string]struct{}) {
	topLevelEvents := 0

	for _, node := range src.AST.Nodes {
		switch node.NodeType {
		case "ImportDirective":
			detectImportStandard(node.File, standards)
		case "EventDefinition":
			topLevelEvents++
		case "ContractDefinition":
			summary := analyzeContract(src, node, topLevelEvents, rep, standards)
			rep.Contracts = append(rep.Contracts, summary)
		}
	}
}

func analyzeContract(src *solc.SourceOutput, contract *solc.Node, topLevelEvents int, rep *Report, standards map[string]struct{}) ContractSummary {
	summary := ContractSummary{
		Name:     contract.Name,
		Kind:     contract.ContractKind,
		File:     src.Path,
		Abstract: contract.Abstract,
		Events:   topLevelEvents,
	}

	for _, base := range contract.BaseContracts {
		if base.BaseName != nil && base.BaseName.Name != "" {
			summary.Bases = append(summary.Bases, base.BaseName.Name)
			detectBaseStandard(base.BaseName.Name, standards)
		}
	}

	fnNames := make(map[string]bool)
	var warnedDynamicERC20 bool

	for _, member := range contract.Nodes {
		switch member.NodeType {
		case "VariableDeclaration":
			summary.StateVars++
			if member.Visibility == "public" && member.Name != "" {
				fnNames[member.Name] = true
			}
			analyzeVariableDecl(src, contract.Name, member, &summary, rep)
		case "StructDefinition":
			summary.Structs++
		case "EnumDefinition":
			summary.Enums++
		case "ModifierDefinition":
			summary.Modifiers++
		case "EventDefinition":
			summary.Events++
		case "FunctionDefinition":
			if !member.Implemented && contract.ContractKind == "interface" {
				if member.Name != "" {
					fnNames[member.Name] = true
				}
				continue
			}
			if member.Name != "" {
				fnNames[member.Name] = true
			}
			summary.TotalFunctions++
			hasHole := analyzeFunction(src, contract.Name, member, &summary, rep, standards, &warnedDynamicERC20)
			if hasHole {
				summary.HoleFunctions++
			} else {
				summary.CleanFunctions++
			}
		}
	}

	// Detect standards by method signatures (ERC-20 / ERC-721)
	if fnNames["transfer"] && fnNames["approve"] && fnNames["transferFrom"] && fnNames["balanceOf"] {
		standards["ERC-20 (GRC-20 candidate)"] = struct{}{}
	}
	if fnNames["ownerOf"] && fnNames["safeTransferFrom"] && fnNames["tokenURI"] {
		standards["ERC-721 (GRC-721 candidate)"] = struct{}{}
	}

	if summary.TotalFunctions > 0 {
		summary.DeterministicPct = (float64(summary.CleanFunctions) / float64(summary.TotalFunctions)) * 100.0
		// If contract-level holes exist (e.g. int256 state var), never report 100%
		if summary.HoleCount > 0 && summary.DeterministicPct == 100.0 {
			summary.DeterministicPct = 0.0
		}
	} else if summary.HoleCount == 0 {
		summary.DeterministicPct = 100.0
	}

	switch {
	case summary.HoleCount == 0:
		summary.RecommendedMode = "deterministic (--ai=off)"
	case summary.DeterministicPct >= 50:
		summary.RecommendedMode = "hybrid (--ai=assist for isolated holes)"
	default:
		summary.RecommendedMode = "ai-assisted (--ai=assist / idiomatic rewrite)"
	}

	return summary
}

func analyzeVariableDecl(src *solc.SourceOutput, contractName string, v *solc.Node, summary *ContractSummary, rep *Report) {
	if wideType, ok := detectWideSignedType(v.TypeName, v.TypeDescriptions); ok {
		summary.HoleCount++
		rep.addFinding(Finding{
			Level:      LevelHole,
			Code:       "UNSUPPORTED_WIDE_SIGNED_INT",
			Contract:   contractName,
			Message:    fmt.Sprintf("Signed integer >64 bits (%s) on state variable '%s' (I256 not yet in solrt)", wideType, v.Name),
			Location:   solc.SrcLocation(src.Path, src.Content, v.Src),
			Suggestion: "Use int64 or smaller if values fit in 64 bits, or resolve with --ai=assist / custom I256 to avoid silent truncation.",
		})
	}
	initNode := v.InitialValue
	if initNode == nil {
		initNode = v.Value.Node
	}
	if initNode == nil {
		return
	}
	solc.Walk(initNode, func(n *solc.Node) bool {
		if isHardcodedEVMAddress(n) {
			summary.WarnCount++
			rep.addFinding(Finding{
				Level:      LevelWarn,
				Code:       "HARDCODED_EVM_ADDRESS",
				Contract:   contractName,
				Message:    fmt.Sprintf("Hardcoded EVM address literal (%s) in state variable '%s'", n.Value.String, v.Name),
				Location:   solc.SrcLocation(src.Path, src.Content, n.Src),
				Suggestion: "Replace the 0x... address with a gno.land Bech32 address (g1...) or pass it via Init().",
			})
		}
		return true
	})
}

func analyzeFunction(
	src *solc.SourceOutput,
	contractName string,
	fn *solc.Node,
	summary *ContractSummary,
	rep *Report,
	standards map[string]struct{},
	warnedDynamicERC20 *bool,
) (hasHole bool) {
	fnLabel := fn.Name
	if fnLabel == "" {
		fnLabel = fn.Kind
	}

	// fallback() / receive()
	if fn.Kind == "fallback" || fn.Kind == "receive" {
		hasHole = true
		summary.HoleCount++
		rep.addFinding(Finding{
			Level:      LevelHole,
			Code:       "UNSUPPORTED_FALLBACK",
			Contract:   contractName,
			Function:   fnLabel,
			Message:    fmt.Sprintf("Function '%s()' has no direct equivalent in Gno", fn.Kind),
			Location:   solc.SrcLocation(src.Path, src.Content, fn.Src),
			Suggestion: "Gno dispatches calls by explicit function name; expose a named method instead.",
		})
	}

	// constructor with arguments
	if fn.Kind == "constructor" && len(fn.Parameters.ParamNodes()) > 0 {
		summary.WarnCount++
		rep.addFinding(Finding{
			Level:      LevelWarn,
			Code:       "CONSTRUCTOR_WITH_ARGS",
			Contract:   contractName,
			Function:   "constructor",
			Message:    fmt.Sprintf("Constructor with %d parameters (Gno 'func init()' takes no arguments)", len(fn.Parameters.ParamNodes())),
			Location:   solc.SrcLocation(src.Path, src.Content, fn.Src),
			Suggestion: "smelt will generate an explicit Init(...) function guarded by deployer and 'initialized'.",
		})
	}

	// payable
	if fn.StateMutability == "payable" {
		summary.WarnCount++
		rep.addFinding(Finding{
			Level:      LevelWarn,
			Code:       "PAYABLE_NATIVE_VALUE",
			Contract:   contractName,
			Function:   fnLabel,
			Message:    fmt.Sprintf("Function '%s' is payable (receives native coins via msg.value)", fnLabel),
			Location:   solc.SrcLocation(src.Path, src.Content, fn.Src),
			Suggestion: "In Gno, attached coins are read via chain/banker (BankerTypeOriginSend) with explicit denom (e.g. ugnot).",
		})
	}

	// Check parameters and return values for >64-bit signed ints (int72..int256)
	for _, p := range append(fn.Parameters.ParamNodes(), fn.ReturnParameters.ParamNodes()...) {
		if wideType, ok := detectWideSignedType(p.TypeName, p.TypeDescriptions); ok {
			hasHole = true
			summary.HoleCount++
			rep.addFinding(Finding{
				Level:      LevelHole,
				Code:       "UNSUPPORTED_WIDE_SIGNED_INT",
				Contract:   contractName,
				Function:   fnLabel,
				Message:    fmt.Sprintf("Signed integer >64 bits (%s) in signature of '%s'", wideType, fnLabel),
				Location:   solc.SrcLocation(src.Path, src.Content, p.Src),
				Suggestion: "smelt never silently truncates int256 to int64; use int64 or resolve explicitly.",
			})
		}
	}

	if fn.Body == nil {
		return hasHole
	}

	solc.Walk(fn.Body, func(n *solc.Node) bool {
		switch n.NodeType {
		case "VariableDeclaration":
			if wideType, ok := detectWideSignedType(n.TypeName, n.TypeDescriptions); ok {
				hasHole = true
				summary.HoleCount++
				rep.addFinding(Finding{
					Level:      LevelHole,
					Code:       "UNSUPPORTED_WIDE_SIGNED_INT",
					Contract:   contractName,
					Function:   fnLabel,
					Message:    fmt.Sprintf("Local signed integer >64 bits (%s %s) in '%s'", wideType, n.Name, fnLabel),
					Location:   solc.SrcLocation(src.Path, src.Content, n.Src),
					Suggestion: "smelt never silently truncates int256 to int64; use int64 or resolve explicitly.",
				})
			}
		case "InlineAssembly":
			hasHole = true
			summary.HoleCount++
			rep.addFinding(Finding{
				Level:      LevelHole,
				Code:       "UNSUPPORTED_YUL",
				Contract:   contractName,
				Function:   fnLabel,
				Message:    fmt.Sprintf("Inline assembly (Yul) block in '%s'", fnLabel),
				Location:   solc.SrcLocation(src.Path, src.Content, n.Src),
				Suggestion: "Use --ai=assist (HoleResolver) or rewrite the high-level logic with Gno primitives (banker/grc20).",
			})
			return false // do not descend into Yul sub-AST

		case "TryStatement":
			hasHole = true
			summary.HoleCount++
			rep.addFinding(Finding{
				Level:      LevelHole,
				Code:       "UNSUPPORTED_TRY_CATCH",
				Contract:   contractName,
				Function:   fnLabel,
				Message:    fmt.Sprintf("try/catch statement in '%s' (partial rollback semantics differ in GnoVM)", fnLabel),
				Location:   solc.SrcLocation(src.Path, src.Content, n.Src),
				Suggestion: "Refactor to return explicit Go/Gno errors instead of catching sub-call reverts.",
			})

		case "UncheckedBlock":
			summary.WarnCount++
			rep.addFinding(Finding{
				Level:      LevelWarn,
				Code:       "UNCHECKED_BLOCK",
				Contract:   contractName,
				Function:   fnLabel,
				Message:    fmt.Sprintf("unchecked {} block in '%s'", fnLabel),
				Location:   solc.SrcLocation(src.Path, src.Content, n.Src),
				Suggestion: "Mapped to Unchecked* operations in solrt (explicit wrap-around).",
			})

		case "NewExpression":
			if n.TypeName != nil && n.TypeName.NodeType == "UserDefinedTypeName" {
				hasHole = true
				summary.HoleCount++
				rep.addFinding(Finding{
					Level:      LevelHole,
					Code:       "UNSUPPORTED_CREATE",
					Contract:   contractName,
					Function:   fnLabel,
					Message:    fmt.Sprintf("Dynamic deployment 'new %s(...)' in '%s'", n.TypeName.Name, fnLabel),
					Location:   solc.SrcLocation(src.Path, src.Content, n.Src),
					Suggestion: "In Gno, Realms cannot deploy other Realms at runtime; store managed structs inside a factory Realm.",
				})
			}

		case "MemberAccess":
			switch n.MemberName {
			case "delegatecall":
				hasHole = true
				summary.HoleCount++
				rep.addFinding(Finding{
					Level:      LevelHole,
					Code:       "UNSUPPORTED_DELEGATECALL",
					Contract:   contractName,
					Function:   fnLabel,
					Message:    fmt.Sprintf("Low-level '.delegatecall()' in '%s'", fnLabel),
					Location:   solc.SrcLocation(src.Path, src.Content, n.Src),
					Suggestion: "Gno does not support EVM delegatecall/proxies; use package composition or native governance.",
				})
			case "call", "staticcall", "callcode":
				if isAddressType(n.Expression) {
					hasHole = true
					summary.HoleCount++
					rep.addFinding(Finding{
						Level:      LevelHole,
						Code:       "UNSUPPORTED_LOW_LEVEL_CALL",
						Contract:   contractName,
						Function:   fnLabel,
						Message:    fmt.Sprintf("Low-level '.%s()' on address in '%s'", n.MemberName, fnLabel),
						Location:   solc.SrcLocation(src.Path, src.Content, n.Src),
						Suggestion: "Use typed calls to Gno interfaces/packages or chain/banker for native coin transfers.",
					})
				}
			case "origin":
				if n.Expression != nil && n.Expression.NodeType == "Identifier" && n.Expression.Name == "tx" {
					summary.WarnCount++
					rep.addFinding(Finding{
						Level:      LevelWarn,
						Code:       "TX_ORIGIN_USAGE",
						Contract:   contractName,
						Function:   fnLabel,
						Message:    fmt.Sprintf("Use of tx.origin in '%s'", fnLabel),
						Location:   solc.SrcLocation(src.Path, src.Content, n.Src),
						Suggestion: "Mapped to runtime.OriginCaller(); verify whether you actually need origin or cur.Previous().",
					})
				}
			case "balance":
				if isAddressType(n.Expression) {
					summary.WarnCount++
					rep.addFinding(Finding{
						Level:      LevelWarn,
						Code:       "NATIVE_BALANCE_QUERY",
						Contract:   contractName,
						Function:   fnLabel,
						Message:    fmt.Sprintf("Native balance query '.balance' in '%s'", fnLabel),
						Location:   solc.SrcLocation(src.Path, src.Content, n.Src),
						Suggestion: "Mapped to banker.NewReadonlyBanker().GetCoin(addr, denom).",
					})
				}
			case "mulDiv":
				if n.Expression != nil && n.Expression.Name == "PRBMath" {
					standards["PRBMath (mulDiv -> solrt.MulDiv)"] = struct{}{}
				}
			}

			// this.foo()
			if n.Expression != nil && n.Expression.NodeType == "Identifier" && n.Expression.Name == "this" {
				summary.WarnCount++
				rep.addFinding(Finding{
					Level:      LevelWarn,
					Code:       "EXTERNAL_SELF_CALL",
					Contract:   contractName,
					Function:   fnLabel,
					Message:    fmt.Sprintf("External self-call 'this.%s(...)' in '%s'", n.MemberName, fnLabel),
					Location:   solc.SrcLocation(src.Path, src.Content, n.Src),
					Suggestion: "Simplified in Gno to a direct local function call inside the same Realm.",
				})
			}

			// SafeERC20.*
			if n.Expression != nil && n.Expression.NodeType == "Identifier" && n.Expression.Name == "SafeERC20" {
				standards["ERC-20 / SafeERC20"] = struct{}{}
			}

		case "FunctionCall":
			// IERC20(address)
			if n.Kind == "typeConversion" && n.Expression != nil && n.Expression.Name == "IERC20" {
				standards["ERC-20 / SafeERC20"] = struct{}{}
				if !*warnedDynamicERC20 {
					*warnedDynamicERC20 = true
					summary.WarnCount++
					rep.addFinding(Finding{
						Level:      LevelWarn,
						Code:       "DYNAMIC_ERC20_CAST",
						Contract:   contractName,
						Function:   fnLabel,
						Message:    "Dynamic cast IERC20(address) detected (runtime token dispatch by address)",
						Location:   solc.SrcLocation(src.Path, src.Content, n.Src),
						Suggestion: "In Gno you cannot cast an address to an interface at runtime; use grc20.Teller or a token registry (grc20reg).",
					})
				}
			}

		case "Identifier":
			if n.Name == "selfdestruct" {
				hasHole = true
				summary.HoleCount++
				rep.addFinding(Finding{
					Level:      LevelHole,
					Code:       "UNSUPPORTED_SELFDESTRUCT",
					Contract:   contractName,
					Function:   fnLabel,
					Message:    fmt.Sprintf("Use of selfdestruct in '%s'", fnLabel),
					Location:   solc.SrcLocation(src.Path, src.Content, n.Src),
					Suggestion: "Replace with a 'paused/deprecated' flag and explicit withdrawal via banker.",
				})
			}

		case "Literal":
			if isHardcodedEVMAddress(n) {
				summary.WarnCount++
				rep.addFinding(Finding{
					Level:      LevelWarn,
					Code:       "HARDCODED_EVM_ADDRESS",
					Contract:   contractName,
					Function:   fnLabel,
					Message:    fmt.Sprintf("Hardcoded EVM address (%s) in '%s'", n.Value.String, fnLabel),
					Location:   solc.SrcLocation(src.Path, src.Content, n.Src),
					Suggestion: "Replace with a gno.land Bech32 address (g1...).",
				})
			}
		}
		return true
	})

	return hasHole
}

func isHardcodedEVMAddress(n *solc.Node) bool {
	if n == nil || n.NodeType != "Literal" || n.TypeDescriptions == nil {
		return false
	}
	if !strings.HasPrefix(n.TypeDescriptions.TypeIdentifier, "t_address") {
		return false
	}
	val := strings.ToLower(strings.TrimSpace(n.Value.String))
	if !strings.HasPrefix(val, "0x") || len(val) != 42 {
		return false
	}
	// Ignorar address(0) / 0x000...000
	return strings.Trim(val[2:], "0") != ""
}

func isAddressType(n *solc.Node) bool {
	if n == nil || n.TypeDescriptions == nil {
		return false
	}
	ti := n.TypeDescriptions.TypeIdentifier
	return strings.HasPrefix(ti, "t_address") || strings.Contains(n.TypeDescriptions.TypeString, "address")
}

func detectWideSignedType(tn *solc.Node, td *solc.TypeDescriptions) (string, bool) {
	check := func(s string) (string, bool) {
		for _, tok := range strings.FieldsFunc(s, func(r rune) bool {
			return !((r >= 'a' && r <= 'z') || (r >= '0' && r <= '9'))
		}) {
			if tok == "int" {
				return "int256", true
			}
			if strings.HasPrefix(tok, "int") && len(tok) > 3 {
				bits := 0
				valid := true
				for i := 3; i < len(tok); i++ {
					if tok[i] < '0' || tok[i] > '9' {
						valid = false
						break
					}
					bits = bits*10 + int(tok[i]-'0')
				}
				if valid && bits > 64 {
					return tok, true
				}
			}
		}
		return "", false
	}
	if tn != nil && tn.Name != "" {
		if w, ok := check(tn.Name); ok {
			return w, true
		}
	}
	if td != nil && td.TypeString != "" {
		if w, ok := check(td.TypeString); ok {
			return w, true
		}
	}
	return "", false
}

func detectImportStandard(imp string, standards map[string]struct{}) {
	lower := strings.ToLower(imp)
	switch {
	case strings.Contains(lower, "reentrancyguard"):
		standards["OpenZeppelin ReentrancyGuard"] = struct{}{}
	case strings.Contains(lower, "safeerc20") || strings.Contains(lower, "ierc20"):
		standards["ERC-20 / SafeERC20"] = struct{}{}
	case strings.Contains(lower, "ownable"):
		standards["OpenZeppelin Ownable (ownable package candidate)"] = struct{}{}
	case strings.Contains(lower, "pausable"):
		standards["OpenZeppelin Pausable"] = struct{}{}
	case strings.Contains(lower, "prbmath"):
		standards["PRBMath (mulDiv -> solrt.MulDiv)"] = struct{}{}
	}
}

func detectBaseStandard(name string, standards map[string]struct{}) {
	switch name {
	case "ReentrancyGuard":
		standards["OpenZeppelin ReentrancyGuard"] = struct{}{}
	case "Ownable":
		standards["OpenZeppelin Ownable (ownable package candidate)"] = struct{}{}
	case "Pausable":
		standards["OpenZeppelin Pausable"] = struct{}{}
	case "ERC20":
		standards["ERC-20 (GRC-20 candidate)"] = struct{}{}
	case "ERC721":
		standards["ERC-721 (GRC-721 candidate)"] = struct{}{}
	}
}
