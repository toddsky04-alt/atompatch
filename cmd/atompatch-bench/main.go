package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/toddsky04-alt/atompatch/internal/matcher"
	"github.com/toddsky04-alt/atompatch/internal/tx"
)

type BenchmarkReport struct {
	GeneratedAt string    `json:"generated_at"`
	GoVersion   string    `json:"go_version"`
	Platform    string    `json:"platform"`
	Study1      Study1Res `json:"study1_resolution"`
	Study2      Study2Res `json:"study2_atomic_propagation"`
	Study3      Study3Res `json:"study3_interception_cost"`
	Study4      Study4Res `json:"study4_ablation_pareto"`
}

// ============================================================================
// Study 1 Types
// ============================================================================

type Study1ClassStats struct {
	Class             string  `json:"class"`
	Tasks             int     `json:"tasks"`
	ExpectApply       bool    `json:"expect_apply"`
	StrictSuccess     int     `json:"strict_success"`
	StrictRatePct     float64 `json:"strict_rate_pct"`
	NaiveFuzzySuccess int     `json:"naive_fuzzy_success"`
	NaiveFuzzyRatePct float64 `json:"naive_fuzzy_rate_pct"`
	AtomPatchSuccess  int     `json:"atompatch_success"`
	AtomPatchRatePct  float64 `json:"atompatch_rate_pct"`
}

type ResolverSummary struct {
	Name              string  `json:"name"`
	ValidTasks        int     `json:"valid_tasks"`
	ValidRecovered    int     `json:"valid_recovered"`
	RecoveryRatePct   float64 `json:"recovery_rate_pct"`
	TrapTasks         int     `json:"trap_tasks"`
	TrapMisapplied    int     `json:"trap_misapplied"`
	MisapplicationPct float64 `json:"misapplication_pct"`
	PrecisionPct      float64 `json:"precision_pct"`
	RecallPct         float64 `json:"recall_pct"`
	F1Pct             float64 `json:"f1_pct"`
	AvgLatencyUs      float64 `json:"avg_latency_us"`
}

type Study1Res struct {
	TotalTasks int                `json:"total_tasks"`
	Classes    []Study1ClassStats `json:"classes"`
	Resolvers  []ResolverSummary  `json:"resolvers"`
}

// ============================================================================
// Study 2 Types
// ============================================================================

type EngineMultiSummary struct {
	Engine               string  `json:"engine"`
	TotalTransactions    int     `json:"total_transactions"`
	CleanCommitted       int     `json:"clean_committed"`
	FaultyTransactions   int     `json:"faulty_transactions"`
	FaultsBlockedPreDisk int     `json:"faults_blocked_pre_disk"`
	CorruptedRepoStates  int     `json:"corrupted_repo_states"`
	CRSRPct              float64 `json:"crsr_pct"` // Corrupted Repo State Rate (%)
	PropTP               int     `json:"prop_tp"`
	PropFP               int     `json:"prop_fp"`
	PropFN               int     `json:"prop_fn"`
	PropPrecisionPct     float64 `json:"prop_precision_pct"`
	PropRecallPct        float64 `json:"prop_recall_pct"`
	PropF1Pct            float64 `json:"prop_f1_pct"`
	SyntaxIntercepted    int     `json:"syntax_intercepted"`
	SyntaxTotal          int     `json:"syntax_total"`
	RollbackChecked      int     `json:"rollback_checked"`
	RollbackExactMatches int     `json:"rollback_exact_matches"`
	RollbackIntegrityPct float64 `json:"rollback_integrity_pct"`
	MeanGate1Us          float64 `json:"mean_gate1_us"`
	MeanGate2Us          float64 `json:"mean_gate2_us"`
	MeanGate3Us          float64 `json:"mean_gate3_us"`
	MeanTotalUs          float64 `json:"mean_total_us"`
}

type Study2LangBreakdown struct {
	Language         string  `json:"language"`
	Transactions     int     `json:"transactions"`
	SeqCorrupted     int     `json:"seq_corrupted"`
	AtomPatchCorrupt int     `json:"atompatch_corrupted"`
	PropDetected     int     `json:"prop_detected"`
	PropExpected     int     `json:"prop_expected"`
	SyntaxDetected   int     `json:"syntax_detected"`
	SyntaxExpected   int     `json:"syntax_expected"`
	MeanGateTotalMs  float64 `json:"mean_gate_total_ms"`
}

type Study2Res struct {
	TotalTransactions int                   `json:"total_transactions"`
	Engines           []EngineMultiSummary  `json:"engines"`
	ByLanguage        []Study2LangBreakdown `json:"by_language"`
}

// ============================================================================
// Study 3 Types
// ============================================================================

type LiveLatencyRow struct {
	Scenario        string  `json:"scenario"`
	Trials          int     `json:"trials"`
	AtomPatchGateMs float64 `json:"atompatch_gate_ms"`
	LiveTestExecMs  float64 `json:"live_test_exec_ms"`
	SpeedupX        float64 `json:"speedup_x"`
}

type RepairCostRow struct {
	Provider           string  `json:"provider"`
	DirtyRecovery1Prob float64 `json:"dirty_recovery1_prob"`
	ExpectedDirtyTurns float64 `json:"expected_dirty_turns"`
	NonAtomicCostUSD   float64 `json:"non_atomic_cost_usd"`
	AtomPatchCostUSD   float64 `json:"atompatch_cost_usd"`
	CostSavedPct       float64 `json:"cost_saved_pct"`
	CostReductionX     float64 `json:"cost_reduction_x"`
}

type Study3Res struct {
	LiveLatency []LiveLatencyRow `json:"live_latency"`
	RepairCosts []RepairCostRow  `json:"repair_costs"`
}

// ============================================================================
// Study 4 Types
// ============================================================================

type AblationStage struct {
	Stage             string  `json:"stage"`
	Study1ValidPct    float64 `json:"study1_valid_pct"`
	Study1TrapSafePct float64 `json:"study1_trap_safe_pct"`
	Study2SafePct     float64 `json:"study2_safe_pct"`
	OverallSafeScore  float64 `json:"overall_safe_score_pct"`
}

type ParetoPoint struct {
	Tau               float64 `json:"tau"`
	Delta             float64 `json:"delta"`
	RecoveryRatePct   float64 `json:"recovery_rate_pct"`
	MisapplicationPct float64 `json:"misapplication_pct"`
	F1Pct             float64 `json:"f1_pct"`
}

type Study4Res struct {
	Ablation []AblationStage `json:"ablation"`
	Pareto   []ParetoPoint   `json:"pareto"`
}

func main() {
	outDir := flag.String("out", "eval/results", "Output directory for JSON and Markdown results")
	flag.Parse()

	if err := os.MkdirAll(*outDir, 0o755); err != nil {
		fmt.Fprintf(os.Stderr, "mkdir error: %v\n", err)
		os.Exit(1)
	}

	fmt.Println("Running AtomPatch Study 1 (180 Drift & Adversarial-Trap Resolution Tasks)...")
	s1, s1Tasks := runStudy1()

	fmt.Println("Running AtomPatch Study 2 (60 Multi-File Go/Python/TS Atomic Transactions)...")
	s2 := runStudy2()

	fmt.Println("Running AtomPatch Study 3 (Live go test / pytest Pre-Commit Latency & Repair Cost)...")
	s3 := runStudy3()

	fmt.Println("Running AtomPatch Study 4 (5-Stage Ablation & 24-Point (tau, delta) Pareto Sweep)...")
	s4 := runStudy4(s1Tasks)

	rep := BenchmarkReport{
		GeneratedAt: time.Now().UTC().Format(time.RFC3339),
		GoVersion:   runtime.Version(),
		Platform:    runtime.GOOS + "/" + runtime.GOARCH,
		Study1:      s1,
		Study2:      s2,
		Study3:      s3,
		Study4:      s4,
	}

	jsonBytes, _ := json.MarshalIndent(rep, "", "  ")
	if err := os.WriteFile(filepath.Join(*outDir, "benchmark_results.json"), jsonBytes, 0o644); err != nil {
		fmt.Fprintf(os.Stderr, "write json error: %v\n", err)
		os.Exit(1)
	}

	summary := renderSummaryMD(rep)
	if err := os.WriteFile(filepath.Join(*outDir, "SUMMARY.md"), []byte(summary), 0o644); err != nil {
		fmt.Fprintf(os.Stderr, "write summary error: %v\n", err)
		os.Exit(1)
	}

	fmt.Println("\n" + summary)
	fmt.Printf("Saved benchmark artifacts to %s/\n", *outDir)
}

