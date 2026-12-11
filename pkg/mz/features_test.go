package mz

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestMatchesQueryVariantsAndBoundaries(t *testing.T) {
	cases := []struct {
		text  string
		query string
		want  bool
	}{
		{"Trying T3 Code today", "T3 Code", true},
		{"Using t3-code on Windows", "T3 Code", true},
		{"Check out t3_code repo", "T3 Code", true},
		{"I switched to T3Code yesterday", "T3 Code", true},
		{"I switched to t3code yesterday", "t3code", true},
		{"Trying T3 Code today", "t3code", true},
		{"Using t3-code on Windows", "t3code", true},
		{"Running t 3 code locally", "t3code", true},
		{"Very good idea", "go", false},
		{"Learning golang today", "go", false},
		{"A nice logo", "go", false},
		{"Written in Go!", "go", true},
		{"(go) is fast", "go", true},
		{"Perché usare città-vecchia", "città vecchia", true},
		{"Some text", "", false},
		{"Some text", "   ---   ", false},
		{"", "go", false},
	}

	for _, tc := range cases {
		if got := MatchesQuery(tc.text, tc.query); got != tc.want {
			t.Errorf("MatchesQuery(%q, %q) = %v, want %v", tc.text, tc.query, got, tc.want)
		}
	}
}

