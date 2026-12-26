package matcher

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"unicode"

	"github.com/toddsky04-alt/atompatch/internal/symbols"
)

// Tier indicates which resolution tier matched a patch hunk.
type Tier string

const (
	TierExact      Tier = "TIER1_EXACT"
	TierIndentNorm Tier = "TIER2_INDENT_NORM"
	TierFuzzyLCS   Tier = "TIER3_FUZZY_LCS"
	TierSymbol     Tier = "TIER4_SYMBOL_SCOPED"
	TierFailed     Tier = "FAILED"
)

// Options configures the 4-tier cascade patch resolver and its dual safety gate (Tau, Delta).
type Options struct {
	StartLine        int     // Optional 1-indexed start line hint
	EndLine          int     // Optional 1-indexed end line hint
	TargetSymbol     string  // Optional Tier-4 structural symbol target (e.g. "Engine.Apply")
	AllowMultiple    bool    // Allow replacing all exact occurrences in Tier 1
	EnableIndentNorm bool    // Enable Tier 2 indentation-normalized resolution
	EnableFuzzy      bool    // Enable Tier 3 bounded token-anchored LCS fuzzy resolution
	Tau              float64 // Minimum similarity threshold for Tier 3 (default 0.86)
	Delta            float64 // Minimum uniqueness margin sigma(c*) - sigma(c2) for Tier 3 (default 0.08)
}

// DefaultOptions returns the recommended AtomPatch dual-gate resolver configuration.
func DefaultOptions() Options {
	return Options{
		EnableIndentNorm: true,
		EnableFuzzy:      true,
		Tau:              0.86,
		Delta:            0.08,
	}
}

// Candidate reports a candidate match span for ambiguity or failure recovery diagnostics.
type Candidate struct {
	StartLine  int     `json:"start_line"` // 1-indexed inclusive
	EndLine    int     `json:"end_line"`   // 1-indexed inclusive
	Similarity float64 `json:"similarity"`
	Preview    string  `json:"preview"`
}

// Result captures the exact resolution outcome, updated file content, and recovery hints on failure.
type Result struct {
	Applied        bool        `json:"applied"`
	Tier           Tier        `json:"tier"`
	UpdatedContent string      `json:"-"`
	MatchedStart   int         `json:"matched_start_line,omitempty"`
	MatchedEnd     int         `json:"matched_end_line,omitempty"`
	Similarity     float64     `json:"similarity,omitempty"`
	Margin         float64     `json:"margin,omitempty"`
	Replacements   int         `json:"replacements,omitempty"`
	FailureReason  string      `json:"failure_reason,omitempty"` // NOT_FOUND, AMBIGUOUS_EXACT, AMBIGUOUS_INDENT, AMBIGUOUS_FUZZY, SYMBOL_NOT_FOUND
	Message        string      `json:"message,omitempty"`
	TopCandidates  []Candidate `json:"top_candidates,omitempty"`
}

// Apply resolves Search -> Replace against content using the 4-tier cascade with dual safety gating.
func Apply(path, content, search, replace string, opts Options) Result {
	if opts.Tau <= 0 {
		opts.Tau = 0.86
	}
	if opts.Delta < 0 {
		opts.Delta = 0
	}

	// Preserve CRLF vs LF seamlessly by normalizing internally and restoring line endings at end.
	useCRLF := strings.Contains(content, "\r\n")
	normContent := strings.ReplaceAll(content, "\r\n", "\n")
	normSearch := strings.ReplaceAll(search, "\r\n", "\n")
	normReplace := strings.ReplaceAll(replace, "\r\n", "\n")

	restoreEOL := func(s string) string {
		if useCRLF {
			return strings.ReplaceAll(s, "\n", "\r\n")
		}
		return s
	}

	// Tier 4: Symbol-scoped structural targeting (immune to line-number drift)
	if strings.TrimSpace(opts.TargetSymbol) != "" {
		res := applySymbolScoped(path, normContent, normSearch, normReplace, opts)
		if res.Applied {
			res.UpdatedContent = restoreEOL(res.UpdatedContent)
		}
		return res
	}

	if normSearch == "" {
		return Result{
			Applied:       false,
			Tier:          TierFailed,
			FailureReason: "EMPTY_SEARCH",
			Message:       "search text is empty; specify search text or target_symbol",
		}
	}

	res := resolveCascade(normContent, normSearch, normReplace, opts)
	if res.Applied {
		res.UpdatedContent = restoreEOL(res.UpdatedContent)
	}
	return res
}