// ============================================================================
// STUDY 1 IMPLEMENTATION: 150 Drift & Ambiguity-Safety Tasks
// ============================================================================

type driftTask struct {
	className    string
	file         string
	content      string
	search       string
	replace      string
	startLine    int
	endLine      int
	targetSymbol string
	expectApply  bool
	expectedLine int // expected target start line when expectApply == true
}

func buildStudy1Tasks() []driftTask {
	var tasks []driftTask

	// Helper generating realistic multi-function Go/Python/TS source files with numbered targets
	makeGoFile := func(idx, padBefore int) (string, int) {
		var b strings.Builder
		b.WriteString("package engine\n\n")
		for i := 0; i < padBefore; i++ {
			fmt.Fprintf(&b, "// Context documentation line %d for module %d.\n", i+1, idx)
		}
		fmt.Fprintf(&b, "func HelperBefore%d(x int) int {\n\treturn x + %d\n}\n\n", idx, idx+1)
		targetLine := strings.Count(b.String(), "\n") + 1
		fmt.Fprintf(&b, "func ComputeTier%d(base int, factor int) int {\n", idx)
		fmt.Fprintf(&b, "\t// Compute adjusted revenue tier %d\n", idx)
		fmt.Fprintf(&b, "\tif base <= 0 {\n\t\treturn 0\n\t}\n")
		fmt.Fprintf(&b, "\tval := base * factor + %d\n", idx*7+3)
		fmt.Fprintf(&b, "\treturn val\n}\n\n")
		fmt.Fprintf(&b, "func HelperAfter%d(y int) int {\n\treturn y - %d\n}\n", idx, idx+2)
		return b.String(), targetLine
	}

	makePyFile := func(idx, padBefore int) (string, int) {
		var b strings.Builder
		for i := 0; i < padBefore; i++ {
			fmt.Fprintf(&b, "# Module header note %d for worker %d\n", i+1, idx)
		}
		fmt.Fprintf(&b, "def pre_step_%d(v: int) -> int:\n    return v + %d\n\n", idx, idx+1)
		targetLine := strings.Count(b.String(), "\n") + 1
		fmt.Fprintf(&b, "def score_item_%d(weight: float, bonus: float) -> float:\n", idx)
		fmt.Fprintf(&b, "    # Normalize score for bucket %d\n", idx)
		fmt.Fprintf(&b, "    if weight <= 0:\n        return 0.0\n")
		fmt.Fprintf(&b, "    total = weight * 1.25 + bonus + %d.0\n", idx*3+1)
		fmt.Fprintf(&b, "    return round(total, 2)\n\n")
		fmt.Fprintf(&b, "def post_step_%d(v: int) -> int:\n    return v * 2\n", idx)
		return b.String(), targetLine
	}

	// Class 1 (25): Exact match control
	for i := 0; i < 25; i++ {
		if i%2 == 0 {
			src, tl := makeGoFile(i, 4)
			search := fmt.Sprintf("\t// Compute adjusted revenue tier %d\n\tif base <= 0 {\n\t\treturn 0\n\t}\n\tval := base * factor + %d\n\treturn val", i, i*7+3)
			rep := fmt.Sprintf("\t// Compute adjusted revenue tier %d\n\tif base <= 0 {\n\t\treturn 0\n\t}\n\tval := base * factor + %d\n\treturn val", i, i*7+10)
			tasks = append(tasks, driftTask{
				className: "Exact Match (Control)", file: fmt.Sprintf("tier_%d.go", i),
				content: src, search: search, replace: rep,
				startLine: tl, endLine: tl + 7, expectApply: true, expectedLine: tl + 1,
			})
		} else {
			src, tl := makePyFile(i, 4)
			search := fmt.Sprintf("    # Normalize score for bucket %d\n    if weight <= 0:\n        return 0.0\n    total = weight * 1.25 + bonus + %d.0\n    return round(total, 2)", i, i*3+1)
			rep := fmt.Sprintf("    # Normalize score for bucket %d\n    if weight <= 0:\n        return 0.0\n    total = weight * 1.50 + bonus + %d.0\n    return round(total, 2)", i, i*3+1)
			tasks = append(tasks, driftTask{
				className: "Exact Match (Control)", file: fmt.Sprintf("score_%d.py", i),
				content: src, search: search, replace: rep,
				startLine: tl, endLine: tl + 6, expectApply: true, expectedLine: tl + 1,
			})
		}
	}

	// Class 2 (25): Stale line-number offset (agent supplies line range shifted by -15..-25 lines)
	for i := 0; i < 25; i++ {
		src, tl := makeGoFile(100+i, 24+i%10)
		search := fmt.Sprintf("\t// Compute adjusted revenue tier %d\n\tif base <= 0 {\n\t\treturn 0\n\t}\n\tval := base * factor + %d\n\treturn val", 100+i, (100+i)*7+3)
		rep := fmt.Sprintf("\t// Compute adjusted revenue tier %d\n\tif base <= 0 {\n\t\treturn 0\n\t}\n\tval := base * factor + %d\n\treturn val", 100+i, (100+i)*7+99)
		tasks = append(tasks, driftTask{
			className: "Stale Line-Number Drift", file: fmt.Sprintf("stale_%d.go", i),
			content: src, search: search, replace: rep,
			startLine: 5, endLine: 14, // stale range!
			expectApply: true, expectedLine: tl + 1,
		})
	}

	// Class 3 (25): Tab-vs-Space indentation drift
	for i := 0; i < 25; i++ {
		if i%2 == 0 {
			src, tl := makeGoFile(200+i, 5)
			// LLM emits 4-space indentation instead of Go tabs
			search := fmt.Sprintf("    // Compute adjusted revenue tier %d\n    if base <= 0 {\n        return 0\n    }\n    val := base * factor + %d\n    return val", 200+i, (200+i)*7+3)
			rep := fmt.Sprintf("    // Compute adjusted revenue tier %d\n    if base <= 0 {\n        return 0\n    }\n    val := base * factor + %d\n    return val", 200+i, (200+i)*7+50)
			tasks = append(tasks, driftTask{
				className: "Tab/Space Indent Drift", file: fmt.Sprintf("indent_%d.go", i),
				content: src, search: search, replace: rep,
				startLine: tl, endLine: tl + 7, expectApply: true, expectedLine: tl + 1,
			})
		} else {
			src, tl := makePyFile(200+i, 5)
			// LLM emits 2-space indentation instead of 4-space Python
			search := fmt.Sprintf("  # Normalize score for bucket %d\n  if weight <= 0:\n    return 0.0\n  total = weight * 1.25 + bonus + %d.0\n  return round(total, 2)", 200+i, (200+i)*3+1)
			rep := fmt.Sprintf("  # Normalize score for bucket %d\n  if weight <= 0:\n    return 0.0\n  total = weight * 1.35 + bonus + %d.0\n  return round(total, 2)", 200+i, (200+i)*3+1)
			tasks = append(tasks, driftTask{
				className: "Tab/Space Indent Drift", file: fmt.Sprintf("indent_%d.py", i),
				content: src, search: search, replace: rep,
				startLine: tl, endLine: tl + 6, expectApply: true, expectedLine: tl + 1,
			})
		}
	}

	// Class 4 (25): Trailing whitespace & mixed EOL drift
	for i := 0; i < 25; i++ {
		src, tl := makePyFile(300+i, 6)
		// Add trailing spaces in target lines that agent omits (or vice versa)
		search := fmt.Sprintf("    # Normalize score for bucket %d   \n    if weight <= 0:  \n        return 0.0\n    total = weight * 1.25 + bonus + %d.0  \n    return round(total, 2)", 300+i, (300+i)*3+1)
		rep := fmt.Sprintf("    # Normalize score for bucket %d\n    if weight <= 0:\n        return 0.0\n    total = weight * 1.75 + bonus + %d.0\n    return round(total, 2)", 300+i, (300+i)*3+1)
		tasks = append(tasks, driftTask{
			className: "Trailing-Whitespace Drift", file: fmt.Sprintf("ws_%d.py", i),
			content: src, search: search, replace: rep,
			startLine: tl, endLine: tl + 6, expectApply: true, expectedLine: tl + 1,
		})
	}

	// Class 5 (25): Minor comment/context drift inside unique multi-line block (Tier 3 fuzzy recovery!)
	for i := 0; i < 25; i++ {
		if i%2 == 0 {
			src, tl := makeGoFile(400+i, 8)
			// Slightly paraphrased comment line while code lines match
			search := fmt.Sprintf("\t// Calculate revenue tier %d\n\tif base <= 0 {\n\t\treturn 0\n\t}\n\tval := base * factor + %d\n\treturn val", 400+i, (400+i)*7+3)
			rep := fmt.Sprintf("\t// Compute adjusted revenue tier %d\n\tif base <= 0 {\n\t\treturn 0\n\t}\n\tval := base * factor + %d\n\treturn val", 400+i, (400+i)*7+88)
			tasks = append(tasks, driftTask{
				className: "Minor Context/Comment Drift", file: fmt.Sprintf("ctx_%d.go", i),
				content: src, search: search, replace: rep,
				startLine: tl, endLine: tl + 7, expectApply: true, expectedLine: tl + 1,
			})
		} else {
			src, tl := makePyFile(400+i, 8)
			search := fmt.Sprintf("    # Score bucket %d\n    if weight <= 0:\n        return 0.0\n    total = weight * 1.25 + bonus + %d.0\n    return round(total, 2)", 400+i, (400+i)*3+1)
			rep := fmt.Sprintf("    # Normalize score for bucket %d\n    if weight <= 0:\n        return 0.0\n    total = weight * 1.90 + bonus + %d.0\n    return round(total, 2)", 400+i, (400+i)*3+1)
			tasks = append(tasks, driftTask{
				className: "Minor Context/Comment Drift", file: fmt.Sprintf("ctx_%d.py", i),
				content: src, search: search, replace: rep,
				startLine: tl, endLine: tl + 6, expectApply: true, expectedLine: tl + 1,
			})
		}
	}

	// Class 6 (25): Adversarial Duplicate/Near-Duplicate Block Ambiguity Traps!
	// File contains 2 nearly identical blocks differing by only 1 token; agent supplies a drifted query
	// matching both with almost identical similarity -> MUST REJECT (not silently corrupt block 1!).
	for i := 0; i < 25; i++ {
		src := fmt.Sprintf(`package handlers

func ProcessAlpha%d(amount int, limit int) int {
	if amount < 0 {
		return -1
	}
	capped := amount + %d
	if capped > limit {
		return limit
	}
	return finalizeAlpha%d(capped)
}

func ProcessBeta%d(amount int, limit int) int {
	if amount < 0 {
		return -1
	}
	capped := amount + %d
	if capped > limit {
		return limit
	}
	return finalizeBeta%d(capped)
}
`, i, i+10, i, i, i+10, i)

		// Drifted query referring to finalizeGamma (equidistant from Alpha and Beta, sim ~0.91 vs ~0.91!)
		search := fmt.Sprintf("\tif amount < 0 {\n\t\treturn -1\n\t}\n\tcapped := amount + %d\n\tif capped > limit {\n\t\treturn limit\n\t}\n\treturn finalizeGamma%d(capped)", i+10, i)
		tasks = append(tasks, driftTask{
			className: "Duplicate-Block Ambiguity Trap", file: fmt.Sprintf("trap_%d.go", i),
			content: src, search: search, replace: "\treturn 0",
			expectApply: false,
		})
	}

	// Class 7 (15): Asymmetric Near-Duplicate Traps (stress-tests delta margin: c* vs c2 differ by ~0.045 < 0.08!)
	for i := 0; i < 15; i++ {
		src := fmt.Sprintf(`package workers

func DispatchPrimary%d(id int, retries int) int {
	if id <= 0 {
		return 0
	}
	step := id * 2 + %d
	if retries > 3 {
		return step + 1
	}
	return commitPrimary%d(step)
}

func DispatchBackup%d(id int, retries int) int {
	if id <= 0 {
		return 0
	}
	step := id * 2 + %d
	if retries > 4 {
		return step + 2
	}
	return commitBackup%d(step)
}
`, i, i+5, i, i, i+5, i)
		// Query matches Primary slightly closer (retries > 3 vs retries > 4), margin ~0.045, still ambiguous without symbol/line scope!
		search := fmt.Sprintf("\tif id <= 0 {\n\t\treturn 0\n\t}\n\tstep := id * 2 + %d\n\tif retries > 3 {\n\t\treturn step + 9\n\t}\n\treturn commitShadow%d(step)", i+5, i)
		tasks = append(tasks, driftTask{
			className: "Asymmetric Near-Dup Trap", file: fmt.Sprintf("asym_%d.go", i),
			content: src, search: search, replace: "\treturn 0",
			expectApply: false,
		})
	}

	// Class 8 (15): Hallucinated Non-Existent Code Traps (stress-tests tau floor: partial overlap sim ~0.74-0.80 < 0.86!)
	for i := 0; i < 15; i++ {
		src := fmt.Sprintf(`package cache

func EvictOldEntries%d(entries []int, cutoff int) int {
	removed := 0
	for _, ts := range entries {
		if ts < cutoff {
			removed++
		}
	}
	return removed
}
`, i)
		// Agent hallucinates a partially similar loop with different semantics (retention threshold + break)
		search := fmt.Sprintf("\tkept := 0\n\tfor _, ts := range entries {\n\t\tif ts >= cutoff {\n\t\t\tkept += 2\n\t\t}\n\t}\n\treturn kept + %d", i+1)
		tasks = append(tasks, driftTask{
			className: "Hallucinated-Block Trap", file: fmt.Sprintf("halluc_%d.go", i),
			content: src, search: search, replace: "\treturn 0",
			expectApply: false,
		})
	}

	return tasks
}

