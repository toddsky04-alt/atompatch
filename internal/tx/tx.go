package tx

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/toddsky04-alt/atompatch/internal/matcher"
	"github.com/toddsky04-alt/atompatch/internal/symbols"
	"github.com/toddsky04-alt/atompatch/internal/syntax"
)

// PatchOp specifies one file mutation inside an atomic multi-file transaction.
type PatchOp struct {
	File          string `json:"file"`
	Action        string `json:"action,omitempty"` // "edit" (default), "create", "delete"
	Search        string `json:"search,omitempty"`
	Replace       string `json:"replace,omitempty"`
	StartLine     int    `json:"start_line,omitempty"`
	EndLine       int    `json:"end_line,omitempty"`
	TargetSymbol  string `json:"target_symbol,omitempty"`
	AllowMultiple bool   `json:"allow_multiple,omitempty"`
}

// Options configures transaction execution, verification gates, and journal storage.
type Options struct {
	RootDir               string
	StateDir              string
	Session               string
	DryRun                bool
	EnableIndentNorm      bool
	EnableFuzzy           bool
	Tau                   float64
	Delta                 float64
	EnableSyntaxGate      bool
	EnablePropagationGate bool
	UsePythonCompile      bool
}

// DefaultOptions returns production AtomPatch ACID options with all 3 pre-commit gates enabled.
func DefaultOptions(rootDir string) Options {
	return Options{
		RootDir:               rootDir,
		Session:               "default",
		EnableIndentNorm:      true,
		EnableFuzzy:           true,
		Tau:                   0.86,
		Delta:                 0.08,
		EnableSyntaxGate:      true,
		EnablePropagationGate: true,
	}
}

// OpOutcome records per-operation resolution metadata.
type OpOutcome struct {
	Index  int            `json:"index"`
	File   string         `json:"file"`
	Action string         `json:"action"`
	Match  matcher.Result `json:"match"`
}

// GateTimings tracks microsecond overhead for each transaction phase.
type GateTimings struct {
	Gate1ResolveUs     int64 `json:"gate1_resolve_us"`
	Gate2SyntaxUs      int64 `json:"gate2_syntax_us"`
	Gate3PropagationUs int64 `json:"gate3_propagation_us"`
	CommitUs           int64 `json:"commit_us"`
	TotalUs            int64 `json:"total_us"`
}

// Result summarizes the full outcome of an atomic transaction.
type Result struct {
	TxID              string                     `json:"tx_id,omitempty"`
	Status            string                     `json:"status"` // COMMITTED, VERIFIED_DRY_RUN, ABORTED_MATCH, ABORTED_SYNTAX, ABORTED_PROPAGATION, ABORTED_IO
	Committed         bool                       `json:"committed"`
	FilesTouched      []string                   `json:"files_touched"`
	DiskModified      bool                       `json:"disk_modified"`
	OpOutcomes        []OpOutcome                `json:"op_outcomes"`
	SyntaxErrors      []syntax.Diagnostic        `json:"syntax_errors,omitempty"`
	PropagationErrors []symbols.PropagationError `json:"propagation_errors,omitempty"`
	ErrorMessage      string                     `json:"error_message,omitempty"`
	Timings           GateTimings                `json:"timings"`
	Summary           string                     `json:"summary"`
}

// FileSnapshot preserves pre- and post-images for atomic undo/rollback.
type FileSnapshot struct {
	RelPath      string `json:"rel_path"`
	ExistedPrior bool   `json:"existed_prior"`
	DeletedAfter bool   `json:"deleted_after"`
	PreContent   string `json:"pre_content"`
	PreSHA256    string `json:"pre_sha256"`
	PostSHA256   string `json:"post_sha256"`
}

// JournalEntry represents one committed atomic transaction persisted in the local undo log.
type JournalEntry struct {
	TxID       string         `json:"tx_id"`
	Timestamp  string         `json:"timestamp"`
	RootDir    string         `json:"root_dir"`
	Files      []string       `json:"files"`
	Snapshots  []FileSnapshot `json:"snapshots"`
	RolledBack bool           `json:"rolled_back"`
}

