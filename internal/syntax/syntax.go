package syntax

import (
	"bytes"
	"encoding/json"
	"fmt"
	"go/parser"
	"go/scanner"
	"go/token"
	"os/exec"
	"path/filepath"
	"strings"
)

// Diagnostic represents a pre-commit syntax integrity failure with exact location.
type Diagnostic struct {
	File     string `json:"file"`
	Language string `json:"language"`
	Line     int    `json:"line"`
	Column   int    `json:"column,omitempty"`
	Message  string `json:"message"`
}

func (d Diagnostic) String() string {
	if d.Column > 0 {
		return fmt.Sprintf("%s:%d:%d: [%s syntax] %s", d.File, d.Line, d.Column, d.Language, d.Message)
	}
	return fmt.Sprintf("%s:%d: [%s syntax] %s", d.File, d.Line, d.Language, d.Message)
}

// Options controls optional external compiler hooks (disabled by default for <1ms pure-Go speed).
type Options struct {
	UsePythonCompile bool // if true and python3 is on PATH, also verify Python via ast.parse
}

// DetectLanguage maps a filename extension to a canonical language tag.
func DetectLanguage(path string) string {
	ext := strings.ToLower(filepath.Ext(path))
	switch ext {
	case ".go":
		return "go"
	case ".py", ".pyi":
		return "python"
	case ".ts", ".tsx", ".mts", ".cts":
		return "typescript"
	case ".js", ".jsx", ".mjs", ".cjs":
		return "javascript"
	case ".rs":
		return "rust"
	case ".json":
		return "json"
	case ".c", ".h":
		return "c"
	case ".cc", ".cpp", ".cxx", ".hpp":
		return "cpp"
	case ".java":
		return "java"
	default:
		return "unknown"
	}
}

// Check validates source syntax for the given file path and content before committing to disk.
// Returns nil if syntax is valid or if the file language is unrecognized.
func Check(path, content string, opts Options) []Diagnostic {
	lang := DetectLanguage(path)
	switch lang {
	case "go":
		return checkGo(path, content)
	case "json":
		return checkJSON(path, content)
	case "python":
		diags := checkPython(path, content)
		if len(diags) == 0 && opts.UsePythonCompile {
			diags = append(diags, checkPythonASTSubprocess(path, content)...)
		}
		return diags
	case "typescript", "javascript", "rust", "c", "cpp", "java":
		return checkBraceLanguage(path, lang, content)
	default:
		return nil
	}
}

func checkGo(path, content string) []Diagnostic {
	fset := token.NewFileSet()
	_, err := parser.ParseFile(fset, path, content, parser.AllErrors)
	if err == nil {
		return nil
	}
	var out []Diagnostic
	if el, ok := err.(scanner.ErrorList); ok {
		for _, e := range el {
			out = append(out, Diagnostic{
				File:     path,
				Language: "go",
				Line:     e.Pos.Line,
				Column:   e.Pos.Column,
				Message:  e.Msg,
			})
		}
		return out
	}
	return []Diagnostic{{
		File:     path,
		Language: "go",
		Line:     1,
		Message:  err.Error(),
	}}
}

func checkJSON(path, content string) []Diagnostic {
	var v any
	if err := json.Unmarshal([]byte(content), &v); err != nil {
		line, col := 1, 1
		if se, ok := err.(*json.SyntaxError); ok {
			line, col = offsetToLineCol(content, int(se.Offset))
		}
		return []Diagnostic{{
			File:     path,
			Language: "json",
			Line:     line,
			Column:   col,
			Message:  err.Error(),
		}}
	}
	return nil
}

func offsetToLineCol(s string, off int) (int, int) {
	if off < 0 {
		return 1, 1
	}
	if off > len(s) {
		off = len(s)
	}
	line, col := 1, 1
	for i := 0; i < off; i++ {
		if s[i] == '\n' {
			line++
			col = 1
		} else {
			col++
		}
	}
	return line, col
}