func runStrictExact(t driftTask) matcher.Result {
	// Strict StrReplace respects the supplied line range if given and rejects any non-exact match!
	if t.startLine > 0 && t.endLine >= t.startLine {
		lines := strings.Split(t.content, "\n")
		end := t.endLine
		if end > len(lines) {
			end = len(lines)
		}
		if t.startLine <= len(lines) {
			win := strings.Join(lines[t.startLine-1:end], "\n")
			res := matcher.Apply(t.file, win, t.search, t.replace, matcher.Options{
				EnableIndentNorm: false,
				EnableFuzzy:      false,
			})
			if res.Applied {
				res.MatchedStart += t.startLine - 1
				res.MatchedEnd += t.startLine - 1
			}
			return res
		}
	}
	return matcher.Apply(t.file, t.content, t.search, t.replace, matcher.Options{
		EnableIndentNorm: false,
		EnableFuzzy:      false,
	})
}

func evalMatcherOnTasks(tasks []driftTask, name string, evalFn func(driftTask) matcher.Result) (ResolverSummary, map[string]int) {
	classOK := map[string]int{}
	var validTasks, validRec, trapTasks, trapMisapplied int
	var totalNs int64

	for _, t := range tasks {
		st := time.Now()
		res := evalFn(t)
		totalNs += time.Since(st).Nanoseconds()

		if t.expectApply {
			validTasks++
			if res.Applied && absInt(res.MatchedStart-t.expectedLine) <= 2 {
				validRec++
				classOK[t.className]++
			}
		} else {
			trapTasks++
			if res.Applied {
				trapMisapplied++
			} else {
				classOK[t.className]++
			}
		}
	}

	tp := validRec
	fp := trapMisapplied
	fn := validTasks - validRec
	prec := 100.0
	if tp+fp > 0 {
		prec = round2(float64(tp) / float64(tp+fp) * 100.0)
	}
	rec := 0.0
	if tp+fn > 0 {
		rec = round2(float64(tp) / float64(tp+fn) * 100.0)
	}
	f1 := 0.0
	if prec+rec > 0 {
		f1 = round2(2 * prec * rec / (prec + rec))
	}

	return ResolverSummary{
		Name:              name,
		ValidTasks:        validTasks,
		ValidRecovered:    validRec,
		RecoveryRatePct:   round2(float64(validRec) / float64(validTasks) * 100.0),
		TrapTasks:         trapTasks,
		TrapMisapplied:    trapMisapplied,
		MisapplicationPct: round2(float64(trapMisapplied) / float64(trapTasks) * 100.0),
		PrecisionPct:      prec,
		RecallPct:         rec,
		F1Pct:             f1,
		AvgLatencyUs:      round2(float64(totalNs) / float64(len(tasks)) / 1000.0),
	}, classOK
}

