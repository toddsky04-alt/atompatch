package symbols

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"unicode"

	"github.com/toddsky04-alt/atompatch/internal/syntax"
)

// Symbol describes a top-level or member code declaration with exact line span and parameter arity.
type Symbol struct {
	Name      string `json:"name"`       // Qualified name (e.g. "Engine.Apply", "Pricing.calc", "Add")
	ShortName string `json:"short_name"` // Unqualified identifier (e.g. "Apply", "calc", "Add")
	Receiver  string `json:"receiver,omitempty"`
	Kind      string `json:"kind"` // func, method, type, class, interface
	Exported  bool   `json:"exported"`
	File      string `json:"file"`
	StartLine int    `json:"start_line"` // 1-indexed inclusive
	EndLine   int    `json:"end_line"`   // 1-indexed inclusive
	HasArity  bool   `json:"has_arity"`
	MinArgs   int    `json:"min_args"`
	MaxArgs   int    `json:"max_args"` // -1 if Variadic
	Variadic  bool   `json:"variadic"`
}

// PropagationError describes a cross-file caller/importer broken by a staged edit.
type PropagationError struct {
	Kind       string `json:"kind"` // DANGLING_REFERENCE or ARITY_MISMATCH
	Symbol     string `json:"symbol"`
	DefinedIn  string `json:"defined_in"`
	CallerFile string `json:"caller_file"`
	CallerLine int    `json:"caller_line"`
	Detail     string `json:"detail"`
	Snippet    string `json:"snippet,omitempty"`
}

func (e PropagationError) String() string {
	return fmt.Sprintf("%s:%d: [%s] %s — %s", e.CallerFile, e.CallerLine, e.Kind, e.Symbol, e.Detail)
}

// Extract returns all structural symbols with exact spans and arities from a file.
func Extract(path, content string) []Symbol {
	lang := syntax.DetectLanguage(path)
	switch lang {
	case "go":
		return extractGo(path, content)
	case "python":
		return extractPython(path, content)
	case "typescript", "javascript":
		return extractTSJS(path, content)
	case "rust":
		return extractRust(path, content)
	default:
		return nil
	}
}

// FindSymbol looks up a symbol by qualified name (e.g., "Engine.Apply") or unique short name ("Apply").
func FindSymbol(syms []Symbol, target string) (Symbol, bool, []Symbol) {
	target = strings.TrimSpace(target)
	var exact []Symbol
	for _, s := range syms {
		if s.Name == target {
			exact = append(exact, s)
		}
	}
	if len(exact) == 1 {
		return exact[0], true, exact
	}
	if len(exact) > 1 {
		return Symbol{}, false, exact
	}

	var byShort []Symbol
	for _, s := range syms {
		if s.ShortName == target {
			byShort = append(byShort, s)
		}
	}
	if len(byShort) == 1 {
		return byShort[0], true, byShort
	}
	return Symbol{}, false, byShort
}

func extractGo(path, content string) []Symbol {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, path, content, parser.ParseComments)
	if err != nil {
		return nil
	}
	var out []Symbol
	for _, decl := range f.Decls {
		switch d := decl.(type) {
		case *ast.FuncDecl:
			name := d.Name.Name
			recv := ""
			kind := "func"
			if d.Recv != nil && len(d.Recv.List) > 0 {
				recv = goExprTypeName(d.Recv.List[0].Type)
				kind = "method"
			}
			qual := name
			if recv != "" {
				qual = recv + "." + name
			}
			minA, maxA, variadic := goFuncArity(d.Type.Params)
			start := fset.Position(d.Pos()).Line
			if d.Doc != nil {
				docLine := fset.Position(d.Doc.Pos()).Line
				if docLine < start {
					start = docLine
				}
			}
			end := fset.Position(d.End()).Line
			out = append(out, Symbol{
				Name:      qual,
				ShortName: name,
				Receiver:  recv,
				Kind:      kind,
				Exported:  isUpperStart(name),
				File:      path,
				StartLine: start,
				EndLine:   end,
				HasArity:  true,
				MinArgs:   minA,
				MaxArgs:   maxA,
				Variadic:  variadic,
			})
		case *ast.GenDecl:
			if d.Tok != token.TYPE {
				continue
			}
			for _, spec := range d.Specs {
				ts, ok := spec.(*ast.TypeSpec)
				if !ok {
					continue
				}
				name := ts.Name.Name
				kind := "type"
				if _, isIface := ts.Type.(*ast.InterfaceType); isIface {
					kind = "interface"
				}
				start := fset.Position(d.Pos()).Line
				if len(d.Specs) > 1 {
					start = fset.Position(ts.Pos()).Line
				}
				end := fset.Position(ts.End()).Line
				out = append(out, Symbol{
					Name:      name,
					ShortName: name,
					Kind:      kind,
					Exported:  isUpperStart(name),
					File:      path,
					StartLine: start,
					EndLine:   end,
				})
			}
		}
	}
	return out
}