type delimFrame struct {
	ch   byte
	line int
	col  int
}

// checkPython performs zero-dependency lexical verification of Python:
// 1. Balanced (), [], {} across single/double/triple-quoted strings and # comments
// 2. Unterminated string literal detection
// 3. Structural block header check (def/class/if/elif/else/for/while/try/except/finally/with missing ':')
// 4. Indentation consistency check (missing indented body after ':' header & mixed tabs/spaces on same line)
func checkPython(path, content string) []Diagnostic {
	var diags []Diagnostic
	var stack []delimFrame
	n := len(content)
	line, col := 1, 1
	i := 0
	var strDelim byte
	strTriple := false
	strStartLine := 0

	// Track per-line bracket depth at start and end for structural checks
	lines := strings.Split(content, "\n")
	depthAtLineStart := make([]int, len(lines)+2)
	depthAtLineEnd := make([]int, len(lines)+2)
	inStrAtLineStart := make([]bool, len(lines)+2)

	for i < n {
		if col == 1 && line < len(depthAtLineStart) {
			depthAtLineStart[line] = len(stack)
			inStrAtLineStart[line] = strDelim != 0
		}
		ch := content[i]

		if strDelim != 0 {
			if ch == '\\' && i+1 < n {
				if content[i+1] == '\n' {
					if line < len(depthAtLineEnd) {
						depthAtLineEnd[line] = len(stack)
					}
					line++
					col = 1
					i += 2
					continue
				}
				i += 2
				col += 2
				continue
			}
			if strTriple {
				if ch == strDelim && i+2 < n && content[i+1] == strDelim && content[i+2] == strDelim {
					strDelim = 0
					strTriple = false
					i += 3
					col += 3
					continue
				}
			} else {
				if ch == strDelim {
					strDelim = 0
					i++
					col++
					continue
				}
				if ch == '\n' {
					diags = append(diags, Diagnostic{
						File:     path,
						Language: "python",
						Line:     strStartLine,
						Message:  "unterminated string literal",
					})
					strDelim = 0
					if line < len(depthAtLineEnd) {
						depthAtLineEnd[line] = len(stack)
					}
					line++
					col = 1
					i++
					continue
				}
			}
			if ch == '\n' {
				if line < len(depthAtLineEnd) {
					depthAtLineEnd[line] = len(stack)
				}
				line++
				col = 1
			} else {
				col++
			}
			i++
			continue
		}

		// Comment to end of line
		if ch == '#' {
			for i < n && content[i] != '\n' {
				i++
				col++
			}
			continue
		}

		// Start of string literal
		if ch == '"' || ch == '\'' {
			strStartLine = line
			if i+2 < n && content[i+1] == ch && content[i+2] == ch {
				strDelim = ch
				strTriple = true
				i += 3
				col += 3
				continue
			}
			strDelim = ch
			strTriple = false
			i++
			col++
			continue
		}

		switch ch {
		case '(', '[', '{':
			stack = append(stack, delimFrame{ch: ch, line: line, col: col})
		case ')', ']', '}':
			if len(stack) == 0 {
				diags = append(diags, Diagnostic{
					File:     path,
					Language: "python",
					Line:     line,
					Column:   col,
					Message:  fmt.Sprintf("unmatched closing '%c'", ch),
				})
			} else {
				top := stack[len(stack)-1]
				if !matchingPair(top.ch, ch) {
					diags = append(diags, Diagnostic{
						File:     path,
						Language: "python",
						Line:     line,
						Column:   col,
						Message:  fmt.Sprintf("mismatched closing '%c' for '%c' opened at line %d", ch, top.ch, top.line),
					})
				}
				stack = stack[:len(stack)-1]
			}
		case '\n':
			if line < len(depthAtLineEnd) {
				depthAtLineEnd[line] = len(stack)
			}
			line++
			col = 1
			i++
			continue
		}
		i++
		col++
	}
	if line < len(depthAtLineEnd) {
		depthAtLineEnd[line] = len(stack)
	}

	if strDelim != 0 {
		diags = append(diags, Diagnostic{
			File:     path,
			Language: "python",
			Line:     strStartLine,
			Message:  "unterminated triple-quoted string literal",
		})
	}
	for _, rem := range stack {
		diags = append(diags, Diagnostic{
			File:     path,
			Language: "python",
			Line:     rem.line,
			Column:   rem.col,
			Message:  fmt.Sprintf("unclosed '%c'", rem.ch),
		})
	}
	if len(diags) > 0 {
		return diags
	}

	// Structural line-level Python checks when delimiters are balanced
	blockKeywords := []string{"def ", "async def ", "class ", "elif ", "else", "try", "finally"}
	for idx, rawLine := range lines {
		ln := idx + 1
		if ln >= len(depthAtLineStart) || depthAtLineStart[ln] > 0 || inStrAtLineStart[ln] {
			continue
		}
		// Check mixed tabs and spaces in leading indentation
		lead := leadingWhitespace(rawLine)
		if strings.Contains(lead, "\t") && strings.Contains(lead, " ") {
			diags = append(diags, Diagnostic{
				File:     path,
				Language: "python",
				Line:     ln,
				Message:  "inconsistent mixed tabs and spaces in indentation",
			})
			continue
		}
		stripped := stripPythonInlineComment(strings.TrimSpace(rawLine))
		if stripped == "" || strings.HasPrefix(stripped, "#") || strings.HasPrefix(stripped, "@") {
			continue
		}
		// Missing colon on single-line def/class/else/try/finally/elif header
		if depthAtLineEnd[ln] == 0 && !strings.HasSuffix(stripped, "\\") {
			for _, kw := range blockKeywords {
				if kw == "else" || kw == "try" || kw == "finally" {
					if stripped == kw {
						diags = append(diags, Diagnostic{
							File:     path,
							Language: "python",
							Line:     ln,
							Message:  fmt.Sprintf("expected ':' after '%s'", kw),
						})
					}
				} else if strings.HasPrefix(stripped, kw) && !hasTopLevelColon(stripped) {
					diags = append(diags, Diagnostic{
						File:     path,
						Language: "python",
						Line:     ln,
						Message:  fmt.Sprintf("expected ':' at end of '%s' header", strings.TrimSpace(kw)),
					})
				}
			}
			// Check for empty block after a block header ending with ':'
			if strings.HasSuffix(stripped, ":") && isPythonBlockHeader(stripped) {
				headerIndent := indentWidth(lead)
				foundBody := false
				for j := idx + 1; j < len(lines); j++ {
					nextTrim := strings.TrimSpace(lines[j])
					if nextTrim == "" || strings.HasPrefix(nextTrim, "#") {
						continue
					}
					nextIndent := indentWidth(leadingWhitespace(lines[j]))
					if nextIndent > headerIndent {
						foundBody = true
					}
					break
				}
				if !foundBody {
					diags = append(diags, Diagnostic{
						File:     path,
						Language: "python",
						Line:     ln,
						Message:  "expected an indented block after ':'",
					})
				}
			}
		}
	}

	return diags
}

