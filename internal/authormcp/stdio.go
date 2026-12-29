// Package authormcp exposes fixture authoring over the MCP standard streams.
package authormcp

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/awis/awis/internal/buildinfo"
)

const (
	protocolVersion = "2025-11-25"
	maxFrameBytes   = 512 << 10
	maxToolCalls    = 4
	toolTimeout     = 15 * time.Second
	frameWriteLimit = 5 * time.Second
)

var errInvalidParams = errors.New("invalid params")

type request struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type response struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

type toolDefinition struct {
	Name        string          `json:"name"`
	Description string          `json:"description"`
	InputSchema inputSchema     `json:"inputSchema"`
	Annotations map[string]bool `json:"annotations"`
}

type tool struct {
	definition toolDefinition
	invoke     func(context.Context, json.RawMessage) toolResult
}

type textContent struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

type toolResult struct {
	Content           []textContent   `json:"content"`
	StructuredContent json.RawMessage `json:"structuredContent"`
	IsError           bool            `json:"isError,omitempty"`
}

type server struct {
	ctx        context.Context
	cancel     context.CancelFunc
	writer     *json.Encoder
	writeLimit time.Duration
	tools      []tool
	negotiated bool
	ready      bool

	outputMu sync.Mutex
	writeErr error
	activeMu sync.Mutex
	active   map[string]context.CancelFunc
	workers  sync.WaitGroup
}

func serve(ctx context.Context, input io.ReadCloser, output io.WriteCloser, tools []tool, writeLimit time.Duration) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	closeStreams := func() {
		_ = input.Close()
		_ = output.Close()
	}
	stopClose := context.AfterFunc(ctx, closeStreams)
	defer func() {
		if stopClose() {
			closeStreams()
		}
	}()
	s := server{
		ctx: ctx, cancel: cancel, writer: json.NewEncoder(output), writeLimit: writeLimit, tools: tools,
		active: make(map[string]context.CancelFunc),
	}
	scanner := bufio.NewScanner(input)
	scanner.Buffer(make([]byte, 4096), maxFrameBytes)
	for ctx.Err() == nil && scanner.Scan() {
		s.handle(scanner.Bytes())
	}

	if err := scanner.Err(); err != nil && ctx.Err() == nil {
		cancel()
		s.workers.Wait()
		return errors.New("read MCP stdio frame failed or exceeded the size limit")
	}
	cancel()
	s.workers.Wait()
	return s.writeErr
}

func (s *server) send(r response) { s.sendFor(s.ctx, r) }

func (s *server) sendFor(ctx context.Context, r response) {
	s.outputMu.Lock()
	defer s.outputMu.Unlock()
	if ctx.Err() != nil {
		return
	}
	r.JSONRPC = "2.0"
	timeout := time.AfterFunc(s.writeLimit, s.cancel)
	defer timeout.Stop()
	if err := s.writer.Encode(r); err != nil {
		s.writeErr = errors.New("write MCP stdio frame failed")
		s.cancel()
	}
}

func (s *server) rpcError(id json.RawMessage, code int, message string) {
	s.send(response{ID: id, Error: &rpcError{Code: code, Message: message}})
}

func (s *server) handle(frame []byte) {
	if !utf8.Valid(frame) || !json.Valid(frame) {
		s.rpcError(nil, -32700, "Parse error")
		return
	}
	var req request
	if !uniqueFields(frame) || json.Unmarshal(frame, &req) != nil || req.JSONRPC != "2.0" || req.Method == "" {
		s.rpcError(nil, -32600, "Invalid Request")
		return
	}
	if len(req.ID) == 0 {
		s.notification(req)
		return
	}
	key, ok := requestKey(req.ID)
	if !ok {
		s.rpcError(nil, -32600, "Invalid Request")
		return
	}

	s.activeMu.Lock()
	duplicate := s.active[key] != nil
	s.activeMu.Unlock()
	if duplicate {
		s.rpcError(nil, -32600, "Request ID already active")
		return
	}

	switch req.Method {
	case "ping":
		s.send(response{ID: req.ID, Result: struct{}{}})
	case "initialize":
		s.initialize(req)
	case "tools/list", "tools/call":
		if !s.ready {
			s.rpcError(req.ID, -32002, "Server not initialized")
			return
		}
		if req.Method == "tools/list" {
			s.listTools(req)
		} else {
			s.callTool(req, key)
		}
	default:
		// Modern MCP clients use this error from server/discover to fall back
		// to legacy initialization on this same stdio connection.
		s.rpcError(req.ID, -32601, "Method not found")
	}
}