func goExprTypeName(e ast.Expr) string {
	switch t := e.(type) {
	case *ast.Ident:
		return t.Name
	case *ast.StarExpr:
		return goExprTypeName(t.X)
	case *ast.IndexExpr:
		return goExprTypeName(t.X)
	case *ast.IndexListExpr:
		return goExprTypeName(t.X)
	default:
		return ""
	}
}

func goFuncArity(params *ast.FieldList) (minArgs, maxArgs int, variadic bool) {
	if params == nil {
		return 0, 0, false
	}
	for _, field := range params.List {
		count := len(field.Names)
		if count == 0 {
			count = 1
		}
		if _, isEll := field.Type.(*ast.Ellipsis); isEll {
			variadic = true
			continue
		}
		minArgs += count
		maxArgs += count
	}
	if variadic {
		maxArgs = -1
	}
	return minArgs, maxArgs, variadic
}

var (
	pyClassRe = regexp.MustCompile(`^([ \t]*)class\s+([A-Za-z_][A-Za-z0-9_]*)\b`)
	pyDefRe   = regexp.MustCompile(`^([ \t]*)(?:async\s+)?def\s+([A-Za-z_][A-Za-z0-9_]*)\s*\(`)
)

func extractPython(path, content string) []Symbol {
	lines := strings.Split(content, "\n")
	var out []Symbol
	type classFrame struct {
		name   string
		indent int
	}
	var classes []classFrame

	for i := 0; i < len(lines); i++ {
		raw := lines[i]
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		ind := indentCols(raw)
		for len(classes) > 0 && ind <= classes[len(classes)-1].indent {
			classes = classes[:len(classes)-1]
		}

		if m := pyClassRe.FindStringSubmatch(raw); m != nil {
			name := m[2]
			end := findPythonBlockEnd(lines, i, ind)
			out = append(out, Symbol{
				Name:      name,
				ShortName: name,
				Kind:      "class",
				Exported:  !strings.HasPrefix(name, "_"),
				File:      path,
				StartLine: i + 1,
				EndLine:   end,
			})
			classes = append(classes, classFrame{name: name, indent: ind})
			continue
		}

		if m := pyDefRe.FindStringSubmatch(raw); m != nil {
			name := m[2]
			end := findPythonBlockEnd(lines, i, ind)
			paramStr := extractParenGroup(lines, i, strings.IndexByte(raw, '('))
			isMethod := len(classes) > 0
			qual := name
			recv := ""
			kind := "func"
			if isMethod {
				recv = classes[len(classes)-1].name
				qual = recv + "." + name
				kind = "method"
			}
			minA, maxA, variadic := parsePythonParams(paramStr, isMethod)
			out = append(out, Symbol{
				Name:      qual,
				ShortName: name,
				Receiver:  recv,
				Kind:      kind,
				Exported:  !strings.HasPrefix(name, "_"),
				File:      path,
				StartLine: i + 1,
				EndLine:   end,
				HasArity:  true,
				MinArgs:   minA,
				MaxArgs:   maxA,
				Variadic:  variadic,
			})
		}
	}
	return out
}

func findPythonBlockEnd(lines []string, headerIdx, headerIndent int) int {
	end := headerIdx + 1
	// Advance past multi-line header if needed
	j := headerIdx + 1
	for j < len(lines) {
		t := strings.TrimSpace(lines[j])
		if t == "" || strings.HasPrefix(t, "#") {
			j++
			continue
		}
		if indentCols(lines[j]) <= headerIndent {
			break
		}
		end = j + 1
		j++
	}
	return end
}

func parsePythonParams(paramStr string, isMethod bool) (int, int, bool) {
	parts := splitTopLevelCSV(paramStr)
	minA, maxA := 0, 0
	variadic := false
	for idx, raw := range parts {
		p := strings.TrimSpace(raw)
		if p == "" || p == "/" || p == "*" {
			continue
		}
		if isMethod && idx == 0 {
			namePart := strings.TrimSpace(strings.Split(strings.Split(p, ":")[0], "=")[0])
			if namePart == "self" || namePart == "cls" {
				continue
			}
		}
		if strings.HasPrefix(p, "*") {
			variadic = true
			continue
		}
		if containsTopLevelEq(p) {
			maxA++
		} else {
			minA++
			maxA++
		}
	}
	if variadic {
		maxA = -1
	}
	return minA, maxA, variadic
}