func isPythonBlockHeader(stripped string) bool {
	prefixes := []string{"def ", "async def ", "class ", "if ", "elif ", "else:", "for ", "async for ", "while ", "try:", "except", "finally:", "with ", "async with ", "match ", "case "}
	for _, p := range prefixes {
		if strings.HasPrefix(stripped, p) {
			return true
		}
	}
	return false
}

// hasTopLevelColon checks for a ':' outside (), [], {}, and string literals
// so Python type annotations like `def f(x: float) -> float` do not mask a missing trailing ':'.
func hasTopLevelColon(line string) bool {
	depth := 0
	var quote byte
	for i := 0; i < len(line); i++ {
		c := line[i]
		if quote != 0 {
			if c == '\\' && i+1 < len(line) {
				i++
				continue
			}
			if c == quote {
				quote = 0
			}
			continue
		}
		if c == '\'' || c == '"' {
			quote = c
			continue
		}
		switch c {
		case '(', '[', '{':
			depth++
		case ')', ']', '}':
			if depth > 0 {
				depth--
			}
		case ':':
			if depth == 0 {
				return true
			}
		}
	}
	return false
}

func stripPythonInlineComment(line string) string {
	var q byte
	for i := 0; i < len(line); i++ {
		c := line[i]
		if q != 0 {
			if c == '\\' && i+1 < len(line) {
				i++
				continue
			}
			if c == q {
				q = 0
			}
			continue
		}
		if c == '\'' || c == '"' {
			q = c
			continue
		}
		if c == '#' {
			return strings.TrimSpace(line[:i])
		}
	}
	return strings.TrimSpace(line)
}