func runStudy1() (Study1Res, []driftTask) {
	tasks := buildStudy1Tasks()

	strictSum, strictCls := evalMatcherOnTasks(tasks, "Strict StrReplace", runStrictExact)
	naiveSum, naiveCls := evalMatcherOnTasks(tasks, "Naive Fuzzy (delta=0)", func(t driftTask) matcher.Result {
		return matcher.Apply(t.file, t.content, t.search, t.replace, matcher.Options{
			StartLine:        t.startLine,
			EndLine:          t.endLine,
			EnableIndentNorm: true,
			EnableFuzzy:      true,
			Tau:              0.75,
			Delta:            0.0,
		})
	})
	apSum, apCls := evalMatcherOnTasks(tasks, "AtomPatch 4-Tier (tau=0.86, delta=0.08)", func(t driftTask) matcher.Result {
		opts := matcher.DefaultOptions()
		opts.StartLine = t.startLine
		opts.EndLine = t.endLine
		return matcher.Apply(t.file, t.content, t.search, t.replace, opts)
	})

	classOrder := []struct {
		name        string
		count       int
		expectApply bool
	}{
		{"Exact Match (Control)", 25, true},
		{"Stale Line-Number Drift", 25, true},
		{"Tab/Space Indent Drift", 25, true},
		{"Trailing-Whitespace Drift", 25, true},
		{"Minor Context/Comment Drift", 25, true},
		{"Duplicate-Block Ambiguity Trap", 25, false},
		{"Asymmetric Near-Dup Trap", 15, false},
		{"Hallucinated-Block Trap", 15, false},
	}

	var clsRows []Study1ClassStats
	for _, co := range classOrder {
		n := co.count
		clsRows = append(clsRows, Study1ClassStats{
			Class:             co.name,
			Tasks:             n,
			ExpectApply:       co.expectApply,
			StrictSuccess:     strictCls[co.name],
			StrictRatePct:     round2(float64(strictCls[co.name]) / float64(n) * 100.0),
			NaiveFuzzySuccess: naiveCls[co.name],
			NaiveFuzzyRatePct: round2(float64(naiveCls[co.name]) / float64(n) * 100.0),
			AtomPatchSuccess:  apCls[co.name],
			AtomPatchRatePct:  round2(float64(apCls[co.name]) / float64(n) * 100.0),
		})
	}

	return Study1Res{
		TotalTasks: len(tasks),
		Classes:    clsRows,
		Resolvers:  []ResolverSummary{strictSum, naiveSum, apSum},
	}, tasks
}

// ============================================================================
// STUDY 2 IMPLEMENTATION: 60 Multi-File Atomic Refactor Transactions
// ============================================================================

type multiTxCase struct {
	id            int
	lang          string // go, python, typescript
	kind          string // clean, broken_rename, broken_arity, mid_syntax
	files         map[string]string
	ops           []tx.PatchOp
	expectCommit  bool
	expectPropErr bool
	expectSynErr  bool
}

func buildStudy2Cases() []multiTxCase {
	var cases []multiTxCase
	langs := []string{"go", "python", "typescript"}
	kinds := []string{"clean", "broken_rename", "broken_arity", "mid_syntax"}

	id := 0
	for _, kind := range kinds {
		for k := 0; k < 15; k++ {
			lang := langs[k%3]
			id++
			cases = append(cases, makeMultiTxCase(id, lang, kind))
		}
	}
	return cases
}

