package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/matteodante/mz-cli/pkg/mz"
)

func TestMCPProtocolAndToolCalls(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/top/rss":
			_, _ = w.Write([]byte(`<?xml version="1.0" encoding="UTF-8"?>
<rss version="2.0" xmlns:dc="http://purl.org/dc/elements/1.1/"><channel>
  <title>Macchina Zero · Front page</title>
  <item>
    <title>MCP Test Story</title>
    <link>https://example.org/mcp</link>
    <comments>https://macchinazero.com/item/99</comments>
    <dc:creator>tester</dc:creator>
    <category>opensource</category>
  </item>
</channel></rss>`))
		case "/item/27":
			_, _ = w.Write([]byte(`<!doctype html><html><body><main id="main">
				<section class="lead"><article class="story" id="i27"><div class="score"><b>5</b></div><div class="story-main"><h2><a class="headline" href="/item/27">Thread</a></h2></div></article></section>
				<section class="comments">
					<article class="comment" id="c1" data-seq="1">
						<div class="comment-row"><div class="score"><b>2</b></div><div class="comment-content"><div class="meta"><a class="author" href="/u/a">a</a></div><div class="body">root</div></div></div>
						<div class="branch"><article class="comment" id="c2" data-seq="2"><div class="comment-row"><div class="score"><b>1</b></div><div class="comment-content"><div class="meta"><a class="author" href="/u/b">b</a></div><div class="body">child</div></div></div></article></div>
					</article>
				</section>
			</main></body></html>`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer upstream.Close()

	srv := New(mz.Options{BaseURL: upstream.URL, Delay: -1}, "1.2.3")

	input := strings.Join([]string{
		"   ",
		`{not json`,
		`{}`,
		`{"jsonrpc":"2.0","id":true,"method":"ping"}`,
		`{"jsonrpc":"1.0","id":1,"method":"ping"}`,
		`{"jsonrpc":"2.0","id":2,"method":"initialize","params":"bad"}`,
		`{"jsonrpc":"2.0","id":3,"method":"initialize","params":{"protocolVersion":"2025-06-18"}}`,
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
		`{"jsonrpc":"2.0","id":4,"method":"tools/list","params":{}}`,
		`{"jsonrpc":"2.0","id":5,"method":"tools/call","params":{"name":"mz_trending","arguments":{"rss":true,"format":"markdown"}}}`,
		`{"jsonrpc":"2.0","id":6,"method":"tools/call","params":{"name":"mz_trending","arguments":{"rss":true,"page":2}}}`,
		`{"jsonrpc":"2.0","id":7,"method":"tools/call","params":{"name":"mz_trending","arguments":{"format":"yaml"}}}`,
		`{"jsonrpc":"2.0","id":8,"method":"tools/call","params":{"name":"mz_thread","arguments":{}}}`,
		`{"jsonrpc":"2.0","id":9,"method":"tools/call","params":{"name":"mz_thread","arguments":{"id":27,"flat":true,"format":"json"}}}`,
		`{"jsonrpc":"2.0","id":10,"method":"tools/call","params":{"name":"no_such_tool","arguments":{}}}`,
		`{"jsonrpc":"2.0","id":11,"method":"tools/call","params":{"name":"mz_thread","arguments":{"id":999999}}}`,
	}, "\n") + "\n"

	var out bytes.Buffer
	if err := srv.ServeStdio(context.Background(), strings.NewReader(input), &out); err != nil {
		t.Fatalf("ServeStdio failed: %v", err)
	}

	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) != 14 {
		t.Fatalf("expected 14 responses (whitespace and notification skipped), got %d:\n%s", len(lines), out.String())
	}

	byID := map[string]string{}
	var nullResps []string
	for _, l := range lines {
		var env struct {
			ID json.RawMessage `json:"id"`
		}
		if err := json.Unmarshal([]byte(l), &env); err != nil {
			t.Fatalf("invalid json response %q: %v", l, err)
		}
		idStr := strings.TrimSpace(string(env.ID))
		if idStr == "null" {
			nullResps = append(nullResps, l)
		} else {
			byID[idStr] = l
		}
	}

	if len(nullResps) != 3 {
		t.Fatalf("expected 3 null-id error responses (parse error, {}, bool id), got %d: %v", len(nullResps), nullResps)
	}
	if !strings.Contains(nullResps[0], `-32700`) || !strings.Contains(nullResps[1], `-32600`) || !strings.Contains(nullResps[2], `-32600`) {
		t.Fatalf("unexpected null-id responses: %v", nullResps)
	}
	if !strings.Contains(byID["1"], `-32600`) {
		t.Fatalf("bad jsonrpc version must return -32600, got: %s", byID["1"])
	}
	if !strings.Contains(byID["2"], `-32602`) {
		t.Fatalf("string initialize.params must return -32602, got: %s", byID["2"])
	}
	if !strings.Contains(byID["3"], `"protocolVersion":"2025-06-18"`) || !strings.Contains(byID["3"], `"version":"1.2.3"`) {
		t.Fatalf("initialize must negotiate 2025-06-18 and stamped version 1.2.3, got: %s", byID["3"])
	}

	var listResp struct {
		Result struct {
			Tools []toolDef `json:"tools"`
		} `json:"result"`
	}
	if err := json.Unmarshal([]byte(byID["4"]), &listResp); err != nil {
		t.Fatalf("unmarshal tools/list: %v", err)
	}
	if len(listResp.Result.Tools) != 8 || !listResp.Result.Tools[0].Annotations.ReadOnlyHint || !listResp.Result.Tools[0].Annotations.OpenWorldHint {
		t.Fatalf("expected 8 read-only annotated MCP tools, got %+v", listResp.Result.Tools)
	}

	if !strings.Contains(byID["5"], "MCP Test Story") {
		t.Fatalf("unexpected trending response: %s", byID["5"])
	}
	for _, id := range []string{"6", "7", "8", "10"} {
		if !strings.Contains(byID[id], `-32602`) {
			t.Fatalf("id=%s must return -32602, got: %s", id, byID[id])
		}
	}

	var threadResp struct {
		Result struct {
			Content []struct {
				Text string `json:"text"`
			} `json:"content"`
		} `json:"result"`
	}
	if err := json.Unmarshal([]byte(byID["9"]), &threadResp); err != nil {
		t.Fatalf("unmarshal thread: %v", err)
	}
	var th mz.Thread
	if err := json.Unmarshal([]byte(threadResp.Result.Content[0].Text), &th); err != nil {
		t.Fatalf("unmarshal thread json: %v", err)
	}
	if len(th.Comments) != 2 || len(th.Comments[0].Children) != 0 {
		t.Fatalf("expected 2 flattened comments, got %+v", th.Comments)
	}

	if !strings.Contains(byID["11"], `"isError":true`) || !strings.Contains(byID["11"], "resource not found") {
		t.Fatalf("404 tool error must be actionable isError:true, got: %s", byID["11"])
	}
}
