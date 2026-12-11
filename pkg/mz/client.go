package mz

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const (
	DefaultBaseURL   = "https://macchinazero.com"
	DefaultUserAgent = "mz-cli/0.1 (+https://github.com/matteodante/mz-cli)"
	DefaultDelay     = 1 * time.Second
	DefaultTimeout   = 20 * time.Second
	MaxBodyBytes     = 8 << 20
)

// Options configures a Macchina Zero HTTP client.
// Delay of 0 uses DefaultDelay; a negative Delay disables pacing.
type Options struct {
	BaseURL    string
	UserAgent  string
	Delay      time.Duration
	Timeout    time.Duration
	MaxRetries int
	HTTPClient *http.Client
}

// Client is a concurrency-safe, rate-limited scraper for Macchina Zero.
type Client struct {
	baseURL    string
	userAgent  string
	delay      time.Duration
	maxRetries int
	httpClient *http.Client

	gate    chan struct{}
	lastReq time.Time
}

// NewClient constructs a Client with safe defaults.
func NewClient(opts Options) *Client {
	base := strings.TrimRight(strings.TrimSpace(opts.BaseURL), "/")
	if base == "" {
		base = DefaultBaseURL
	}
	ua := strings.TrimSpace(opts.UserAgent)
	if ua == "" {
		ua = DefaultUserAgent
	}
	delay := opts.Delay
	if delay == 0 {
		delay = DefaultDelay
	} else if delay < 0 {
		delay = 0
	}
	timeout := opts.Timeout
	if timeout <= 0 {
		timeout = DefaultTimeout
	}
	retries := opts.MaxRetries
	if retries <= 0 {
		retries = 3
	}
	hc := opts.HTTPClient
	if hc == nil {
		// Upstream caches guest pages for 5s only when requests carry no session cookie (http.go).
		hc = &http.Client{Timeout: timeout}
	}
	return &Client{
		baseURL:    base,
		userAgent:  ua,
		delay:      delay,
		maxRetries: retries,
		httpClient: hc,
		gate:       make(chan struct{}, 1),
	}
}

// BaseURL returns the configured upstream base URL.
func (c *Client) BaseURL() string { return c.baseURL }

func (c *Client) waitTurn(ctx context.Context) error {
	if c.delay <= 0 {
		return ctx.Err()
	}
	select {
	case <-ctx.Done():
		return ctx.Err()
	case c.gate <- struct{}{}:
	}
	defer func() { <-c.gate }()

	if !c.lastReq.IsZero() {
		if wait := c.delay - time.Since(c.lastReq); wait > 0 {
			if err := sleepCtx(ctx, wait); err != nil {
				return err
			}
		}
	}
	c.lastReq = time.Now()
	return nil
}