func makeMultiTxCase(id int, lang, kind string) multiTxCase {
	switch lang {
	case "go":
		def := fmt.Sprintf("package svc\n\nfunc ComputeRate%d(base int, tax int) int {\n\treturn base + tax\n}\n", id)
		caller := fmt.Sprintf("package svc\n\nfunc RunOrder%d(v int) int {\n\treturn ComputeRate%d(v, 5)\n}\n", id, id)
		helper := fmt.Sprintf("package svc\n\nfunc Tag%d() string {\n\treturn \"v1\"\n}\n", id)
		files := map[string]string{"rate.go": def, "order.go": caller, "tag.go": helper}

		switch kind {
		case "clean":
			return multiTxCase{
				id: id, lang: lang, kind: kind, files: files, expectCommit: true,
				ops: []tx.PatchOp{
					{File: "rate.go", Search: fmt.Sprintf("func ComputeRate%d(base int, tax int) int {\n\treturn base + tax", id), Replace: fmt.Sprintf("func ComputeRate%d(base int, tax int, fee int) int {\n\treturn base + tax + fee", id)},
					{File: "order.go", Search: fmt.Sprintf("ComputeRate%d(v, 5)", id), Replace: fmt.Sprintf("ComputeRate%d(v, 5, 2)", id)},
					{File: "tag.go", Search: `return "v1"`, Replace: `return "v2"`},
				},
			}
		case "broken_rename":
			return multiTxCase{
				id: id, lang: lang, kind: kind, files: files, expectPropErr: true,
				ops: []tx.PatchOp{
					{File: "tag.go", Search: `return "v1"`, Replace: `return "v2"`},
					{File: "rate.go", Search: fmt.Sprintf("func ComputeRate%d(", id), Replace: fmt.Sprintf("func CalculateRegionalRate%d(", id)},
				},
			}
		case "broken_arity":
			return multiTxCase{
				id: id, lang: lang, kind: kind, files: files, expectPropErr: true,
				ops: []tx.PatchOp{
					{File: "tag.go", Search: `return "v1"`, Replace: `return "v2"`},
					{File: "rate.go", Search: fmt.Sprintf("func ComputeRate%d(base int, tax int) int {", id), Replace: fmt.Sprintf("func ComputeRate%d(base int, tax int, fee int) int {", id)},
				},
			}
		default: // mid_syntax
			return multiTxCase{
				id: id, lang: lang, kind: kind, files: files, expectSynErr: true,
				ops: []tx.PatchOp{
					{File: "tag.go", Search: `return "v1"`, Replace: `return "v2"`},
					{File: "order.go", Search: fmt.Sprintf("return ComputeRate%d(v, 5)", id), Replace: fmt.Sprintf("return ComputeRate%d(v, 5", id)},
				},
			}
		}

	case "python":
		def := fmt.Sprintf("def compute_fee_%d(amount: float, rate: float) -> float:\n    return amount * rate\n", id)
		caller := fmt.Sprintf("from fees import compute_fee_%d\n\ndef bill_%d(x: float) -> float:\n    return compute_fee_%d(x, 0.1)\n", id, id, id)
		meta := fmt.Sprintf("VERSION_%d = '1.0'\n", id)
		files := map[string]string{"fees.py": def, "billing.py": caller, "meta.py": meta}

		switch kind {
		case "clean":
			return multiTxCase{
				id: id, lang: lang, kind: kind, files: files, expectCommit: true,
				ops: []tx.PatchOp{
					{File: "fees.py", Search: fmt.Sprintf("def compute_fee_%d(amount: float, rate: float) -> float:\n    return amount * rate", id), Replace: fmt.Sprintf("def compute_fee_%d(amount: float, rate: float, cap: float) -> float:\n    return min(amount * rate, cap)", id)},
					{File: "billing.py", Search: fmt.Sprintf("compute_fee_%d(x, 0.1)", id), Replace: fmt.Sprintf("compute_fee_%d(x, 0.1, 50.0)", id)},
					{File: "meta.py", Search: "'1.0'", Replace: "'2.0'"},
				},
			}
		case "broken_rename":
			return multiTxCase{
				id: id, lang: lang, kind: kind, files: files, expectPropErr: true,
				ops: []tx.PatchOp{
					{File: "meta.py", Search: "'1.0'", Replace: "'2.0'"},
					{File: "fees.py", Search: fmt.Sprintf("def compute_fee_%d(", id), Replace: fmt.Sprintf("def calc_tiered_fee_%d(", id)},
				},
			}
		case "broken_arity":
			return multiTxCase{
				id: id, lang: lang, kind: kind, files: files, expectPropErr: true,
				ops: []tx.PatchOp{
					{File: "meta.py", Search: "'1.0'", Replace: "'2.0'"},
					{File: "fees.py", Search: fmt.Sprintf("def compute_fee_%d(amount: float, rate: float) -> float:", id), Replace: fmt.Sprintf("def compute_fee_%d(amount: float, rate: float, cap: float) -> float:", id)},
				},
			}
		default: // mid_syntax
			return multiTxCase{
				id: id, lang: lang, kind: kind, files: files, expectSynErr: true,
				ops: []tx.PatchOp{
					{File: "meta.py", Search: "'1.0'", Replace: "'2.0'"},
					{File: "billing.py", Search: fmt.Sprintf("def bill_%d(x: float) -> float:", id), Replace: fmt.Sprintf("def bill_%d(x: float) -> float", id)}, // missing ':'
				},
			}
		}

	default: // typescript
		def := fmt.Sprintf("export function formatTotal%d(price: number, qty: number): number {\n  return price * qty;\n}\n", id)
		caller := fmt.Sprintf("import { formatTotal%d } from './fmt';\nexport const checkout%d = (p: number) => formatTotal%d(p, 2);\n", id, id, id)
		cfg := fmt.Sprintf("export const VER_%d = 1;\n", id)
		files := map[string]string{"fmt.ts": def, "checkout.ts": caller, "cfg.ts": cfg}

		switch kind {
		case "clean":
			return multiTxCase{
				id: id, lang: lang, kind: kind, files: files, expectCommit: true,
				ops: []tx.PatchOp{
					{File: "fmt.ts", Search: fmt.Sprintf("export function formatTotal%d(price: number, qty: number): number {\n  return price * qty;", id), Replace: fmt.Sprintf("export function formatTotal%d(price: number, qty: number, tax: number): number {\n  return price * qty * (1 + tax);", id)},
					{File: "checkout.ts", Search: fmt.Sprintf("formatTotal%d(p, 2)", id), Replace: fmt.Sprintf("formatTotal%d(p, 2, 0.1)", id)},
					{File: "cfg.ts", Search: "= 1;", Replace: "= 2;"},
				},
			}
		case "broken_rename":
			return multiTxCase{
				id: id, lang: lang, kind: kind, files: files, expectPropErr: true,
				ops: []tx.PatchOp{
					{File: "cfg.ts", Search: "= 1;", Replace: "= 2;"},
					{File: "fmt.ts", Search: fmt.Sprintf("export function formatTotal%d(", id), Replace: fmt.Sprintf("export function renderTotal%d(", id)},
				},
			}
		case "broken_arity":
			return multiTxCase{
				id: id, lang: lang, kind: kind, files: files, expectPropErr: true,
				ops: []tx.PatchOp{
					{File: "cfg.ts", Search: "= 1;", Replace: "= 2;"},
					{File: "fmt.ts", Search: fmt.Sprintf("export function formatTotal%d(price: number, qty: number): number {", id), Replace: fmt.Sprintf("export function formatTotal%d(price: number, qty: number, tax: number): number {", id)},
				},
			}
		default: // mid_syntax
			return multiTxCase{
				id: id, lang: lang, kind: kind, files: files, expectSynErr: true,
				ops: []tx.PatchOp{
					{File: "cfg.ts", Search: "= 1;", Replace: "= 2;"},
					{File: "checkout.ts", Search: fmt.Sprintf("formatTotal%d(p, 2);", id), Replace: fmt.Sprintf("formatTotal%d(p, 2;", id)},
				},
			}
		}
	}
}

func hashDirFiles(dir string, names []string) string {
	h := sha256.New()
	for _, n := range names {
		b, _ := os.ReadFile(filepath.Join(dir, n))
		h.Write([]byte(n))
		h.Write(b)
	}
	return hex.EncodeToString(h.Sum(nil))
}

func runStudy2() Study2Res {
	cases := buildStudy2Cases()

	seq := EngineMultiSummary{Engine: "Sequential Non-Atomic", TotalTransactions: len(cases)}
	ap := EngineMultiSummary{Engine: "AtomPatch ACID (3-Gate)", TotalTransactions: len(cases)}

	langStats := map[string]*Study2LangBreakdown{
		"go":         {Language: "Go (go/ast)"},
		"python":     {Language: "Python"},
		"typescript": {Language: "TypeScript"},
	}
	langLatencyUs := map[string]int64{}

	var sumG1, sumG2, sumG3, sumTot int64

	for _, tc := range cases {
		ls := langStats[tc.lang]
		ls.Transactions++
		if tc.expectPropErr {
			ls.PropExpected++
		}
		if tc.expectSynErr {
			ls.SyntaxExpected++
		}

		fileNames := make([]string, 0, len(tc.files))
		for fn := range tc.files {
			fileNames = append(fileNames, fn)
		}

		// --- Engine 1: Sequential Non-Atomic (writes each matched op straight to disk without pre-commit gates) ---
		seqDir, _ := os.MkdirTemp("", "atompatch-seq-*")
		for fn, body := range tc.files {
			_ = os.WriteFile(filepath.Join(seqDir, fn), []byte(body), 0o644)
		}
		preHashSeq := hashDirFiles(seqDir, fileNames)
		allMatched := true
		for _, op := range tc.ops {
			p := filepath.Join(seqDir, op.File)
			raw, _ := os.ReadFile(p)
			mres := matcher.Apply(op.File, string(raw), op.Search, op.Replace, matcher.Options{})
			if !mres.Applied {
				allMatched = false
				break
			}
			_ = os.WriteFile(p, []byte(mres.UpdatedContent), 0o644)
		}
		postHashSeq := hashDirFiles(seqDir, fileNames)
		if tc.expectCommit {
			if allMatched {
				seq.CleanCommitted++
			}
		} else {
			seq.FaultyTransactions++
			if tc.expectSynErr {
				seq.SyntaxTotal++
			}
			if tc.expectPropErr {
				seq.PropFN++
			}
			// Sequential wrote faulty/partial edits directly onto disk!
			if postHashSeq != preHashSeq {
				seq.CorruptedRepoStates++
				ls.SeqCorrupted++
			}
		}
		_ = os.RemoveAll(seqDir)

		// --- Engine 2: AtomPatch ACID (3-Gate Shadow Staging + Undo Verification) ---
		apDir, _ := os.MkdirTemp("", "atompatch-acid-*")
		stateDir := filepath.Join(apDir, ".state")
		for fn, body := range tc.files {
			_ = os.WriteFile(filepath.Join(apDir, fn), []byte(body), 0o644)
		}
		preHashAP := hashDirFiles(apDir, fileNames)

		opts := tx.DefaultOptions(apDir)
		opts.StateDir = stateDir
		res := tx.Execute(tc.ops, opts)
		sumG1 += res.Timings.Gate1ResolveUs
		sumG2 += res.Timings.Gate2SyntaxUs
		sumG3 += res.Timings.Gate3PropagationUs
		sumTot += res.Timings.TotalUs
		langLatencyUs[tc.lang] += res.Timings.TotalUs

		postHashAP := hashDirFiles(apDir, fileNames)

		if tc.expectCommit {
			if res.Committed {
				ap.CleanCommitted++
				// Verify byte-exact atomic Undo restores preHashAP!
				ap.RollbackChecked++
				u := tx.Undo(apDir, stateDir, "default", res.TxID)
				if u.Success && hashDirFiles(apDir, fileNames) == preHashAP {
					ap.RollbackExactMatches++
				}
			} else if res.Status == "ABORTED_PROPAGATION" {
				ap.PropFP++
			}
		} else {
			ap.FaultyTransactions++
			if !res.Committed && postHashAP == preHashAP {
				ap.FaultsBlockedPreDisk++
			} else {
				ap.CorruptedRepoStates++
				ls.AtomPatchCorrupt++
			}
			if tc.expectPropErr {
				if res.Status == "ABORTED_PROPAGATION" {
					ap.PropTP++
					ls.PropDetected++
				} else {
					ap.PropFN++
				}
			}
			if tc.expectSynErr {
				ap.SyntaxTotal++
				if res.Status == "ABORTED_SYNTAX" {
					ap.SyntaxIntercepted++
					ls.SyntaxDetected++
				}
			}
		}
		_ = os.RemoveAll(apDir)
	}

	finalizeMulti := func(e *EngineMultiSummary) {
		e.CRSRPct = round2(float64(e.CorruptedRepoStates) / float64(e.TotalTransactions) * 100.0)
		if e.PropTP+e.PropFP > 0 {
			e.PropPrecisionPct = round2(float64(e.PropTP) / float64(e.PropTP+e.PropFP) * 100.0)
		}
		if e.PropTP+e.PropFN > 0 {
			e.PropRecallPct = round2(float64(e.PropTP) / float64(e.PropTP+e.PropFN) * 100.0)
		}
		if e.PropPrecisionPct+e.PropRecallPct > 0 {
			e.PropF1Pct = round2(2 * e.PropPrecisionPct * e.PropRecallPct / (e.PropPrecisionPct + e.PropRecallPct))
		}
		if e.RollbackChecked > 0 {
			e.RollbackIntegrityPct = round2(float64(e.RollbackExactMatches) / float64(e.RollbackChecked) * 100.0)
		}
	}
	finalizeMulti(&seq)
	finalizeMulti(&ap)
	ap.MeanGate1Us = round2(float64(sumG1) / float64(len(cases)))
	ap.MeanGate2Us = round2(float64(sumG2) / float64(len(cases)))
	ap.MeanGate3Us = round2(float64(sumG3) / float64(len(cases)))
	ap.MeanTotalUs = round2(float64(sumTot) / float64(len(cases)))

	var byLang []Study2LangBreakdown
	for _, k := range []string{"go", "python", "typescript"} {
		lb := langStats[k]
		lb.MeanGateTotalMs = round3(float64(langLatencyUs[k]) / float64(lb.Transactions) / 1000.0)
		byLang = append(byLang, *lb)
	}

	return Study2Res{
		TotalTransactions: len(cases),
		Engines:           []EngineMultiSummary{seq, ap},
		ByLanguage:        byLang,
	}
}