// Journal is the persistent per-workspace session transaction log.
type Journal struct {
	Version   int            `json:"version"`
	Session   string         `json:"session"`
	RootDir   string         `json:"root_dir"`
	TotalTx   int            `json:"total_tx"`
	AbortedTx int            `json:"aborted_tx"`
	SyntaxCat int            `json:"syntax_intercepted"`
	PropCat   int            `json:"propagation_intercepted"`
	MatchCat  int            `json:"match_aborted"`
	Entries   []JournalEntry `json:"entries"`
}

// UndoResult reports the outcome of rolling back a committed transaction.
type UndoResult struct {
	Success       bool     `json:"success"`
	TxID          string   `json:"tx_id"`
	RestoredFiles []string `json:"restored_files"`
	ErrorMessage  string   `json:"error_message,omitempty"`
}

// Execute runs an ACID shadow transaction across 1..M patch operations.
// Zero bytes are written to disk unless ALL 3 pre-commit gates succeed.
func Execute(ops []PatchOp, opts Options) Result {
	tStart := time.Now()
	if len(ops) == 0 {
		res := Result{
			Status:       "ABORTED_MATCH",
			ErrorMessage: "no patch operations supplied",
		}
		res.Summary = FormatReport(res)
		return res
	}
	if opts.RootDir == "" {
		if wd, err := os.Getwd(); err == nil {
			opts.RootDir = wd
		}
	}
	absRoot, err := filepath.Abs(opts.RootDir)
	if err != nil {
		res := Result{Status: "ABORTED_IO", ErrorMessage: err.Error()}
		res.Summary = FormatReport(res)
		return res
	}
	opts.RootDir = absRoot
	if opts.Session == "" {
		opts.Session = "default"
	}

	// ---------------- GATE 1: Shadow Staging & 4-Tier Resolution ----------------
	t1 := time.Now()
	beforeFiles := make(map[string]string)
	existedPrior := make(map[string]bool)
	shadowFiles := make(map[string]string)
	deletedFiles := make(map[string]bool)
	var touchedOrder []string
	touchedSeen := make(map[string]bool)

	recordTouched := func(rel string) {
		if !touchedSeen[rel] {
			touchedSeen[rel] = true
			touchedOrder = append(touchedOrder, rel)
		}
	}

	var outcomes []OpOutcome
	for idx, op := range ops {
		action := strings.ToLower(strings.TrimSpace(op.Action))
		if action == "" {
			action = "edit"
		}
		rel, absPath, pathErr := resolveInsideRoot(absRoot, op.File)
		if pathErr != nil {
			res := Result{
				Status:       "ABORTED_MATCH",
				FilesTouched: touchedOrder,
				OpOutcomes:   outcomes,
				ErrorMessage: fmt.Sprintf("op #%d (%s): %v", idx, op.File, pathErr),
				Timings:      GateTimings{Gate1ResolveUs: time.Since(t1).Microseconds(), TotalUs: time.Since(tStart).Microseconds()},
			}
			recordAbortStat(opts, "match")
			res.Summary = FormatReport(res)
			return res
		}

		// Load pre-image into shadow once per file
		if _, loaded := existedPrior[rel]; !loaded {
			data, rerr := os.ReadFile(absPath)
			if rerr == nil {
				existedPrior[rel] = true
				beforeFiles[rel] = string(data)
				shadowFiles[rel] = string(data)
			} else if os.IsNotExist(rerr) {
				existedPrior[rel] = false
				beforeFiles[rel] = ""
				shadowFiles[rel] = ""
			} else {
				res := Result{
					Status:       "ABORTED_IO",
					FilesTouched: touchedOrder,
					OpOutcomes:   outcomes,
					ErrorMessage: fmt.Sprintf("op #%d: failed reading %s: %v", idx, rel, rerr),
					Timings:      GateTimings{Gate1ResolveUs: time.Since(t1).Microseconds(), TotalUs: time.Since(tStart).Microseconds()},
				}
				res.Summary = FormatReport(res)
				return res
			}
		}

		switch action {
		case "create":
			shadowFiles[rel] = op.Replace
			deletedFiles[rel] = false
			recordTouched(rel)
			outcomes = append(outcomes, OpOutcome{
				Index:  idx,
				File:   rel,
				Action: action,
				Match: matcher.Result{
					Applied:      true,
					Tier:         matcher.TierExact,
					Replacements: 1,
				},
			})

		case "delete":
			if !existedPrior[rel] {
				res := Result{
					Status:       "ABORTED_MATCH",
					FilesTouched: touchedOrder,
					OpOutcomes:   outcomes,
					ErrorMessage: fmt.Sprintf("op #%d: cannot delete non-existent file %s", idx, rel),
					Timings:      GateTimings{Gate1ResolveUs: time.Since(t1).Microseconds(), TotalUs: time.Since(tStart).Microseconds()},
				}
				recordAbortStat(opts, "match")
				res.Summary = FormatReport(res)
				return res
			}
			shadowFiles[rel] = ""
			deletedFiles[rel] = true
			recordTouched(rel)
			outcomes = append(outcomes, OpOutcome{
				Index:  idx,
				File:   rel,
				Action: action,
				Match: matcher.Result{
					Applied:      true,
					Tier:         matcher.TierExact,
					Replacements: 1,
				},
			})

		case "edit":
			if !existedPrior[rel] && shadowFiles[rel] == "" {
				res := Result{
					Status:       "ABORTED_MATCH",
					FilesTouched: touchedOrder,
					OpOutcomes:   outcomes,
					ErrorMessage: fmt.Sprintf("op #%d: target file %s does not exist (use action=create for new files)", idx, rel),
					Timings:      GateTimings{Gate1ResolveUs: time.Since(t1).Microseconds(), TotalUs: time.Since(tStart).Microseconds()},
				}
				recordAbortStat(opts, "match")
				res.Summary = FormatReport(res)
				return res
			}
			mopts := matcher.Options{
				StartLine:        op.StartLine,
				EndLine:          op.EndLine,
				TargetSymbol:     op.TargetSymbol,
				AllowMultiple:    op.AllowMultiple,
				EnableIndentNorm: opts.EnableIndentNorm,
				EnableFuzzy:      opts.EnableFuzzy,
				Tau:              opts.Tau,
				Delta:            opts.Delta,
			}
			mres := matcher.Apply(rel, shadowFiles[rel], op.Search, op.Replace, mopts)
			outcomes = append(outcomes, OpOutcome{
				Index:  idx,
				File:   rel,
				Action: action,
				Match:  mres,
			})
			if !mres.Applied {
				res := Result{
					Status:       "ABORTED_MATCH",
					FilesTouched: touchedOrder,
					OpOutcomes:   outcomes,
					ErrorMessage: fmt.Sprintf("op #%d (%s): %s — %s", idx, rel, mres.FailureReason, mres.Message),
					Timings:      GateTimings{Gate1ResolveUs: time.Since(t1).Microseconds(), TotalUs: time.Since(tStart).Microseconds()},
				}
				recordAbortStat(opts, "match")
				res.Summary = FormatReport(res)
				return res
			}
			shadowFiles[rel] = mres.UpdatedContent
			deletedFiles[rel] = false
			recordTouched(rel)

		default:
			res := Result{
				Status:       "ABORTED_MATCH",
				FilesTouched: touchedOrder,
				OpOutcomes:   outcomes,
				ErrorMessage: fmt.Sprintf("op #%d: unknown action %q", idx, action),
				Timings:      GateTimings{Gate1ResolveUs: time.Since(t1).Microseconds(), TotalUs: time.Since(tStart).Microseconds()},
			}
			res.Summary = FormatReport(res)
			return res
		}
	}
	gate1Us := time.Since(t1).Microseconds()

	// ---------------- GATE 2: Pre-Commit Syntax Integrity ----------------
	t2 := time.Now()
	if opts.EnableSyntaxGate {
		var synErrs []syntax.Diagnostic
		synOpts := syntax.Options{UsePythonCompile: opts.UsePythonCompile}
		for _, rel := range touchedOrder {
			if deletedFiles[rel] {
				continue
			}
			synErrs = append(synErrs, syntax.Check(rel, shadowFiles[rel], synOpts)...)
		}
		if len(synErrs) > 0 {
			gate2Us := time.Since(t2).Microseconds()
			res := Result{
				Status:       "ABORTED_SYNTAX",
				FilesTouched: touchedOrder,
				OpOutcomes:   outcomes,
				SyntaxErrors: synErrs,
				ErrorMessage: fmt.Sprintf("pre-commit syntax gate blocked transaction: %d syntax error(s); 0 files written to disk", len(synErrs)),
				Timings: GateTimings{
					Gate1ResolveUs: gate1Us,
					Gate2SyntaxUs:  gate2Us,
					TotalUs:        time.Since(tStart).Microseconds(),
				},
			}
			recordAbortStat(opts, "syntax")
			res.Summary = FormatReport(res)
			return res
		}
	}
	gate2Us := time.Since(t2).Microseconds()

	// ---------------- GATE 3: Cross-File Symbol & Signature Propagation ----------------
	t3 := time.Now()
	if opts.EnablePropagationGate {
		propErrs := symbols.CheckPropagation(absRoot, beforeFiles, shadowFiles)
		if len(propErrs) > 0 {
			gate3Us := time.Since(t3).Microseconds()
			res := Result{
				Status:            "ABORTED_PROPAGATION",
				FilesTouched:      touchedOrder,
				OpOutcomes:        outcomes,
				PropagationErrors: propErrs,
				ErrorMessage:      fmt.Sprintf("pre-commit propagation gate blocked transaction: %d broken cross-file reference(s)/arity mismatch(es); 0 files written to disk", len(propErrs)),
				Timings: GateTimings{
					Gate1ResolveUs:     gate1Us,
					Gate2SyntaxUs:      gate2Us,
					Gate3PropagationUs: gate3Us,
					TotalUs:            time.Since(tStart).Microseconds(),
				},
			}
			recordAbortStat(opts, "propagation")
			res.Summary = FormatReport(res)
			return res
		}
	}
	gate3Us := time.Since(t3).Microseconds()

	// Dry-run mode ends cleanly before touching disk
	if opts.DryRun {
		res := Result{
			Status:       "VERIFIED_DRY_RUN",
			Committed:    false,
			DiskModified: false,
			FilesTouched: touchedOrder,
			OpOutcomes:   outcomes,
			Timings: GateTimings{
				Gate1ResolveUs:     gate1Us,
				Gate2SyntaxUs:      gate2Us,
				Gate3PropagationUs: gate3Us,
				TotalUs:            time.Since(tStart).Microseconds(),
			},
		}
		res.Summary = FormatReport(res)
		return res
	}

	// ---------------- PHASE 4: Atomic Disk Commit & Persistent Undo Journal ----------------
	t4 := time.Now()
	journal, _ := LoadJournal(opts.RootDir, opts.StateDir, opts.Session)
	nextSeq := journal.TotalTx + 1
	txID := fmt.Sprintf("tx-%03d-%s", nextSeq, shortHash(fmt.Sprintf("%d:%v:%d", nextSeq, touchedOrder, time.Now().UnixNano())))

	var snapshots []FileSnapshot
	for _, rel := range touchedOrder {
		snapshots = append(snapshots, FileSnapshot{
			RelPath:      rel,
			ExistedPrior: existedPrior[rel],
			DeletedAfter: deletedFiles[rel],
			PreContent:   beforeFiles[rel],
			PreSHA256:    sha256Hex(beforeFiles[rel]),
			PostSHA256:   sha256Hex(shadowFiles[rel]),
		})
	}

	// Apply atomic writes; if any write fails midway, immediately restore already-written files!
	var applied []FileSnapshot
	for _, snap := range snapshots {
		absPath := filepath.Join(absRoot, filepath.FromSlash(snap.RelPath))
		var werr error
		if snap.DeletedAfter {
			werr = os.Remove(absPath)
		} else {
			werr = atomicWriteFile(absPath, []byte(shadowFiles[snap.RelPath]))
		}
		if werr != nil {
			// Roll back already-applied files to guarantee 0% partial state
			for i := len(applied) - 1; i >= 0; i-- {
				_ = restoreSnapshot(absRoot, applied[i])
			}
			res := Result{
				Status:       "ABORTED_IO",
				Committed:    false,
				DiskModified: false,
				FilesTouched: touchedOrder,
				OpOutcomes:   outcomes,
				ErrorMessage: fmt.Sprintf("atomic write failed on %s (%v); rolled back %d file(s) cleanly", snap.RelPath, werr, len(applied)),
				Timings: GateTimings{
					Gate1ResolveUs:     gate1Us,
					Gate2SyntaxUs:      gate2Us,
					Gate3PropagationUs: gate3Us,
					CommitUs:           time.Since(t4).Microseconds(),
					TotalUs:            time.Since(tStart).Microseconds(),
				},
			}
			res.Summary = FormatReport(res)
			return res
		}
		applied = append(applied, snap)
	}

	// Persist journal entry
	journal.TotalTx = nextSeq
	journal.Entries = append(journal.Entries, JournalEntry{
		TxID:      txID,
		Timestamp: time.Now().UTC().Format(time.RFC3339),
		RootDir:   absRoot,
		Files:     touchedOrder,
		Snapshots: snapshots,
	})
	_ = SaveJournal(opts.RootDir, opts.StateDir, opts.Session, journal)

	commitUs := time.Since(t4).Microseconds()
	res := Result{
		TxID:         txID,
		Status:       "COMMITTED",
		Committed:    true,
		DiskModified: true,
		FilesTouched: touchedOrder,
		OpOutcomes:   outcomes,
		Timings: GateTimings{
			Gate1ResolveUs:     gate1Us,
			Gate2SyntaxUs:      gate2Us,
			Gate3PropagationUs: gate3Us,
			CommitUs:           commitUs,
			TotalUs:            time.Since(tStart).Microseconds(),
		},
	}
	res.Summary = FormatReport(res)
	return res
}