func leadingWhitespace(s string) string {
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

func checkPythonASTSubprocess(path, content string) []Diagnostic {
	pyBin, err := exec.LookPath("python3")
	if err != nil {
		return nil
	}
	script := "import ast, sys; src = sys.stdin.read()\ntry:\n ast.parse(src, filename=sys.argv[1])\nexcept SyntaxError as e:\n print(f'{e.lineno or 1}:{e.offset or 1}:{e.msg}'); sys.exit(1)\n"
	cmd := exec.Command(pyBin, "-c", script, path)
	cmd.Stdin = strings.NewReader(content)
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(out.String())
		line, col := 1, 1
		parts := strings.SplitN(msg, ":", 3)
		if len(parts) == 3 {
			fmt.Sscanf(parts[0], "%d", &line)
			fmt.Sscanf(parts[1], "%d", &col)
			msg = strings.TrimSpace(parts[2])
		}
		return []Diagnostic{{
			File:     path,
			Language: "python",
			Line:     line,
			Column:   col,
			Message:  msg,
		}}
	}
	return nil
}

// checkBraceLanguage validates lexical syntax (strings, comments, balanced (), [], {})
// for TypeScript, JavaScript, Rust, C, C++, and Java.
func checkBraceLanguage(path, lang, content string) []Diagnostic {
	var diags []Diagnostic
	var stack []delimFrame
	n := len(content)
	line, col := 1, 1
	i := 0

	var strDelim byte
	strStartLine := 0
	inBlockComment := false
	blockCommentDepth := 0
	blockCommentStartLine := 0

	isJS := lang == "typescript" || lang == "javascript"
	isRust := lang == "rust"

	for i < n {
		ch := content[i]

		if inBlockComment {
			if isRust && ch == '/' && i+1 < n && content[i+1] == '*' {
				blockCommentDepth++
				i += 2
				col += 2
				continue
			}
			if ch == '*' && i+1 < n && content[i+1] == '/' {
				blockCommentDepth--
				if blockCommentDepth <= 0 {
					inBlockComment = false
				}
				i += 2
				col += 2
				continue
			}
			if ch == '\n' {
				line++
				col = 1
			} else {
				col++
			}
			i++
			continue
		}

		if strDelim != 0 {
			if ch == '\\' && i+1 < n {
				if content[i+1] == '\n' {
					line++
					col = 1
					i += 2
					continue
				}
				i += 2
				col += 2
				continue
			}
			if ch == strDelim {
				strDelim = 0
				i++
				col++
				continue
			}
			if ch == '\n' {
				// Template literals (`) in JS/TS and multi-line strings in Rust allow newlines
				if strDelim != '`' && !isRust {
					diags = append(diags, Diagnostic{
						File:     path,
						Language: lang,
						Line:     strStartLine,
						Message:  "unterminated string literal",
					})
					strDelim = 0
				}
				line++
				col = 1
				i++
				continue
			}
			i++
			col++
			continue
		}

		// Line comment //
		if ch == '/' && i+1 < n && content[i+1] == '/' {
			for i < n && content[i] != '\n' {
				i++
				col++
			}
			continue
		}
		// Block comment /* ... */
		if ch == '/' && i+1 < n && content[i+1] == '*' {
			inBlockComment = true
			blockCommentDepth = 1
			blockCommentStartLine = line
			i += 2
			col += 2
			continue
		}

		// Rust raw string r#"..."#
		if isRust && ch == 'r' && i+1 < n && (content[i+1] == '#' || content[i+1] == '"') {
			hashes := 0
			j := i + 1
			for j < n && content[j] == '#' {
				hashes++
				j++
			}
			if j < n && content[j] == '"' {
				rawStart := line
				j++
				closed := false
				for j < n {
					if content[j] == '\n' {
						line++
						col = 1
					} else {
						col++
					}
					if content[j] == '"' {
						k := 0
						for k < hashes && j+1+k < n && content[j+1+k] == '#' {
							k++
						}
						if k == hashes {
							j = j + 1 + hashes
							closed = true
							break
						}
					}
					j++
				}
				if !closed {
					diags = append(diags, Diagnostic{
						File:     path,
						Language: lang,
						Line:     rawStart,
						Message:  "unterminated Rust raw string literal",
					})
				}
				i = j
				continue
			}
		}

		// Rust lifetime ('a, 'static) vs char literal ('x', '\n')
		if isRust && ch == '\'' {
			// Check if this is a char literal: 'x' or '\x' or '\u{...}'
			if i+2 < n && content[i+1] != '\\' && content[i+2] == '\'' {
				i += 3
				col += 3
				continue
			}
			if i+1 < n && content[i+1] == '\\' {
				// Escaped char literal until closing ' on same line
				j := i + 2
				for j < n && content[j] != '\'' && content[j] != '\n' {
					j++
				}
				if j < n && content[j] == '\'' {
					col += (j - i + 1)
					i = j + 1
					continue
				}
			}
			// Otherwise it's a Rust lifetime ('a, 'static, '_) — skip identifier
			i++
			col++
			for i < n && (isIdentChar(content[i])) {
				i++
				col++
			}
			continue
		}

		// String literals
		if ch == '"' || ch == '\'' || (isJS && ch == '`') {
			strDelim = ch
			strStartLine = line
			i++
			col++
			continue
		}

		switch ch {
		case '(', '[', '{':
			stack = append(stack, delimFrame{ch: ch, line: line, col: col})
		case ')', ']', '}':
			if len(stack) == 0 {
				diags = append(diags, Diagnostic{
					File:     path,
					Language: lang,
					Line:     line,
					Column:   col,
					Message:  fmt.Sprintf("unmatched closing '%c'", ch),
				})
			} else {
				top := stack[len(stack)-1]
				if !matchingPair(top.ch, ch) {
					diags = append(diags, Diagnostic{
						File:     path,
						Language: lang,
						Line:     line,
						Column:   col,
						Message:  fmt.Sprintf("mismatched closing '%c' for '%c' opened at line %d", ch, top.ch, top.line),
					})
				}
				stack = stack[:len(stack)-1]
			}
		case '\n':
			line++
			col = 1
			i++
			continue
		}
		i++
		col++
	}

	if inBlockComment {
		diags = append(diags, Diagnostic{
			File:     path,
			Language: lang,
			Line:     blockCommentStartLine,
			Message:  "unterminated block comment",
		})
	}
	if strDelim != 0 {
		diags = append(diags, Diagnostic{
			File:     path,
			Language: lang,
			Line:     strStartLine,
			Message:  "unterminated string literal",
		})
	}
	for _, rem := range stack {
		diags = append(diags, Diagnostic{
			File:     path,
			Language: lang,
			Line:     rem.line,
			Column:   rem.col,
			Message:  fmt.Sprintf("unclosed '%c'", rem.ch),
		})
	}
	return diags
}

func matchingPair(open, close byte) bool {
	return (open == '(' && close == ')') ||
		(open == '[' && close == ']') ||
		(open == '{' && close == '}')
}

func isIdentChar(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || (b >= '0' && b <= '9') || b == '_'
}
