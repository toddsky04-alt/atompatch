package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestCLIDemoAndVersion(t *testing.T) {
	var out, errBuf bytes.Buffer
	if code := runCLI([]string{"version"}, strings.NewReader(""), &out, &errBuf); code != 0 {
		t.Fatalf("version failed: code=%d err=%s", code, errBuf.String())
	}
	if !strings.Contains(out.String(), "atompatch") {
		t.Fatalf("unexpected version output: %s", out.String())
	}

	out.Reset()
	errBuf.Reset()
	if code := runCLI([]string{"demo"}, strings.NewReader(""), &out, &errBuf); code != 0 {
		t.Fatalf("demo failed: code=%d err=%s", code, errBuf.String())
	}
	s := out.String()
	for _, want := range []string{"TIER2_INDENT_NORM", "ABORTED: CROSS-FILE PROPAGATION GATE", "COMMITTED", "ROLLED BACK"} {
		if !strings.Contains(s, want) {
			t.Fatalf("demo output missing %q:\n%s", want, s)
		}
	}
}