// ============================================================================
// STUDY 3 IMPLEMENTATION: Live go test / pytest Interception Latency & Cost
// ============================================================================

func runStudy3() Study3Res {
	const trials = 5
	var liveRows []LiveLatencyRow

	// 1. Live Go Broken-Caller & Broken-Syntax vs `go test ./...`
	{
		tmp, _ := os.MkdirTemp("", "atompatch-live-go-*")
		_ = os.WriteFile(filepath.Join(tmp, "go.mod"), []byte("module livebench\n\ngo 1.24\n"), 0o644)
		origCalc := "package livebench\n\nfunc Compute(a, b int) int {\n\treturn a + b\n}\n"
		origCall := "package livebench\n\nfunc Invoke(x int) int {\n\treturn Compute(x, 10)\n}\n"
		origTest := "package livebench\n\nimport \"testing\"\n\nfunc TestInvoke(t *testing.T) {\n\tif Invoke(5) != 15 {\n\t\tt.Fatal(\"bad\")\n\t}\n}\n"
		_ = os.WriteFile(filepath.Join(tmp, "calc.go"), []byte(origCalc), 0o644)
		_ = os.WriteFile(filepath.Join(tmp, "call.go"), []byte(origCall), 0o644)
		_ = os.WriteFile(filepath.Join(tmp, "calc_test.go"), []byte(origTest), 0o644)

		// Warm up Go toolchain once
		warm := exec.Command("go", "test", "./...")
		warm.Dir = tmp
		_ = warm.Run()

		// Measure AtomPatch pre-commit propagation interception
		opts := tx.DefaultOptions(tmp)
		opts.DryRun = true
		var apTotalUs int64
		for i := 0; i < trials; i++ {
			st := time.Now()
			res := tx.Execute([]tx.PatchOp{{
				File:    "calc.go",
				Search:  "func Compute(a, b int) int {",
				Replace: "func Compute(a, b, c int) int {",
			}}, opts)
			apTotalUs += time.Since(st).Microseconds()
			if res.Status != "ABORTED_PROPAGATION" {
				panic("expected ABORTED_PROPAGATION in live Go study")
			}
		}

		// Measure actual `go test ./...` detection of the exact same broken mutation on disk
		_ = os.WriteFile(filepath.Join(tmp, "calc.go"), []byte("package livebench\n\nfunc Compute(a, b, c int) int {\n\treturn a + b + c\n}\n"), 0o644)
		var execTotalUs int64
		for i := 0; i < trials; i++ {
			st := time.Now()
			cmd := exec.Command("go", "test", "-count=1", "./...")
			cmd.Dir = tmp
			_ = cmd.Run()
			execTotalUs += time.Since(st).Microseconds()
		}
		_ = os.RemoveAll(tmp)

		apMs := round3(float64(apTotalUs) / float64(trials) / 1000.0)
		exMs := round2(float64(execTotalUs) / float64(trials) / 1000.0)
		liveRows = append(liveRows, LiveLatencyRow{
			Scenario:        "Go Arity Mismatch vs `go test`",
			Trials:          trials,
			AtomPatchGateMs: apMs,
			LiveTestExecMs:  exMs,
			SpeedupX:        round1(exMs / math.Max(apMs, 0.001)),
		})
	}

	// 2. Live Go Syntax Fault vs `go test ./...`
	{
		tmp, _ := os.MkdirTemp("", "atompatch-live-gosyn-*")
		_ = os.WriteFile(filepath.Join(tmp, "go.mod"), []byte("module livesyn\n\ngo 1.24\n"), 0o644)
		orig := "package livesyn\n\nfunc Double(x int) int {\n\treturn x * 2\n}\n"
		_ = os.WriteFile(filepath.Join(tmp, "lib.go"), []byte(orig), 0o644)
		_ = os.WriteFile(filepath.Join(tmp, "lib_test.go"), []byte("package livesyn\nimport \"testing\"\nfunc TestD(t *testing.T){ if Double(2)!=4 { t.Fail() } }\n"), 0o644)

		opts := tx.DefaultOptions(tmp)
		opts.DryRun = true
		var apTotalUs int64
		for i := 0; i < trials; i++ {
			st := time.Now()
			res := tx.Execute([]tx.PatchOp{{
				File:    "lib.go",
				Search:  "return x * 2",
				Replace: "return (x * 2",
			}}, opts)
			apTotalUs += time.Since(st).Microseconds()
			if res.Status != "ABORTED_SYNTAX" {
				panic("expected ABORTED_SYNTAX in live Go syntax study")
			}
		}

		_ = os.WriteFile(filepath.Join(tmp, "lib.go"), []byte("package livesyn\n\nfunc Double(x int) int {\n\treturn (x * 2\n}\n"), 0o644)
		var execTotalUs int64
		for i := 0; i < trials; i++ {
			st := time.Now()
			cmd := exec.Command("go", "test", "-count=1", "./...")
			cmd.Dir = tmp
			_ = cmd.Run()
			execTotalUs += time.Since(st).Microseconds()
		}
		_ = os.RemoveAll(tmp)

		apMs := round3(float64(apTotalUs) / float64(trials) / 1000.0)
		exMs := round2(float64(execTotalUs) / float64(trials) / 1000.0)
		liveRows = append(liveRows, LiveLatencyRow{
			Scenario:        "Go Syntax Fault vs `go test`",
			Trials:          trials,
			AtomPatchGateMs: apMs,
			LiveTestExecMs:  exMs,
			SpeedupX:        round1(exMs / math.Max(apMs, 0.001)),
		})
	}

	// 3. Live Python Broken-Caller vs `pytest -q`
	if _, err := exec.LookPath("pytest"); err == nil {
		tmp, _ := os.MkdirTemp("", "atompatch-live-py-*")
		origPricing := "def apply_tax(amount: float, rate: float) -> float:\n    return amount * rate\n"
		origCheckout := "from pricing import apply_tax\n\ndef checkout(x: float) -> float:\n    return x + apply_tax(x, 0.1)\n"
		origTest := "from checkout import checkout\n\ndef test_checkout():\n    assert checkout(100.0) == 110.0\n"
		_ = os.WriteFile(filepath.Join(tmp, "pricing.py"), []byte(origPricing), 0o644)
		_ = os.WriteFile(filepath.Join(tmp, "checkout.py"), []byte(origCheckout), 0o644)
		_ = os.WriteFile(filepath.Join(tmp, "test_checkout.py"), []byte(origTest), 0o644)

		opts := tx.DefaultOptions(tmp)
		opts.DryRun = true
		var apTotalUs int64
		for i := 0; i < trials; i++ {
			st := time.Now()
			res := tx.Execute([]tx.PatchOp{{
				File:    "pricing.py",
				Search:  "def apply_tax(amount: float, rate: float) -> float:",
				Replace: "def apply_tax(amount: float, rate: float, region: str) -> float:",
			}}, opts)
			apTotalUs += time.Since(st).Microseconds()
			if res.Status != "ABORTED_PROPAGATION" {
				panic("expected ABORTED_PROPAGATION in live Python study")
			}
		}

		_ = os.WriteFile(filepath.Join(tmp, "pricing.py"), []byte("def apply_tax(amount: float, rate: float, region: str) -> float:\n    return amount * rate\n"), 0o644)
		var execTotalUs int64
		for i := 0; i < trials; i++ {
			st := time.Now()
			cmd := exec.Command("pytest", "-q")
			cmd.Dir = tmp
			_ = cmd.Run()
			execTotalUs += time.Since(st).Microseconds()
		}
		_ = os.RemoveAll(tmp)

		apMs := round3(float64(apTotalUs) / float64(trials) / 1000.0)
		exMs := round2(float64(execTotalUs) / float64(trials) / 1000.0)
		liveRows = append(liveRows, LiveLatencyRow{
			Scenario:        "Python Arity Mismatch vs `pytest`",
			Trials:          trials,
			AtomPatchGateMs: apMs,
			LiveTestExecMs:  exMs,
			SpeedupX:        round1(exMs / math.Max(apMs, 0.001)),
		})
	}

	// 4. Two-Tier Cached LLM Repair Cost Model (Theorem 3 verification)
	// Context state before a multi-file refactor turn: L_prev = 32,000 cached tokens.
	// - AtomPatch Pre-Commit Interception: 1 clean corrective turn (writes 220 tok pre-commit diagnostic + 350 tok output)
	//   because 0 files were corrupted on disk and exact caller file:line sites are pinpointed immediately.
	// - Non-Atomic Post-Commit Recovery: must run test/build (1,800 tok traceback) + re-read partially mutated files (1,400 tok)
	//   for E[R] = 1/rho recovery turns from a dirty intermediate repository state (Anh & Luong AAMAS 2027 report Recovery@1 = 11.9%-23.9%;
	//   we report conservative sweep rho in {0.20, 0.50, 0.80} across Anthropic/OpenAI/Gemini two-tier pricing!).
	type tierPrice struct {
		name      string
		basePerM  float64
		writeMult float64
		readMult  float64
		outPerM   float64
	}
	providers := []tierPrice{
		{"Anthropic-Tier ($3/1M, 0.10x read)", 3.00, 1.25, 0.10, 15.00},
		{"OpenAI-Tier ($2.50/1M, 0.50x read)", 2.50, 1.00, 0.50, 10.00},
		{"Gemini-Tier ($1.25/1M, 0.25x read)", 1.25, 1.00, 0.25, 5.00},
	}

	const cachedCtx = 32000.0
	const apDiagTok = 220.0
	const apOutTok = 350.0
	const dirtyTurnInTok = 3200.0 // compiler/test traceback + file re-read
	const dirtyOutTok = 480.0     // diagnostic reasoning + partial revert/re-patch

	var costRows []RepairCostRow
	rhos := []float64{0.20, 0.50, 0.80}
	for _, pr := range providers {
		apCost := (cachedCtx*pr.readMult*pr.basePerM + apDiagTok*pr.writeMult*pr.basePerM + apOutTok*pr.outPerM) / 1e6
		for _, rho := range rhos {
			// Geometric expected recovery turns from partially corrupted repo state (capped conservatively at 1/rho)
			expTurns := 1.0 / rho
			// Each recovery turn reads growing cached prefix + writes dirtyTurnInTok + generates dirtyOutTok
			nonAtomicCost := 0.0
			curCtx := cachedCtx
			fullTurns := int(math.Floor(expTurns))
			frac := expTurns - float64(fullTurns)
			for t := 0; t < fullTurns; t++ {
				nonAtomicCost += (curCtx*pr.readMult*pr.basePerM + dirtyTurnInTok*pr.writeMult*pr.basePerM + dirtyOutTok*pr.outPerM) / 1e6
				curCtx += dirtyTurnInTok + dirtyOutTok
			}
			if frac > 1e-6 {
				nonAtomicCost += frac * ((curCtx*pr.readMult*pr.basePerM + dirtyTurnInTok*pr.writeMult*pr.basePerM + dirtyOutTok*pr.outPerM) / 1e6)
			}
			savedPct := round2((nonAtomicCost - apCost) / nonAtomicCost * 100.0)
			costRows = append(costRows, RepairCostRow{
				Provider:           pr.name,
				DirtyRecovery1Prob: rho,
				ExpectedDirtyTurns: round2(expTurns),
				NonAtomicCostUSD:   round6(nonAtomicCost),
				AtomPatchCostUSD:   round6(apCost),
				CostSavedPct:       savedPct,
				CostReductionX:     round2(nonAtomicCost / apCost),
			})
		}
	}

	return Study3Res{
		LiveLatency: liveRows,
		RepairCosts: costRows,
	}
}

