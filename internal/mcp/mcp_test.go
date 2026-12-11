package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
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
	if len(listResp.Result.Tools) != 10 {
		t.Fatalf("expected 10 annotated MCP tools, got %d: %+v", len(listResp.Result.Tools), listResp.Result.Tools)
	}
	byName := map[string]toolDef{}
	for _, td := range listResp.Result.Tools {
		byName[td.Name] = td
	}
	if !byName["mz_trending"].Annotations.ReadOnlyHint || !byName["mz_trending"].Annotations.OpenWorldHint {
		t.Fatalf("mz_trending must be readOnly+openWorld: %+v", byName["mz_trending"].Annotations)
	}
	if !byName["mz_thread"].Annotations.ReadOnlyHint || !byName["mz_thread"].Annotations.OpenWorldHint {
		t.Fatalf("mz_thread must be readOnly+openWorld: %+v", byName["mz_thread"].Annotations)
	}
	if !byName["mz_bookmarks"].Annotations.ReadOnlyHint || byName["mz_bookmarks"].Annotations.OpenWorldHint {
		t.Fatalf("mz_bookmarks must be readOnly+closedWorld: %+v", byName["mz_bookmarks"].Annotations)
	}
	if byName["mz_bookmark"].Annotations.ReadOnlyHint || byName["mz_bookmark"].Annotations.OpenWorldHint {
		t.Fatalf("mz_bookmark must be write+closedWorld: %+v", byName["mz_bookmark"].Annotations)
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

func TestMCPCommentSearchFocusAndBookmarks(t *testing.T) {
	bmPath := filepath.Join(t.TempDir(), "bookmarks.json")
	t.Setenv("MZ_BOOKMARKS_FILE", bmPath)

	var seenURIs []string
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seenURIs = append(seenURIs, r.URL.RequestURI())
		switch r.URL.Path {
		case "/comments":
			_, _ = w.Write([]byte(`<!doctype html><html><body><main id="main">
				<article class="comment" id="c47">
					<a class="source" href="/item/29">↳ Coding Agents</a>
					<div class="comment-row"><div class="score"><b>5</b></div><div class="comment-content">
						<div class="meta">
							<a class="author" href="/u/alice">alice</a>
							<a href="/item/29?focus=47#c47" title="11 Dec 2026, 10:00 UTC">1h ago</a>
						</div>
						<div class="body">Testing T3Code right now.</div>
					</div></div>
				</article>
			</main></body></html>`))
		case "/search":
			_, _ = w.Write([]byte(`<!doctype html><html><body><main id="main">
				<article class="story" id="i29"><div class="score"><b>9</b></div><div class="story-main"><h2><a class="headline" href="/item/29">T3-Code Editor</a></h2></div></article>
				<article class="story" id="i30"><div class="score"><b>4</b></div><div class="story-main"><h2><a class="headline" href="/item/30">Clean Code</a></h2></div></article>
			</main></body></html>`))
		case "/item/29":
			if r.URL.Query().Get("show") == "new" && r.URL.Query().Get("since") == "10" {
				_, _ = w.Write([]byte(`<!doctype html><html><body><main id="main">
					<section class="lead"><article class="story" id="i29"><div class="score"><b>9</b></div><div class="story-main"><h2><a class="headline" href="/item/29">Coding Agents</a></h2></div></article></section>
					<div class="bar thread-tabs" data-thread="29" data-latest="15" data-since="10"></div>
					<section class="comments">
						<article class="comment" id="c55" data-seq="15">
							<div class="comment-row"><div class="score"><b>3</b></div><div class="comment-content"><div class="meta"><a class="author" href="/u/newuser">newuser</a></div><div class="body">Fresh reply</div></div></div>
						</article>
					</section>
				</main></body></html>`))
				return
			}
			_, _ = w.Write([]byte(`<!doctype html><html><body><main id="main">
				<section class="lead"><article class="story" id="i29"><div class="score"><b>9</b></div><div class="story-main"><h2><a class="headline" href="/item/29">Coding Agents</a></h2></div></article></section>
				<section class="comments">
					<article class="comment" id="c40" data-seq="1">
						<div class="comment-row"><div class="score"><b>2</b></div><div class="comment-content"><div class="meta"><a class="author" href="/u/root">root</a></div><div class="body">Parent</div></div></div>
						<div class="branch">
							<article class="comment" id="c47" data-seq="10">
								<div class="comment-row"><div class="score"><b>5</b></div><div class="comment-content"><div class="meta"><a class="author" href="/u/alice">alice</a></div><div class="body">Testing T3Code right now.</div></div></div>
							</article>
						</div>
					</article>
					<article class="comment" id="c99" data-seq="12">
						<div class="comment-row"><div class="score"><b>1</b></div><div class="comment-content"><div class="meta"><a class="author" href="/u/other">other</a></div><div class="body">Unrelated root</div></div></div>
					</article>
				</section>
			</main></body></html>`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer upstream.Close()

	srv := New(mz.Options{BaseURL: upstream.URL, Delay: -1}, "0.2.0")

	call := func(name string, args string) (string, bool, *rpcError) {
		return srv.callTool(context.Background(), name, json.RawMessage(args))
	}

	if _, _, perr := call("mz_search", `{"query":"T3 Code","scope":"bogus"}`); perr == nil || perr.Code != -32602 {
		t.Fatalf("expected -32602 for invalid scope, got %+v", perr)
	}
	if _, _, perr := call("mz_search", `{"query":"T3 Code","scope":"comments","pages":6}`); perr == nil || perr.Code != -32602 {
		t.Fatalf("expected -32602 for pages=6, got %+v", perr)
	}
	if _, _, perr := call("mz_search", `{"query":"T3 Code","scope":"comments","expand_threads":6}`); perr == nil || perr.Code != -32602 {
		t.Fatalf("expected -32602 for expand_threads=6, got %+v", perr)
	}

	txt, isErr, perr := call("mz_search", `{"query":"T3 Code","scope":"all","pages":2,"expand_threads":0,"format":"json"}`)
	if perr != nil || isErr {
		t.Fatalf("mz_search scope=all failed: isErr=%v perr=%+v txt=%s", isErr, perr, txt)
	}
	var allRes mz.AllSearchResult
	if err := json.Unmarshal([]byte(txt), &allRes); err != nil {
		t.Fatalf("unmarshal all search result: %v", err)
	}
	if len(allRes.Titles.Stories) != 1 || allRes.Titles.Stories[0].ID != 29 {
		t.Fatalf("expected filtered title match #29, got %+v", allRes.Titles.Stories)
	}
	if allRes.Comments.TotalMatches != 1 || allRes.Comments.ThreadsExpanded != 0 {
		t.Fatalf("expected 1 comment match and 0 expanded threads (expand_threads=0), got %+v", allRes.Comments)
	}

	if _, _, perr := call("mz_thread", `{"id":29,"comment_id":47,"since":5}`); perr == nil || perr.Code != -32602 {
		t.Fatalf("expected -32602 for comment_id+since, got %+v", perr)
	}
	if _, _, perr := call("mz_thread", `{"id":29,"comment_id":47,"all":true}`); perr == nil || perr.Code != -32602 {
		t.Fatalf("expected -32602 for comment_id+all, got %+v", perr)
	}
	if _, _, perr := call("mz_thread", `{"id":29,"comment_id":47,"resume":true}`); perr == nil || perr.Code != -32602 {
		t.Fatalf("expected -32602 for comment_id+resume, got %+v", perr)
	}
	if _, _, perr := call("mz_thread", `{"id":29,"resume":true,"since":5}`); perr == nil || perr.Code != -32602 {
		t.Fatalf("expected -32602 for resume+since, got %+v", perr)
	}

	focusMD, isErr, perr := call("mz_thread", `{"id":29,"comment_id":47}`)
	if perr != nil || isErr || !strings.Contains(focusMD, "[FOCUSED]") || strings.Contains(focusMD, "Unrelated root") {
		t.Fatalf("unexpected focused thread markdown: isErr=%v perr=%+v\n%s", isErr, perr, focusMD)
	}

	if _, _, perr := call("mz_bookmark", `{"action":"bad","id":29}`); perr == nil || perr.Code != -32602 {
		t.Fatalf("expected -32602 for bad bookmark action, got %+v", perr)
	}
	if _, _, perr := call("mz_bookmark", `{"action":"set","id":29,"last_seq":-1}`); perr == nil || perr.Code != -32602 {
		t.Fatalf("expected -32602 for negative last_seq, got %+v", perr)
	}

	if _, isErr, perr := call("mz_bookmark", `{"action":"set","id":29,"last_seq":10,"title":"Coding Agents"}`); perr != nil || isErr {
		t.Fatalf("mz_bookmark set failed: isErr=%v perr=%+v", isErr, perr)
	}

	beforeBytes, err := os.ReadFile(bmPath)
	if err != nil {
		t.Fatalf("read bookmark file: %v", err)
	}

	resumedMD, isErr, perr := call("mz_thread", `{"id":29,"resume":true}`)
	if perr != nil || isErr {
		t.Fatalf("mz_thread resume failed: isErr=%v perr=%+v txt=%s", isErr, perr, resumedMD)
	}
	if !strings.Contains(resumedMD, "Fresh reply") || !strings.Contains(resumedMD, "Resumed from seq 10") {
		t.Fatalf("expected resumed thread markdown with fresh reply and footer, got:\n%s", resumedMD)
	}

	afterBytes, err := os.ReadFile(bmPath)
	if err != nil {
		t.Fatalf("read bookmark file after resume: %v", err)
	}
	if !bytes.Equal(beforeBytes, afterBytes) {
		t.Fatalf("mz_thread resume must be strictly read-only and must not modify bookmarks file")
	}

	listJSON, isErr, perr := call("mz_bookmarks", `{"format":"json"}`)
	if perr != nil || isErr || !strings.Contains(listJSON, `"thread_id": 29`) {
		t.Fatalf("mz_bookmarks failed: isErr=%v perr=%+v txt=%s", isErr, perr, listJSON)
	}

	delJSON, isErr, perr := call("mz_bookmark", `{"action":"delete","id":29,"format":"json"}`)
	if perr != nil || isErr || !strings.Contains(delJSON, `"deleted": true`) {
		t.Fatalf("mz_bookmark delete failed: isErr=%v perr=%+v txt=%s", isErr, perr, delJSON)
	}
}