func (s *server) initialize(req request) {
	var params struct {
		Version string `json:"protocolVersion"`
	}
	// A tunnel can start another logical session on this ready stdio
	// connection. Return the same capabilities without resetting the session.
	if (s.negotiated && !s.ready) || json.Unmarshal(req.Params, &params) != nil || params.Version == "" {
		s.rpcError(req.ID, -32602, "Invalid params")
		return
	}
	s.negotiated = true
	s.send(response{ID: req.ID, Result: map[string]any{
		"protocolVersion": protocolVersion,
		"capabilities":    map[string]any{"tools": struct{}{}},
		"serverInfo":      map[string]string{"name": "awis-authoring", "version": buildinfo.Version},
	}})
}

func (s *server) notification(req request) {
	switch req.Method {
	case "notifications/initialized":
		s.ready = s.negotiated
	case "notifications/cancelled":
		var params struct {
			ID json.RawMessage `json:"requestId"`
		}
		if json.Unmarshal(req.Params, &params) != nil {
			return
		}
		key, ok := requestKey(params.ID)
		if !ok {
			return
		}
		s.activeMu.Lock()
		if cancel := s.active[key]; cancel != nil {
			cancel()
		}
		s.activeMu.Unlock()
	}
}

func requestKey(id json.RawMessage) (string, bool) {
	if len(id) == 0 {
		return "", false
	}
	if id[0] == '"' {
		var value string
		if json.Unmarshal(id, &value) == nil {
			return "string:" + value, true
		}
	}
	if n, err := strconv.ParseInt(string(id), 10, 64); err == nil {
		return "integer:" + strconv.FormatInt(n, 10), true
	}
	return "", false
}

// encoding/json accepts duplicate keys and case aliases on structs. Check
// each RPC envelope, tool params object and flat argument map before using
// it to select a tool, input specification or publication destination.
// The enclosing frame is already size-bounded and syntactically valid.
func uniqueFields(raw []byte) bool {
	dec := json.NewDecoder(bytes.NewReader(raw))
	tok, err := dec.Token()
	if err != nil || tok != json.Delim('{') {
		return false
	}
	seen := map[string]bool{}
	var value json.RawMessage
	for dec.More() {
		k, err := dec.Token()
		key, ok := k.(string)
		if err != nil || !ok {
			return false
		}
		key = strings.ToLower(key)
		if seen[key] || dec.Decode(&value) != nil {
			return false
		}
		seen[key] = true
	}
	_, err = dec.Token()
	return err == nil && dec.Decode(&value) == io.EOF
}

func decodeObject(raw json.RawMessage, into any) error {
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 {
		raw = []byte("{}")
	}
	if !uniqueFields(raw) {
		return errInvalidParams
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(into); err != nil {
		return errInvalidParams
	}
	return nil
}

func (s *server) listTools(req request) {
	var params struct {
		Cursor string          `json:"cursor"`
		Meta   json.RawMessage `json:"_meta"`
	}
	if decodeObject(req.Params, &params) != nil || params.Cursor != "" {
		s.rpcError(req.ID, -32602, "Invalid params")
		return
	}
	definitions := make([]toolDefinition, len(s.tools))
	for i, t := range s.tools {
		definitions[i] = t.definition
	}
	s.send(response{ID: req.ID, Result: map[string]any{"tools": definitions}})
}

func (s *server) callTool(req request, key string) {
	var params struct {
		Name      string          `json:"name"`
		Arguments json.RawMessage `json:"arguments"`
		Meta      json.RawMessage `json:"_meta"`
	}
	if decodeObject(req.Params, &params) != nil || params.Name == "" {
		s.rpcError(req.ID, -32602, "Invalid params")
		return
	}
	for _, t := range s.tools {
		if t.definition.Name == params.Name {
			s.startTool(req.ID, key, t, params.Arguments)
			return
		}
	}
	s.rpcError(req.ID, -32602, "Unknown tool")
}

func (s *server) startTool(id json.RawMessage, key string, t tool, arguments json.RawMessage) {
	s.activeMu.Lock()
	if len(s.active) >= maxToolCalls {
		s.activeMu.Unlock()
		s.rpcError(id, -32000, "Too many active tool calls")
		return
	}
	ctx, cancel := context.WithCancel(s.ctx)
	s.active[key] = cancel
	s.activeMu.Unlock()
	s.workers.Add(1)
	go func() {
		defer s.workers.Done()
		defer cancel()
		defer func() {
			s.activeMu.Lock()
			delete(s.active, key)
			s.activeMu.Unlock()
		}()
		work, stop := context.WithTimeout(ctx, toolTimeout)
		defer stop()
		result := t.invoke(work, arguments)
		s.sendFor(ctx, response{ID: id, Result: result})
	}()
}