var (
	tsFuncRe  = regexp.MustCompile(`^([ \t]*)(export\s+)?(?:default\s+)?(?:async\s+)?function\s+([A-Za-z_$][A-Za-z0-9_$]*)\s*(?:<[^>]*>)?\s*\(`)
	tsArrowRe = regexp.MustCompile(`^([ \t]*)(export\s+)?const\s+([A-Za-z_$][A-Za-z0-9_$]*)\s*(?::[^=]+)?=\s*(?:async\s+)?\(`)
	tsClassRe = regexp.MustCompile(`^([ \t]*)(export\s+)?(?:abstract\s+)?(class|interface)\s+([A-Za-z_$][A-Za-z0-9_$]*)\b`)
)

func extractTSJS(path, content string) []Symbol {
	lines := strings.Split(content, "\n")
	var out []Symbol
	for i := 0; i < len(lines); i++ {
		raw := lines[i]
		if m := tsClassRe.FindStringSubmatch(raw); m != nil {
			name := m[4]
			end := findBraceBlockEnd(lines, i)
			out = append(out, Symbol{
				Name:      name,
				ShortName: name,
				Kind:      m[3],
				Exported:  strings.TrimSpace(m[2]) != "" || !strings.HasPrefix(name, "_"),
				File:      path,
				StartLine: i + 1,
				EndLine:   end,
			})
			continue
		}
		if m := tsFuncRe.FindStringSubmatch(raw); m != nil {
			name := m[3]
			end := findBraceBlockEnd(lines, i)
			pIdx := strings.IndexByte(raw, '(')
			pStr := extractParenGroup(lines, i, pIdx)
			minA, maxA, variadic := parseTSParams(pStr)
			out = append(out, Symbol{
				Name:      name,
				ShortName: name,
				Kind:      "func",
				Exported:  strings.TrimSpace(m[2]) != "" || !strings.HasPrefix(name, "_"),
				File:      path,
				StartLine: i + 1,
				EndLine:   end,
				HasArity:  true,
				MinArgs:   minA,
				MaxArgs:   maxA,
				Variadic:  variadic,
			})
			continue
		}
		if m := tsArrowRe.FindStringSubmatch(raw); m != nil {
			name := m[3]
			eqIdx := strings.IndexByte(raw, '=')
			pRel := strings.IndexByte(raw[eqIdx:], '(')
			if pRel < 0 {
				continue
			}
			pStr := extractParenGroup(lines, i, eqIdx+pRel)
			end := findBraceBlockEnd(lines, i)
			minA, maxA, variadic := parseTSParams(pStr)
			out = append(out, Symbol{
				Name:      name,
				ShortName: name,
				Kind:      "func",
				Exported:  strings.TrimSpace(m[2]) != "" || !strings.HasPrefix(name, "_"),
				File:      path,
				StartLine: i + 1,
				EndLine:   end,
				HasArity:  true,
				MinArgs:   minA,
				MaxArgs:   maxA,
				Variadic:  variadic,
			})
		}
	}
	return out
}

func parseTSParams(paramStr string) (int, int, bool) {
	parts := splitTopLevelCSV(paramStr)
	minA, maxA := 0, 0
	variadic := false
	for _, raw := range parts {
		p := strings.TrimSpace(raw)
		if p == "" {
			continue
		}
		if strings.HasPrefix(p, "...") {
			variadic = true
			continue
		}
		namePart := strings.TrimSpace(strings.Split(p, ":")[0])
		if strings.HasSuffix(namePart, "?") || containsTopLevelEq(p) {
			maxA++
		} else {
			minA++
			maxA++
		}
	}
	if variadic {
		maxA = -1
	}
	return minA, maxA, variadic
}

var (
	rsFnRe     = regexp.MustCompile(`^([ \t]*)(pub(?:\([^)]*\))?\s+)?(?:async\s+)?(?:unsafe\s+)?fn\s+([A-Za-z_][A-Za-z0-9_]*)\s*(?:<[^>]*>)?\s*\(`)
	rsStructRe = regexp.MustCompile(`^([ \t]*)(pub(?:\([^)]*\))?\s+)?(struct|enum|trait)\s+([A-Za-z_][A-Za-z0-9_]*)\b`)
)

