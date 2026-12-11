package mz

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const sampleFeedHTML = `<!doctype html>
<html>
<head><title>Top · Macchina Zero</title></head>
<body>
<main id="main">
  <div class="fresh"><b>Just posted</b><a href="/item/301">Fresh Link</a></div>
  <article class="story pinned" id="i27">
    <div class="score "><b>14</b></div>
    <div class="story-main">
      <h2><span class="pin-badge">Pinned</span> <a class="headline" href="/item/27">[META] Feedback</a></h2>
      <div class="meta">
        <a class="author" href="/u/antirez"><svg class="avatar"></svg> antirez<span class="mod-badge">MOD</span></a>
        <span class="dot">·</span>
        <a href="/item/27" title="11 Dec 2026, 08:55 UTC">2h ago</a>
      </div>
    </div>
    <a class="discussion" href="/item/27" aria-label="44 comments">44</a>
  </article>
  <article class="story" id="i204">
    <div class="score "><b>9</b></div>
    <div class="story-main">
      <h2><a class="headline" href="https://github.com/example/proj">Cool Go Tool</a> <span class="domain">github.com</span></h2>
      <div class="meta">
        <span class="author"><svg class="avatar"></svg> anon-42</span>
        <span class="dot">·</span>
        <a href="/item/204" title="11 Dec 2026, 11:32 UTC">5m ago</a>
        <span class="dot">·</span>
        <a class="tag" href="/s/opensource">#opensource</a>
        <span>edited</span>
      </div>
    </div>
    <a class="discussion" href="/item/204" aria-label="7 comments">7</a>
  </article>
  <div class="pager"><a href="/?page=2">More →</a></div>
</main>
</body>
</html>`

const sampleThreadHTML = `<!doctype html>
<html>
<head><title>[META] Feedback · Macchina Zero</title></head>
<body>
<main id="main">
  <section class="lead">
    <article class="story pinned" id="i27">
      <div class="score "><b>14</b></div>
      <div class="story-main">
        <h2><a class="headline" href="/item/27">[META] Feedback</a></h2>
        <div class="meta">
          <a class="author" href="/u/antirez">antirez<span class="mod-badge">MOD</span></a>
          <a href="/item/27" title="11 Dec 2026, 08:55 UTC">2h ago</a>
        </div>
      </div>
      <a class="discussion" href="/item/27">2</a>
    </article>
    <div class="body">Welcome to Macchina Zero.<br><q>Keep it simple.</q></div>
  </section>
  <div class="bar thread-tabs" data-thread="27" data-latest="50" data-since="0"></div>
  <section class="comments">
    <article class="comment" id="c47" data-seq="42">
      <div class="comment-row">
        <div class="score "><b>5</b></div>
        <div class="comment-content">
          <div class="meta">
            <a class="author" href="/u/zorinik"><svg></svg> zorinik</a>
            <a href="/item/27?focus=47#c47" title="11 Dec 2026, 10:08 UTC">1h ago</a>
          </div>
          <div class="body">Bel posto :)</div>
          <div class="comment-controls">
            <div class="actions">
              <span class="reaction-counts" role="group">
                <span role="img" data-tip="Love" aria-label="Love, 7">7</span>
                <span role="img" data-tip="Insightful" aria-label="Insightful, 2">2</span>
              </span>
            </div>
          </div>
        </div>
      </div>
      <div class="branch">
        <article class="comment" id="c48" data-seq="45">
          <div class="comment-row">
            <div class="score "><b>3</b></div>
            <div class="comment-content">
              <div class="meta">
                <a class="author" href="/u/antirez">antirez<span class="mod-badge">MOD</span></a>
                <a href="/item/27?focus=48#c48" title="11 Dec 2026, 10:15 UTC">55m ago</a>
                <span class="tag">OP</span>
                <a href="/item/27?focus=47#c47">parent</a>
              </div>
              <div class="body">Grazie!</div>
            </div>
          </div>
        </article>
      </div>
    </article>
    <article class="comment" id="c49">
      <div class="tombstone">[deleted by user]</div>
    </article>
  </section>
</main>
</body>
</html>`

