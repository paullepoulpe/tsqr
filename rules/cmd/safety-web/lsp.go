package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/paullepoulpe/tsqr"
	"github.com/paullepoulpe/tsqr/rules/safety_web"
	"github.com/paullepoulpe/tsqr/runner"
)

// cmdLSP runs a Language Server over stdio. It publishes safety-web
// diagnostics on open/change/save, type-aware when possible (low-confidence
// findings map to warnings, high-confidence to errors).
func cmdLSP(args []string) int {
	srv := &lspServer{
		in:     bufio.NewReader(os.Stdin),
		out:    os.Stdout,
		docs:   map[string]string{},
		tmpDir: mustTempDir(),
	}
	defer os.RemoveAll(srv.tmpDir)
	return srv.serve()
}

func mustTempDir() string {
	d, err := os.MkdirTemp("", "safety-web-lsp-")
	if err != nil {
		return os.TempDir()
	}
	return d
}

type lspServer struct {
	in      *bufio.Reader
	out     io.Writer
	outMu   sync.Mutex
	docs    map[string]string
	tmpDir  string
	noTyped bool
}

func (s *lspServer) serve() int {
	for {
		msg, err := s.read()
		if err != nil {
			return 0 // stream closed
		}
		var m struct {
			ID     json.RawMessage `json:"id"`
			Method string          `json:"method"`
			Params json.RawMessage `json:"params"`
		}
		if err := json.Unmarshal(msg, &m); err != nil {
			continue
		}
		switch m.Method {
		case "initialize":
			s.reply(m.ID, map[string]any{
				"capabilities": map[string]any{
					"textDocumentSync": 1, // full
				},
				"serverInfo": map[string]any{"name": "safety-web", "version": version},
			})
		case "initialized":
			// no-op
		case "shutdown":
			s.reply(m.ID, nil)
		case "exit":
			return 0
		case "textDocument/didOpen":
			s.didOpen(m.Params)
		case "textDocument/didChange":
			s.didChange(m.Params)
		case "textDocument/didSave":
			s.didSave(m.Params)
		case "textDocument/didClose":
			s.didClose(m.Params)
		default:
			// Unknown request → empty result; unknown notification → ignore.
			if len(m.ID) > 0 {
				s.reply(m.ID, nil)
			}
		}
	}
}

func (s *lspServer) didOpen(params json.RawMessage) {
	var p struct {
		TextDocument struct {
			URI  string `json:"uri"`
			Text string `json:"text"`
		} `json:"textDocument"`
	}
	if json.Unmarshal(params, &p) != nil {
		return
	}
	s.docs[p.TextDocument.URI] = p.TextDocument.Text
	s.publish(p.TextDocument.URI)
}

func (s *lspServer) didChange(params json.RawMessage) {
	var p struct {
		TextDocument struct {
			URI string `json:"uri"`
		} `json:"textDocument"`
		ContentChanges []struct {
			Text string `json:"text"`
		} `json:"contentChanges"`
	}
	if json.Unmarshal(params, &p) != nil || len(p.ContentChanges) == 0 {
		return
	}
	// Full sync: last change carries the whole document.
	s.docs[p.TextDocument.URI] = p.ContentChanges[len(p.ContentChanges)-1].Text
	s.publish(p.TextDocument.URI)
}

func (s *lspServer) didSave(params json.RawMessage) {
	var p struct {
		TextDocument struct {
			URI string `json:"uri"`
		} `json:"textDocument"`
	}
	if json.Unmarshal(params, &p) != nil {
		return
	}
	s.publish(p.TextDocument.URI)
}

func (s *lspServer) didClose(params json.RawMessage) {
	var p struct {
		TextDocument struct {
			URI string `json:"uri"`
		} `json:"textDocument"`
	}
	if json.Unmarshal(params, &p) != nil {
		return
	}
	delete(s.docs, p.TextDocument.URI)
	s.notify("textDocument/publishDiagnostics", map[string]any{
		"uri":         p.TextDocument.URI,
		"diagnostics": []any{},
	})
}