func applySymbolScoped(path, content, search, replace string, opts Options) Result {
	syms := symbols.Extract(path, content)
	sym, ok, cands := symbols.FindSymbol(syms, opts.TargetSymbol)
	if !ok {
		if len(cands) > 1 {
			var cs []Candidate
			for _, s := range cands {
				cs = append(cs, Candidate{
					StartLine:  s.StartLine,
					EndLine:    s.EndLine,
					Similarity: 1.0,
					Preview:    fmt.Sprintf("%s (%s:%d-%d)", s.Name, s.Kind, s.StartLine, s.EndLine),
				})
			}
			return Result{
				Applied:       false,
				Tier:          TierFailed,
				FailureReason: "AMBIGUOUS_SYMBOL",
				Message:       fmt.Sprintf("symbol %q matched %d declarations; qualify with Receiver.Method", opts.TargetSymbol, len(cands)),
				TopCandidates: cs,
			}
		}
		return Result{
			Applied:       false,
			Tier:          TierFailed,
			FailureReason: "SYMBOL_NOT_FOUND",
			Message:       fmt.Sprintf("symbol %q not found in %s", opts.TargetSymbol, path),
		}
	}

	lines, trailingNL := splitLines(content)
	if sym.StartLine < 1 || sym.EndLine > len(lines) || sym.StartLine > sym.EndLine {
		return Result{
			Applied:       false,
			Tier:          TierFailed,
			FailureReason: "SYMBOL_RANGE_INVALID",
			Message:       fmt.Sprintf("symbol %q resolved to invalid range %d-%d", sym.Name, sym.StartLine, sym.EndLine),
		}
	}

	// Whole-symbol replacement when search is empty
	if strings.TrimSpace(search) == "" {
		repLines, _ := splitLines(replace)
		newLines := make([]string, 0, len(lines)-(sym.EndLine-sym.StartLine+1)+len(repLines))
		newLines = append(newLines, lines[:sym.StartLine-1]...)
		newLines = append(newLines, repLines...)
		newLines = append(newLines, lines[sym.EndLine:]...)
		return Result{
			Applied:        true,
			Tier:           TierSymbol,
			UpdatedContent: joinLines(newLines, trailingNL),
			MatchedStart:   sym.StartLine,
			MatchedEnd:     sym.EndLine,
			Similarity:     1.0,
			Margin:         1.0,
			Replacements:   1,
		}
	}

	// Sub-patch strictly scoped inside symbol span [StartLine, EndLine]
	subBody := strings.Join(lines[sym.StartLine-1:sym.EndLine], "\n")
	subOpts := opts
	subOpts.TargetSymbol = ""
	subOpts.StartLine = 0
	subOpts.EndLine = 0
	subRes := resolveCascade(subBody, search, replace, subOpts)
	if !subRes.Applied {
		for i := range subRes.TopCandidates {
			subRes.TopCandidates[i].StartLine += sym.StartLine - 1
			subRes.TopCandidates[i].EndLine += sym.StartLine - 1
		}
		return subRes
	}

	repSpanLines, _ := splitLines(subRes.UpdatedContent)
	newLines := make([]string, 0, len(lines)-(sym.EndLine-sym.StartLine+1)+len(repSpanLines))
	newLines = append(newLines, lines[:sym.StartLine-1]...)
	newLines = append(newLines, repSpanLines...)
	newLines = append(newLines, lines[sym.EndLine:]...)
	return Result{
		Applied:        true,
		Tier:           TierSymbol,
		UpdatedContent: joinLines(newLines, trailingNL),
		MatchedStart:   sym.StartLine + subRes.MatchedStart - 1,
		MatchedEnd:     sym.StartLine + subRes.MatchedEnd - 1,
		Similarity:     subRes.Similarity,
		Margin:         subRes.Margin,
		Replacements:   subRes.Replacements,
	}
}