// Undo atomically rolls back the specified transaction ID (or the latest active transaction if txID == "").
func Undo(rootDir, stateDir, session, txID string) UndoResult {
	absRoot, err := filepath.Abs(rootDir)
	if err != nil {
		return UndoResult{ErrorMessage: err.Error()}
	}
	if session == "" {
		session = "default"
	}
	journal, err := LoadJournal(absRoot, stateDir, session)
	if err != nil {
		return UndoResult{ErrorMessage: fmt.Sprintf("failed to load journal: %v", err)}
	}
	targetIdx := -1
	if txID == "" {
		for i := len(journal.Entries) - 1; i >= 0; i-- {
			if !journal.Entries[i].RolledBack {
				targetIdx = i
				break
			}
		}
	} else {
		for i := len(journal.Entries) - 1; i >= 0; i-- {
			if journal.Entries[i].TxID == txID {
				targetIdx = i
				break
			}
		}
	}
	if targetIdx < 0 {
		return UndoResult{ErrorMessage: "no matching active transaction to undo"}
	}

	entry := &journal.Entries[targetIdx]
	var restored []string
	for i := len(entry.Snapshots) - 1; i >= 0; i-- {
		snap := entry.Snapshots[i]
		if err := restoreSnapshot(absRoot, snap); err != nil {
			return UndoResult{
				TxID:          entry.TxID,
				RestoredFiles: restored,
				ErrorMessage:  fmt.Sprintf("failed restoring %s: %v", snap.RelPath, err),
			}
		}
		restored = append(restored, snap.RelPath)
	}
	sort.Strings(restored)
	entry.RolledBack = true
	_ = SaveJournal(absRoot, stateDir, session, journal)
	return UndoResult{
		Success:       true,
		TxID:          entry.TxID,
		RestoredFiles: restored,
	}
}

