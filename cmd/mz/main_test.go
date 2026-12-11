package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/matteodante/mz-cli/pkg/mz"
)

func TestCLIFlagsHelpVersionValidationAndDelimiter(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/item/27":
			_, _ = w.Write([]byte(`<!doctype html><html><body><main id="main">
				<section class="lead"><article class="story" id="i27"><div class="score"><b>5</b></div><div class="story-main"><h2><a class="headline" href="/item/27">Meta</a></h2></div></article></section>
				<section class="comments"></section>
			</main></body></html>`))
		case "/search":
			_, _ = w.Write([]byte(`<!doctype html><html><body><main id="main"><div class="empty">None</div></main></body></html>`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer upstream.Close()

	var out, errBuf bytes.Buffer
	if err := run(context.Background(), []string{"-v"}, &out, &errBuf); err != nil {
		t.Fatalf("-v failed: %v", err)
	}
	if !strings.Contains(out.String(), "mz ") {
		t.Fatalf("expected version on stdout, got %q", out.String())
	}

	out.Reset()
	errBuf.Reset()
	err := run(context.Background(), []string{"thread", "--help"}, &out, &errBuf)
	if !errors.Is(err, flag.ErrHelp) || out.Len() != 0 {
		t.Fatalf("expected flag.ErrHelp with empty stdout, got err=%v out=%q", err, out.String())
	}

	out.Reset()
	errBuf.Reset()
	err = run(context.Background(), []string{
		"--base-url", upstream.URL, "--delay", "-1ns",
		"thread", "--flat", "27", "--json",
	}, &out, &errBuf)
	if err != nil || !strings.Contains(out.String(), `"title": "Meta"`) {
		t.Fatalf("mixed positional and flags failed: err=%v out=%q", err, out.String())
	}

	if err := run(context.Background(), []string{"top", "--format", "jsno"}, &out, &errBuf); err == nil {
		t.Fatalf("expected error on invalid --format")
	}
	if err := run(context.Background(), []string{"top", "--json", "--format", "jsonl"}, &out, &errBuf); err == nil {
		t.Fatalf("expected error on conflicting --json and --format jsonl")
	}
	if err := run(context.Background(), []string{"top", "--rss", "--page", "2"}, &out, &errBuf); err == nil {
		t.Fatalf("expected error on --rss with --page 2")
	}

	out.Reset()
	errBuf.Reset()
	err = run(context.Background(), []string{
		"--base-url", upstream.URL, "--delay", "-1ns",
		"search", "--", "--help",
	}, &out, &errBuf)
	if err != nil {
		t.Fatalf("search -- --help should search literal '--help', got err=%v", err)
	}
}

func TestCLISearchCommentsFocusAndBookmarks(t *testing.T) {
	bmPath := filepath.Join(t.TempDir(), "bookmarks.json")
	t.Setenv("MZ_BOOKMARKS_FILE", bmPath)

	var lastThreadURI string
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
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
						<div class="body">Using T3-Code every day.</div>
					</div></div>
				</article>
			</main></body></html>`))
		case "/search":
			_, _ = w.Write([]byte(`<!doctype html><html><body><main id="main">
				<article class="story" id="i29"><div class="score"><b>9</b></div><div class="story-main"><h2><a class="headline" href="/item/29">T3Code Launch</a></h2></div></article>
				<article class="story" id="i30"><div class="score"><b>3</b></div><div class="story-main"><h2><a class="headline" href="/item/30">Legacy Code</a></h2></div></article>
			</main></body></html>`))
		case "/item/29":
			lastThreadURI = r.URL.RequestURI()
			if r.URL.Query().Get("show") == "new" && r.URL.Query().Get("since") == "10" {
				_, _ = w.Write([]byte(`<!doctype html><html><body><main id="main">
					<section class="lead"><article class="story" id="i29"><div class="score"><b>9</b></div><div class="story-main"><h2><a class="headline" href="/item/29">Coding Agents</a></h2></div></article></section>
					<div class="bar thread-tabs" data-thread="29" data-latest="18" data-since="10"></div>
					<section class="comments">
						<article class="comment" id="c60" data-seq="18">
							<div class="comment-row"><div class="score"><b>4</b></div><div class="comment-content"><div class="meta"><a class="author" href="/u/bob">bob</a></div><div class="body">New reply after resume</div></div></div>
						</article>
					</section>
				</main></body></html>`))
				return
			}
			_, _ = w.Write([]byte(`<!doctype html><html><body><main id="main">
				<section class="lead"><article class="story" id="i29"><div class="score"><b>9</b></div><div class="story-main"><h2><a class="headline" href="/item/29">Coding Agents</a></h2></div></article></section>
				<div class="bar thread-tabs" data-thread="29" data-latest="10" data-since="0"></div>
				<section class="comments">
					<article class="comment" id="c40" data-seq="1">
						<div class="comment-row"><div class="score"><b>2</b></div><div class="comment-content"><div class="meta"><a class="author" href="/u/root">root</a></div><div class="body">Ancestor</div></div></div>
						<div class="branch">
							<article class="comment" id="c47" data-seq="10">
								<div class="comment-row"><div class="score"><b>5</b></div><div class="comment-content"><div class="meta"><a class="author" href="/u/alice">alice</a></div><div class="body">Using T3-Code every day.</div></div></div>
							</article>
						</div>
					</article>
					<article class="comment" id="c99" data-seq="9">
						<div class="comment-row"><div class="score"><b>1</b></div><div class="comment-content"><div class="meta"><a class="author" href="/u/other">other</a></div><div class="body">Other branch</div></div></div>
					</article>
				</section>
			</main></body></html>`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer upstream.Close()

	runCLI := func(args ...string) (string, error) {
		var out, errBuf bytes.Buffer
		full := append([]string{"--base-url", upstream.URL, "--delay", "-1ns"}, args...)
		err := run(context.Background(), full, &out, &errBuf)
		return out.String(), err
	}

	if _, err := runCLI("search", "T3 Code", "--comments", "--all"); err == nil {
		t.Fatalf("expected error combining --comments and --all")
	}
	if _, err := runCLI("search", "T3 Code", "--comments", "--pages", "11"); err == nil {
		t.Fatalf("expected error on --pages 11")
	}

	out, err := runCLI("search", "T3 Code", "--comments", "--pages", "2", "--expand", "1")
	if err != nil {
		t.Fatalf("search --comments failed: %v", err)
	}
	if !strings.Contains(out, "Scanned 1 comments across 1 pages") || !strings.Contains(out, "Using T3-Code every day.") {
		t.Fatalf("unexpected search --comments output:\n%s", out)
	}

	out, err = runCLI("search", "T3 Code", "--all", "--json")
	if err != nil {
		t.Fatalf("search --all --json failed: %v", err)
	}
	var allRes mz.AllSearchResult
	if err := json.Unmarshal([]byte(out), &allRes); err != nil {
		t.Fatalf("unmarshal all search json: %v", err)
	}
	if len(allRes.Titles.Stories) != 1 || allRes.Titles.Stories[0].ID != 29 || allRes.Comments.TotalMatches != 1 {
		t.Fatalf("unexpected --all search result: %+v", allRes)
	}

	if _, err := runCLI("thread", "https://macchinazero.com/item/29?focus=47#c47", "--comment", "99"); err == nil {
		t.Fatalf("expected error on conflicting URL comment ID and --comment")
	}
	if _, err := runCLI("thread", "29", "--comment", "47", "--resume"); err == nil {
		t.Fatalf("expected error combining --comment and --resume")
	}
	if _, err := runCLI("thread", "29", "--resume", "--since", "5"); err == nil {
		t.Fatalf("expected error combining --resume and --since")
	}

	out, err = runCLI("thread", "https://macchinazero.com/item/29?focus=47#c47")
	if err != nil {
		t.Fatalf("thread URL focus failed: %v", err)
	}
	if lastThreadURI != "/item/29?focus=47" || !strings.Contains(out, "[FOCUSED]") || strings.Contains(out, "Other branch") {
		t.Fatalf("unexpected focused output (uri=%q):\n%s", lastThreadURI, out)
	}

	out, err = runCLI("thread", "29", "--resume", "--json")
	if err != nil {
		t.Fatalf("first thread --resume failed: %v", err)
	}
	var firstTh mz.Thread
	if err := json.Unmarshal([]byte(out), &firstTh); err != nil {
		t.Fatalf("unmarshal first resumed thread: %v", err)
	}
	if firstTh.ResumedFrom != 0 || firstTh.MaxSeq != 10 {
		t.Fatalf("expected initial resume to fetch full thread with MaxSeq=10, got %+v", firstTh)
	}

	out, err = runCLI("thread", "29", "--resume", "--json")
	if err != nil {
		t.Fatalf("second thread --resume failed: %v", err)
	}
	var secondTh mz.Thread
	if err := json.Unmarshal([]byte(out), &secondTh); err != nil {
		t.Fatalf("unmarshal second resumed thread: %v", err)
	}
	if secondTh.ResumedFrom != 10 || secondTh.MaxSeq != 18 || !strings.Contains(lastThreadURI, "since=10") {
		t.Fatalf("expected second resume to fetch since=10 and return seq=18 (uri=%q): %+v", lastThreadURI, secondTh)
	}

	out, err = runCLI("bookmarks", "--json")
	if err != nil {
		t.Fatalf("bookmarks --json failed: %v", err)
	}
	var bms []mz.Bookmark
	if err := json.Unmarshal([]byte(out), &bms); err != nil {
		t.Fatalf("unmarshal bookmarks json: %v", err)
	}
	if len(bms) != 1 || bms[0].ThreadID != 29 || bms[0].LastSeq != 18 {
		t.Fatalf("expected updated bookmark at seq=18, got %+v", bms)
	}

	out, err = runCLI("bookmarks", "--delete", "29")
	if err != nil || !strings.Contains(out, "Deleted bookmark for thread #29") {
		t.Fatalf("bookmarks --delete 29 failed: err=%v out=%q", err, out)
	}

	out, err = runCLI("bookmarks")
	if err != nil || !strings.Contains(out, "No saved bookmarks.") {
		t.Fatalf("expected empty bookmarks after delete, got err=%v out=%q", err, out)
	}
}

func TestCLIResumeDoesNotAdvancePastMultiPageUnread(t *testing.T) {
	t.Setenv("MZ_BOOKMARKS_FILE", filepath.Join(t.TempDir(), "bookmarks.json"))

	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if r.URL.Path == "/item/88" && q.Get("show") == "new" && q.Get("since") == "10" {
			if q.Get("page") == "2" {
				_, _ = w.Write([]byte(`<!doctype html><html><body><main id="main">
					<section class="lead"><article class="story" id="i88"><div class="score"><b>5</b></div><div class="story-main"><h2><a class="headline" href="/item/88">Busy</a></h2></div></article></section>
					<div class="bar thread-tabs" data-thread="88" data-latest="112" data-since="10"></div>
					<section class="comments">
						<article class="comment" id="c11" data-seq="11"><div class="comment-row"><div class="score"><b>1</b></div><div class="comment-content"><div class="meta"><a class="author" href="/u/a">a</a></div><div class="body">older unread</div></div></div></article>
					</section>
				</main></body></html>`))
				return
			}
			_, _ = w.Write([]byte(`<!doctype html><html><body><main id="main">
				<section class="lead"><article class="story" id="i88"><div class="score"><b>5</b></div><div class="story-main"><h2><a class="headline" href="/item/88">Busy</a></h2></div></article></section>
				<div class="bar thread-tabs" data-thread="88" data-latest="112" data-since="10"></div>
				<section class="comments">
					<article class="comment" id="c112" data-seq="112"><div class="comment-row"><div class="score"><b>1</b></div><div class="comment-content"><div class="meta"><a class="author" href="/u/b">b</a></div><div class="body">newest unread</div></div></div></article>
				</section>
				<div class="pager"><a href="/item/88?show=new&amp;since=10&amp;page=2">More →</a></div>
			</main></body></html>`))
			return
		}
		http.NotFound(w, r)
	}))
	defer upstream.Close()

	store, err := mz.DefaultBookmarkStore()
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Upsert(mz.Bookmark{ThreadID: 88, Title: "Busy", LastSeq: 10}); err != nil {
		t.Fatal(err)
	}

	var out, errBuf bytes.Buffer
	if err := run(context.Background(), []string{"--base-url", upstream.URL, "--delay", "-1ns", "thread", "88", "--resume", "--json"}, &out, &errBuf); err != nil {
		t.Fatalf("resume page 1 failed: %v", err)
	}
	if !strings.Contains(errBuf.String(), "not advanced") {
		t.Fatalf("expected stderr warning that bookmark was not advanced, got %q", errBuf.String())
	}
	bm, ok, _ := store.Get(88)
	if !ok || bm.LastSeq != 10 {
		t.Fatalf("bookmark must remain at 10 when HasNext is true, got %+v", bm)
	}

	out.Reset()
	errBuf.Reset()
	if err := run(context.Background(), []string{"--base-url", upstream.URL, "--delay", "-1ns", "thread", "88", "--resume", "--all", "--json"}, &out, &errBuf); err != nil {
		t.Fatalf("resume --all failed: %v", err)
	}
	var full mz.Thread
	if err := json.Unmarshal(out.Bytes(), &full); err != nil {
		t.Fatalf("unmarshal full unread: %v", err)
	}
	if len(full.Comments) != 2 {
		t.Fatalf("expected 2 unread comments across 2 pages, got %d", len(full.Comments))
	}
	bm, _, _ = store.Get(88)
	if bm.LastSeq != 112 {
		t.Fatalf("bookmark should advance to 112 after --resume --all drains all pages, got %+v", bm)
	}
}