func extractRust(path, content string) []Symbol {
	lines := strings.Split(content, "\n")
	var out []Symbol
	for i := 0; i < len(lines); i++ {
		raw := lines[i]
		if m := rsStructRe.FindStringSubmatch(raw); m != nil {
			name := m[4]
			end := findBraceBlockEnd(lines, i)
			out = append(out, Symbol{
				Name:      name,
				ShortName: name,
				Kind:      "type",
				Exported:  strings.TrimSpace(m[2]) != "",
				File:      path,
				StartLine: i + 1,
				EndLine:   end,
			})
			continue
		}
		if m := rsFnRe.FindStringSubmatch(raw); m != nil {
			name := m[3]
			end := findBraceBlockEnd(lines, i)
			pIdx := strings.IndexByte(raw, '(')
			pStr := extractParenGroup(lines, i, pIdx)
			minA, maxA := parseRustParams(pStr)
			out = append(out, Symbol{
				Name:      name,
				ShortName: name,
				Kind:      "func",
				Exported:  strings.TrimSpace(m[2]) != "",
				File:      path,
				StartLine: i + 1,
				EndLine:   end,
				HasArity:  true,
				MinArgs:   minA,
				MaxArgs:   maxA,
			})
		}
	}
	return out
}

func parseRustParams(paramStr string) (int, int) {
	parts := splitTopLevelCSV(paramStr)
	count := 0
	for _, raw := range parts {
		p := strings.TrimSpace(raw)
		if p == "" || p == "self" || p == "&self" || p == "&mut self" || p == "mut self" {
			continue
		}
		count++
	}
	return count, count
}

// CheckPropagation verifies that staged symbol deletions, renames, or parameter-arity changes
// do not leave broken dangling references or incompatible call sites in untouched workspace files.
func CheckPropagation(rootDir string, beforeFiles, afterFiles map[string]string) []PropagationError {
	type changedSym struct {
		before Symbol
		after  *Symbol // nil if deleted/renamed
		lang   string
		pkg    string // Go package name if applicable
	}

	// Build complete post-edit symbol presence index so moving a symbol across staged files is allowed.
	allAfterNames := map[string]bool{}
	for path, content := range afterFiles {
		for _, s := range Extract(path, content) {
			allAfterNames[s.ShortName] = true
			allAfterNames[s.Name] = true
		}
	}

	var changes []changedSym
	touchedLangs := map[string]bool{}

	// Deterministic file order
	paths := make([]string, 0, len(beforeFiles))
	for p := range beforeFiles {
		paths = append(paths, p)
	}
	sort.Strings(paths)

	for _, relPath := range paths {
		lang := syntax.DetectLanguage(relPath)
		if lang != "go" && lang != "python" && lang != "typescript" && lang != "javascript" && lang != "rust" {
			continue
		}
		beforeSyms := Extract(relPath, beforeFiles[relPath])
		afterContent := afterFiles[relPath]
		afterSyms := Extract(relPath, afterContent)

		afterByKey := map[string]Symbol{}
		afterByShort := map[string][]Symbol{}
		for _, s := range afterSyms {
			afterByKey[s.Name] = s
			afterByShort[s.ShortName] = append(afterByShort[s.ShortName], s)
		}

		goPkg := ""
		if lang == "go" {
			goPkg = extractGoPackageName(beforeFiles[relPath])
		}

		for _, bs := range beforeSyms {
			// Skip internal/unexported single-letter or test functions
			if len(bs.ShortName) <= 1 || strings.HasPrefix(bs.ShortName, "Test") || strings.HasPrefix(bs.ShortName, "test_") {
				continue
			}
			as, existsExact := afterByKey[bs.Name]
			if !existsExact {
				// Check if short name moved to another staged file (clean refactor)
				if allAfterNames[bs.ShortName] {
					// If signature arity changed in-place with renamed receiver, check below if unique
					if cands := afterByShort[bs.ShortName]; len(cands) == 1 && bs.HasArity && cands[0].HasArity {
						c := cands[0]
						if arityIncompatible(bs, c) {
							changes = append(changes, changedSym{before: bs, after: &c, lang: lang, pkg: goPkg})
							touchedLangs[lang] = true
						}
					}
					continue
				}
				// Symbol was deleted or renamed!
				// For Go, check exported symbols across repo AND unexported symbols in same package directory.
				changes = append(changes, changedSym{before: bs, after: nil, lang: lang, pkg: goPkg})
				touchedLangs[lang] = true
				continue
			}
			if bs.HasArity && as.HasArity && arityIncompatible(bs, as) {
				asCopy := as
				changes = append(changes, changedSym{before: bs, after: &asCopy, lang: lang, pkg: goPkg})
				touchedLangs[lang] = true
			}
		}
	}

	if len(changes) == 0 {
		return nil
	}

	// Collect all workspace files matching touched ecosystems
	workspaceFiles := collectWorkspaceFiles(rootDir, touchedLangs, afterFiles)

	var errs []PropagationError
	for _, wf := range workspaceFiles {
		lang := syntax.DetectLanguage(wf.relPath)
		for _, ch := range changes {
			if !sameEcosystem(lang, ch.lang) {
				continue
			}
			// Do not check a file against itself if it's the defining file and wasn't broken externally
			// Wait: what if a deleted/changed symbol is still called in the SAME file? Catching same-file stale callers is also helpful,
			// EXCEPT skip declaration line itself! Even better: check BOTH peer files and same file (excluding declaration line).
			if lang == "go" {
				samePkg := filepath.Dir(wf.relPath) == filepath.Dir(ch.before.File)
				if !ch.before.Exported && !samePkg {
					continue
				}
				errs = append(errs, checkGoFileReferences(wf.relPath, wf.content, ch.before, ch.after, samePkg, ch.pkg)...)
			} else {
				// Non-Go languages: skip checking deleted symbol inside the defining file's own declaration
				errs = append(errs, checkTextFileReferences(wf.relPath, wf.content, ch.before, ch.after)...)
			}
		}
	}

	// Deterministic sort and dedup
	sort.Slice(errs, func(i, j int) bool {
		if errs[i].CallerFile != errs[j].CallerFile {
			return errs[i].CallerFile < errs[j].CallerFile
		}
		if errs[i].CallerLine != errs[j].CallerLine {
			return errs[i].CallerLine < errs[j].CallerLine
		}
		return errs[i].Symbol < errs[j].Symbol
	})
	return dedupPropagationErrors(errs)
}