func restoreSnapshot(absRoot string, snap FileSnapshot) error {
	absPath := filepath.Join(absRoot, filepath.FromSlash(snap.RelPath))
	if !snap.ExistedPrior {
		if err := os.Remove(absPath); err != nil && !os.IsNotExist(err) {
			return err
		}
		return nil
	}
	return atomicWriteFile(absPath, []byte(snap.PreContent))
}

// FormatReport produces a concise, high-salience agent-ready summary of a transaction.
func FormatReport(res Result) string {
	var b strings.Builder
	switch res.Status {
	case "COMMITTED":
		fmt.Fprintf(&b, "[atompatch COMMITTED | %s | %d file(s) | %d op(s) | %.2f ms]\n",
			res.TxID, len(res.FilesTouched), len(res.OpOutcomes), float64(res.Timings.TotalUs)/1000.0)
		for _, o := range res.OpOutcomes {
			if o.Action == "edit" {
				fmt.Fprintf(&b, "  ✓ %s (lines %d-%d, %s, sim=%.2f)\n",
					o.File, o.Match.MatchedStart, o.Match.MatchedEnd, o.Match.Tier, o.Match.Similarity)
			} else {
				fmt.Fprintf(&b, "  ✓ %s (%s)\n", o.File, o.Action)
			}
		}
		fmt.Fprintf(&b, "  (gates: resolve=%.2fms, syntax=%.2fms, propagation=%.2fms | undo: `atompatch undo %s`)\n",
			float64(res.Timings.Gate1ResolveUs)/1000.0,
			float64(res.Timings.Gate2SyntaxUs)/1000.0,
			float64(res.Timings.Gate3PropagationUs)/1000.0,
			res.TxID)

	case "VERIFIED_DRY_RUN":
		fmt.Fprintf(&b, "[atompatch VERIFIED (dry-run) | %d file(s) | %d op(s) | %.2f ms | 0 bytes written]\n",
			len(res.FilesTouched), len(res.OpOutcomes), float64(res.Timings.TotalUs)/1000.0)
		for _, o := range res.OpOutcomes {
			fmt.Fprintf(&b, "  ✓ %s (lines %d-%d, %s)\n", o.File, o.Match.MatchedStart, o.Match.MatchedEnd, o.Match.Tier)
		}

	case "ABORTED_MATCH":
		fmt.Fprintf(&b, "!! [atompatch ABORTED: MATCH/AMBIGUITY | 0 files written to disk]\n")
		fmt.Fprintf(&b, "   %s\n", res.ErrorMessage)
		if len(res.OpOutcomes) > 0 {
			last := res.OpOutcomes[len(res.OpOutcomes)-1]
			if len(last.Match.TopCandidates) > 0 {
				b.WriteString("   Top candidate locations (supply start_line/end_line or target_symbol):\n")
				for _, c := range last.Match.TopCandidates {
					fmt.Fprintf(&b, "     - lines %d-%d (sim=%.3f): %s\n", c.StartLine, c.EndLine, c.Similarity, c.Preview)
				}
			}
		}

	case "ABORTED_SYNTAX":
		fmt.Fprintf(&b, "!! [atompatch ABORTED: PRE-COMMIT SYNTAX GATE | 0 files written to disk]\n")
		fmt.Fprintf(&b, "   %s\n", res.ErrorMessage)
		for _, d := range res.SyntaxErrors {
			fmt.Fprintf(&b, "   - %s\n", d.String())
		}

	case "ABORTED_PROPAGATION":
		fmt.Fprintf(&b, "!! [atompatch ABORTED: CROSS-FILE PROPAGATION GATE | 0 files written to disk]\n")
		fmt.Fprintf(&b, "   %s\n", res.ErrorMessage)
		for _, pe := range res.PropagationErrors {
			fmt.Fprintf(&b, "   - %s\n", pe.String())
			if pe.Snippet != "" {
				fmt.Fprintf(&b, "       %s\n", pe.Snippet)
			}
		}
		b.WriteString("   Fix: include the caller updates above in the same atomic tx_multi_edit call.\n")

	default:
		fmt.Fprintf(&b, "!! [atompatch %s | 0 files written]\n   %s\n", res.Status, res.ErrorMessage)
	}
	return b.String()
}