func TestSearchCommentsExpansionDedupAndCoverage(t *testing.T) {
	var requested []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requested = append(requested, r.URL.RequestURI())
		switch r.URL.RequestURI() {
		case "/comments":
			_, _ = w.Write([]byte(`<!doctype html><html><body><main id="main">
				<article class="comment" id="c201">
					<a class="source" href="/item/29">↳ Editor tools</a>
					<div class="comment-row"><div class="score"><b>4</b></div><div class="comment-content">
						<div class="meta">
							<a class="author" href="/u/alice">alice</a>
							<a href="/item/29?focus=201#c201" title="11 Dec 2026, 11:00 UTC">10m ago</a>
						</div>
						<div class="body">I love T3Code for multi-agent work.</div>
					</div></div>
				</article>
				<article class="comment" id="c202">
					<a class="source" href="/item/30">↳ Other topic</a>
					<div class="comment-row"><div class="score"><b>1</b></div><div class="comment-content">
						<div class="meta">
							<a class="author" href="/u/bob">bob</a>
							<a href="/item/30?focus=202#c202" title="11 Dec 2026, 10:00 UTC">1h ago</a>
						</div>
						<div class="body">Unrelated discussion about compilers.</div>
					</div></div>
				</article>
				<div class="pager"><a href="/comments?page=2">More →</a></div>
			</main></body></html>`))
		case "/comments?page=2":
			_, _ = w.Write([]byte(`<!doctype html><html><body><main id="main">
				<article class="comment" id="c190">
					<a class="source" href="/item/31">↳ Second thread</a>
					<div class="comment-row"><div class="score"><b>2</b></div><div class="comment-content">
						<div class="meta">
							<a class="author" href="/u/carol">carol</a>
							<a href="/item/31?focus=190#c190" title="10 Dec 2026, 22:15 UTC">13h ago</a>
						</div>
						<div class="body">Also tried t3-code last week.</div>
					</div></div>
				</article>
			</main></body></html>`))
		case "/item/29":
			_, _ = w.Write([]byte(`<!doctype html><html><body><main id="main">
				<section class="lead"><article class="story" id="i29"><div class="score"><b>12</b></div><div class="story-main"><h2><a class="headline" href="/item/29">Editor tools full title</a></h2></div></article></section>
				<section class="comments">
					<article class="comment" id="c201" data-seq="12">
						<div class="comment-row"><div class="score"><b>4</b></div><div class="comment-content">
							<div class="meta"><a class="author" href="/u/alice">alice</a></div>
							<div class="body">I love T3Code for multi-agent work.</div>
						</div></div>
					</article>
					<article class="comment" id="c199" data-seq="5">
						<div class="comment-row"><div class="score"><b>6</b></div><div class="comment-content">
							<div class="meta"><a class="author" href="/u/dave">dave</a></div>
							<div class="body">Earlier mention of T3 Code in the same thread.</div>
						</div></div>
					</article>
				</section>
			</main></body></html>`))
		case "/item/31":
			_, _ = w.Write([]byte(`<!doctype html><html><body><main id="main">
				<section class="lead"><article class="story" id="i31"><div class="score"><b>3</b></div><div class="story-main"><h2><a class="headline" href="/item/31">Second thread full</a></h2></div></article></section>
				<section class="comments">
					<article class="comment" id="c190" data-seq="2">
						<div class="comment-row"><div class="score"><b>2</b></div><div class="comment-content">
							<div class="meta"><a class="author" href="/u/carol">carol</a></div>
							<div class="body">Also tried t3-code last week.</div>
						</div></div>
					</article>
				</section>
			</main></body></html>`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	cl := NewClient(Options{BaseURL: srv.URL, Delay: -1})
	res, err := cl.SearchComments(context.Background(), "T3 Code", CommentSearchOptions{
		Pages:         5,
		ExpandThreads: 1,
		ThreadPages:   2,
	})
	if err != nil {
		t.Fatalf("SearchComments failed: %v", err)
	}
	if res.PagesScanned != 2 || res.CommentsScanned != 3 || res.ThreadsExpanded != 1 {
		t.Fatalf("unexpected coverage: pages=%d comments=%d expanded=%d", res.PagesScanned, res.CommentsScanned, res.ThreadsExpanded)
	}
	if res.OldestCommentAt == nil || res.OldestCommentAt.Format("2006-01-02 15:04") != "2026-12-10 22:15" {
		t.Fatalf("unexpected oldest_comment_at: %v", res.OldestCommentAt)
	}
	if res.TotalMatches != 3 || len(res.Threads) != 2 {
		t.Fatalf("expected 3 matches across 2 threads, got %d across %d", res.TotalMatches, len(res.Threads))
	}

	th0 := res.Threads[0]
	if th0.ThreadID != 29 || !th0.Expanded || th0.ThreadTitle != "Editor tools full title" {
		t.Fatalf("unexpected first thread group: %+v", th0)
	}
	if len(th0.Matches) != 2 || th0.Matches[0].ID != 199 || th0.Matches[0].Seq != 5 || th0.Matches[1].ID != 201 || th0.Matches[1].Seq != 12 {
		t.Fatalf("expected deduplicated matches sorted by seq asc (199 then 201), got %+v", th0.Matches)
	}

	th1 := res.Threads[1]
	if th1.ThreadID != 31 || th1.Expanded || len(th1.Matches) != 1 {
		t.Fatalf("second thread should not have been expanded (expand=1), got %+v", th1)
	}

	human := FormatCommentSearchHuman(res)
	md := FormatCommentSearchMarkdown(res)
	for name, out := range map[string]string{"human": human, "markdown": md} {
		if !strings.Contains(out, "Scanned 3 comments across 2 pages (oldest 2026-12-10 22:15Z); expanded 1 threads.") {
			t.Fatalf("%s output missing coverage line: %q", name, out)
		}
	}

	emptyRes, err := cl.SearchComments(context.Background(), "nonexistentterm", CommentSearchOptions{Pages: 2, ExpandThreads: -1})
	if err != nil {
		t.Fatalf("empty SearchComments failed: %v", err)
	}
	if emptyRes.TotalMatches != 0 || emptyRes.ThreadsExpanded != 0 {
		t.Fatalf("expected 0 matches and 0 expanded, got %+v", emptyRes)
	}
	if !strings.Contains(FormatCommentSearchHuman(emptyRes), "Scanned 3 comments across 2 pages") {
		t.Fatalf("zero-match human output must still include coverage metadata")
	}
	if !strings.Contains(FormatCommentSearchMarkdown(emptyRes), "Scanned 3 comments across 2 pages") {
		t.Fatalf("zero-match markdown output must still include coverage metadata")
	}
}

func TestSearchAllUsesLongestTokenAndFiltersTitles(t *testing.T) {
	var searchQueries []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/search":
			searchQueries = append(searchQueries, r.URL.Query().Get("q"))
			_, _ = w.Write([]byte(`<!doctype html><html><body><main id="main">
				<article class="story" id="i10"><div class="score"><b>5</b></div><div class="story-main"><h2><a class="headline" href="/item/10">Clean Code Principles</a></h2></div></article>
				<article class="story" id="i11"><div class="score"><b>9</b></div><div class="story-main"><h2><a class="headline" href="/item/11">T3Code 1.0 Released</a></h2></div></article>
			</main></body></html>`))
		case "/comments":
			_, _ = w.Write([]byte(`<!doctype html><html><body><main id="main"></main></body></html>`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	cl := NewClient(Options{BaseURL: srv.URL, Delay: -1})
	res, err := cl.SearchAll(context.Background(), "T3 Code", 1, CommentSearchOptions{Pages: 1, ExpandThreads: -1})
	if err != nil {
		t.Fatalf("SearchAll failed: %v", err)
	}
	if strings.Join(searchQueries, ",") != "code,t3code" {
		t.Fatalf("expected upstream queries [code, t3code], got %v", searchQueries)
	}
	if len(res.Titles.Stories) != 1 || res.Titles.Stories[0].ID != 11 {
		t.Fatalf("expected title results filtered to T3Code story #11, got %+v", res.Titles.Stories)
	}
	if res.Titles.Query != "T3 Code" {
		t.Fatalf("expected full query preserved on Titles, got %q", res.Titles.Query)
	}
}

func TestParseThreadTarget(t *testing.T) {
	valid := []struct {
		raw       string
		threadID  int64
		commentID int64
	}{
		{"29", 29, 0},
		{" 29 ", 29, 0},
		{"https://macchinazero.com/item/29", 29, 0},
		{"https://macchinazero.com/item/29/", 29, 0},
		{"/item/29", 29, 0},
		{"https://macchinazero.com/item/29?focus=47#c47", 29, 47},
		{"/item/29#c47", 29, 47},
		{"/item/29?focus=47", 29, 47},
	}
	for _, tc := range valid {
		tid, cid, err := ParseThreadTarget(tc.raw)
		if err != nil || tid != tc.threadID || cid != tc.commentID {
			t.Errorf("ParseThreadTarget(%q) = (%d, %d, %v), want (%d, %d, nil)", tc.raw, tid, cid, err, tc.threadID, tc.commentID)
		}
	}

	invalid := []string{
		"",
		"0",
		"-5",
		"+29",
		"some title text",
		"item/29",
		"https://macchinazero.com/u/antirez",
		"ftp://macchinazero.com/item/29",
		"https://macchinazero.com/item/29?focus=47#c99",
		"/item/29?focus=0",
		"/item/29#c0",
		"/item/29#other",
	}
	for _, raw := range invalid {
		if tid, cid, err := ParseThreadTarget(raw); err == nil {
			t.Errorf("ParseThreadTarget(%q) unexpectedly succeeded: (%d, %d)", raw, tid, cid)
		}
	}
}

func TestThreadFocusPrunesBranchAndMarksFocused(t *testing.T) {
	var gotURI string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotURI = r.URL.RequestURI()
		_, _ = w.Write([]byte(`<!doctype html><html><body><main id="main">
			<section class="lead"><article class="story" id="i29"><div class="score"><b>10</b></div><div class="story-main"><h2><a class="headline" href="/item/29">Deep Thread</a></h2></div></article></section>
			<section class="comments">
				<article class="comment" id="c10" data-seq="1">
					<div class="comment-row"><div class="score"><b>5</b></div><div class="comment-content"><div class="meta"><a class="author" href="/u/root1">root1</a></div><div class="body">root ancestor</div></div></div>
					<div class="branch">
						<article class="comment" id="c11" data-seq="2">
							<div class="comment-row"><div class="score"><b>1</b></div><div class="comment-content"><div class="meta"><a class="author" href="/u/sib">sib</a></div><div class="body">unrelated sibling</div></div></div>
						</article>
						<article class="comment" id="c47" data-seq="3">
							<div class="comment-row"><div class="score"><b>8</b></div><div class="comment-content"><div class="meta"><a class="author" href="/u/target">target</a><span class="tag">OP</span></div><div class="body">target comment</div></div></div>
							<div class="branch">
								<article class="comment" id="c48" data-seq="4">
									<div class="comment-row"><div class="score"><b>2</b></div><div class="comment-content"><div class="meta"><a class="author" href="/u/child">child</a></div><div class="body">reply to target</div></div></div>
								</article>
							</div>
						</article>
					</div>
				</article>
				<article class="comment" id="c99" data-seq="50">
					<div class="comment-row"><div class="score"><b>1</b></div><div class="comment-content"><div class="meta"><a class="author" href="/u/other">other</a></div><div class="body">other root</div></div></div>
				</article>
			</section>
		</main></body></html>`))
	}))
	defer srv.Close()

	cl := NewClient(Options{BaseURL: srv.URL, Delay: -1})
	th, err := cl.ThreadFocus(context.Background(), 29, 47)
	if err != nil {
		t.Fatalf("ThreadFocus failed: %v", err)
	}
	if gotURI != "/item/29?focus=47" {
		t.Fatalf("expected request to /item/29?focus=47, got %q", gotURI)
	}
	if th.FocusedCommentID != 47 || th.CommentTotal != 3 || th.MaxSeq != 4 || th.HasNext {
		t.Fatalf("unexpected focused metadata: focus=%d total=%d maxSeq=%d hasNext=%v", th.FocusedCommentID, th.CommentTotal, th.MaxSeq, th.HasNext)
	}
	if len(th.Comments) != 1 || th.Comments[0].ID != 10 {
		t.Fatalf("expected only ancestor root #10, got %+v", th.Comments)
	}
	if len(th.Comments[0].Children) != 1 || th.Comments[0].Children[0].ID != 47 {
		t.Fatalf("expected sibling #11 pruned leaving only #47, got %+v", th.Comments[0].Children)
	}
	if len(th.Comments[0].Children[0].Children) != 1 || th.Comments[0].Children[0].Children[0].ID != 48 {
		t.Fatalf("expected #47's child #48 preserved, got %+v", th.Comments[0].Children[0].Children)
	}

	md := FormatThreadMarkdown(th)
	if !strings.Contains(md, "**target** [OP] [FOCUSED]") {
		t.Fatalf("expected [FOCUSED] badge on target comment in markdown, got:\n%s", md)
	}
	if strings.Contains(md, "unrelated sibling") || strings.Contains(md, "other root") {
		t.Fatalf("pruned comments leaked into markdown:\n%s", md)
	}

	if _, err := cl.ThreadFocus(context.Background(), 29, 9999); err == nil || !strings.Contains(err.Error(), "comment 9999 not found in thread 29") {
		t.Fatalf("expected not-found error for missing comment, got %v", err)
	}
}

func TestBookmarkStoreCRUDAndAtomicOverwrite(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "nested", "bookmarks.json")
	store := NewBookmarkStore(path)

	items, err := store.Load()
	if err != nil || len(items) != 0 {
		t.Fatalf("missing file should return empty map, got %v err=%v", items, err)
	}

	t1 := time.Date(2026, 12, 11, 9, 0, 0, 0, time.UTC)
	t2 := time.Date(2026, 12, 11, 10, 0, 0, 0, time.UTC)
	if err := store.Upsert(Bookmark{ThreadID: 29, Title: "First", Link: "https://macchinazero.com/item/29", LastSeq: 10, UpdatedAt: t1}); err != nil {
		t.Fatalf("first Upsert failed: %v", err)
	}
	if err := store.Upsert(Bookmark{ThreadID: 30, Title: "Second", Link: "https://macchinazero.com/item/30", LastSeq: 20, UpdatedAt: t2}); err != nil {
		t.Fatalf("second Upsert (overwrite) failed: %v", err)
	}

	list, err := store.List()
	if err != nil || len(list) != 2 || list[0].ThreadID != 30 || list[1].ThreadID != 29 {
		t.Fatalf("expected bookmarks sorted by UpdatedAt desc (#30 then #29), got %+v err=%v", list, err)
	}

	deleted, err := store.Delete(29)
	if err != nil || !deleted {
		t.Fatalf("expected Delete(29) to return true, got %v err=%v", deleted, err)
	}
	deletedAgain, err := store.Delete(29)
	if err != nil || deletedAgain {
		t.Fatalf("expected second Delete(29) to return false, got %v err=%v", deletedAgain, err)
	}

	t.Setenv("MZ_BOOKMARKS_FILE", path)
	defStore, err := DefaultBookmarkStore()
	if err != nil || defStore.Path != path {
		t.Fatalf("DefaultBookmarkStore should respect MZ_BOOKMARKS_FILE, got %+v err=%v", defStore, err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("expected bookmark file on disk: %v", err)
	}
}