func arityIncompatible(before, after Symbol) bool {
	if before.MinArgs != after.MinArgs || before.MaxArgs != after.MaxArgs || before.Variadic != after.Variadic {
		// Tightened bounds or shifted arity
		if after.MinArgs > before.MinArgs {
			return true
		}
		if !after.Variadic && (before.Variadic || after.MaxArgs < before.MaxArgs) {
			return true
		}
	}
	return false
}

func sameEcosystem(a, b string) bool {
	if a == b {
		return true
	}
	return (a == "typescript" || a == "javascript") && (b == "typescript" || b == "javascript")
}

type wsFile struct {
	relPath string
	content string
}

func collectWorkspaceFiles(rootDir string, langs map[string]bool, shadow map[string]string) []wsFile {
	seen := map[string]bool{}
	var out []wsFile

	// Add all shadow files first
	for rel, body := range shadow {
		norm := filepath.ToSlash(filepath.Clean(rel))
		seen[norm] = true
		if langs[syntax.DetectLanguage(norm)] || (langs["typescript"] && syntax.DetectLanguage(norm) == "javascript") || (langs["javascript"] && syntax.DetectLanguage(norm) == "typescript") {
			out = append(out, wsFile{relPath: norm, content: body})
		}
	}

	if rootDir == "" {
		return out
	}

	const maxFiles = 2000
	count := 0
	_ = filepath.WalkDir(rootDir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			name := d.Name()
			if name == ".git" || name == "node_modules" || name == "vendor" || name == "target" || name == "__pycache__" || name == ".venv" || name == "dist" || name == "build" {
				return filepath.SkipDir
			}
			return nil
		}
		if count >= maxFiles {
			return filepath.SkipAll
		}
		rel, err := filepath.Rel(rootDir, path)
		if err != nil {
			return nil
		}
		norm := filepath.ToSlash(filepath.Clean(rel))
		if seen[norm] {
			return nil
		}
		lang := syntax.DetectLanguage(norm)
		if !langs[lang] && !(langs["typescript"] && lang == "javascript") && !(langs["javascript"] && lang == "typescript") {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil || len(data) > 512*1024 {
			return nil
		}
		seen[norm] = true
		count++
		out = append(out, wsFile{relPath: norm, content: string(data)})
		return nil
	})
	return out
}

func extractGoPackageName(content string) string {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "f.go", content, parser.PackageClauseOnly)
	if err != nil || f == nil {
		return ""
	}
	return f.Name.Name
}

