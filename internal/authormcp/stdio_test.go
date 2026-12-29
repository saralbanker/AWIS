package authormcp

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net"
	"strings"
	"testing"
	"time"
)

type rpcProbe struct {
	t       *testing.T
	client  net.Conn
	scanner *bufio.Scanner
}

func startProbe(t *testing.T, tools ...tool) *rpcProbe {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	server, client := net.Pipe()
	done := make(chan error, 1)
	go func() { done <- serve(ctx, server, server, tools, frameWriteLimit) }()
	t.Cleanup(func() {
		cancel()
		_ = client.Close()
		select {
		case err := <-done:
			if err != nil {
				t.Errorf("stdio server shutdown: %v", err)
			}
		case <-time.After(3 * time.Second):
			t.Error("stdio server did not shut down")
		}
	})
	if err := client.SetDeadline(time.Now().Add(5 * time.Second)); err != nil {
		t.Fatal(err)
	}
	scanner := bufio.NewScanner(client)
	scanner.Buffer(make([]byte, 4096), maxFrameBytes)
	return &rpcProbe{t: t, client: client, scanner: scanner}
}

func (p *rpcProbe) send(s string) {
	p.t.Helper()
	if _, err := io.WriteString(p.client, s+"\n"); err != nil {
		p.t.Fatal(err)
	}
}

func (p *rpcProbe) receive() response {
	p.t.Helper()
	if !p.scanner.Scan() {
		p.t.Fatalf("no response: %v", p.scanner.Err())
	}
	var out response
	if err := json.Unmarshal(p.scanner.Bytes(), &out); err != nil {
		p.t.Fatal(err)
	}
	if out.JSONRPC != "2.0" {
		p.t.Fatalf("bad response envelope: %+v", out)
	}
	return out
}

func (p *rpcProbe) ready() {
	p.t.Helper()
	p.send(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-11-25","capabilities":{},"clientInfo":{"name":"awis-probe","version":"1"}}}`)
	res := p.receive()
	got, ok := res.Result.(map[string]any)
	if res.Error != nil || !ok || got["protocolVersion"] != protocolVersion {
		p.t.Fatalf("initialize failed: %+v", res)
	}
	p.send(`{"jsonrpc":"2.0","method":"notifications/initialized"}`)
}

func TestProtocolNegotiationAndErrors(t *testing.T) {
	p := startProbe(t)
	p.send(`{"jsonrpc":"2.0","id":0,"method":"server/discover","params":{"_meta":{"io.modelcontextprotocol/protocolVersion":"2026-07-28"}}}`)
	if r := p.receive(); r.Error == nil || r.Error.Code != -32601 {
		t.Fatalf("modern probe must permit legacy fallback: %+v", r)
	}
	p.send(`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`)
	if r := p.receive(); r.Error == nil || r.Error.Code != -32002 {
		t.Fatalf("uninitialized tools/list: %+v", r)
	}
	p.ready()
	p.send(`{"jsonrpc":"2.0","id":3,"method":"tools/list","params":{}}`)
	if r := p.receive(); r.Result == nil || r.Error != nil {
		t.Fatalf("tools/list failed: %+v", r)
	}
	p.send(`{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"unknown"}}`)
	if r := p.receive(); r.Error == nil || r.Error.Code != -32602 {
		t.Fatalf("unknown tool: %+v", r)
	}
	p.send(`{"jsonrpc":"2.0","method":`)
	if r := p.receive(); r.Error == nil || r.Error.Code != -32700 {
		t.Fatalf("malformed frame: %+v", r)
	}
	p.send(`{"jsonrpc":"2.0","id":null,"method":"ping"}`)
	if r := p.receive(); r.Error == nil || r.Error.Code != -32600 {
		t.Fatalf("invalid ID: %+v", r)
	}
}

func TestProtocolRepeatedInitialization(t *testing.T) {
	p := startProbe(t)
	p.ready()

	p.send(`{"jsonrpc":"2.0","id":2,"method":"initialize","params":{"protocolVersion":"2025-11-25","capabilities":{},"clientInfo":{"name":"awis-second-session","version":"1"}}}`)
	res := p.receive()
	result, ok := res.Result.(map[string]any)
	if res.Error != nil || !ok || result["protocolVersion"] != protocolVersion {
		t.Fatalf("second initialization failed: %+v", res)
	}
	p.send(`{"jsonrpc":"2.0","method":"notifications/initialized"}`)
	p.send(`{"jsonrpc":"2.0","id":3,"method":"tools/list","params":{}}`)
	if r := p.receive(); r.Result == nil || r.Error != nil {
		t.Fatalf("tools/list after reinitialization failed: %+v", r)
	}
	p.send(`{"jsonrpc":"2.0","id":4,"method":"initialize","params":{"protocolVersion":17}}`)
	if r := p.receive(); r.Error == nil || r.Error.Code != -32602 {
		t.Fatalf("malformed reinitialization was accepted: %+v", r)
	}
}

func TestProtocolCancellation(t *testing.T) {
	started := make(chan struct{})
	released := make(chan struct{})
	p := startProbe(t, tool{
		definition: toolDefinition{Name: "hold"},
		invoke: func(ctx context.Context, _ json.RawMessage) toolResult {
			close(started)
			<-ctx.Done()
			close(released)
			return toolResult{}
		},
	})
	p.ready()
	p.send(`{"jsonrpc":"2.0","id":"working","method":"tools/call","params":{"name":"hold"}}`)
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("tool did not start")
	}
	p.send(`{"jsonrpc":"2.0","id":"working","method":"tools/call","params":{"name":"hold"}}`)
	if r := p.receive(); r.Error == nil || r.Error.Code != -32600 {
		t.Fatalf("duplicate in-flight ID: %+v", r)
	}
	p.send(`{"jsonrpc":"2.0","method":"notifications/cancelled","params":{"requestId":"working"}}`)
	select {
	case <-released:
	case <-time.After(time.Second):
		t.Fatal("tool context was not canceled")
	}
	p.send(`{"jsonrpc":"2.0","id":2,"method":"ping"}`)
	if r := p.receive(); string(r.ID) != "2" || r.Error != nil {
		t.Fatalf("unexpected response to canceled call: %+v", r)
	}
	if err := p.client.SetReadDeadline(time.Now().Add(40 * time.Millisecond)); err != nil {
		t.Fatal(err)
	}
	if p.scanner.Scan() {
		t.Fatalf("unexpected response after cancel: %s", p.scanner.Bytes())
	}
}