// JournalPath returns the out-of-repo persistent journal file path for a workspace + session.
func JournalPath(rootDir, stateDir, session string) string {
	base := stateDir
	if base == "" {
		base = os.Getenv("ATOMPATCH_STATE_DIR")
	}
	if base == "" {
		home, err := os.UserHomeDir()
		if err == nil {
			base = filepath.Join(home, ".cache", "atompatch")
		} else {
			base = filepath.Join(os.TempDir(), "atompatch-cache")
		}
	}
	if session == "" {
		session = "default"
	}
	abs, err := filepath.Abs(rootDir)
	if err != nil {
		abs = rootDir
	}
	key := shortHash(abs) + "_" + sanitizeSession(session)
	return filepath.Join(base, key+".json")
}

// LoadJournal reads the workspace transaction journal (returning an empty initialized journal if none exists).
func LoadJournal(rootDir, stateDir, session string) (*Journal, error) {
	p := JournalPath(rootDir, stateDir, session)
	data, err := os.ReadFile(p)
	if err != nil {
		if os.IsNotExist(err) {
			return &Journal{Version: 1, Session: session, RootDir: rootDir}, nil
		}
		return &Journal{Version: 1, Session: session, RootDir: rootDir}, err
	}
	var j Journal
	if err := json.Unmarshal(data, &j); err != nil {
		return &Journal{Version: 1, Session: session, RootDir: rootDir}, err
	}
	if j.Version == 0 {
		j.Version = 1
	}
	return &j, nil
}