func (c *Client) get(ctx context.Context, path string, accept string) ([]byte, error) {
	fullURL := c.baseURL + path
	var lastErr error

	for attempt := 0; attempt <= c.maxRetries; attempt++ {
		if err := c.waitTurn(ctx); err != nil {
			return nil, err
		}

		req, err := http.NewRequestWithContext(ctx, http.MethodGet, fullURL, nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("User-Agent", c.userAgent)
		if accept != "" {
			req.Header.Set("Accept", accept)
		}

		resp, err := c.httpClient.Do(req)
		if err != nil {
			lastErr = err
			if attempt == c.maxRetries {
				return nil, err
			}
			if err := sleepCtx(ctx, retryWait(attempt, "")); err != nil {
				return nil, err
			}
			continue
		}

		body, readErr := io.ReadAll(io.LimitReader(resp.Body, MaxBodyBytes+1))
		resp.Body.Close()

		if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode == http.StatusServiceUnavailable {
			lastErr = fmt.Errorf("HTTP %d from %s", resp.StatusCode, path)
			if attempt == c.maxRetries {
				return nil, lastErr
			}
			if err := sleepCtx(ctx, retryWait(attempt, resp.Header.Get("Retry-After"))); err != nil {
				return nil, err
			}
			continue
		}

		if readErr != nil {
			return nil, readErr
		}
		if len(body) > MaxBodyBytes {
			return nil, fmt.Errorf("response from %s exceeds %d byte limit", path, MaxBodyBytes)
		}
		if resp.StatusCode != http.StatusOK {
			return nil, fmt.Errorf("HTTP %d from %s", resp.StatusCode, path)
		}
		return body, nil
	}

	return nil, lastErr
}

func retryWait(attempt int, retryAfter string) time.Duration {
	if retryAfter != "" {
		if secs, err := strconv.Atoi(strings.TrimSpace(retryAfter)); err == nil && secs > 0 {
			return time.Duration(min(secs, 120)) * time.Second
		}
		if t, err := http.ParseTime(retryAfter); err == nil {
			if d := time.Until(t); d > 0 {
				return min(d, 120*time.Second)
			}
		}
	}
	return time.Duration(1<<attempt) * time.Second
}

func sleepCtx(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

// Top fetches the front-page stories HTML feed ("/").
func (c *Client) Top(ctx context.Context, page int) (*FeedPage, error) {
	return c.fetchFeedHTML(ctx, "top", "/", page)
}

// New fetches the newest stories HTML feed ("/new").
func (c *Client) New(ctx context.Context, page int) (*FeedPage, error) {
	return c.fetchFeedHTML(ctx, "new", "/new", page)
}

// TopRSS fetches the /top/rss XML feed.
func (c *Client) TopRSS(ctx context.Context) (*FeedPage, error) {
	body, err := c.get(ctx, "/top/rss", "application/rss+xml, application/xml, text/xml")
	if err != nil {
		return nil, err
	}
	return ParseFeedRSS(body, c.baseURL, "top-rss", "/top/rss")
}

// NewRSS fetches the /rss XML feed.
func (c *Client) NewRSS(ctx context.Context) (*FeedPage, error) {
	body, err := c.get(ctx, "/rss", "application/rss+xml, application/xml, text/xml")
	if err != nil {
		return nil, err
	}
	return ParseFeedRSS(body, c.baseURL, "new-rss", "/rss")
}

// CommentsRSS fetches the /comments/rss XML feed.
func (c *Client) CommentsRSS(ctx context.Context) (*CommentsPage, error) {
	body, err := c.get(ctx, "/comments/rss", "application/rss+xml, application/xml, text/xml")
	if err != nil {
		return nil, err
	}
	return ParseCommentsRSS(body, c.baseURL, "/comments/rss")
}

// Comments fetches the global comments HTML page ("/comments").
func (c *Client) Comments(ctx context.Context, page int) (*CommentsPage, error) {
	page = max(page, 1)
	path := "/comments"
	if page > 1 {
		path += "?page=" + strconv.Itoa(page)
	}
	body, err := c.get(ctx, path, "text/html")
	if err != nil {
		return nil, err
	}
	return ParseCommentsHTML(body, c.baseURL, path, page)
}

// Community fetches stories in a specific community ("/s/<name>").
func (c *Client) Community(ctx context.Context, name string, sortNew bool, page int) (*FeedPage, error) {
	name = strings.TrimPrefix(strings.TrimSpace(name), "#")
	if name == "" {
		return nil, fmt.Errorf("community name is required")
	}
	page = max(page, 1)
	q := url.Values{}
	if sortNew {
		q.Set("show", "new")
	}
	if page > 1 {
		q.Set("page", strconv.Itoa(page))
	}
	path := "/s/" + url.PathEscape(name)
	if enc := q.Encode(); enc != "" {
		path += "?" + enc
	}
	body, err := c.get(ctx, path, "text/html")
	if err != nil {
		return nil, err
	}
	src := "community:" + name
	if sortNew {
		src += ":new"
	}
	return ParseFeedHTML(body, c.baseURL, src, path, page)
}

// Communities fetches active communities and open proposals ("/communities").
func (c *Client) Communities(ctx context.Context) (*CommunitiesPage, error) {
	body, err := c.get(ctx, "/communities", "text/html")
	if err != nil {
		return nil, err
	}
	return ParseCommunitiesHTML(body, c.baseURL)
}

// Search searches recent story titles by one keyword ("/search?q=...").
func (c *Client) Search(ctx context.Context, keyword string, page int) (*FeedPage, error) {
	keyword = strings.TrimSpace(keyword)
	if keyword == "" {
		return nil, fmt.Errorf("search keyword is required")
	}
	page = max(page, 1)
	q := url.Values{}
	q.Set("q", keyword)
	if page > 1 {
		q.Set("page", strconv.Itoa(page))
	}
	path := "/search?" + q.Encode()
	body, err := c.get(ctx, path, "text/html")
	if err != nil {
		return nil, err
	}
	fp, err := ParseFeedHTML(body, c.baseURL, "search", path, page)
	if err != nil {
		return nil, err
	}
	fp.Query = keyword
	return fp, nil
}

// ThreadOptions configures Client.FetchThread.
type ThreadOptions struct {
	Page      int
	All       bool
	MaxPages  int
	Since     int64
	CommentID int64
	Flat      bool
}

// ParseThreadTarget parses a numeric thread ID or a full/relative Macchina Zero item/comment URL.
func ParseThreadTarget(raw string) (threadID int64, commentID int64, err error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return 0, 0, fmt.Errorf("thread target is required")
	}

	if !strings.HasPrefix(s, "+") && !strings.HasPrefix(s, "-") {
		if id, parseErr := strconv.ParseInt(s, 10, 64); parseErr == nil {
			if id < 1 {
				return 0, 0, fmt.Errorf("invalid thread id %q: must be >= 1", raw)
			}
			return id, 0, nil
		}
	}

	u, err := url.Parse(s)
	if err != nil {
		return 0, 0, fmt.Errorf("invalid thread target %q: %w", raw, err)
	}
	if u.Scheme != "" || u.Host != "" {
		if (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			return 0, 0, fmt.Errorf("invalid thread target %q: expected numeric ID or /item/<id> URL", raw)
		}
	}

	path := strings.TrimSuffix(u.Path, "/")
	if !strings.HasPrefix(path, "/item/") {
		return 0, 0, fmt.Errorf("invalid thread target %q: expected numeric ID or /item/<id> URL", raw)
	}
	idPart := strings.TrimPrefix(path, "/item/")
	if idPart == "" || strings.Contains(idPart, "/") || strings.HasPrefix(idPart, "+") || strings.HasPrefix(idPart, "-") {
		return 0, 0, fmt.Errorf("invalid thread target %q: expected numeric ID or /item/<id> URL", raw)
	}
	threadID, err = strconv.ParseInt(idPart, 10, 64)
	if err != nil || threadID < 1 {
		return 0, 0, fmt.Errorf("invalid thread id in %q", raw)
	}

	var focusID int64
	if focusRaw := strings.TrimSpace(u.Query().Get("focus")); focusRaw != "" {
		focusID, err = strconv.ParseInt(focusRaw, 10, 64)
		if err != nil || focusID < 1 || strings.HasPrefix(focusRaw, "+") {
			return 0, 0, fmt.Errorf("invalid focus comment id %q in %q", focusRaw, raw)
		}
	}

	var fragID int64
	if u.Fragment != "" {
		if !strings.HasPrefix(u.Fragment, "c") {
			return 0, 0, fmt.Errorf("invalid comment anchor #%s in %q", u.Fragment, raw)
		}
		fragRaw := strings.TrimPrefix(u.Fragment, "c")
		fragID, err = strconv.ParseInt(fragRaw, 10, 64)
		if err != nil || fragID < 1 || strings.HasPrefix(fragRaw, "+") {
			return 0, 0, fmt.Errorf("invalid comment anchor #%s in %q", u.Fragment, raw)
		}
	}

	if focusID > 0 && fragID > 0 && focusID != fragID {
		return 0, 0, fmt.Errorf("conflicting comment IDs in %q: focus=%d and #c%d", raw, focusID, fragID)
	}
	if focusID > 0 {
		commentID = focusID
	} else {
		commentID = fragID
	}
	return threadID, commentID, nil
}

// FetchThread fetches a thread using unified page, focus, incremental since, pagination, and flattening options.
func (c *Client) FetchThread(ctx context.Context, id int64, opts ThreadOptions) (*Thread, error) {
	var (
		th  *Thread
		err error
	)
	switch {
	case opts.CommentID > 0:
		th, err = c.ThreadFocus(ctx, id, opts.CommentID)
	case opts.Since > 0 && opts.All:
		th, err = c.ThreadSinceAll(ctx, id, opts.Since, opts.MaxPages)
	case opts.Since > 0:
		th, err = c.ThreadSince(ctx, id, opts.Since, opts.Page)
	case opts.All:
		th, err = c.ThreadAll(ctx, id, opts.MaxPages)
	default:
		th, err = c.Thread(ctx, id, opts.Page)
	}
	if err != nil {
		return nil, err
	}
	if opts.Flat {
		th.Comments = FlattenComments(th.Comments)
	}
	return th, nil
}

// ThreadFocus fetches /item/<threadID>?focus=<commentID> and prunes comments to the ancestor path,
// the target comment, and its full reply subtree. When ancestors or replies span pages, it merges
// up to 5 thread pages to preserve full cross-page branch context.
func (c *Client) ThreadFocus(ctx context.Context, threadID, commentID int64) (*Thread, error) {
	if threadID < 1 {
		return nil, fmt.Errorf("invalid thread id: %d", threadID)
	}
	if commentID < 1 {
		return nil, fmt.Errorf("invalid comment id: %d", commentID)
	}
	path := fmt.Sprintf("/item/%d?focus=%d", threadID, commentID)
	body, err := c.get(ctx, path, "text/html")
	if err != nil {
		return nil, err
	}
	th, err := ParseThreadHTML(body, c.baseURL, 1)
	if err != nil {
		return nil, err
	}
	pruned, found := pruneToCommentBranch(th.Comments, commentID)
	if !found {
		return nil, fmt.Errorf("comment %d not found in thread %d", commentID, threadID)
	}

	needsCrossPage := th.HasNext || (len(pruned) > 0 && pruned[0].ParentID != 0 && pruned[0].ParentID != th.Story.ID)
	if needsCrossPage {
		if full, err := c.ThreadAll(ctx, threadID, 5); err == nil {
			if fullPruned, ok := pruneToCommentBranch(full.Comments, commentID); ok {
				th = full
				pruned = fullPruned
			}
		}
	}

	th.Comments = pruned
	th.FocusedCommentID = commentID
	th.CommentTotal, th.MaxSeq = countAndMaxSeq(th.Comments)
	return th, nil
}

func pruneToCommentBranch(comments []Comment, targetID int64) ([]Comment, bool) {
	for _, c := range comments {
		if c.ID == targetID {
			return []Comment{c}, true
		}
		if len(c.Children) > 0 {
			if sub, ok := pruneToCommentBranch(c.Children, targetID); ok {
				kept := c
				kept.Children = sub
				return []Comment{kept}, true
			}
		}
	}
	return nil, false
}

// Thread fetches one page of a discussion thread ("/item/<id>").
func (c *Client) Thread(ctx context.Context, id int64, page int) (*Thread, error) {
	if id < 1 {
		return nil, fmt.Errorf("invalid thread id: %d", id)
	}
	page = max(page, 1)
	path := fmt.Sprintf("/item/%d", id)
	if page > 1 {
		path += "?page=" + strconv.Itoa(page)
	}
	body, err := c.get(ctx, path, "text/html")
	if err != nil {
		return nil, err
	}
	return ParseThreadHTML(body, c.baseURL, page)
}

// ThreadSince fetches comments posted after sinceSeq ("/item/<id>?show=new&since=<seq>").
func (c *Client) ThreadSince(ctx context.Context, id int64, sinceSeq int64, page int) (*Thread, error) {
	if id < 1 {
		return nil, fmt.Errorf("invalid thread id: %d", id)
	}
	page = max(page, 1)
	q := url.Values{}
	q.Set("show", "new")
	if sinceSeq > 0 {
		q.Set("since", strconv.FormatInt(sinceSeq, 10))
	}
	if page > 1 {
		q.Set("page", strconv.Itoa(page))
	}
	path := fmt.Sprintf("/item/%d?%s", id, q.Encode())
	body, err := c.get(ctx, path, "text/html")
	if err != nil {
		return nil, err
	}
	th, err := ParseThreadHTML(body, c.baseURL, page)
	if err != nil {
		return nil, err
	}
	th.Mode = "new"
	th.Since = sinceSeq
	return th, nil
}

// ThreadSinceAll fetches up to maxPages of comments posted after sinceSeq and merges them.
func (c *Client) ThreadSinceAll(ctx context.Context, id int64, sinceSeq int64, maxPages int) (*Thread, error) {
	if maxPages <= 0 {
		maxPages = 20
	}
	first, err := c.ThreadSince(ctx, id, sinceSeq, 1)
	if err != nil {
		return nil, err
	}
	seen := make(map[int64]bool, len(first.Comments))
	for _, cm := range first.Comments {
		if cm.ID != 0 {
			seen[cm.ID] = true
		}
	}
	for page := 2; first.HasNext && page <= maxPages; page++ {
		next, err := c.ThreadSince(ctx, id, sinceSeq, page)
		if err != nil {
			return nil, err
		}
		for _, cm := range next.Comments {
			if cm.ID != 0 && seen[cm.ID] {
				continue
			}
			if cm.ID != 0 {
				seen[cm.ID] = true
			}
			first.Comments = append(first.Comments, cm)
		}
		first.MaxSeq = max(first.MaxSeq, next.MaxSeq)
		first.LatestSeq = max(first.LatestSeq, next.LatestSeq)
		first.HasNext = next.HasNext
		first.NextPage = next.NextPage
	}
	first.CommentTotal, first.MaxSeq = countAndMaxSeq(first.Comments)
	return first, nil
}

// ThreadAll fetches up to maxPages of a thread, merges comments, and reattaches cross-page replies to their parents.
func (c *Client) ThreadAll(ctx context.Context, id int64, maxPages int) (*Thread, error) {
	if maxPages <= 0 {
		maxPages = 20
	}
	first, err := c.Thread(ctx, id, 1)
	if err != nil {
		return nil, err
	}
	merged := first.Comments
	for page := 2; first.HasNext && page <= maxPages; page++ {
		next, err := c.Thread(ctx, id, page)
		if err != nil {
			return nil, err
		}
		merged = append(merged, next.Comments...)
		first.MaxSeq = max(first.MaxSeq, next.MaxSeq)
		first.LatestSeq = max(first.LatestSeq, next.LatestSeq)
		first.HasNext = next.HasNext
		first.NextPage = next.NextPage
	}
	first.Comments = rebuildCommentTree(merged, first.Story.ID)
	first.CommentTotal, first.MaxSeq = countAndMaxSeq(first.Comments)
	return first, nil
}

func rebuildCommentTree(pages []Comment, storyID int64) []Comment {
	flat := FlattenComments(pages)
	nodes := make([]*Comment, 0, len(flat))
	byID := make(map[int64]*Comment, len(flat))
	for i := range flat {
		c := flat[i]
		if _, dup := byID[c.ID]; dup && c.ID != 0 {
			continue
		}
		cp := &c
		nodes = append(nodes, cp)
		if cp.ID != 0 {
			byID[cp.ID] = cp
		}
	}
	var roots []*Comment
	childRefs := make(map[int64][]*Comment)
	for _, n := range nodes {
		if n.ParentID != 0 && n.ParentID != storyID && n.ParentID != n.ID {
			if _, ok := byID[n.ParentID]; ok {
				childRefs[n.ParentID] = append(childRefs[n.ParentID], n)
				continue
			}
		}
		roots = append(roots, n)
	}
	var build func(*Comment, int) Comment
	build = func(n *Comment, depth int) Comment {
		out := *n
		out.Depth = depth
		kids := childRefs[n.ID]
		if len(kids) > 0 {
			out.Children = make([]Comment, 0, len(kids))
			for _, k := range kids {
				out.Children = append(out.Children, build(k, depth+1))
			}
		}
		return out
	}
	res := make([]Comment, 0, len(roots))
	for _, r := range roots {
		res = append(res, build(r, 0))
	}
	return res
}

// User fetches a user profile and recent activity ("/u/<username>").
func (c *Client) User(ctx context.Context, username string, page int) (*UserProfile, error) {
	username = strings.TrimSpace(username)
	if username == "" {
		return nil, fmt.Errorf("username is required")
	}
	page = max(page, 1)
	path := "/u/" + url.PathEscape(username)
	if page > 1 {
		path += "?page=" + strconv.Itoa(page)
	}
	body, err := c.get(ctx, path, "text/html")
	if err != nil {
		return nil, err
	}
	return ParseUserHTML(body, c.baseURL, username, page)
}

func (c *Client) fetchFeedHTML(ctx context.Context, source, basePath string, page int) (*FeedPage, error) {
	page = max(page, 1)
	path := basePath
	if page > 1 {
		path += "?page=" + strconv.Itoa(page)
	}
	body, err := c.get(ctx, path, "text/html")
	if err != nil {
		return nil, err
	}
	return ParseFeedHTML(body, c.baseURL, source, path, page)
}