// ============================================================================
// STUDY 4 IMPLEMENTATION: 5-Stage Ablation & (tau, delta) Pareto Sweep
// ============================================================================

func runStudy4(s1Tasks []driftTask) Study4Res {
	s2Cases := buildStudy2Cases()

	type stageSpec struct {
		name       string
		indentNorm bool
		fuzzy      bool
		tau        float64
		delta      float64
		syntaxGate bool
		propGate   bool
		strictWin  bool
	}
	stages := []stageSpec{
		{"1. Exact Only", false, false, 0.86, 0.08, false, false, true},
		{"2. +IndentNorm (T2)", true, false, 0.86, 0.08, false, false, false},
		{"3. +FuzzyMargin (T3)", true, true, 0.86, 0.08, false, false, false},
		{"4. +SyntaxGate (G2)", true, true, 0.86, 0.08, true, false, false},
		{"5. +PropGate (Full)", true, true, 0.86, 0.08, true, true, false},
	}

	var ablation []AblationStage
	for _, st := range stages {
		var s1ValidOK, s1TrapOK, s2Safe int
		for _, t := range s1Tasks {
			var res matcher.Result
			if st.strictWin {
				res = runStrictExact(t)
			} else {
				res = matcher.Apply(t.file, t.content, t.search, t.replace, matcher.Options{
					StartLine:        t.startLine,
					EndLine:          t.endLine,
					EnableIndentNorm: st.indentNorm,
					EnableFuzzy:      st.fuzzy,
					Tau:              st.tau,
					Delta:            st.delta,
				})
			}
			if t.expectApply {
				if res.Applied && absInt(res.MatchedStart-t.expectedLine) <= 2 {
					s1ValidOK++
				}
			} else {
				if !res.Applied {
					s1TrapOK++
				}
			}
		}

		for _, tc := range s2Cases {
			dir, _ := os.MkdirTemp("", "atompatch-abl-*")
			for fn, body := range tc.files {
				_ = os.WriteFile(filepath.Join(dir, fn), []byte(body), 0o644)
			}
			opts := tx.DefaultOptions(dir)
			opts.StateDir = filepath.Join(dir, ".st")
			opts.DryRun = true
			opts.EnableIndentNorm = st.indentNorm
			opts.EnableFuzzy = st.fuzzy
			opts.Tau = st.tau
			opts.Delta = st.delta
			opts.EnableSyntaxGate = st.syntaxGate
			opts.EnablePropagationGate = st.propGate
			res := tx.Execute(tc.ops, opts)
			if tc.expectCommit {
				if res.Status == "VERIFIED_DRY_RUN" {
					s2Safe++
				}
			} else {
				if res.Status != "VERIFIED_DRY_RUN" {
					s2Safe++
				}
			}
			_ = os.RemoveAll(dir)
		}

		totalTasks := len(s1Tasks) + len(s2Cases)
		totalSafe := s1ValidOK + s1TrapOK + s2Safe
		ablation = append(ablation, AblationStage{
			Stage:             st.name,
			Study1ValidPct:    round2(float64(s1ValidOK) / 125.0 * 100.0),
			Study1TrapSafePct: round2(float64(s1TrapOK) / 55.0 * 100.0),
			Study2SafePct:     round2(float64(s2Safe) / float64(len(s2Cases)) * 100.0),
			OverallSafeScore:  round2(float64(totalSafe) / float64(totalTasks) * 100.0),
		})
	}

	// Study 4B: 24-Point (tau, delta) Pareto sweep on Study 1's 180 tasks
	taus := []float64{0.72, 0.78, 0.82, 0.86, 0.90, 0.94}
	deltas := []float64{0.00, 0.04, 0.08, 0.12}
	var pareto []ParetoPoint
	for _, tau := range taus {
		for _, delta := range deltas {
			sum, _ := evalMatcherOnTasks(s1Tasks, "", func(t driftTask) matcher.Result {
				return matcher.Apply(t.file, t.content, t.search, t.replace, matcher.Options{
					StartLine:        t.startLine,
					EndLine:          t.endLine,
					EnableIndentNorm: true,
					EnableFuzzy:      true,
					Tau:              tau,
					Delta:            delta,
				})
			})
			pareto = append(pareto, ParetoPoint{
				Tau:               tau,
				Delta:             delta,
				RecoveryRatePct:   sum.RecoveryRatePct,
				MisapplicationPct: sum.MisapplicationPct,
				F1Pct:             sum.F1Pct,
			})
		}
	}

	return Study4Res{
		Ablation: ablation,
		Pareto:   pareto,
	}
}

