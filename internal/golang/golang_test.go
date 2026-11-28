package golang

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFormatValid(t *testing.T) {
	in := "package main\nimport \"fmt\"\nfunc main(){\nfmt.Println( 1+2 )\n}\n"
	out, errs := Format(in)
	want := "package main\n\nimport \"fmt\"\n\nfunc main() {\n\tfmt.Println(1 + 2)\n}\n"
	if errs != nil || out != want {
		t.Fatalf("errs=%v out=%q", errs, out)
	}
}

func TestFormatInvalidKeepsOriginal(t *testing.T) {
	in := "package main\n\nfunc main() {\n\tfmt.Println(\"x\"\n}\n"
	out, errs := Format(in)
	if out != in {
		t.Fatal("original code was modified")
	}
	if len(errs) == 0 || errs[0].Line != 4 {
		t.Fatalf("errs = %+v", errs)
	}
}

func TestCheckImports(t *testing.T) {
	std := map[string]bool{"fmt": true, "net/http": true}
	if err := CheckImports("package main\nimport (\"fmt\"; \"net/http\")\n", std); err != nil {
		t.Fatal(err)
	}
	err := CheckImports("package main\n\nimport (\n\t\"fmt\"\n\t\"github.com/x/y\"\n\t\"C\"\n)\n", std)
	ie, ok := err.(*ImportError)
	if !ok || len(ie.Paths) != 2 || ie.Lines[0] != 5 || ie.Lines[1] != 6 {
		t.Fatalf("%#v", err)
	}
	// Syntax errors are left to the compiler.
	if err := CheckImports("package main\nimport (", std); err != nil {
		t.Fatal(err)
	}
}

func TestBaseEnvBlocksNetworkAndSecrets(t *testing.T) {
	t.Setenv("AWS_SECRET_ACCESS_KEY", "nope")
	t.Setenv("GITHUB_TOKEN", "nope")
	t.Setenv("GOPROXY", "https://proxy.golang.org")
	env := strings.Join(BaseEnv(SDK{GOROOT: "/opt/go"}), "\n")
	for _, want := range []string{"GOPROXY=off", "GOTOOLCHAIN=local", "GOWORK=off", "GOROOT=/opt/go"} {
		if !strings.Contains(env, want) {
			t.Errorf("missing %s", want)
		}
	}
	if strings.Contains(env, "AWS_SECRET") || strings.Contains(env, "GITHUB_TOKEN") || strings.Contains(env, "proxy.golang.org") {
		t.Error("secret or proxy leaked into toolchain env")
	}
	penv := strings.Join(ProgramEnv(), "\n")
	if strings.Contains(penv, "GITHUB_TOKEN") {
		t.Error("secret leaked into program env")
	}
}

func TestDetectAndStdlib(t *testing.T) {
	sdk, err := Detect(context.Background(), "")
	if err != nil {
		t.Skip("no Go SDK")
	}
	if !sdk.Supported || !strings.HasPrefix(sdk.Version, "go1.") || sdk.GOROOT == "" {
		t.Fatalf("%+v", sdk)
	}
	var std StdLib
	pkgs, err := std.Packages(context.Background(), sdk)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{"fmt", "sync", "context", "sync/atomic", "net/http"} {
		if !pkgs[p] {
			t.Errorf("%s not in std", p)
		}
	}
	if pkgs["golang.org/x/tools"] {
		t.Error("x/tools in std")
	}
}

func TestDetectConfiguredMissingFallsBack(t *testing.T) {
	if _, err := Detect(context.Background(), ""); err != nil {
		t.Skip("no Go SDK")
	}
	sdk, err := Detect(context.Background(), filepath.Join(t.TempDir(), "nope", "go"))
	if err != nil || sdk.Path == "" {
		t.Fatalf("fallback failed: %v", err)
	}
}

func TestDetectNoSDK(t *testing.T) {
	dir := t.TempDir()
	notExec := filepath.Join(dir, "go")
	os.WriteFile(notExec, []byte("#!/bin/sh\n"), 0o600) // not executable
	broken := filepath.Join(dir, "broken-go")
	os.WriteFile(broken, []byte("#!/bin/sh\nexit 3\n"), 0o700)
	_, err := detectFrom(context.Background(), []string{filepath.Join(dir, "missing"), notExec, broken, dir})
	if err == nil {
		t.Fatal("expected an error without a usable SDK")
	}
}

func TestParseVersion(t *testing.T) {
	cases := map[string]string{"go1.27.1": "1.27", "go1.22rc1": "1.22", "devel": "1.22"}
	for in, want := range cases {
		if got := (SDK{Version: in}).LanguageVersion(); got != want {
			t.Errorf("%s -> %s want %s", in, got, want)
		}
	}
}
