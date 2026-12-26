package symbols

import (
	"os"
	"path/filepath"
	"testing"
)

func TestExtractGoAndPropagation(t *testing.T) {
	dir := t.TempDir()
	beforeCalc := "package billing\n\nfunc ComputeTax(amount float64, rate float64) float64 {\n\treturn amount * rate\n}\n"
	caller := "package billing\n\nfunc Invoice(v float64) float64 {\n\treturn ComputeTax(v, 0.1)\n}\n"
	_ = os.WriteFile(filepath.Join(dir, "calc.go"), []byte(beforeCalc), 0o644)
	_ = os.WriteFile(filepath.Join(dir, "invoice.go"), []byte(caller), 0o644)

	// 1. Arity change without updating caller -> ARITY_MISMATCH
	afterArity := "package billing\n\nfunc ComputeTax(amount float64, rate float64, region string) float64 {\n\treturn amount * rate\n}\n"
	errs := CheckPropagation(dir, map[string]string{"calc.go": beforeCalc}, map[string]string{"calc.go": afterArity})
	if len(errs) != 1 || errs[0].Kind != "ARITY_MISMATCH" || errs[0].CallerFile != "invoice.go" {
		t.Fatalf("expected 1 ARITY_MISMATCH in invoice.go, got %+v", errs)
	}

	// 2. Atomic co-edit updating both calc.go and invoice.go -> 0 errors!
	callerFixed := "package billing\n\nfunc Invoice(v float64) float64 {\n\treturn ComputeTax(v, 0.1, \"US\")\n}\n"
	errs = CheckPropagation(dir,
		map[string]string{"calc.go": beforeCalc, "invoice.go": caller},
		map[string]string{"calc.go": afterArity, "invoice.go": callerFixed},
	)
	if len(errs) != 0 {
		t.Fatalf("expected 0 propagation errors for atomic co-edit, got %+v", errs)
	}

	// 3. Rename without updating caller -> DANGLING_REFERENCE
	afterRename := "package billing\n\nfunc CalculateRegionalTax(amount float64, rate float64) float64 {\n\treturn amount * rate\n}\n"
	errs = CheckPropagation(dir, map[string]string{"calc.go": beforeCalc}, map[string]string{"calc.go": afterRename})
	if len(errs) != 1 || errs[0].Kind != "DANGLING_REFERENCE" {
		t.Fatalf("expected 1 DANGLING_REFERENCE, got %+v", errs)
	}
}

func TestPythonAndTSPropagation(t *testing.T) {
	dir := t.TempDir()
	pyBefore := "def apply_discount(price: float, pct: float) -> float:\n    return price * (1.0 - pct)\n"
	pyCaller := "from pricing import apply_discount\n\ndef checkout(p):\n    return apply_discount(p, 0.2)\n"
	_ = os.WriteFile(filepath.Join(dir, "pricing.py"), []byte(pyBefore), 0o644)
	_ = os.WriteFile(filepath.Join(dir, "checkout.py"), []byte(pyCaller), 0o644)

	pyAfterArity := "def apply_discount(price: float, pct: float, cap: float) -> float:\n    return min(price * (1.0 - pct), cap)\n"
	errs := CheckPropagation(dir, map[string]string{"pricing.py": pyBefore}, map[string]string{"pricing.py": pyAfterArity})
	if len(errs) != 1 || errs[0].Kind != "ARITY_MISMATCH" || errs[0].CallerLine != 4 {
		t.Fatalf("expected python ARITY_MISMATCH at line 4, got %+v", errs)
	}

	// TypeScript rename test
	tsBefore := "export function formatPrice(v: number): string {\n  return `$${v}`;\n}\n"
	tsCaller := "import { formatPrice } from './fmt';\nexport const render = (x: number) => formatPrice(x);\n"
	_ = os.WriteFile(filepath.Join(dir, "fmt.ts"), []byte(tsBefore), 0o644)
	_ = os.WriteFile(filepath.Join(dir, "ui.ts"), []byte(tsCaller), 0o644)

	tsAfterRename := "export function formatCurrency(v: number): string {\n  return `$${v}`;\n}\n"
	errs = CheckPropagation(dir, map[string]string{"fmt.ts": tsBefore}, map[string]string{"fmt.ts": tsAfterRename})
	if len(errs) == 0 || errs[0].Kind != "DANGLING_REFERENCE" {
		t.Fatalf("expected TS DANGLING_REFERENCE, got %+v", errs)
	}
}
