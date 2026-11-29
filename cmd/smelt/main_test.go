package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestHelpFlagsExitZeroAndNeverLeakSecrets(t *testing.T) {
	bin := filepath.Join(t.TempDir(), "smelt-test-bin")
	goBin := filepath.Join(runtime.GOROOT(), "bin", "go")
	build := exec.Command(goBin, "build", "-o", bin, ".")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("go build failed: %v\n%s", err, string(out))
	}

	for _, sub := range []string{"analyze", "convert", "verify", "deploy"} {
		cmd := exec.Command(bin, sub, "-h")
		cmd.Env = append(os.Environ(),
			"OPENAI_API_KEY=sk-secret-openai-99999",
			"SMELT_AI_API_KEY=sk-secret-smelt-88888",
		)
		var out bytes.Buffer
		cmd.Stdout = &out
		cmd.Stderr = &out

		if err := cmd.Run(); err != nil {
			t.Errorf("smelt %s -h should exit 0, error=%v\n%s", sub, err, out.String())
		}
		text := out.String()
		if strings.Contains(text, "sk-secret-openai") || strings.Contains(text, "sk-secret-smelt") {
			t.Errorf("smelt %s -h leaked an API key in help output:\n%s", sub, text)
		}
		if strings.Contains(text, "flag: help requested") {
			t.Errorf("smelt %s -h must not print 'flag: help requested':\n%s", sub, text)
		}
	}
}

func TestConvertAcceptsFlagsAfterPositionalArgs(t *testing.T) {
	bin := filepath.Join(t.TempDir(), "smelt-test-bin")
	goBin := filepath.Join(runtime.GOROOT(), "bin", "go")
	if out, err := exec.Command(goBin, "build", "-o", bin, ".").CombinedOutput(); err != nil {
		t.Fatalf("go build failed: %v\n%s", err, string(out))
	}

	outDir := filepath.Join(t.TempDir(), "counter")
	solPath := filepath.Join("..", "..", "testdata", "contracts", "Counter.sol")
	cmd := exec.Command(bin, "convert", solPath, "-o", outDir)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("smelt convert <file> -o <dir> failed: %v\n%s", err, string(out))
	}
	if _, err := os.Stat(filepath.Join(outDir, "counter.gno")); err != nil {
		t.Fatalf("expected counter.gno in %s: %v", outDir, err)
	}
}

func TestDeployDryRunReadsGnomod(t *testing.T) {
	bin := filepath.Join(t.TempDir(), "smelt-test-bin")
	goBin := filepath.Join(runtime.GOROOT(), "bin", "go")
	if out, err := exec.Command(goBin, "build", "-o", bin, ".").CombinedOutput(); err != nil {
		t.Fatalf("go build failed: %v\n%s", err, string(out))
	}

	pkgDir := filepath.Join("..", "..", "gno", "p", "solrt")
	cmd := exec.Command(bin, "deploy", pkgDir, "--network", "onyx", "--key", "smelt-deployer")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("smelt deploy dry-run failed: %v\n%s", err, string(out))
	}
	text := string(out)
	for _, want := range []string{
		"onyx-1",
		"https://rpc.onyx.testnets.gno.land:443",
		"maketx addpkg",
		"gno.land/p/",
		"smelt-deployer",
		"Dry run only",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("expected %q in smelt deploy output:\n%s", want, text)
		}
	}
}