// SaveJournal atomically writes the workspace journal outside the target Git repository.
func SaveJournal(rootDir, stateDir, session string, j *Journal) error {
	p := JournalPath(rootDir, stateDir, session)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(j, "", "  ")
	if err != nil {
		return err
	}
	return atomicWriteFile(p, data)
}

func recordAbortStat(opts Options, kind string) {
	if opts.DryRun {
		return
	}
	j, _ := LoadJournal(opts.RootDir, opts.StateDir, opts.Session)
	j.AbortedTx++
	switch kind {
	case "syntax":
		j.SyntaxCat++
	case "propagation":
		j.PropCat++
	case "match":
		j.MatchCat++
	}
	_ = SaveJournal(opts.RootDir, opts.StateDir, opts.Session, j)
}

func resolveInsideRoot(absRoot, file string) (string, string, error) {
	if strings.TrimSpace(file) == "" {
		return "", "", fmt.Errorf("empty file path")
	}
	var abs string
	if filepath.IsAbs(file) {
		abs = filepath.Clean(file)
	} else {
		abs = filepath.Clean(filepath.Join(absRoot, file))
	}
	rel, err := filepath.Rel(absRoot, abs)
	if err != nil {
		return "", "", err
	}
	if strings.HasPrefix(rel, "..") {
		return "", "", fmt.Errorf("path %q escapes workspace root %s", file, absRoot)
	}
	return filepath.ToSlash(rel), abs, nil
}

func atomicWriteFile(target string, data []byte) error {
	dir := filepath.Dir(target)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	perm := os.FileMode(0o644)
	if st, err := os.Stat(target); err == nil {
		perm = st.Mode().Perm()
	}
	tmp, err := os.CreateTemp(dir, ".atompatch-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
		return err
	}
	if err := tmp.Chmod(perm); err != nil {
		// Ignore chmod failure on Windows filesystems if unsupported
		_ = err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	if err := os.Rename(tmpName, target); err != nil {
		// Windows fallback if destination exists and rename fails
		_ = os.Remove(target)
		if err2 := os.Rename(tmpName, target); err2 != nil {
			_ = os.Remove(tmpName)
			return err2
		}
	}
	return nil
}

func sha256Hex(s string) string {
	h := sha256.Sum256([]byte(s))
	return hex.EncodeToString(h[:])
}

func shortHash(s string) string {
	return sha256Hex(s)[:10]
}

func sanitizeSession(s string) string {
	var b strings.Builder
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			b.WriteRune(r)
		} else {
			b.WriteByte('_')
		}
	}
	if b.Len() == 0 {
		return "default"
	}
	return b.String()
}
