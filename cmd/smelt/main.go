package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/aber-dev-crypto/smelt/internal/ai"
	"github.com/aber-dev-crypto/smelt/internal/analyzer"
	gnogen "github.com/aber-dev-crypto/smelt/internal/codegen/gno"
	"github.com/aber-dev-crypto/smelt/internal/frontend/solc"
	"github.com/aber-dev-crypto/smelt/internal/pipeline"
	"github.com/aber-dev-crypto/smelt/internal/verify"
)

var version = "0.5.0-dev"

type stringSliceFlag []string

func (s *stringSliceFlag) String() string { return strings.Join(*s, ",") }
func (s *stringSliceFlag) Set(v string) error {
	*s = append(*s, v)
	return nil
}

func main() {
	if len(os.Args) < 2 {
		printUsage()
		os.Exit(1)
	}

	switch os.Args[1] {
	case "analyze":
		if err := runAnalyze(os.Args[2:]); err != nil {
			fmt.Fprintf(os.Stderr, "error: %v\n", err)
			os.Exit(1)
		}
	case "convert":
		if err := runConvert(os.Args[2:]); err != nil {
			fmt.Fprintf(os.Stderr, "error: %v\n", err)
			os.Exit(1)
		}
	case "verify":
		if err := runVerify(os.Args[2:]); err != nil {
			fmt.Fprintf(os.Stderr, "error: %v\n", err)
			os.Exit(1)
		}
	case "deploy":
		if err := runDeploy(os.Args[2:]); err != nil {
			fmt.Fprintf(os.Stderr, "error: %v\n", err)
			os.Exit(1)
		}
	case "version", "-v", "--version":
		fmt.Printf("smelt %s\n", version)
	case "help", "-h", "--help":
		printUsage()
	default:
		fmt.Fprintf(os.Stderr, "unknown command: %s\n\n", os.Args[1])
		printUsage()
		os.Exit(1)
	}
}

func runAnalyze(args []string) error {
	fs := flag.NewFlagSet("analyze", flag.ContinueOnError)
	jsonOut := fs.Bool("json", false, "Emit report as JSON")
	solcBin := fs.String("solc", "", "Explicit path to solc or solcjs binary")
	noShims := fs.Bool("no-shims", false, "Disable built-in shims for @openzeppelin/@prb/math")
	strictPragma := fs.Bool("strict-pragma", false, "Do not relax pinned 0.8.x pragmas when solc version differs")
	var includePaths stringSliceFlag
	fs.Var(&includePaths, "include-path", "Additional directory for resolving imports (repeatable)")

	if err := fs.Parse(reorderFlagArgs(fs, args)); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if fs.NArg() == 0 {
		return fmt.Errorf("usage: smelt analyze [options] <file.sol | directory> [...]")
	}

	runner := solc.NewRunner(solc.Options{
		BinaryPath:   *solcBin,
		IncludePaths: includePaths,
		UseShims:     !*noShims,
		RelaxPragma:  !*strictPragma,
	})
	compiled, err := runner.Compile(context.Background(), fs.Args())
	if err != nil {
		return err
	}

	rep := analyzer.Analyze(compiled)
	if *jsonOut {
		return analyzer.FormatJSON(os.Stdout, rep)
	}
	analyzer.FormatText(os.Stdout, rep)
	return nil
}

