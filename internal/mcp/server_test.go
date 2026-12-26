package mcp

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMCPServerEndToEnd(t *testing.T) {
	dir := t.TempDir()
	stateDir := t.TempDir()
	_ = os.WriteFile(filepath.Join(dir, "math.go"), []byte("package m\n\nfunc Double(x int) int {\n\treturn x * 2\n}\n"), 0o644)

	mkReq := func(id int, method string, params any) string {
		b, _ := json.Marshal(map[string]any{
			"jsonrpc": "2.0",
			"id":      id,
			"method":  method,
			"params":  params,
		})
		return string(b)
	}

	input := strings.Join([]string{
		mkReq(1, "initialize", map[string]any{}),
		mkReq(2, "tools/list", map[string]any{}),
		mkReq(3, "tools/call", map[string]any{
			"name": "tx_edit",
			"arguments": map[string]any{
				"file":    "math.go",
				"search":  "return x * 2",
				"replace": "return x * 3",
			},
		}),
		mkReq(4, "tools/call", map[string]any{
			"name":      "tx_status",
			"arguments": map[string]any{},
		}),
		mkReq(5, "tools/call", map[string]any{
			"name":      "tx_undo",
			"arguments": map[string]any{},
		}),
	}, "\n") + "\n"

	var out bytes.Buffer
	srv := &Server{RootDir: dir, StateDir: stateDir, Session: "test", Version: "0.1.0"}
	if err := srv.Serve(strings.NewReader(input), &out); err != nil {
		t.Fatalf("Serve error: %v", err)
	}

	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) != 5 {
		t.Fatalf("expected 5 JSON-RPC responses, got %d:\n%s", len(lines), out.String())
	}
	if !strings.Contains(lines[1], "tx_multi_edit") || !strings.Contains(lines[2], "COMMITTED") || !strings.Contains(lines[4], "ROLLED BACK") {
		t.Fatalf("unexpected MCP responses:\n%s", out.String())
	}
}
