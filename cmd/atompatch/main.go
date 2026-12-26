package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/toddsky04-alt/atompatch/internal/mcp"
	"github.com/toddsky04-alt/atompatch/internal/tx"
)

var (
	version = "0.1.0"
	commit  = "dev"
	date    = "unknown"
)

func main() {
	os.Exit(runCLI(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

func runCLI(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		printUsage(stdout)
		return 0
	}
	sub := args[0]
	rest := args[1:]

	switch sub {
	case "-h", "--help", "help":
		printUsage(stdout)
		return 0
	case "-v", "--version", "version":
		fmt.Fprintf(stdout, "atompatch %s (commit %s, built %s)\n", version, commit, date)
		return 0
	case "apply":
		return cmdApply(rest, stdout, stderr)
	case "symbol":
		return cmdSymbol(rest, stdout, stderr)
	case "multi":
		return cmdMulti(rest, false, stdin, stdout, stderr)
	case "verify":
		return cmdMulti(rest, true, stdin, stdout, stderr)
	case "undo", "rollback":
		return cmdUndo(rest, stdout, stderr)
	case "log", "status":
		return cmdLog(rest, stdout, stderr)
	case "init":
		return cmdInit(rest, stdout, stderr)
	case "mcp":
		return cmdMCP(rest, stdin, stdout, stderr)
	case "demo":
		return cmdDemo(stdout)
	default:
		fmt.Fprintf(stderr, "unknown subcommand %q\n\n", sub)
		printUsage(stderr)
		return 2
	}
}

func printUsage(w io.Writer) {
	fmt.Fprint(w, `atompatch — Atomic Transactional Code Patching Engine with Pre-Commit AST & Cross-File Propagation Verification

USAGE:
  atompatch apply  --file <f> --search <old> --replace <new> [--start N --end M --dry-run --json]
  atompatch symbol --file <f> --symbol <Name> [--search <old>] --replace <new> [--dry-run --json]
  atompatch multi  --plan <ops.json|-> [--dry-run --json]
  atompatch verify --plan <ops.json|-> [--json]
  atompatch undo   [--root <dir> --session <name>] [<tx-id>]
  atompatch log    [--root <dir> --session <name>]
  atompatch init   [--write]
  atompatch mcp    [--root <dir> --session <name>]
  atompatch demo
  atompatch version
`)
}

func cmdApply(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("apply", flag.ContinueOnError)
	fs.SetOutput(stderr)
	root := fs.String("root", ".", "Workspace root directory")
	session := fs.String("session", "default", "Session name")
	file := fs.String("file", "", "Target file path")
	search := fs.String("search", "", "Search snippet")
	replace := fs.String("replace", "", "Replacement snippet")
	startLine := fs.Int("start", 0, "Optional 1-indexed start line hint")
	endLine := fs.Int("end", 0, "Optional 1-indexed end line hint")
	allowMulti := fs.Bool("allow-multiple", false, "Allow multiple exact replacements")
	dryRun := fs.Bool("dry-run", false, "Verify all 3 gates without writing to disk")
	asJSON := fs.Bool("json", false, "Output structured JSON result")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if *file == "" {
		fmt.Fprintln(stderr, "error: --file is required")
		return 2
	}
	opts := tx.DefaultOptions(*root)
	opts.Session = *session
	opts.DryRun = *dryRun
	res := tx.Execute([]tx.PatchOp{{
		File:          *file,
		Action:        "edit",
		Search:        *search,
		Replace:       *replace,
		StartLine:     *startLine,
		EndLine:       *endLine,
		AllowMultiple: *allowMulti,
	}}, opts)
	return emitTxResult(res, *dryRun, *asJSON, stdout)
}

func cmdSymbol(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("symbol", flag.ContinueOnError)
	fs.SetOutput(stderr)
	root := fs.String("root", ".", "Workspace root directory")
	session := fs.String("session", "default", "Session name")
	file := fs.String("file", "", "Target file path")
	sym := fs.String("symbol", "", "Target function, method, struct, or class name")
	search := fs.String("search", "", "Optional sub-snippet inside the symbol")
	replace := fs.String("replace", "", "Replacement snippet")
	dryRun := fs.Bool("dry-run", false, "Verify without writing")
	asJSON := fs.Bool("json", false, "Output structured JSON result")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if *file == "" || *sym == "" {
		fmt.Fprintln(stderr, "error: --file and --symbol are required")
		return 2
	}
	opts := tx.DefaultOptions(*root)
	opts.Session = *session
	opts.DryRun = *dryRun
	res := tx.Execute([]tx.PatchOp{{
		File:         *file,
		Action:       "edit",
		TargetSymbol: *sym,
		Search:       *search,
		Replace:      *replace,
	}}, opts)
	return emitTxResult(res, *dryRun, *asJSON, stdout)
}

func cmdMulti(args []string, forceDryRun bool, stdin io.Reader, stdout, stderr io.Writer) int {
	name := "multi"
	if forceDryRun {
		name = "verify"
	}
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(stderr)
	root := fs.String("root", ".", "Workspace root directory")
	session := fs.String("session", "default", "Session name")
	plan := fs.String("plan", "-", "Path to JSON patch ops file (or '-' for stdin)")
	dryRun := fs.Bool("dry-run", forceDryRun, "Dry-run all 3 gates without disk writes")
	asJSON := fs.Bool("json", false, "Output structured JSON result")
	if err := fs.Parse(args); err != nil {
		return 2
	}

	var raw []byte
	var err error
	if *plan == "-" {
		raw, err = io.ReadAll(stdin)
	} else {
		raw, err = os.ReadFile(*plan)
	}
	if err != nil {
		fmt.Fprintf(stderr, "error reading plan: %v\n", err)
		return 2
	}

	var ops []tx.PatchOp
	// Accept either a bare JSON array [] or {"ops": [...]}
	trim := strings.TrimSpace(string(raw))
	if strings.HasPrefix(trim, "{") {
		var wrapper struct {
			Ops []tx.PatchOp `json:"ops"`
		}
		if err := json.Unmarshal(raw, &wrapper); err != nil {
			fmt.Fprintf(stderr, "invalid JSON plan: %v\n", err)
			return 2
		}
		ops = wrapper.Ops
	} else {
		if err := json.Unmarshal(raw, &ops); err != nil {
			fmt.Fprintf(stderr, "invalid JSON plan: %v\n", err)
			return 2
		}
	}

	opts := tx.DefaultOptions(*root)
	opts.Session = *session
	opts.DryRun = *dryRun || forceDryRun
	res := tx.Execute(ops, opts)
	return emitTxResult(res, opts.DryRun, *asJSON, stdout)
}

func emitTxResult(res tx.Result, dryRun, asJSON bool, stdout io.Writer) int {
	if asJSON {
		enc := json.NewEncoder(stdout)
		enc.SetIndent("", "  ")
		_ = enc.Encode(res)
	} else {
		fmt.Fprint(stdout, res.Summary)
	}
	if res.Committed || (dryRun && res.Status == "VERIFIED_DRY_RUN") {
		return 0
	}
	return 1
}

func cmdUndo(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("undo", flag.ContinueOnError)
	fs.SetOutput(stderr)
	root := fs.String("root", ".", "Workspace root directory")
	session := fs.String("session", "default", "Session name")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	txID := ""
	if fs.NArg() > 0 {
		txID = fs.Arg(0)
	}
	u := tx.Undo(*root, "", *session, txID)
	if !u.Success {
		fmt.Fprintf(stderr, "!! [atompatch UNDO FAILED] %s\n", u.ErrorMessage)
		return 1
	}
	fmt.Fprintf(stdout, "[atompatch ROLLED BACK | %s | restored %d file(s): %s]\n",
		u.TxID, len(u.RestoredFiles), strings.Join(u.RestoredFiles, ", "))
	return 0
}

func cmdLog(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("log", flag.ContinueOnError)
	fs.SetOutput(stderr)
	root := fs.String("root", ".", "Workspace root directory")
	session := fs.String("session", "default", "Session name")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	j, err := tx.LoadJournal(*root, "", *session)
	if err != nil {
		fmt.Fprintf(stderr, "error loading journal: %v\n", err)
		return 1
	}
	fmt.Fprintf(stdout, "[atompatch log | session=%s | committed=%d | aborted=%d (match=%d, syntax=%d, propagation=%d)]\n",
		j.Session, j.TotalTx, j.AbortedTx, j.MatchCat, j.SyntaxCat, j.PropCat)
	for _, e := range j.Entries {
		state := "ACTIVE"
		if e.RolledBack {
			state = "UNDONE"
		}
		fmt.Fprintf(stdout, "  %s [%s] %s (%s)\n", e.TxID, state, strings.Join(e.Files, ", "), e.Timestamp)
	}
	return 0
}

func cmdInit(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("init", flag.ContinueOnError)
	fs.SetOutput(stderr)
	write := fs.Bool("write", false, "Write .mcp.json and .agents/skills/atompatch/SKILL.md")
	if err := fs.Parse(args); err != nil {
		return 2
	}

	mcpJSON := `{
  "mcpServers": {
    "atompatch": {
      "command": "atompatch",
      "args": ["mcp", "--session", "default"]
    }
  }
}
`
	skillMD := `---
name: atompatch
description: Atomic transactional code patching with pre-commit AST syntax and cross-file dependency propagation verification.
---

# AtomPatch Agent Protocol

1. For single-file edits, use ` + "`tx_edit`" + ` (or ` + "`tx_symbol_edit`" + ` when editing a named function/method/class).
2. For multi-file refactors (e.g., renaming a function or adding a parameter), ALWAYS bundle definition + all caller edits into ONE atomic ` + "`tx_multi_edit`" + ` call.
3. If ` + "`ABORTED_PROPAGATION`" + ` or ` + "`ABORTED_SYNTAX`" + ` fires, ZERO files were mutated on disk — add the reported caller fixes and retry cleanly.
4. Use ` + "`tx_undo`" + ` for instant byte-exact rollback of any committed transaction.
`

	if !*write {
		fmt.Fprintln(stdout, "# Preview (run `atompatch init --write` to create files):")
		fmt.Fprintln(stdout, "--- .mcp.json ---")
		fmt.Fprint(stdout, mcpJSON)
		fmt.Fprintln(stdout, "--- .agents/skills/atompatch/SKILL.md ---")
		fmt.Fprint(stdout, skillMD)
		return 0
	}

	if err := os.WriteFile(".mcp.json", []byte(mcpJSON), 0o644); err != nil {
		fmt.Fprintf(stderr, "error writing .mcp.json: %v\n", err)
		return 1
	}
	skillPath := filepath.Join(".agents", "skills", "atompatch", "SKILL.md")
	if err := os.MkdirAll(filepath.Dir(skillPath), 0o755); err != nil {
		fmt.Fprintf(stderr, "error creating skill dir: %v\n", err)
		return 1
	}
	if err := os.WriteFile(skillPath, []byte(skillMD), 0o644); err != nil {
		fmt.Fprintf(stderr, "error writing SKILL.md: %v\n", err)
		return 1
	}
	fmt.Fprintf(stdout, "Wrote .mcp.json and %s\n", skillPath)
	return 0
}

func cmdMCP(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("mcp", flag.ContinueOnError)
	fs.SetOutput(stderr)
	root := fs.String("root", ".", "Workspace root directory")
	session := fs.String("session", "default", "Session name")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	srv := &mcp.Server{
		RootDir: *root,
		Session: *session,
		Version: version,
	}
	if err := srv.Serve(stdin, stdout); err != nil {
		fmt.Fprintf(stderr, "mcp error: %v\n", err)
		return 1
	}
	return 0
}

func cmdDemo(stdout io.Writer) int {
	tmp, err := os.MkdirTemp("", "atompatch-demo-*")
	if err != nil {
		return 1
	}
	defer os.RemoveAll(tmp)
	stateDir := filepath.Join(tmp, ".state")

	calc := "package billing\n\nfunc ComputeTax(amount float64, rate float64) float64 {\n\tif amount <= 0 {\n\t\treturn 0\n\t}\n\treturn amount * rate\n}\n"
	caller := "package billing\n\nfunc Checkout(subtotal float64) float64 {\n\treturn subtotal + ComputeTax(subtotal, 0.08)\n}\n"
	_ = os.WriteFile(filepath.Join(tmp, "calc.go"), []byte(calc), 0o644)
	_ = os.WriteFile(filepath.Join(tmp, "checkout.go"), []byte(caller), 0o644)

	opts := tx.DefaultOptions(tmp)
	opts.StateDir = stateDir

	fmt.Fprintln(stdout, "=== STEP 1: Tier-2 Indentation Adaptation (4-space LLM patch applied cleanly to tab-indented Go file) ===")
	r1 := tx.Execute([]tx.PatchOp{{
		File:    "calc.go",
		Search:  "    if amount <= 0 {\n        return 0\n    }",
		Replace: "    if amount <= 0 {\n        return 0.0\n    }",
	}}, opts)
	fmt.Fprint(stdout, r1.Summary)

	fmt.Fprintln(stdout, "\n=== STEP 2: Pre-Commit Cross-File Propagation Gate (Add parameter to ComputeTax without updating checkout.go) ===")
	r2 := tx.Execute([]tx.PatchOp{{
		File:    "calc.go",
		Search:  "func ComputeTax(amount float64, rate float64) float64 {",
		Replace: "func ComputeTax(amount float64, rate float64, region string) float64 {",
	}}, opts)
	fmt.Fprint(stdout, r2.Summary)

	fmt.Fprintln(stdout, "\n=== STEP 3: Atomic Multi-File Co-Edit (Definition + Caller updated together -> COMMITTED!) ===")
	r3 := tx.Execute([]tx.PatchOp{
		{File: "calc.go", Search: "func ComputeTax(amount float64, rate float64) float64 {", Replace: "func ComputeTax(amount float64, rate float64, region string) float64 {"},
		{File: "checkout.go", Search: "ComputeTax(subtotal, 0.08)", Replace: "ComputeTax(subtotal, 0.08, \"US\")"},
	}, opts)
	fmt.Fprint(stdout, r3.Summary)

	fmt.Fprintln(stdout, "\n=== STEP 4: Instant Atomic Rollback (`atompatch undo`) ===")
	u := tx.Undo(tmp, stateDir, "default", r3.TxID)
	fmt.Fprintf(stdout, "[atompatch ROLLED BACK | %s | restored %d file(s): %s]\n", u.TxID, len(u.RestoredFiles), strings.Join(u.RestoredFiles, ", "))
	return 0
}