func runConvert(args []string) error {
	fs := flag.NewFlagSet("convert", flag.ContinueOnError)
	outDir := fs.String("o", "./out", "Output directory for generated Gno files")
	modPrefix := fs.String("module-prefix", "gno.land/r/nym-smelt001", "Module path prefix for gnomod.toml")
	idiomatic := fs.Bool("idiomatic", false, "Emit idiomatic Gno (ERC-20 -> native GRC-20, ownable, live Markdown Render)")
	runtimeImport := fs.String("runtime-import", "", "Import shared on-chain solrt package (disables embedded solrt_gen.gno)")
	solcBin := fs.String("solc", "", "Explicit path to solc or solcjs binary")
	noShims := fs.Bool("no-shims", false, "Disable built-in library shims")
	strictPragma := fs.Bool("strict-pragma", false, "Do not relax pinned 0.8.x pragmas")
	noRender := fs.Bool("no-render", false, "Skip generating Render(path string) string")
	noTests := fs.Bool("no-tests", false, "Skip generating *_test.gno")
	doVerify := fs.Bool("verify", false, "Automatically run 'gno test' after generation")
	gnoBin := fs.String("gno", "", "Explicit path to gno binary (for --verify or --ai=assist)")

	// Optional surgical AI hole-resolver flags
	aiMode := fs.String("ai", "off", "Hole resolution mode: 'off' (100% deterministic) or 'assist' (verified surgical AI)")
	aiEndpoint := fs.String("ai-endpoint", "http://localhost:11434/v1", "OpenAI-compatible endpoint (env: SMELT_AI_ENDPOINT)")
	aiModel := fs.String("ai-model", "qwen2.5-coder:7b", "AI model for resolving isolated holes (env: SMELT_AI_MODEL)")
	aiAPIKey := fs.String("ai-api-key", "", "Optional API key for AI endpoint (fallback: SMELT_AI_API_KEY or OPENAI_API_KEY)")
	lockfilePath := fs.String("lockfile", "smelt.lock", "Lockfile path for caching verified AI resolutions")
	maxRetries := fs.Int("max-retries", 2, "Maximum AI repair retries when 'gno test' fails")

	var includePaths stringSliceFlag
	fs.Var(&includePaths, "include-path", "Additional directory for resolving imports (repeatable)")

	if err := fs.Parse(reorderFlagArgs(fs, args)); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if fs.NArg() == 0 {
		return fmt.Errorf("usage: smelt convert [options] <file.sol | directory> [...]")
	}
	if *aiMode != "off" && *aiMode != "assist" {
		return fmt.Errorf("--ai must be 'off' or 'assist' (got %q)", *aiMode)
	}

	resolvedEndpoint := *aiEndpoint
	if !flagPassed(fs, "ai-endpoint") {
		resolvedEndpoint = envOr("SMELT_AI_ENDPOINT", resolvedEndpoint)
	}
	resolvedModel := *aiModel
	if !flagPassed(fs, "ai-model") {
		resolvedModel = envOr("SMELT_AI_MODEL", resolvedModel)
	}
	resolvedAPIKey := *aiAPIKey
	if resolvedAPIKey == "" {
		resolvedAPIKey = envOr("SMELT_AI_API_KEY", os.Getenv("OPENAI_API_KEY"))
	}

	genOpts := gnogen.DefaultOptions()
	genOpts.ModulePathPrefix = *modPrefix
	genOpts.Idiomatic = *idiomatic
	genOpts.GenerateRender = !*noRender
	genOpts.GenerateTests = !*noTests
	if *runtimeImport != "" {
		genOpts.EmbedRuntime = false
		genOpts.RuntimeImport = *runtimeImport
	}

	var resolver ai.HoleResolver = ai.NoopResolver{}
	if *aiMode == "assist" {
		resolver = ai.NewOpenAICompatResolver(ai.OpenAICompatConfig{
			Endpoint: resolvedEndpoint,
			Model:    resolvedModel,
			APIKey:   resolvedAPIKey,
		})
	}

	var verifier pipeline.Verifier
	if *doVerify || *gnoBin != "" || *aiMode == "assist" {
		verifier = &verify.Verifier{BinaryPath: *gnoBin}
	}

	res, err := pipeline.Convert(context.Background(), pipeline.ConvertOptions{
		Inputs: fs.Args(),
		OutDir: *outDir,
		Solc: solc.Options{
			BinaryPath:   *solcBin,
			IncludePaths: includePaths,
			UseShims:     !*noShims,
			RelaxPragma:  !*strictPragma,
		},
		Codegen:      genOpts,
		AIMode:       *aiMode,
		AIResolver:   resolver,
		LockfilePath: *lockfilePath,
		Verify:       *doVerify,
		Verifier:     verifier,
		MaxRetries:   *maxRetries,
	})

	if res != nil {
		fmt.Printf("smelt convert: generated %d files in %s (attempts: %d)\n", len(res.Files), *outDir, res.Attempts)
		for _, f := range res.Files {
			fmt.Printf("  - %s\n", f.RelPath)
		}
		if res.TotalHoles > 0 {
			fmt.Printf("Holes: %d total (lock: %d, ai: %d, TODO stubs: %d)\n",
				res.TotalHoles, res.FromLock, res.FromAI, res.FromStub)
		}
		if res.VerifyOutput != "" {
			fmt.Print(res.VerifyOutput)
		}
	}
	return err
}