const sampleRSS = `<?xml version="1.0" encoding="UTF-8"?>
<rss version="2.0" xmlns:dc="http://purl.org/dc/elements/1.1/">
<channel>
  <title>Macchina Zero · Front page</title>
  <link>https://macchinazero.com/</link>
  <item>
    <title>Cora AI agents</title>
    <link>https://usecora.space/</link>
    <comments>https://macchinazero.com/item/197</comments>
    <guid isPermaLink="true">https://macchinazero.com/item/197</guid>
    <pubDate>Fri, 11 Dec 2026 11:27:58 +0000</pubDate>
    <dc:creator>primocora</dc:creator>
    <category>ai</category>
    <description>Hello world!&lt;br&gt;&lt;br&gt;&lt;a href="https://macchinazero.com/item/197"&gt;Discussion on Macchina Zero&lt;/a&gt;</description>
  </item>
</channel>
</rss>`

func TestParseFeedHTML(t *testing.T) {
	fp, err := ParseFeedHTML([]byte(sampleFeedHTML), DefaultBaseURL, "top", "/", 1)
	if err != nil {
		t.Fatalf("ParseFeedHTML error: %v", err)
	}
	if len(fp.Stories) != 2 {
		t.Fatalf("expected 2 stories, got %d", len(fp.Stories))
	}
	if len(fp.Fresh) != 1 || fp.Fresh[0].ID != 301 {
		t.Fatalf("unexpected fresh: %+v", fp.Fresh)
	}
	if !fp.HasNext || fp.NextPage != 2 {
		t.Fatalf("expected NextPage=2, got hasNext=%v next=%d", fp.HasNext, fp.NextPage)
	}

	page2HTML := `<!doctype html><html><body><main id="main"><div class="pager"><a href="/">← Previous</a></div></main></body></html>`
	fp2, err := ParseFeedHTML([]byte(page2HTML), DefaultBaseURL, "top", "/?page=2", 2)
	if err != nil || !fp2.HasPrev || fp2.PrevPage != 1 {
		t.Fatalf("page 2 previous link without ?page= should yield PrevPage=1, got hasPrev=%v prev=%d err=%v", fp2.HasPrev, fp2.PrevPage, err)
	}

	if _, err := ParseFeedHTML([]byte(`<html><body><h1>Maintenance</h1></body></html>`), DefaultBaseURL, "top", "/", 1); err == nil {
		t.Fatalf("expected error on HTML page missing <main id=\"main\">")
	}

	s0 := fp.Stories[0]
	if s0.ID != 27 || !s0.Pinned || s0.Author != "antirez" || !s0.AuthorIsMod || s0.Score != 14 || s0.CommentCount != 44 {
		t.Fatalf("unexpected story[0]: %+v", s0)
	}
	if s0.CreatedAt == nil || s0.CreatedAt.Format("2006-01-02 15:04") != "2026-12-11 08:55" {
		t.Fatalf("unexpected created_at: %v", s0.CreatedAt)
	}

	s1 := fp.Stories[1]
	if s1.ID != 204 || !s1.Anonymous || s1.Author != "anon-42" || s1.Community != "opensource" || !s1.Edited || s1.Domain != "github.com" {
		t.Fatalf("unexpected story[1]: %+v", s1)
	}
}

func TestParseThreadHTML(t *testing.T) {
	th, err := ParseThreadHTML([]byte(sampleThreadHTML), DefaultBaseURL, 1)
	if err != nil {
		t.Fatalf("ParseThreadHTML error: %v", err)
	}
	if th.Story.ID != 27 || th.LatestSeq != 50 || th.MaxSeq != 45 || th.CommentTotal != 3 {
		t.Fatalf("unexpected thread header: id=%d latest=%d max=%d total=%d", th.Story.ID, th.LatestSeq, th.MaxSeq, th.CommentTotal)
	}
	if len(th.Comments) != 2 {
		t.Fatalf("expected 2 root comments, got %d", len(th.Comments))
	}
	c0 := th.Comments[0]
	if c0.ID != 47 || c0.Seq != 42 || c0.Author != "zorinik" || c0.Reactions == nil || c0.Reactions.Love != 7 || c0.Reactions.Insightful != 2 {
		t.Fatalf("unexpected root comment: %+v", c0)
	}
	if len(c0.Children) != 1 {
		t.Fatalf("expected 1 child reply, got %d", len(c0.Children))
	}
	reply := c0.Children[0]
	if reply.ID != 48 || reply.ParentID != 47 || reply.Depth != 1 || !reply.IsOP || !reply.AuthorIsMod {
		t.Fatalf("unexpected reply: %+v", reply)
	}
	if !th.Comments[1].Deleted {
		t.Fatalf("expected second root comment to be deleted tombstone")
	}
	flat := FlattenComments(th.Comments)
	if len(flat) != 3 {
		t.Fatalf("expected 3 flattened comments, got %d", len(flat))
	}
}