func TestProtocolFrameSize(t *testing.T) {
	var output bytes.Buffer
	input := io.NopCloser(strings.NewReader(strings.Repeat(" ", maxFrameBytes+1) + "\n"))
	if err := serve(context.Background(), input, &closeWriter{Writer: &output}, nil, frameWriteLimit); err == nil || output.Len() != 0 {
		t.Fatalf("oversized frame: error=%v response=%s", err, output.String())
	}
}

type closeWriter struct{ io.Writer }

func (*closeWriter) Close() error { return nil }

func TestProtocolUnresponsiveReader(t *testing.T) {
	host, peer := net.Pipe()
	defer func() { _ = peer.Close() }()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- serve(ctx, host, host, nil, 50*time.Millisecond) }()
	if err := peer.SetWriteDeadline(time.Now().Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	if _, err := io.WriteString(peer, `{"jsonrpc":"2.0","id":1,"method":"ping"}`+"\n"); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-done:
		if err == nil || err.Error() != "write MCP stdio frame failed" {
			t.Fatalf("expected bounded protocol write failure, got %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("client's unread output blocked shutdown")
	}
}

func TestRejectAmbiguousPublication(t *testing.T) {
	p := startProbe(t, authoringTool("write", "test", false, []argument{{"bundle", "test", 64}}, func(context.Context, map[string]string) (any, error) {
		t.Error("ambiguous write invoked")
		return nil, nil
	}))
	p.ready()
	p.send(`{"jsonrpc":"2.0","id":2,"method":"ping","METHOD":"tools/call","params":{"name":"write","arguments":{"bundle":"other"}}}`)
	if r := p.receive(); r.Error == nil || r.Error.Code != -32600 {
		t.Fatalf("duplicate method: %+v", r)
	}
	p.send(`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"read","name":"write","arguments":{"bundle":"other"}}}`)
	if r := p.receive(); r.Error == nil || r.Error.Code != -32602 {
		t.Fatalf("duplicate name: %+v", r)
	}
	p.send(`{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"write","arguments":{"bundle":"one","bu\u006edle":"other"}}}`)
	r := p.receive()
	fields, ok := r.Result.(map[string]any)
	if !ok || fields["isError"] != true {
		t.Fatalf("duplicate destination: %+v", r)
	}
}