func runVerify(args []string) error {
	fs := flag.NewFlagSet("verify", flag.ContinueOnError)
	gnoBin := fs.String("gno", "", "Explicit path to gno binary")
	if err := fs.Parse(reorderFlagArgs(fs, args)); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	dir := "."
	if fs.NArg() > 0 {
		dir = fs.Arg(0)
	}

	v := &verify.Verifier{BinaryPath: *gnoBin}
	res, err := v.VerifyDir(context.Background(), dir)
	if res != nil && res.Stdout != "" {
		fmt.Print(res.Stdout)
	}
	if res != nil && res.Stderr != "" {
		fmt.Fprint(os.Stderr, res.Stderr)
	}
	return err
}

func runDeploy(args []string) error {
	fs := flag.NewFlagSet("deploy", flag.ContinueOnError)
	network := fs.String("network", "onyx", "Target network preset: 'onyx' (testnet), 'mainnet', or 'local'")
	keyName := fs.String("key", "smelt-deployer", "Local gnokey key name or address")
	pkgPath := fs.String("pkgpath", "", "Package/realm path (default: auto-read from gnomod.toml)")
	chainID := fs.String("chainid", "", "Override chain ID from --network preset")
	remote := fs.String("remote", "", "Override RPC endpoint from --network preset")
	maxDeposit := fs.String("max-deposit", "20000000ugnot", "Maximum storage deposit for addpkg")
	gasFee := fs.String("gas-fee", "1000000ugnot", "Gas fee for maketx addpkg")
	gasWanted := fs.String("gas-wanted", "150000000", "Gas wanted for maketx addpkg")
	gnokeyBin := fs.String("gnokey", "gnokey", "Path to gnokey binary")
	broadcast := fs.Bool("broadcast", false, "Execute gnokey maketx addpkg interactively (default prints command only)")

	if err := fs.Parse(reorderFlagArgs(fs, args)); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if fs.NArg() == 0 {
		return fmt.Errorf("usage: smelt deploy [options] <pkg-dir>")
	}

	pkgDir := fs.Arg(0)
	resolvedPath := *pkgPath
	if resolvedPath == "" {
		var err error
		resolvedPath, err = readModuleFromGnomod(filepath.Join(pkgDir, "gnomod.toml"))
		if err != nil {
			return fmt.Errorf("could not read module from %s (pass --pkgpath explicitly): %w", filepath.Join(pkgDir, "gnomod.toml"), err)
		}
	}

	var presetChainID, presetRemote, gnowebBase string
	switch strings.ToLower(*network) {
	case "onyx", "testnet":
		presetChainID = "onyx-1"
		presetRemote = "https://rpc.onyx.testnets.gno.land:443"
		gnowebBase = "https://onyx.testnets.gno.land"
	case "mainnet":
		presetChainID = "gnoland-1"
		presetRemote = "https://rpc.gno.land:443"
		gnowebBase = "https://gno.land"
	case "local", "dev":
		presetChainID = "dev"
		presetRemote = "127.0.0.1:26657"
		gnowebBase = "http://127.0.0.1:8888"
	default:
		return fmt.Errorf("unknown --network %q (expected 'onyx', 'mainnet', or 'local')", *network)
	}

	finalChainID := presetChainID
	if *chainID != "" {
		finalChainID = *chainID
	}
	finalRemote := presetRemote
	if *remote != "" {
		finalRemote = *remote
	}

	cmdArgs := []string{
		"maketx", "addpkg",
		"-pkgpath", resolvedPath,
		"-pkgdir", pkgDir,
		"-chainid", finalChainID,
		"-remote", finalRemote,
		"-broadcast=true",
	}
	if *maxDeposit != "" {
		cmdArgs = append(cmdArgs, "-max-deposit", *maxDeposit)
	}
	if *gasFee != "" {
		cmdArgs = append(cmdArgs, "-gas-fee", *gasFee)
	}
	if *gasWanted != "" {
		cmdArgs = append(cmdArgs, "-gas-wanted", *gasWanted)
	}
	cmdArgs = append(cmdArgs, *keyName)

	relURL := strings.TrimPrefix(resolvedPath, "gno.land")
	fmt.Printf("smelt deploy (%s / %s)\n", *network, finalChainID)
	fmt.Printf("  pkgpath : %s\n", resolvedPath)
	fmt.Printf("  pkgdir  : %s\n", pkgDir)
	fmt.Printf("  gnoweb  : %s%s\n\n", gnowebBase, relURL)
	fmt.Printf("Command:\n  %s %s\n", *gnokeyBin, strings.Join(cmdArgs, " "))

	if !*broadcast {
		fmt.Println("\nDry run only. Pass --broadcast to execute with gnokey.")
		return nil
	}

	cmd := exec.Command(*gnokeyBin, cmdArgs...)
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return cmd.Run()
}

