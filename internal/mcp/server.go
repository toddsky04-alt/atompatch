package mcp

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"github.com/toddsky04-alt/atompatch/internal/tx"
)

// Server implements a zero-dependency stdio JSON-RPC 2.0 MCP server for AtomPatch.
type Server struct {
	RootDir  string
	StateDir string
	Session  string
	Version  string
}

type rpcRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      any             `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type rpcResponse struct {
	JSONRPC string    `json:"jsonrpc"`
	ID      any       `json:"id,omitempty"`
	Result  any       `json:"result,omitempty"`
	Error   *rpcError `json:"error,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

// Serve runs the JSON-RPC 2.0 loop over stdin/stdout (newline-delimited JSON).
func (s *Server) Serve(in io.Reader, out io.Writer) error {
	if s.Version == "" {
		s.Version = "0.1.0"
	}
	if s.Session == "" {
		s.Session = "default"
	}
	scanner := bufio.NewScanner(in)
	scanner.Buffer(make([]byte, 0, 64*1024), 16*1024*1024)
	enc := json.NewEncoder(out)

	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		var req rpcRequest
		if err := json.Unmarshal([]byte(line), &req); err != nil {
			_ = enc.Encode(rpcResponse{
				JSONRPC: "2.0",
				Error:   &rpcError{Code: -32700, Message: "parse error: " + err.Error()},
			})
			continue
		}
		// Notifications have nil ID and require no response
		if req.ID == nil && strings.HasPrefix(req.Method, "notifications/") {
			continue
		}
		resp := s.handle(req)
		if req.ID != nil {
			if err := enc.Encode(resp); err != nil {
				return err
			}
		}
	}
	return scanner.Err()
}

func (s *Server) handle(req rpcRequest) rpcResponse {
	switch req.Method {
	case "initialize":
		return rpcResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result: map[string]any{
				"protocolVersion": "2024-11-05",
				"capabilities":    map[string]any{"tools": map[string]any{}},
				"serverInfo": map[string]any{
					"name":    "atompatch",
					"version": s.Version,
				},
			},
		}
	case "ping":
		return rpcResponse{JSONRPC: "2.0", ID: req.ID, Result: map[string]any{}}
	case "tools/list":
		return rpcResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result:  map[string]any{"tools": toolSchemas()},
		}
	case "tools/call":
		return s.handleToolCall(req)
	default:
		return rpcResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Error:   &rpcError{Code: -32601, Message: "method not found: " + req.Method},
		}
	}
}

type toolCallParams struct {
	Name      string          `json:"name"`
	Arguments json.RawMessage `json:"arguments"`
}

func (s *Server) handleToolCall(req rpcRequest) rpcResponse {
	var p toolCallParams
	if err := json.Unmarshal(req.Params, &p); err != nil {
		return rpcResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Error:   &rpcError{Code: -32602, Message: "invalid params: " + err.Error()},
		}
	}

	opts := tx.DefaultOptions(s.RootDir)
	opts.StateDir = s.StateDir
	opts.Session = s.Session

	switch p.Name {
	case "tx_edit":
		var args struct {
			File          string `json:"file"`
			Search        string `json:"search"`
			Replace       string `json:"replace"`
			StartLine     int    `json:"start_line"`
			EndLine       int    `json:"end_line"`
			AllowMultiple bool   `json:"allow_multiple"`
			DryRun        bool   `json:"dry_run"`
		}
		if err := json.Unmarshal(p.Arguments, &args); err != nil {
			return toolError(req.ID, "invalid arguments: "+err.Error())
		}
		opts.DryRun = args.DryRun
		res := tx.Execute([]tx.PatchOp{{
			File:          args.File,
			Action:        "edit",
			Search:        args.Search,
			Replace:       args.Replace,
			StartLine:     args.StartLine,
			EndLine:       args.EndLine,
			AllowMultiple: args.AllowMultiple,
		}}, opts)
		return toolResult(req.ID, res.Summary, !res.Committed && !args.DryRun)

	case "tx_symbol_edit":
		var args struct {
			File         string `json:"file"`
			TargetSymbol string `json:"target_symbol"`
			Search       string `json:"search"`
			Replace      string `json:"replace"`
			DryRun       bool   `json:"dry_run"`
		}
		if err := json.Unmarshal(p.Arguments, &args); err != nil {
			return toolError(req.ID, "invalid arguments: "+err.Error())
		}
		opts.DryRun = args.DryRun
		res := tx.Execute([]tx.PatchOp{{
			File:         args.File,
			Action:       "edit",
			TargetSymbol: args.TargetSymbol,
			Search:       args.Search,
			Replace:      args.Replace,
		}}, opts)
		return toolResult(req.ID, res.Summary, !res.Committed && !args.DryRun)

	case "tx_multi_edit":
		var args struct {
			Ops    []tx.PatchOp `json:"ops"`
			DryRun bool         `json:"dry_run"`
		}
		if err := json.Unmarshal(p.Arguments, &args); err != nil {
			return toolError(req.ID, "invalid arguments: "+err.Error())
		}
		opts.DryRun = args.DryRun
		res := tx.Execute(args.Ops, opts)
		return toolResult(req.ID, res.Summary, !res.Committed && !args.DryRun)

	case "tx_verify":
		var args struct {
			Ops []tx.PatchOp `json:"ops"`
		}
		if err := json.Unmarshal(p.Arguments, &args); err != nil {
			return toolError(req.ID, "invalid arguments: "+err.Error())
		}
		opts.DryRun = true
		res := tx.Execute(args.Ops, opts)
		return toolResult(req.ID, res.Summary, res.Status != "VERIFIED_DRY_RUN")

	case "tx_undo":
		var args struct {
			TxID string `json:"tx_id"`
		}
		_ = json.Unmarshal(p.Arguments, &args)
		u := tx.Undo(s.RootDir, s.StateDir, s.Session, args.TxID)
		if !u.Success {
			return toolResult(req.ID, "!! [atompatch UNDO FAILED] "+u.ErrorMessage, true)
		}
		msg := fmt.Sprintf("[atompatch ROLLED BACK | %s | restored %d file(s): %s]",
			u.TxID, len(u.RestoredFiles), strings.Join(u.RestoredFiles, ", "))
		return toolResult(req.ID, msg, false)

	case "tx_status":
		j, err := tx.LoadJournal(s.RootDir, s.StateDir, s.Session)
		if err != nil {
			return toolError(req.ID, err.Error())
		}
		var b strings.Builder
		fmt.Fprintf(&b, "[atompatch status | session=%s | committed=%d | aborted=%d (match=%d, syntax=%d, propagation=%d)]\n",
			j.Session, j.TotalTx, j.AbortedTx, j.MatchCat, j.SyntaxCat, j.PropCat)
		start := len(j.Entries) - 5
		if start < 0 {
			start = 0
		}
		for i := start; i < len(j.Entries); i++ {
			e := j.Entries[i]
			state := "ACTIVE"
			if e.RolledBack {
				state = "UNDONE"
			}
			fmt.Fprintf(&b, "  %s [%s] %s (%s)\n", e.TxID, state, strings.Join(e.Files, ", "), e.Timestamp)
		}
		return toolResult(req.ID, b.String(), false)

	default:
		return toolError(req.ID, "unknown tool: "+p.Name)
	}
}

