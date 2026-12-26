package matcher

import (
	"strings"
	"testing"
)

func TestTier1ExactAndAmbiguityGuard(t *testing.T) {
	src := "func a() int {\n\treturn 1\n}\nfunc b() int {\n\treturn 1\n}\n"
	res := Apply("a.go", src, "\treturn 1", "\treturn 2", DefaultOptions())
	if res.Applied || res.FailureReason != "AMBIGUOUS_EXACT" {
		t.Fatalf("expected AMBIGUOUS_EXACT rejection, got %+v", res)
	}
	if len(res.TopCandidates) != 2 {
		t.Fatalf("expected 2 candidates, got %d", len(res.TopCandidates))
	}

	// Scoping with line range uniquely resolves it
	opts := DefaultOptions()
	opts.StartLine = 4
	opts.EndLine = 6
	res = Apply("a.go", src, "\treturn 1", "\treturn 2", opts)
	if !res.Applied || res.Tier != TierExact || res.MatchedStart != 5 {
		t.Fatalf("expected TierExact at line 5, got %+v", res)
	}
}

func TestTier2IndentAdaptation(t *testing.T) {
	// Target uses tabs, LLM patch supplies 4-space indentation
	src := "package p\n\nfunc Calc(x int) int {\n\tif x > 0 {\n\t\treturn x * 2\n\t}\n\treturn 0\n}\n"
	search := "    if x > 0 {\n        return x * 2\n    }"
	replace := "    if x > 0 {\n        return x * 3\n    }"

	res := Apply("calc.go", src, search, replace, DefaultOptions())
	if !res.Applied || res.Tier != TierIndentNorm {
		t.Fatalf("expected TIER2_INDENT_NORM, got %+v", res)
	}
	if !strings.Contains(res.UpdatedContent, "\t\treturn x * 3") {
		t.Fatalf("expected tab indentation preserved, got:\n%s", res.UpdatedContent)
	}
}

func TestTier3FuzzyRecoveryAndDuplicateTrapSafety(t *testing.T) {
	// Minor comment/context drift should recover cleanly when unique
	src := "def process(items):\n    total = 0\n    # accumulate valid items\n    for x in items:\n        total += x\n    return total\n"
	search := "    total = 0\n    # sum items\n    for x in items:\n        total += x\n    return total"
	replace := "    total = 0\n    for x in items:\n        if x > 0:\n            total += x\n    return total"
	res := Apply("p.py", src, search, replace, DefaultOptions())
	if !res.Applied || res.Tier != TierFuzzyLCS {
		t.Fatalf("expected TIER3_FUZZY_LCS recovery, got %+v", res)
	}

	// Near-duplicate block trap: two nearly identical handlers -> MUST reject via delta margin!
	dupSrc := `func handleV1(req Request) error {
	val := req.Amount * 10
	if val < 0 {
		return ErrNeg
	}
	return saveV1(val)
}

func handleV2(req Request) error {
	val := req.Amount * 10
	if val < 0 {
		return ErrNeg
	}
	return saveV2(val)
}
`
	// Slightly drifted query matching both handleV1 and handleV2 almost equally
	ambigQuery := "\tval := req.Amount * 10\n\tif val < 0 {\n\t\treturn ErrNeg\n\t}\n\treturn saveV3(val)"
	resTrap := Apply("h.go", dupSrc, ambigQuery, "\treturn nil", DefaultOptions())
	if resTrap.Applied {
		t.Fatalf("expected AMBIGUOUS_FUZZY rejection on duplicate trap, but falsely applied at lines %d-%d!", resTrap.MatchedStart, resTrap.MatchedEnd)
	}
}

func TestTier4SymbolScopedImmunityToLineDrift(t *testing.T) {
	src := "package svc\n\nfunc First() int {\n\treturn 1\n}\n\nfunc Second() int {\n\treturn 1\n}\n"
	opts := DefaultOptions()
	opts.TargetSymbol = "Second"
	res := Apply("svc.go", src, "\treturn 1", "\treturn 42", opts)
	if !res.Applied || res.Tier != TierSymbol || res.MatchedStart != 8 {
		t.Fatalf("expected TIER4_SYMBOL_SCOPED at line 8, got %+v", res)
	}
	if !strings.Contains(res.UpdatedContent, "func First() int {\n\treturn 1\n}") {
		t.Fatalf("First() should remain untouched:\n%s", res.UpdatedContent)
	}
	if !strings.Contains(res.UpdatedContent, "func Second() int {\n\treturn 42\n}") {
		t.Fatalf("Second() should be updated:\n%s", res.UpdatedContent)
	}
}