func checkGoFileReferences(file, content string, before Symbol, after *Symbol, samePkg bool, defPkg string) []PropagationError {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, file, content, 0)
	if err != nil {
		return nil
	}
	lines := strings.Split(content, "\n")
	var errs []PropagationError

	// Check if this Go file imports the defining package (when in a different package)
	importsPkg := samePkg
	if !samePkg && defPkg != "" {
		for _, imp := range f.Imports {
			p := strings.Trim(imp.Path.Value, `"`)
			if strings.HasSuffix(p, "/"+defPkg) || p == defPkg {
				importsPkg = true
				break
			}
		}
		// For method calls on exported types, caller may receive the type transitively without direct import.
		if before.Kind == "method" {
			importsPkg = true
		}
	}
	if !importsPkg {
		return nil
	}

	target := before.ShortName

	ast.Inspect(f, func(n ast.Node) bool {
		if n == nil {
			return false
		}
		// Skip the declaration of the symbol itself in the defining file
		if fd, ok := n.(*ast.FuncDecl); ok && file == filepath.ToSlash(filepath.Clean(before.File)) && fd.Name.Name == target {
			return false
		}

		if after == nil {
			// Deleted/renamed symbol check
			switch node := n.(type) {
			case *ast.CallExpr:
				matched := false
				switch fn := node.Fun.(type) {
				case *ast.Ident:
					if samePkg && before.Kind != "method" && fn.Name == target {
						matched = true
					}
				case *ast.SelectorExpr:
					if fn.Sel.Name == target {
						if before.Kind == "method" {
							matched = true
						} else if id, ok := fn.X.(*ast.Ident); ok && id.Name == defPkg {
							matched = true
						}
					}
				}
				if matched {
					ln := fset.Position(node.Pos()).Line
					errs = append(errs, PropagationError{
						Kind:       "DANGLING_REFERENCE",
						Symbol:     before.Name,
						DefinedIn:  before.File,
						CallerFile: file,
						CallerLine: ln,
						Detail:     fmt.Sprintf("symbol '%s' was removed/renamed in %s but is still called here", before.Name, before.File),
						Snippet:    safeLine(lines, ln),
					})
					return false
				}
			case *ast.Ident:
				if before.Kind == "type" || before.Kind == "interface" {
					if samePkg && node.Name == target {
						ln := fset.Position(node.Pos()).Line
						errs = append(errs, PropagationError{
							Kind:       "DANGLING_REFERENCE",
							Symbol:     before.Name,
							DefinedIn:  before.File,
							CallerFile: file,
							CallerLine: ln,
							Detail:     fmt.Sprintf("type '%s' was removed/renamed in %s but is still referenced here", before.Name, before.File),
							Snippet:    safeLine(lines, ln),
						})
					}
				}
			case *ast.SelectorExpr:
				if (before.Kind == "type" || before.Kind == "interface") && node.Sel.Name == target {
					if id, ok := node.X.(*ast.Ident); ok && id.Name == defPkg {
						ln := fset.Position(node.Pos()).Line
						errs = append(errs, PropagationError{
							Kind:       "DANGLING_REFERENCE",
							Symbol:     before.Name,
							DefinedIn:  before.File,
							CallerFile: file,
							CallerLine: ln,
							Detail:     fmt.Sprintf("type '%s' was removed/renamed in %s but is still referenced here", before.Name, before.File),
							Snippet:    safeLine(lines, ln),
						})
					}
				}
			}
			return true
		}

		// Arity mismatch check on CallExpr
		call, ok := n.(*ast.CallExpr)
		if !ok || call.Ellipsis.IsValid() {
			return true
		}
		matched := false
		switch fn := call.Fun.(type) {
		case *ast.Ident:
			if samePkg && before.Kind != "method" && fn.Name == target {
				matched = true
			}
		case *ast.SelectorExpr:
			if fn.Sel.Name == target {
				if before.Kind == "method" {
					matched = true
				} else if id, ok := fn.X.(*ast.Ident); ok && id.Name == defPkg {
					matched = true
				}
			}
		}
		if matched {
			got := len(call.Args)
			if got < after.MinArgs || (!after.Variadic && got > after.MaxArgs) {
				ln := fset.Position(call.Pos()).Line
				errs = append(errs, PropagationError{
					Kind:       "ARITY_MISMATCH",
					Symbol:     after.Name,
					DefinedIn:  after.File,
					CallerFile: file,
					CallerLine: ln,
					Detail:     fmt.Sprintf("call passes %d arg(s), but updated signature in %s expects %s", got, after.File, formatArity(*after)),
					Snippet:    safeLine(lines, ln),
				})
			}
		}
		return true
	})
	return errs
}