func toolResult(id any, text string, isError bool) rpcResponse {
	return rpcResponse{
		JSONRPC: "2.0",
		ID:      id,
		Result: map[string]any{
			"content": []map[string]any{
				{"type": "text", "text": text},
			},
			"isError": isError,
		},
	}
}

func toolError(id any, msg string) rpcResponse {
	return toolResult(id, "!! "+msg, true)
}

func toolSchemas() []map[string]any {
	return []map[string]any{
		{
			"name":        "tx_edit",
			"description": "Atomically edit a single file with 4-tier anchor resolution (exact, indent-normalized, uniqueness-gated fuzzy), pre-commit AST/syntax verification, and cross-file symbol propagation checking.",
			"inputSchema": map[string]any{
				"type":     "object",
				"required": []string{"file", "search", "replace"},
				"properties": map[string]any{
					"file":           map[string]any{"type": "string", "description": "Workspace-relative file path"},
					"search":         map[string]any{"type": "string", "description": "Code snippet to replace"},
					"replace":        map[string]any{"type": "string", "description": "Replacement code snippet"},
					"start_line":     map[string]any{"type": "integer", "description": "Optional 1-indexed start line hint"},
					"end_line":       map[string]any{"type": "integer", "description": "Optional 1-indexed end line hint"},
					"allow_multiple": map[string]any{"type": "boolean"},
					"dry_run":        map[string]any{"type": "boolean"},
				},
			},
		},
		{
			"name":        "tx_symbol_edit",
			"description": "Edit a named function, method, struct, or class span (Tier 4 structural symbol targeting — immune to line-number drift) with pre-commit syntax and cross-file propagation verification.",
			"inputSchema": map[string]any{
				"type":     "object",
				"required": []string{"file", "target_symbol", "replace"},
				"properties": map[string]any{
					"file":          map[string]any{"type": "string"},
					"target_symbol": map[string]any{"type": "string", "description": "Function/method/type name (e.g. Engine.Apply or compute_tax)"},
					"search":        map[string]any{"type": "string", "description": "Optional sub-snippet inside the symbol; omit to replace the full symbol span"},
					"replace":       map[string]any{"type": "string"},
					"dry_run":       map[string]any{"type": "boolean"},
				},
			},
		},
		{
			"name":        "tx_multi_edit",
			"description": "Execute an ACID multi-file refactor transaction. Stages all operations in memory and commits to disk ONLY if all resolutions, AST/syntax checks, and cross-file dependency propagation checks pass.",
			"inputSchema": map[string]any{
				"type":     "object",
				"required": []string{"ops"},
				"properties": map[string]any{
					"ops": map[string]any{
						"type": "array",
						"items": map[string]any{
							"type":     "object",
							"required": []string{"file"},
							"properties": map[string]any{
								"file":          map[string]any{"type": "string"},
								"action":        map[string]any{"type": "string", "enum": []string{"edit", "create", "delete"}},
								"search":        map[string]any{"type": "string"},
								"replace":       map[string]any{"type": "string"},
								"start_line":    map[string]any{"type": "integer"},
								"end_line":      map[string]any{"type": "integer"},
								"target_symbol": map[string]any{"type": "string"},
							},
						},
					},
					"dry_run": map[string]any{"type": "boolean"},
				},
			},
		},
		{
			"name":        "tx_verify",
			"description": "Dry-run a multi-file patch transaction through all 3 pre-commit gates without writing any bytes to disk.",
			"inputSchema": map[string]any{
				"type":     "object",
				"required": []string{"ops"},
				"properties": map[string]any{
					"ops": map[string]any{"type": "array"},
				},
			},
		},
		{
			"name":        "tx_undo",
			"description": "Atomically roll back the latest committed transaction (or a specific tx_id) restoring exact byte-for-byte pre-images.",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"tx_id": map[string]any{"type": "string", "description": "Optional transaction ID; defaults to most recent active transaction"},
				},
			},
		},
		{
			"name":        "tx_status",
			"description": "Show recent atomic transactions and pre-commit interception counts (match, syntax, propagation).",
			"inputSchema": map[string]any{"type": "object"},
		},
	}
}