func resolveCascade(content, search, replace string, opts Options) Result {
	lines, trailingNL := splitLines(content)

	// Optional hint window [StartLine, EndLine]: try scoped resolution first when provided.
	if opts.StartLine > 0 && opts.EndLine >= opts.StartLine && opts.StartLine <= len(lines) {
		end := opts.EndLine
		if end > len(lines) {
			end = len(lines)
		}
		windowText := strings.Join(lines[opts.StartLine-1:end], "\n")
		winOpts := opts
		winOpts.StartLine = 0
		winOpts.EndLine = 0
		winRes := resolveCascadeGlobal(windowText, search, replace, winOpts)
		if winRes.Applied {
			repLines, _ := splitLines(winRes.UpdatedContent)
			newLines := make([]string, 0, len(lines)-(end-opts.StartLine+1)+len(repLines))
			newLines = append(newLines, lines[:opts.StartLine-1]...)
			newLines = append(newLines, repLines...)
			newLines = append(newLines, lines[end:]...)
			winRes.UpdatedContent = joinLines(newLines, trailingNL)
			winRes.MatchedStart += opts.StartLine - 1
			winRes.MatchedEnd += opts.StartLine - 1
			return winRes
		}
		// If window missed (e.g. stale line numbers!), safely fall back to global unique resolution!
	}

	return resolveCascadeGlobal(content, search, replace, opts)
}

func resolveCascadeGlobal(content, search, replace string, opts Options) Result {
	// ---------------- TIER 1: Exact Literal Match ----------------
	if res, decided := tryTier1Exact(content, search, replace, opts.AllowMultiple); decided {
		return res
	}

	lines, trailingNL := splitLines(content)
	searchLines, _ := splitLines(search)
	replaceLines, _ := splitLines(replace)

	// ---------------- TIER 2: Indentation & Trailing-Whitespace Normalized Match ----------------
	if opts.EnableIndentNorm {
		if res, decided := tryTier2IndentNorm(lines, trailingNL, searchLines, replaceLines); decided {
			return res
		}
	}

	// ---------------- TIER 3: Bounded Token-Anchored LCS Fuzzy Matcher with (Tau, Delta) Gate ----------------
	if opts.EnableFuzzy {
		return tryTier3Fuzzy(lines, trailingNL, searchLines, replaceLines, opts.Tau, opts.Delta)
	}

	return Result{
		Applied:       false,
		Tier:          TierFailed,
		FailureReason: "NOT_FOUND",
		Message:       "search block not found in target file",
	}
}

func tryTier1Exact(content, search, replace string, allowMultiple bool) (Result, bool) {
	count := strings.Count(content, search)
	if count == 0 {
		return Result{}, false
	}
	if count > 1 && !allowMultiple {
		cands := findExactCandidates(content, search)
		return Result{
			Applied:       false,
			Tier:          TierFailed,
			FailureReason: "AMBIGUOUS_EXACT",
			Message:       fmt.Sprintf("exact search block matched %d locations; provide more context, start_line/end_line, or target_symbol", count),
			TopCandidates: cands,
		}, true
	}
	idx := strings.Index(content, search)
	startLine := 1 + strings.Count(content[:idx], "\n")
	endLine := startLine + strings.Count(search, "\n")
	var updated string
	if allowMultiple {
		updated = strings.ReplaceAll(content, search, replace)
	} else {
		updated = strings.Replace(content, search, replace, 1)
	}
	return Result{
		Applied:        true,
		Tier:           TierExact,
		UpdatedContent: updated,
		MatchedStart:   startLine,
		MatchedEnd:     endLine,
		Similarity:     1.0,
		Margin:         1.0,
		Replacements:   count,
	}, true
}

func findExactCandidates(content, search string) []Candidate {
	var cands []Candidate
	offset := 0
	for len(cands) < 5 {
		idx := strings.Index(content[offset:], search)
		if idx < 0 {
			break
		}
		abs := offset + idx
		sl := 1 + strings.Count(content[:abs], "\n")
		el := sl + strings.Count(search, "\n")
		preview := firstNonEmptyLine(search)
		cands = append(cands, Candidate{
			StartLine:  sl,
			EndLine:    el,
			Similarity: 1.0,
			Preview:    preview,
		})
		offset = abs + len(search)
		if len(search) == 0 {
			break
		}
	}
	return cands
}