func TestParseFeedRSS(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/top/rss":
			w.Header().Set("Content-Type", "application/rss+xml")
			_, _ = w.Write([]byte(sampleRSS))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	cl := NewClient(Options{
		BaseURL: srv.URL,
		Delay:   -1,
	})

	fp, err := cl.TopRSS(context.Background())
	if err != nil {
		t.Fatalf("TopRSS error: %v", err)
	}
	if fp.Source != "top-rss" {
		t.Fatalf("expected top-rss source, got %s", fp.Source)
	}
	if len(fp.Stories) != 1 || fp.Stories[0].ID != 197 || fp.Stories[0].Community != "ai" {
		t.Fatalf("unexpected rss story: %+v", fp.Stories[0])
	}
	if fp.Stories[0].BodyText != "Hello world!" {
		t.Fatalf("expected cleaned RSS body text, got %q", fp.Stories[0].BodyText)
	}

	selfPostRSS := `<?xml version="1.0" encoding="UTF-8"?><rss version="2.0"><channel><item>
		<title>Ask MZ</title>
		<link>https://macchinazero.com/item/198</link>
		<comments>https://macchinazero.com/item/198</comments>
	</item></channel></rss>`
	fpSelf, err := ParseFeedRSS([]byte(selfPostRSS), "http://127.0.0.1:9999", "top-rss", "/top/rss")
	if err != nil || len(fpSelf.Stories) != 1 || fpSelf.Stories[0].URL != "" || fpSelf.Stories[0].Domain != "" {
		t.Fatalf("text-only RSS story should have empty URL and Domain regardless of baseURL, got %+v err=%v", fpSelf, err)
	}

	cpRSS := &CommentsPage{
		Source:   "comments-rss",
		Title:    "Macchina Zero · Comments",
		Page:     1,
		Comments: []Comment{{ID: 5, Author: "alice", BodyText: "hi", Link: "https://macchinazero.com/item/1#c5"}},
	}
	if md := FormatCommentsMarkdown(cpRSS); strings.Contains(md, "0 pts") {
		t.Fatalf("comments-rss markdown should not display 0 pts, got %q", md)
	}

	if _, err := ParseFeedRSS([]byte(`<html/>`), DefaultBaseURL, "top-rss", "/top/rss"); err == nil {
		t.Fatalf("expected error on unrelated XML without <rss><channel>")
	}
}

func TestThreadAllReattachesCrossPageReplies(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.RequestURI() {
		case "/item/50":
			_, _ = w.Write([]byte(`<!doctype html><html><body><main id="main">
				<section class="lead"><article class="story" id="i50"><div class="score"><b>5</b></div><div class="story-main"><h2><a class="headline" href="/item/50">Big Thread</a></h2></div></article></section>
				<section class="comments">
					<article class="comment" id="c1" data-seq="1"><div class="comment-row"><div class="score"><b>2</b></div><div class="comment-content"><div class="meta"><a class="author" href="/u/a">a</a></div><div class="body">root on p1</div></div></div></article>
				</section>
				<div class="pager"><a href="/item/50?page=2">More →</a></div>
			</main></body></html>`))
		case "/item/50?page=2":
			_, _ = w.Write([]byte(`<!doctype html><html><body><main id="main">
				<section class="lead"><article class="story" id="i50"><div class="score"><b>5</b></div><div class="story-main"><h2><a class="headline" href="/item/50">Big Thread</a></h2></div></article></section>
				<section class="comments">
					<article class="comment" id="c2" data-seq="2"><div class="comment-row"><div class="score"><b>1</b></div><div class="comment-content"><div class="meta"><a class="author" href="/u/b">b</a><a href="/item/50?focus=1#c1">parent</a></div><div class="body">reply on p2</div></div></div></article>
				</section>
			</main></body></html>`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	cl := NewClient(Options{BaseURL: srv.URL, Delay: -1})
	th, err := cl.ThreadAll(context.Background(), 50, 5)
	if err != nil {
		t.Fatalf("ThreadAll failed: %v", err)
	}
	if len(th.Comments) != 1 || len(th.Comments[0].Children) != 1 || th.Comments[0].Children[0].ID != 2 || th.Comments[0].Children[0].Depth != 1 {
		t.Fatalf("cross-page reply was not reattached under parent: %+v", th.Comments)
	}
}