func (s *lspServer) publish(uri string) {
	text, ok := s.docs[uri]
	if !ok {
		return
	}
	diags := s.lint(uri, text)
	lspDiags := make([]any, 0, len(diags))
	for _, d := range diags {
		startLine, startCol := utf16LineCol(text, d.Pos)
		endLine, endCol := utf16LineCol(text, d.End)
		severity := 1 // Error
		if d.LowConfidence {
			severity = 2 // Warning
		}
		lspDiags = append(lspDiags, map[string]any{
			"range": map[string]any{
				"start": map[string]any{"line": startLine, "character": startCol},
				"end":   map[string]any{"line": endLine, "character": endCol},
			},
			"severity": severity,
			"source":   "safety-web",
			"code":     d.Rule,
			"message":  d.Message,
		})
	}
	s.notify("textDocument/publishDiagnostics", map[string]any{
		"uri":         uri,
		"diagnostics": lspDiags,
	})
}

// lint runs the rule set over an in-memory document by mirroring it to a temp
// file (the typed program needs a file on disk).
func (s *lspServer) lint(uri, text string) []tsqr.Diagnostic {
	base := filepath.Base(uriToPath(uri))
	if base == "" || base == "." || base == string(filepath.Separator) {
		base = "document.ts"
	}
	tmp := filepath.Join(s.tmpDir, base)
	if err := os.WriteFile(tmp, []byte(text), 0o644); err != nil {
		return nil
	}
	col := &aggregator{}
	r := runner.Runner{Rules: safety_web.AllRules(), Collector: col}
	_ = r.Run(runner.RunOptions{Files: []string{tmp}, Typed: !s.noTyped, RootDir: s.tmpDir})
	return col.collect(nil, false)
}

// --- JSON-RPC framing ---

func (s *lspServer) read() ([]byte, error) {
	var contentLength int
	for {
		line, err := s.in.ReadString('\n')
		if err != nil {
			return nil, err
		}
		line = strings.TrimRight(line, "\r\n")
		if line == "" {
			break // end of headers
		}
		if cl, ok := strings.CutPrefix(line, "Content-Length:"); ok {
			contentLength, _ = strconv.Atoi(strings.TrimSpace(cl))
		}
	}
	if contentLength <= 0 {
		return nil, fmt.Errorf("missing content length")
	}
	buf := make([]byte, contentLength)
	if _, err := io.ReadFull(s.in, buf); err != nil {
		return nil, err
	}
	return buf, nil
}

func (s *lspServer) write(payload any) {
	b, err := json.Marshal(payload)
	if err != nil {
		return
	}
	s.outMu.Lock()
	defer s.outMu.Unlock()
	fmt.Fprintf(s.out, "Content-Length: %d\r\n\r\n", len(b))
	s.out.Write(b)
}

func (s *lspServer) reply(id json.RawMessage, result any) {
	if len(id) == 0 {
		return
	}
	s.write(map[string]any{"jsonrpc": "2.0", "id": id, "result": result})
}

func (s *lspServer) notify(method string, params any) {
	s.write(map[string]any{"jsonrpc": "2.0", "method": method, "params": params})
}

func uriToPath(uri string) string {
	if u, err := url.Parse(uri); err == nil && u.Scheme == "file" {
		p, _ := url.PathUnescape(u.Path)
		return p
	}
	return uri
}

// utf16LineCol converts a byte offset into a 0-based LSP line and UTF-16
// character offset.
func utf16LineCol(src string, pos int) (int, int) {
	if pos > len(src) {
		pos = len(src)
	}
	line, col := 0, 0
	for i := 0; i < pos; {
		r, size := utf8.DecodeRuneInString(src[i:])
		switch {
		case r == '\n':
			line++
			col = 0
		case r > 0xFFFF:
			col += 2 // surrogate pair in UTF-16
		default:
			col++
		}
		i += size
	}
	return line, col
}
