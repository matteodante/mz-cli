package mz

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func TestConcurrentBookmarkUpsertsPreserveAllEntries(t *testing.T) {
	store := NewBookmarkStore(filepath.Join(t.TempDir(), "bookmarks.json"))
	const n = 15
	var wg sync.WaitGroup
	errs := make(chan error, n)
	for i := 1; i <= n; i++ {
		wg.Add(1)
		go func(id int64) {
			defer wg.Done()
			if err := store.Upsert(Bookmark{ThreadID: id, LastSeq: id * 10}); err != nil {
				errs <- err
			}
		}(int64(i))
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatalf("concurrent upsert failed: %v", err)
	}
	list, err := store.List()
	if err != nil {
		t.Fatalf("List failed: %v", err)
	}
	if len(list) != n {
		t.Fatalf("expected %d bookmarks after concurrent upserts, got %d", n, len(list))
	}
}

func TestSearchSymbolsVariantsAndNoHTTP400(t *testing.T) {
	if MatchesQuery("Qui c'è un esempio", "C++") {
		t.Fatalf("C++ must not match Italian c'è")
	}
	if MatchesQuery("Uso C# ogni giorno", "C++") {
		t.Fatalf("C++ must not match C#")
	}
	if !MatchesQuery("Scritto in C++20 e C++ moderno", "C++") {
		t.Fatalf("C++ should match standalone C++")
	}
	if !MatchesQuery("GitLab pushes update", "Git Lab") {
		t.Fatalf("Git Lab should match GitLab")
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/search":
			q := r.URL.Query().Get("q")
			if len(q) < 2 {
				http.Error(w, "too short", http.StatusBadRequest)
				return
			}
			if q == "gitlab" {
				_, _ = w.Write([]byte(`<!doctype html><html><body><main id="main">
					<article class="story" id="i116"><div class="score"><b>2</b></div><div class="story-main"><h2><a class="headline" href="/item/116">GitLab Prompt Injection</a></h2><div class="meta"><a class="author" href="/u/a">a</a></div></div><a class="discussion" href="/item/116">0</a></article>
				</main></body></html>`))
				return
			}
			_, _ = w.Write([]byte(`<!doctype html><html><body><main id="main"><div class="empty">None</div></main></body></html>`))
		case "/":
			_, _ = w.Write([]byte(`<!doctype html><html><body><main id="main">
				<article class="story" id="i200"><div class="score"><b>5</b></div><div class="story-main"><h2><a class="headline" href="/item/200">Modern C++ Guide</a></h2><div class="meta"><a class="author" href="/u/a">a</a></div></div><a class="discussion" href="/item/200">0</a></article>
			</main></body></html>`))
		case "/comments":
			_, _ = w.Write([]byte(`<!doctype html><html><body><main id="main">
				<article class="comment" id="c1"><a class="source" href="/item/200">Modern C++ Guide</a><div class="comment-row"><div class="score"><b>1</b></div><div class="comment-content"><div class="meta"><a class="author" href="/u/a">a</a></div><div class="body">Qui c'è un testo e uso C++</div></div></div></article>
			</main></body></html>`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	cl := NewClient(Options{BaseURL: srv.URL, Delay: -1})

	resGit, err := cl.SearchAll(context.Background(), "Git Lab", 1, CommentSearchOptions{Pages: 1, ExpandThreads: -1})
	if err != nil || len(resGit.Titles.Stories) != 1 || resGit.Titles.Stories[0].ID != 116 {
		t.Fatalf("Git Lab SearchAll should match GitLab story 116, got res=%+v err=%v", resGit, err)
	}

	resCpp, err := cl.SearchAll(context.Background(), "C++", 1, CommentSearchOptions{Pages: 1, ExpandThreads: -1})
	if err != nil {
		t.Fatalf("C++ SearchAll must not fail with HTTP 400: %v", err)
	}
	if len(resCpp.Titles.Stories) != 1 || resCpp.Comments.TotalMatches != 1 {
		t.Fatalf("expected 1 title and 1 comment for C++, got titles=%d comments=%d", len(resCpp.Titles.Stories), resCpp.Comments.TotalMatches)
	}
}

func TestThreadFocusReconstructsCrossPageAncestors(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.RequestURI() {
		case "/item/77?focus=2":
			_, _ = w.Write([]byte(`<!doctype html><html><body><main id="main">
				<section class="lead"><article class="story" id="i77"><div class="score"><b>5</b></div><div class="story-main"><h2><a class="headline" href="/item/77">Cross Page</a></h2></div></article></section>
				<section class="comments">
					<article class="comment" id="c2" data-seq="2"><div class="comment-row"><div class="score"><b>1</b></div><div class="comment-content"><div class="meta"><a class="author" href="/u/b">b</a><a href="/item/77?focus=1#c1">parent</a></div><div class="body">reply on p2</div></div></div></article>
				</section>
				<div class="pager"><a href="/item/77">← Previous</a></div>
			</main></body></html>`))
		case "/item/77":
			_, _ = w.Write([]byte(`<!doctype html><html><body><main id="main">
				<section class="lead"><article class="story" id="i77"><div class="score"><b>5</b></div><div class="story-main"><h2><a class="headline" href="/item/77">Cross Page</a></h2></div></article></section>
				<section class="comments">
					<article class="comment" id="c1" data-seq="1"><div class="comment-row"><div class="score"><b>3</b></div><div class="comment-content"><div class="meta"><a class="author" href="/u/a">a</a></div><div class="body">ancestor on p1</div></div></div></article>
				</section>
				<div class="pager"><a href="/item/77?page=2">More →</a></div>
			</main></body></html>`))
		case "/item/77?page=2":
			_, _ = w.Write([]byte(`<!doctype html><html><body><main id="main">
				<section class="lead"><article class="story" id="i77"><div class="score"><b>5</b></div><div class="story-main"><h2><a class="headline" href="/item/77">Cross Page</a></h2></div></article></section>
				<section class="comments">
					<article class="comment" id="c2" data-seq="2"><div class="comment-row"><div class="score"><b>1</b></div><div class="comment-content"><div class="meta"><a class="author" href="/u/b">b</a><a href="/item/77?focus=1#c1">parent</a></div><div class="body">reply on p2</div></div></div></article>
				</section>
			</main></body></html>`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	cl := NewClient(Options{BaseURL: srv.URL, Delay: -1})
	th, err := cl.ThreadFocus(context.Background(), 77, 2)
	if err != nil {
		t.Fatalf("ThreadFocus failed: %v", err)
	}
	if len(th.Comments) != 1 || th.Comments[0].ID != 1 || len(th.Comments[0].Children) != 1 || th.Comments[0].Children[0].ID != 2 {
		t.Fatalf("expected page-1 ancestor #1 -> page-2 target #2, got %+v", th.Comments)
	}
}

func TestParseUserHTMLProductionLayout(t *testing.T) {
	raw := `<!doctype html><html><body><main id="main">
	<div class="bar profile">
		<svg class="avatar"></svg>
		<div>
			<div class="inline">
				<h1><span>antirez</span> <span class="mod-badge" title="Site founder">MOD</span></h1>
				<span>Joined <time title="10 Dec 2026, 14:57 UTC">10 Dec 2026</time> · 34` + "\u00a0" + `published</span>
			</div>
		</div>
	</div>
	</main></body></html>`

	up, err := ParseUserHTML([]byte(raw), DefaultBaseURL, "antirez", 1)
	if err != nil {
		t.Fatalf("ParseUserHTML failed: %v", err)
	}
	if up.Username != "antirez" || !up.IsMod || up.PublishedCount != 34 || up.JoinedAt == nil {
		t.Fatalf("unexpected profile: %+v", up)
	}
}

func TestFormatAllSearchMarkdownShowsNextPageWhenPage1FilteredEmpty(t *testing.T) {
	res := &AllSearchResult{
		Query:  "example",
		Titles: &FeedPage{Query: "example", Stories: []Story{}, HasNext: true, NextPage: 2},
	}
	md := FormatAllSearchMarkdown(res)
	if !strings.Contains(md, "More stories available on page 2.") {
		t.Fatalf("expected next page continuation hint in markdown, got:\n%s", md)
	}
}