func checkTextFileReferences(file, content string, before Symbol, after *Symbol) []PropagationError {
	lang := syntax.DetectLanguage(file)
	stripped := stripCommentsAndStringsPreservingLines(content, lang)
	rawLines := strings.Split(content, "\n")
	cleanLines := strings.Split(stripped, "\n")
	target := before.ShortName
	reIdent := regexp.MustCompile(`\b` + regexp.QuoteMeta(target) + `\b`)

	var errs []PropagationError
	isSameFile := filepath.ToSlash(filepath.Clean(file)) == filepath.ToSlash(filepath.Clean(before.File))

	for idx, line := range cleanLines {
		ln := idx + 1
		if !reIdent.MatchString(line) {
			continue
		}
		// Skip declaration line itself in the defining file
		if isSameFile && after != nil && ln >= after.StartLine && ln <= after.StartLine+1 {
			continue
		}
		trim := strings.TrimSpace(line)
		if strings.HasPrefix(trim, "def "+target) || strings.HasPrefix(trim, "async def "+target) ||
			strings.HasPrefix(trim, "function "+target) || strings.HasPrefix(trim, "export function "+target) ||
			strings.HasPrefix(trim, "export async function "+target) || strings.HasPrefix(trim, "fn "+target) ||
			strings.HasPrefix(trim, "pub fn "+target) || strings.HasPrefix(trim, "class "+target) ||
			strings.HasPrefix(trim, "export class "+target) || strings.HasPrefix(trim, "export interface "+target) {
			continue
		}

		locs := reIdent.FindAllStringIndex(line, -1)
		for _, loc := range locs {
			endIdx := loc[1]
			// Check if followed by '(' -> call site
			rest := strings.TrimLeft(line[endIdx:], " \t")
			isCall := strings.HasPrefix(rest, "(")

			if after == nil {
				// Deleted/renamed symbol: flag imports, calls, and direct references in peer files
				if isSameFile && !isCall {
					continue
				}
				errs = append(errs, PropagationError{
					Kind:       "DANGLING_REFERENCE",
					Symbol:     before.Name,
					DefinedIn:  before.File,
					CallerFile: file,
					CallerLine: ln,
					Detail:     fmt.Sprintf("symbol '%s' was removed/renamed in %s but is still referenced here", before.Name, before.File),
					Snippet:    safeLine(rawLines, ln),
				})
				break
			}

			// Arity mismatch check on call sites
			if isCall {
				openPos := strings.IndexByte(line[endIdx:], '(')
				if openPos < 0 {
					continue
				}
				argStr := extractParenGroup(cleanLines, idx, endIdx+openPos)
				argc, hasSpread := countCallArgs(argStr)
				if hasSpread {
					continue
				}
				if argc < after.MinArgs || (!after.Variadic && argc > after.MaxArgs) {
					errs = append(errs, PropagationError{
						Kind:       "ARITY_MISMATCH",
						Symbol:     after.Name,
						DefinedIn:  after.File,
						CallerFile: file,
						CallerLine: ln,
						Detail:     fmt.Sprintf("call passes %d arg(s), but updated signature in %s expects %s", argc, after.File, formatArity(*after)),
						Snippet:    safeLine(rawLines, ln),
					})
					break
				}
			}
		}
	}
	return errs
}

// stripCommentsAndStringsPreservingLines blanks out comments and string literal interiors
// with spaces while preserving every newline so 1-indexed line numbers match exactly.
func stripCommentsAndStringsPreservingLines(src, lang string) string {
	var b strings.Builder
	b.Grow(len(src))
	n := len(src)
	isPy := lang == "python"
	i := 0
	for i < n {
		c := src[i]
		if isPy && c == '#' {
			for i < n && src[i] != '\n' {
				b.WriteByte(' ')
				i++
			}
			continue
		}
		if !isPy && c == '/' && i+1 < n && src[i+1] == '/' {
			for i < n && src[i] != '\n' {
				b.WriteByte(' ')
				i++
			}
			continue
		}
		if !isPy && c == '/' && i+1 < n && src[i+1] == '*' {
			b.WriteString("  ")
			i += 2
			for i < n {
				if src[i] == '*' && i+1 < n && src[i+1] == '/' {
					b.WriteString("  ")
					i += 2
					break
				}
				if src[i] == '\n' {
					b.WriteByte('\n')
				} else {
					b.WriteByte(' ')
				}
				i++
			}
			continue
		}
		if c == '"' || c == '\'' || (!isPy && c == '`') {
			q := c
			triple := isPy && i+2 < n && src[i+1] == q && src[i+2] == q
			b.WriteByte(q)
			i++
			if triple {
				b.WriteByte(' ')
				b.WriteByte(' ')
				i += 2
			}
			for i < n {
				if src[i] == '\\' && i+1 < n {
					if src[i+1] == '\n' {
						b.WriteString(" \n")
					} else {
						b.WriteString("  ")
					}
					i += 2
					continue
				}
				if triple {
					if src[i] == q && i+2 < n && src[i+1] == q && src[i+2] == q {
						b.WriteString("  ")
						b.WriteByte(q)
						i += 3
						break
					}
				} else if src[i] == q {
					b.WriteByte(q)
					i++
					break
				}
				if src[i] == '\n' {
					b.WriteByte('\n')
				} else {
					b.WriteByte(' ')
				}
				i++
			}
			continue
		}
		b.WriteByte(c)
		i++
	}
	return b.String()
}