func tryTier2IndentNorm(lines []string, trailingNL bool, searchLines, replaceLines []string) (Result, bool) {
	m := len(searchLines)
	if m == 0 || m > len(lines) {
		return Result{}, false
	}
	normQuery := make([]string, m)
	for i, l := range searchLines {
		normQuery[i] = strings.TrimSpace(l)
	}

	var matches []int
	for i := 0; i <= len(lines)-m; i++ {
		ok := true
		for j := 0; j < m; j++ {
			if strings.TrimSpace(lines[i+j]) != normQuery[j] {
				ok = false
				break
			}
		}
		if ok {
			matches = append(matches, i)
		}
	}

	if len(matches) == 0 {
		return Result{}, false
	}
	if len(matches) > 1 {
		var cands []Candidate
		for _, pos := range matches {
			if len(cands) >= 5 {
				break
			}
			cands = append(cands, Candidate{
				StartLine:  pos + 1,
				EndLine:    pos + m,
				Similarity: 1.0,
				Preview:    firstNonEmptyLine(strings.Join(lines[pos:pos+m], "\n")),
			})
		}
		return Result{
			Applied:       false,
			Tier:          TierFailed,
			FailureReason: "AMBIGUOUS_INDENT",
			Message:       fmt.Sprintf("indentation-normalized search matched %d locations; provide line range or target_symbol", len(matches)),
			TopCandidates: cands,
		}, true
	}

	pos := matches[0]
	adapted := adaptIndentation(lines[pos:pos+m], searchLines, replaceLines)
	newLines := make([]string, 0, len(lines)-m+len(adapted))
	newLines = append(newLines, lines[:pos]...)
	newLines = append(newLines, adapted...)
	newLines = append(newLines, lines[pos+m:]...)

	return Result{
		Applied:        true,
		Tier:           TierIndentNorm,
		UpdatedContent: joinLines(newLines, trailingNL),
		MatchedStart:   pos + 1,
		MatchedEnd:     pos + m,
		Similarity:     1.0,
		Margin:         1.0,
		Replacements:   1,
	}, true
}

func tryTier3Fuzzy(lines []string, trailingNL bool, searchLines, replaceLines []string, tau, delta float64) Result {
	m := len(searchLines)
	if m == 0 || len(lines) == 0 {
		return Result{
			Applied:       false,
			Tier:          TierFailed,
			FailureReason: "NOT_FOUND",
			Message:       "empty file or query",
		}
	}

	qNorm := normalizeLines(searchLines)
	qTokens := tokenizeBlock(searchLines)

	minWin := m - 1
	if minWin < 1 {
		minWin = 1
	}
	maxWin := m + 1
	if maxWin > len(lines) {
		maxWin = len(lines)
	}

	type scoredWin struct {
		start int // 0-indexed
		end   int // exclusive
		score float64
	}
	var all []scoredWin

	for winLen := minWin; winLen <= maxWin; winLen++ {
		for i := 0; i <= len(lines)-winLen; i++ {
			candLines := lines[i : i+winLen]
			score := blockSimilarity(qNorm, qTokens, candLines)
			if score >= 0.40 {
				all = append(all, scoredWin{start: i, end: i + winLen, score: score})
			}
		}
	}

	if len(all) == 0 {
		return Result{
			Applied:       false,
			Tier:          TierFailed,
			FailureReason: "NOT_FOUND",
			Message:       "no candidate region exceeded baseline similarity",
		}
	}

	sort.Slice(all, func(i, j int) bool {
		if math.Abs(all[i].score-all[j].score) > 1e-9 {
			return all[i].score > all[j].score
		}
		// Prefer exact query length on tie
		di := absInt((all[i].end - all[i].start) - m)
		dj := absInt((all[j].end - all[j].start) - m)
		if di != dj {
			return di < dj
		}
		return all[i].start < all[j].start
	})

	// Non-maximum suppression: keep non-overlapping top candidates so the same span shifted by 1 line
	// does not falsely act as its own competitor c_(2)!
	var nonOverlap []scoredWin
	for _, w := range all {
		overlaps := false
		for _, kept := range nonOverlap {
			if w.start < kept.end && kept.start < w.end {
				overlaps = true
				break
			}
		}
		if !overlaps {
			nonOverlap = append(nonOverlap, w)
			if len(nonOverlap) >= 3 {
				break
			}
		}
	}

	best := nonOverlap[0]
	secondScore := 0.0
	if len(nonOverlap) >= 2 {
		secondScore = nonOverlap[1].score
	}
	margin := best.score - secondScore

	toCands := func() []Candidate {
		out := make([]Candidate, 0, len(nonOverlap))
		for _, w := range nonOverlap {
			out = append(out, Candidate{
				StartLine:  w.start + 1,
				EndLine:    w.end,
				Similarity: round4(w.score),
				Preview:    firstNonEmptyLine(strings.Join(lines[w.start:w.end], "\n")),
			})
		}
		return out
	}

	if best.score < tau {
		return Result{
			Applied:       false,
			Tier:          TierFailed,
			FailureReason: "NOT_FOUND",
			Similarity:    round4(best.score),
			Margin:        round4(margin),
			Message:       fmt.Sprintf("best fuzzy candidate similarity %.3f < threshold tau=%.2f", best.score, tau),
			TopCandidates: toCands(),
		}
	}

	if len(nonOverlap) >= 2 && margin < delta {
		return Result{
			Applied:       false,
			Tier:          TierFailed,
			FailureReason: "AMBIGUOUS_FUZZY",
			Similarity:    round4(best.score),
			Margin:        round4(margin),
			Message:       fmt.Sprintf("ambiguous fuzzy match: best=%.3f (lines %d-%d) vs runner-up=%.3f (lines %d-%d), margin=%.3f < delta=%.2f", best.score, best.start+1, best.end, nonOverlap[1].score, nonOverlap[1].start+1, nonOverlap[1].end, margin, delta),
			TopCandidates: toCands(),
		}
	}

	adapted := adaptIndentation(lines[best.start:best.end], searchLines, replaceLines)
	newLines := make([]string, 0, len(lines)-(best.end-best.start)+len(adapted))
	newLines = append(newLines, lines[:best.start]...)
	newLines = append(newLines, adapted...)
	newLines = append(newLines, lines[best.end:]...)

	return Result{
		Applied:        true,
		Tier:           TierFuzzyLCS,
		UpdatedContent: joinLines(newLines, trailingNL),
		MatchedStart:   best.start + 1,
		MatchedEnd:     best.end,
		Similarity:     round4(best.score),
		Margin:         round4(margin),
		Replacements:   1,
	}
}

