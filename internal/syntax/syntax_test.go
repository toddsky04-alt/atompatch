package syntax

import "testing"

func TestCheckGoValidAndInvalid(t *testing.T) {
	valid := "package demo\n\nfunc Add(a, b int) int { return a + b }\n"
	if d := Check("add.go", valid, Options{}); len(d) != 0 {
		t.Fatalf("expected valid go, got %v", d)
	}
	broken := "package demo\n\nfunc Add(a, b int) int {\n\treturn a +\n}\n"
	if d := Check("add.go", broken, Options{}); len(d) == 0 {
		t.Fatal("expected syntax diagnostic for broken Go file")
	}
}

func TestCheckPythonValidAndInvalid(t *testing.T) {
	valid := `def calc(x: int, y: int) -> int:
    """Compute sum (ignoring unmatched brace { inside docstring)."""
    msg = "hello # not comment"
    return (x + y)
`
	if d := Check("calc.py", valid, Options{}); len(d) != 0 {
		t.Fatalf("expected valid python, got %v", d)
	}

	brokenColon := "def calc(x, y)\n    return x + y\n"
	if d := Check("calc.py", brokenColon, Options{}); len(d) == 0 {
		t.Fatal("expected missing ':' diagnostic")
	}

	brokenTypedColon := "def calc(x: float, y: float) -> float\n    return x + y\n"
	if d := Check("calc.py", brokenTypedColon, Options{}); len(d) == 0 {
		t.Fatal("expected missing ':' diagnostic on type-annotated Python def")
	}

	brokenParen := "def calc(x, y):\n    return (x + y\n"
	if d := Check("calc.py", brokenParen, Options{}); len(d) == 0 {
		t.Fatal("expected unclosed '(' diagnostic")
	}

	brokenIndent := "def calc(x):\nreturn x\n"
	if d := Check("calc.py", brokenIndent, Options{}); len(d) == 0 {
		t.Fatal("expected missing indented block diagnostic")
	}
}

func TestCheckTypeScriptAndRust(t *testing.T) {
	validTS := "export function greet(name: string): string {\n  const s = `hello ${name} {ok}`;\n  return s;\n}\n"
	if d := Check("greet.ts", validTS, Options{}); len(d) != 0 {
		t.Fatalf("expected valid TS, got %v", d)
	}
	brokenTS := "export function greet(name: string): string {\n  return name;\n"
	if d := Check("greet.ts", brokenTS, Options{}); len(d) == 0 {
		t.Fatal("expected unclosed brace in TS")
	}

	validRS := "pub fn first<'a>(xs: &'a [char]) -> Option<char> {\n    let s = r#\"unclosed { inside raw\"#;\n    let _ = ('a', s);\n    xs.first().copied()\n}\n"
	if d := Check("lib.rs", validRS, Options{}); len(d) != 0 {
		t.Fatalf("expected valid Rust with lifetimes and raw strings, got %v", d)
	}
	brokenRS := "pub fn bad() { let x = vec![1, 2; }\n"
	if d := Check("lib.rs", brokenRS, Options{}); len(d) == 0 {
		t.Fatal("expected mismatched delimiter in Rust")
	}
}

func TestCheckJSON(t *testing.T) {
	if d := Check("cfg.json", `{"ok": true, "n": 3}`, Options{}); len(d) != 0 {
		t.Fatalf("expected valid json, got %v", d)
	}
	if d := Check("cfg.json", `{"ok": true, }`, Options{}); len(d) == 0 {
		t.Fatal("expected invalid json diagnostic")
	}
}