func readModuleFromGnomod(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()

	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if strings.HasPrefix(line, "module") {
			parts := strings.SplitN(line, "=", 2)
			if len(parts) == 2 {
				val := strings.Trim(strings.TrimSpace(parts[1]), `"'`)
				if val != "" {
					return val, nil
				}
			}
		}
	}
	if err := sc.Err(); err != nil {
		return "", err
	}
	return "", fmt.Errorf("no module entry found in %s", path)
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func flagPassed(fs *flag.FlagSet, name string) bool {
	found := false
	fs.Visit(func(f *flag.Flag) {
		if f.Name == name {
			found = true
		}
	})
	return found
}

// reorderFlagArgs moves flags ahead of positional arguments so both orders work
// (e.g. `smelt convert Counter.sol -o ./out` and `smelt convert -o ./out Counter.sol`).
func reorderFlagArgs(fs *flag.FlagSet, args []string) []string {
	type boolFlag interface {
		IsBoolFlag() bool
	}
	isBool := func(name string) bool {
		f := fs.Lookup(name)
		if f == nil {
			return false
		}
		bf, ok := f.Value.(boolFlag)
		return ok && bf.IsBoolFlag()
	}

	var flags, pos []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			pos = append(pos, args[i:]...)
			break
		}
		if len(a) > 1 && a[0] == '-' {
			flags = append(flags, a)
			name := strings.TrimLeft(a, "-")
			if !strings.Contains(name, "=") && !isBool(name) && name != "h" && name != "help" && i+1 < len(args) {
				i++
				flags = append(flags, args[i])
			}
			continue
		}
		pos = append(pos, a)
	}
	return append(flags, pos...)
}

func printUsage() {
	fmt.Print(`smelt — Deterministic Solidity -> Gno transpiler & migration suite (smeltcli.xyz)

Usage:
  smelt <command> [options]

Commands:
  analyze <path...>  Audit Solidity contracts and report migration compatibility
  convert <path...>  Transpile Solidity to native Gno (--ai=off by default; --ai=assist optional)
  verify  [dir]      Run 'gno test' on a generated Gno package or realm
  deploy  <dir>      Build or run a 'gnokey maketx addpkg' command for Onyx testnet / mainnet
  version            Print smelt version
`)
}