// adaptIndentation aligns replaceLines to the target block's indentation base and style (tabs vs spaces).
func adaptIndentation(targetLines, searchLines, replaceLines []string) []string {
	targetBase := firstNonEmptyIndent(targetLines)
	searchBase := firstNonEmptyIndent(searchLines)
	if targetBase == searchBase {
		cp := make([]string, len(replaceLines))
		copy(cp, replaceLines)
		return cp
	}

	targetUsesTabs := strings.Contains(targetBase, "\t")
	searchUsesTabs := strings.Contains(searchBase, "\t")

	out := make([]string, len(replaceLines))
	for i, line := range replaceLines {
		if strings.TrimSpace(line) == "" {
			out[i] = ""
			continue
		}
		trimmed := line
		if searchBase != "" && strings.HasPrefix(line, searchBase) {
			trimmed = line[len(searchBase):]
		} else {
			// Compute relative extra indent beyond searchBase columns
			sc := indentWidth(searchBase)
			lc := indentWidth(leadingWS(line))
			if lc >= sc {
				trimmed = stripIndentCols(line, sc)
			} else {
				trimmed = strings.TrimLeft(line, " \t")
			}
		}
		// Convert any remaining relative leading whitespace style if target differs from search
		if targetUsesTabs && !searchUsesTabs {
			relWS := leadingWS(trimmed)
			rest := trimmed[len(relWS):]
			relCols := indentWidth(relWS)
			tabs := relCols / 4
			remSpaces := relCols % 4
			trimmed = strings.Repeat("\t", tabs) + strings.Repeat(" ", remSpaces) + rest
		} else if !targetUsesTabs && searchUsesTabs {
			relWS := leadingWS(trimmed)
			rest := trimmed[len(relWS):]
			trimmed = strings.ReplaceAll(relWS, "\t", "    ") + rest
		}
		out[i] = targetBase + trimmed
	}
	return out
}

func blockSimilarity(qNorm []string, qTokens map[string]int, candLines []string) float64 {
	cNorm := normalizeLines(candLines)
	cTokens := tokenizeBlock(candLines)

	// 1. Multiset token Dice similarity (0..1)
	tokSim := multisetDice(qTokens, cTokens)
	if tokSim < 0.35 {
		return tokSim * 0.5
	}

	// 2. Normalized line-level similarity using LCS of near-matching lines
	lineSim := lineSequenceSimilarity(qNorm, cNorm)

	return 0.55*lineSim + 0.45*tokSim
}