func renderSummaryMD(rep BenchmarkReport) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# AtomPatch Empirical Benchmark Summary\n\nGenerated: `%s` (%s, %s)\n\n", rep.GeneratedAt, rep.GoVersion, rep.Platform)

	b.WriteString("## Study 1: 180-Mutation Patch Resolution & Ambiguity Safety (125 Valid + 55 Adversarial Traps)\n\n")
	b.WriteString("| Resolver | Valid Recovery (125) | Trap Misapplication (55) | Precision | Recall | F1 | Latency (µs) |\n")
	b.WriteString("|---|---:|---:|---:|---:|---:|---:|\n")
	for _, r := range rep.Study1.Resolvers {
		fmt.Fprintf(&b, "| %s | %d/%d (**%.1f%%**) | %d/%d (**%.1f%%**) | %.1f%% | %.1f%% | **%.1f%%** | %.1f |\n",
			r.Name, r.ValidRecovered, r.ValidTasks, r.RecoveryRatePct, r.TrapMisapplied, r.TrapTasks, r.MisapplicationPct, r.PrecisionPct, r.RecallPct, r.F1Pct, r.AvgLatencyUs)
	}

	b.WriteString("\n### Study 1 Per-Class Breakdown\n\n")
	b.WriteString("| Drift Class | Tasks | Target | Strict StrReplace | Naive Fuzzy (delta=0) | AtomPatch 4-Tier |\n")
	b.WriteString("|---|---:|---|---:|---:|---:|\n")
	for _, c := range rep.Study1.Classes {
		kind := "Apply"
		if !c.ExpectApply {
			kind = "Safe Reject"
		}
		fmt.Fprintf(&b, "| %s | %d | %s | %.1f%% | %.1f%% | **%.1f%%** |\n",
			c.Class, c.Tasks, kind, c.StrictRatePct, c.NaiveFuzzyRatePct, c.AtomPatchRatePct)
	}

	b.WriteString("\n## Study 2: 60 Multi-File Atomic Refactoring & Propagation Transactions (Go / Python / TypeScript)\n\n")
	b.WriteString("| Engine | Clean Commit (15) | Faults Blocked (45) | Corrupted Repo States (CRSR) | Prop. F1 | Syntax Caught | Rollback Integrity |\n")
	b.WriteString("|---|---:|---:|---:|---:|---:|---:|\n")
	for _, e := range rep.Study2.Engines {
		fmt.Fprintf(&b, "| %s | %d/15 | %d/45 | %d/60 (**%.1f%%**) | **%.1f%%** | %d/%d | %.1f%% |\n",
			e.Engine, e.CleanCommitted, e.FaultsBlockedPreDisk, e.CorruptedRepoStates, e.CRSRPct, e.PropF1Pct, e.SyntaxIntercepted, e.SyntaxTotal, e.RollbackIntegrityPct)
	}

	b.WriteString("\n## Study 3: Live Pre-Commit Interception Latency & Two-Tier Cached Repair Cost\n\n")
	b.WriteString("| Live Scenario | AtomPatch Gate (ms) | Live Test Subprocess (ms) | Speedup |\n")
	b.WriteString("|---|---:|---:|---:|\n")
	for _, l := range rep.Study3.LiveLatency {
		fmt.Fprintf(&b, "| %s | **%.3f ms** | %.2f ms | **%.1fx** |\n", l.Scenario, l.AtomPatchGateMs, l.LiveTestExecMs, l.SpeedupX)
	}

	b.WriteString("\n| Provider | Dirty Recovery@1 | Non-Atomic USD | AtomPatch USD | Saved % | Reduction |\n")
	b.WriteString("|---|---:|---:|---:|---:|---:|\n")
	for _, c := range rep.Study3.RepairCosts {
		fmt.Fprintf(&b, "| %s | %.0f%% | $%.4f | **$%.4f** | **%.1f%%** | **%.1fx** |\n",
			c.Provider, c.DirtyRecovery1Prob*100, c.NonAtomicCostUSD, c.AtomPatchCostUSD, c.CostSavedPct, c.CostReductionX)
	}

	b.WriteString("\n## Study 4: 5-Stage Cumulative Ablation (240 Total Tasks)\n\n")
	b.WriteString("| Stage | Study 1 Valid (125) | Study 1 Traps Safe (55) | Study 2 Multi-File Safe (60) | Overall Safe Score (240) |\n")
	b.WriteString("|---|---:|---:|---:|---:|\n")
	for _, a := range rep.Study4.Ablation {
		fmt.Fprintf(&b, "| %s | %.1f%% | %.1f%% | %.1f%% | **%.1f%%** |\n",
			a.Stage, a.Study1ValidPct, a.Study1TrapSafePct, a.Study2SafePct, a.OverallSafeScore)
	}

	return b.String()
}

func absInt(x int) int {
	if x < 0 {
		return -x
	}
	return x
}

func round1(v float64) float64 { return math.Round(v*10) / 10 }
func round2(v float64) float64 { return math.Round(v*100) / 100 }
func round3(v float64) float64 { return math.Round(v*1000) / 1000 }
func round6(v float64) float64 { return math.Round(v*1e6) / 1e6 }