func countCallArgs(argStr string) (int, bool) {
	trimmed := strings.TrimSpace(argStr)
	if trimmed == "" {
		return 0, false
	}
	parts := splitTopLevelCSV(trimmed)
	count := 0
	for _, raw := range parts {
		p := strings.TrimSpace(raw)
		if p == "" {
			continue
		}
		if strings.HasPrefix(p, "*") || strings.HasPrefix(p, "...") {
			return count, true
		}
		count++
	}
	return count, false
}

func formatArity(s Symbol) string {
	if s.Variadic {
		return fmt.Sprintf("at least %d arg(s)", s.MinArgs)
	}
	if s.MinArgs == s.MaxArgs {
		return fmt.Sprintf("%d arg(s)", s.MinArgs)
	}
	return fmt.Sprintf("%d..%d arg(s)", s.MinArgs, s.MaxArgs)
}

func safeLine(lines []string, ln int) string {
	if ln < 1 || ln > len(lines) {
		return ""
	}
	return strings.TrimSpace(lines[ln-1])
}

func dedupPropagationErrors(errs []PropagationError) []PropagationError {
	if len(errs) <= 1 {
		return errs
	}
	out := make([]PropagationError, 0, len(errs))
	for _, e := range errs {
		if len(out) > 0 {
			last := out[len(out)-1]
			if last.CallerFile == e.CallerFile && last.CallerLine == e.CallerLine && last.Symbol == e.Symbol && last.Kind == e.Kind {
				continue
			}
		}
		out = append(out, e)
	}
	return out
}

func extractParenGroup(lines []string, startIdx, openCol int) string {
	if openCol < 0 || startIdx >= len(lines) {
		return ""
	}
	var b strings.Builder
	depth := 0
	for i := startIdx; i < len(lines) && i < startIdx+20; i++ {
		line := lines[i]
		c := 0
		if i == startIdx {
			c = openCol
		}
		for ; c < len(line); c++ {
			ch := line[c]
			if ch == '(' {
				depth++
				if depth == 1 {
					continue
				}
			} else if ch == ')' {
				depth--
				if depth == 0 {
					return b.String()
				}
			}
			if depth >= 1 {
				b.WriteByte(ch)
			}
		}
		b.WriteByte(' ')
	}
	return b.String()
}

func splitTopLevelCSV(s string) []string {
	var out []string
	depth := 0
	start := 0
	var quote byte
	for i := 0; i < len(s); i++ {
		c := s[i]
		if quote != 0 {
			if c == '\\' && i+1 < len(s) {
				i++
				continue
			}
			if c == quote {
				quote = 0
			}
			continue
		}
		if c == '"' || c == '\'' || c == '`' {
			quote = c
			continue
		}
		switch c {
		case '(', '[', '{', '<':
			depth++
		case ')', ']', '}', '>':
			if depth > 0 {
				depth--
			}
		case ',':
			if depth == 0 {
				out = append(out, s[start:i])
				start = i + 1
			}
		}
	}
	out = append(out, s[start:])
	return out
}

func containsTopLevelEq(s string) bool {
	depth := 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '(', '[', '{', '<':
			depth++
		case ')', ']', '}', '>':
			if depth > 0 {
				depth--
			}
		case '=':
			if depth == 0 {
				return true
			}
		}
	}
	return false
}

func findBraceBlockEnd(lines []string, startIdx int) int {
	depth := 0
	seenOpen := false
	for i := startIdx; i < len(lines); i++ {
		for j := 0; j < len(lines[i]); j++ {
			switch lines[i][j] {
			case '{':
				depth++
				seenOpen = true
			case '}':
				depth--
				if seenOpen && depth == 0 {
					return i + 1
				}
			}
		}
		if !seenOpen && strings.HasSuffix(strings.TrimSpace(lines[i]), ";") {
			return i + 1
		}
	}
	return startIdx + 1
}

func indentCols(line string) int {
	w := 0
	for i := 0; i < len(line); i++ {
		if line[i] == ' ' {
			w++
		} else if line[i] == '\t' {
			w += 4
		} else {
			break
		}
	}
	return w
}

func isUpperStart(s string) bool {
	for _, r := range s {
		return unicode.IsUpper(r)
	}
	return false
}
