package tx

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAtomicTransactionRollbackOnSyntaxAndPropagation(t *testing.T) {
	dir := t.TempDir()
	stateDir := t.TempDir()

	calcOrig := "package demo\n\nfunc Compute(a, b int) int {\n\treturn a + b\n}\n"
	callerOrig := "package demo\n\nfunc Run() int {\n\treturn Compute(2, 3)\n}\n"
	_ = os.WriteFile(filepath.Join(dir, "calc.go"), []byte(calcOrig), 0o644)
	_ = os.WriteFile(filepath.Join(dir, "caller.go"), []byte(callerOrig), 0o644)

	opts := DefaultOptions(dir)
	opts.StateDir = stateDir

	// 1. Multi-file edit where file #1 is valid but file #2 introduces a syntax error -> MUST write 0 files!
	res := Execute([]PatchOp{
		{File: "calc.go", Search: "return a + b", Replace: "return a * b"},
		{File: "caller.go", Search: "return Compute(2, 3)", Replace: "return Compute(2, 3"}, // broken paren!
	}, opts)
	if res.Committed || res.Status != "ABORTED_SYNTAX" || res.DiskModified {
		t.Fatalf("expected ABORTED_SYNTAX with 0 files modified, got %+v", res)
	}
	gotCalc, _ := os.ReadFile(filepath.Join(dir, "calc.go"))
	if string(gotCalc) != calcOrig {
		t.Fatalf("ACID violated! calc.go was mutated despite syntax abort:\n%s", string(gotCalc))
	}

	// 2. Signature arity change in calc.go without updating caller.go -> MUST block via propagation gate!
	resProp := Execute([]PatchOp{
		{File: "calc.go", Search: "func Compute(a, b int) int {", Replace: "func Compute(a, b, c int) int {"},
	}, opts)
	if resProp.Committed || resProp.Status != "ABORTED_PROPAGATION" || len(resProp.PropagationErrors) != 1 {
		t.Fatalf("expected ABORTED_PROPAGATION with 1 error, got %+v", resProp)
	}
	gotCalc, _ = os.ReadFile(filepath.Join(dir, "calc.go"))
	if string(gotCalc) != calcOrig {
		t.Fatalf("ACID violated! calc.go mutated despite propagation abort")
	}

	// 3. Atomic co-edit updating BOTH calc.go and caller.go -> MUST COMMIT and support instant Undo!
	resOK := Execute([]PatchOp{
		{File: "calc.go", Search: "func Compute(a, b int) int {\n\treturn a + b", Replace: "func Compute(a, b, c int) int {\n\treturn a + b + c"},
		{File: "caller.go", Search: "return Compute(2, 3)", Replace: "return Compute(2, 3, 4)"},
	}, opts)
	if !resOK.Committed || resOK.Status != "COMMITTED" {
		t.Fatalf("expected COMMITTED, got %+v\n%s", resOK, resOK.Summary)
	}

	gotCaller, _ := os.ReadFile(filepath.Join(dir, "caller.go"))
	if !strings.Contains(string(gotCaller), "Compute(2, 3, 4)") {
		t.Fatalf("expected caller.go updated, got %s", string(gotCaller))
	}

	// 4. Instant atomic Undo restores exact byte-for-byte pre-images!
	u := Undo(dir, stateDir, "default", "")
	if !u.Success || u.TxID != resOK.TxID || len(u.RestoredFiles) != 2 {
		t.Fatalf("expected clean undo of 2 files, got %+v", u)
	}
	gotCalcAfterUndo, _ := os.ReadFile(filepath.Join(dir, "calc.go"))
	gotCallerAfterUndo, _ := os.ReadFile(filepath.Join(dir, "caller.go"))
	if string(gotCalcAfterUndo) != calcOrig || string(gotCallerAfterUndo) != callerOrig {
		t.Fatalf("undo did not restore exact pre-images")
	}
}