func lineSequenceSimilarity(a, b []string) float64 {
	na, nb := len(a), len(b)
	if na == 0 && nb == 0 {
		return 1.0
	}
	if na == 0 || nb == 0 {
		return 0.0
	}
	// DP table computing maximum sum of pairwise line similarities along a monotonic alignment
	dp := make([][]float64, na+1)
	for i := range dp {
		dp[i] = make([]float64, nb+1)
	}
	for i := 1; i <= na; i++ {
		for j := 1; j <= nb; j++ {
			ls := singleLineSim(a[i-1], b[j-1])
			v := dp[i-1][j-1] + ls
			if dp[i-1][j] > v {
				v = dp[i-1][j]
			}
			if dp[i][j-1] > v {
				v = dp[i][j-1]
			}
			dp[i][j] = v
		}
	}
	return (2.0 * dp[na][nb]) / float64(na+nb)
}

func singleLineSim(a, b string) float64 {
	if a == b {
		return 1.0
	}
	if a == "" || b == "" {
		return 0.0
	}
	ta := tokenizeLine(a)
	tb := tokenizeLine(b)
	return multisetDice(ta, tb)
}

func multisetDice(a, b map[string]int) float64 {
	var sumA, sumB, inter int
	for _, c := range a {
		sumA += c
	}
	for _, c := range b {
		sumB += c
	}
	if sumA+sumB == 0 {
		return 1.0
	}
	for k, ca := range a {
		if cb, ok := b[k]; ok {
			if ca < cb {
				inter += ca
			} else {
				inter += cb
			}
		}
	}
	return (2.0 * float64(inter)) / float64(sumA+sumB)
}

func tokenizeBlock(lines []string) map[string]int {
	m := make(map[string]int, len(lines)*6)
	for _, l := range lines {
		for tok, c := range tokenizeLine(l) {
			m[tok] += c
		}
	}
	return m
}

func tokenizeLine(line string) map[string]int {
	m := make(map[string]int)
	var cur strings.Builder
	flush := func() {
		if cur.Len() > 0 {
			m[cur.String()]++
			cur.Reset()
		}
	}
	for _, r := range line {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_' {
			cur.WriteRune(r)
		} else {
			flush()
			if !unicode.IsSpace(r) {
				m[string(r)]++
			}
		}
	}
	flush()
	return m
}

func normalizeLines(lines []string) []string {
	out := make([]string, len(lines))
	for i, l := range lines {
		out[i] = strings.Join(strings.Fields(l), " ")
	}
	return out
}

func splitLines(s string) ([]string, bool) {
	if s == "" {
		return nil, false
	}
	trailing := strings.HasSuffix(s, "\n")
	if trailing {
		s = s[:len(s)-1]
	}
	return strings.Split(s, "\n"), trailing
}

func joinLines(lines []string, trailingNL bool) string {
	out := strings.Join(lines, "\n")
	if trailingNL {
		out += "\n"
	}
	return out
}

func firstNonEmptyIndent(lines []string) string {
	for _, l := range lines {
		if strings.TrimSpace(l) != "" {
			return leadingWS(l)
		}
	}
	return ""
}

func firstNonEmptyLine(s string) string {
	for _, l := range strings.Split(s, "\n") {
		if t := strings.TrimSpace(l); t != "" {
			if len(t) > 72 {
				return t[:72] + "..."
			}
			return t
		}
	}
	return ""
}

func leadingWS(s string) string {
	i := 0
	for i < len(s) && (s[i] == ' ' || s[i] == '\t') {
		i++
	}
	return s[:i]
}

func indentWidth(ws string) int {
	w := 0
	for i := 0; i < len(ws); i++ {
		if ws[i] == '\t' {
			w += 4
		} else {
			w++
		}
	}
	return w
}

func stripIndentCols(line string, cols int) string {
	cur := 0
	i := 0
	for i < len(line) && cur < cols {
		if line[i] == '\t' {
			cur += 4
			i++
		} else if line[i] == ' ' {
			cur++
			i++
		} else {
			break
		}
	}
	return line[i:]
}

func absInt(x int) int {
	if x < 0 {
		return -x
	}
	return x
}

func round4(v float64) float64 {
	return math.Round(v*10000) / 10000
}
