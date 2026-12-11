package mcp

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"sync"

	"github.com/matteodante/mz-cli/pkg/mz"
)

const defaultProtocolVersion = "2025-06-18"

var supportedProtocolVersions = map[string]bool{
	"2025-06-18": true,
	"2024-11-05": true,
}

type rpcResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type toolAnnotations struct {
	Title         string `json:"title,omitempty"`
	ReadOnlyHint  bool   `json:"readOnlyHint"`
	OpenWorldHint bool   `json:"openWorldHint"`
}

type toolDef struct {
	Name        string          `json:"name"`
	Description string          `json:"description"`
	InputSchema map[string]any  `json:"inputSchema"`
	Annotations toolAnnotations `json:"annotations"`
}

type initParams struct {
	ProtocolVersion string `json:"protocolVersion"`
}

type cancelParams struct {
	RequestID json.RawMessage `json:"requestId"`
}

type callParams struct {
	Name      string          `json:"name"`
	Arguments json.RawMessage `json:"arguments"`
}

// Server implements a stdio Model Context Protocol (JSON-RPC 2.0) server for AI agents.
type Server struct {
	client  *mz.Client
	version string
}

// New creates an MCP server backed by one rate-limited mz.Client and stamped with version.
func New(opts mz.Options, version string) *Server {
	if strings.TrimSpace(version) == "" {
		version = "dev"
	}
	return &Server{client: mz.NewClient(opts), version: version}
}

// ServeStdio reads newline-delimited JSON-RPC 2.0 requests from in and writes responses to out.
func (s *Server) ServeStdio(ctx context.Context, in io.Reader, out io.Writer) error {
	lines := make(chan []byte)
	readErrCh := make(chan error, 1)

	go func() {
		sc := bufio.NewScanner(in)
		sc.Buffer(make([]byte, 64*1024), 4*1024*1024)
		for sc.Scan() {
			cp := bytes.Clone(bytes.TrimSpace(sc.Bytes()))
			if len(cp) == 0 {
				continue
			}
			select {
			case lines <- cp:
			case <-ctx.Done():
				readErrCh <- ctx.Err()
				close(lines)
				return
			}
		}
		readErrCh <- sc.Err()
		close(lines)
	}()

	var (
		writeMu  sync.Mutex
		cancelMu sync.Mutex
		inflight = map[string]context.CancelFunc{}
		wg       sync.WaitGroup
	)
	enc := json.NewEncoder(out)
	send := func(resp rpcResponse) {
		writeMu.Lock()
		_ = enc.Encode(resp)
		writeMu.Unlock()
	}

	for {
		select {
		case <-ctx.Done():
			cancelMu.Lock()
			for _, cancel := range inflight {
				cancel()
			}
			cancelMu.Unlock()
			wg.Wait()
			return ctx.Err()
		case line, ok := <-lines:
			if !ok {
				wg.Wait()
				return <-readErrCh
			}
			req, errResp := parseRequest(line)
			if errResp != nil {
				send(*errResp)
				continue
			}
			if !req.hasID {
				if req.method == "notifications/cancelled" && len(req.params) > 0 {
					var cp cancelParams
					if json.Unmarshal(req.params, &cp) == nil && len(cp.RequestID) > 0 {
						key := canonicalID(cp.RequestID)
						cancelMu.Lock()
						if cancel, ok := inflight[key]; ok {
							cancel()
						}
						cancelMu.Unlock()
					}
				}
				continue
			}

			if req.method == "tools/call" {
				reqCtx, cancel := context.WithCancel(ctx)
				idKey := canonicalID(req.id)
				cancelMu.Lock()
				inflight[idKey] = cancel
				cancelMu.Unlock()

				wg.Add(1)
				go func(r parsedRequest, c context.Context, key string, fn context.CancelFunc) {
					defer wg.Done()
					defer fn()
					defer func() {
						cancelMu.Lock()
						delete(inflight, key)
						cancelMu.Unlock()
					}()
					resp := s.handle(c, r)
					if c.Err() != nil && ctx.Err() == nil {
						return
					}
					send(resp)
				}(req, reqCtx, idKey, cancel)
				continue
			}

			send(s.handle(ctx, req))
		}
	}
}

type parsedRequest struct {
	id     json.RawMessage
	hasID  bool
	method string
	params json.RawMessage
}

func parseRequest(line []byte) (parsedRequest, *rpcResponse) {
	var raw any
	if err := json.Unmarshal(line, &raw); err != nil {
		return parsedRequest{}, &rpcResponse{
			JSONRPC: "2.0",
			ID:      json.RawMessage("null"),
			Error:   &rpcError{Code: -32700, Message: "parse error"},
		}
	}

	var obj map[string]json.RawMessage
	if err := json.Unmarshal(line, &obj); err != nil || obj == nil {
		return parsedRequest{}, &rpcResponse{
			JSONRPC: "2.0",
			ID:      json.RawMessage("null"),
			Error:   &rpcError{Code: -32600, Message: "invalid request"},
		}
	}

	idOut := json.RawMessage("null")
	hasID := false
	if rawID, ok := obj["id"]; ok {
		if !validRequestID(rawID) {
			return parsedRequest{}, &rpcResponse{
				JSONRPC: "2.0",
				ID:      json.RawMessage("null"),
				Error:   &rpcError{Code: -32600, Message: "invalid request id"},
			}
		}
		idOut = bytes.TrimSpace(rawID)
		hasID = true
	}

	var ver string
	if rawVer, ok := obj["jsonrpc"]; !ok || json.Unmarshal(rawVer, &ver) != nil || ver != "2.0" {
		return parsedRequest{}, &rpcResponse{
			JSONRPC: "2.0",
			ID:      idOut,
			Error:   &rpcError{Code: -32600, Message: "invalid request"},
		}
	}

	var method string
	if rawMethod, ok := obj["method"]; !ok || json.Unmarshal(rawMethod, &method) != nil || method == "" {
		return parsedRequest{}, &rpcResponse{
			JSONRPC: "2.0",
			ID:      idOut,
			Error:   &rpcError{Code: -32600, Message: "invalid request"},
		}
	}

	return parsedRequest{
		id:     idOut,
		hasID:  hasID,
		method: method,
		params: bytes.TrimSpace(obj["params"]),
	}, nil
}

func validRequestID(raw json.RawMessage) bool {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return false
	}
	if bytes.Equal(trimmed, []byte("null")) {
		return true
	}
	var s string
	if json.Unmarshal(trimmed, &s) == nil {
		return true
	}
	var n json.Number
	dec := json.NewDecoder(bytes.NewReader(trimmed))
	dec.UseNumber()
	if err := dec.Decode(&n); err == nil && n != "" {
		var tmp any
		if dec.Decode(&tmp) == io.EOF {
			return true
		}
	}
	return false
}

func canonicalID(raw json.RawMessage) string {
	return string(bytes.TrimSpace(raw))
}

func (s *Server) handle(ctx context.Context, req parsedRequest) rpcResponse {
	switch req.method {
	case "initialize":
		proto := defaultProtocolVersion
		if len(req.params) > 0 && !bytes.Equal(req.params, []byte("null")) {
			if req.params[0] != '{' {
				return rpcResponse{JSONRPC: "2.0", ID: req.id, Error: &rpcError{Code: -32602, Message: "initialize params must be an object"}}
			}
			var p initParams
			if err := json.Unmarshal(req.params, &p); err != nil {
				return rpcResponse{JSONRPC: "2.0", ID: req.id, Error: &rpcError{Code: -32602, Message: "invalid initialize params"}}
			}
			if supportedProtocolVersions[p.ProtocolVersion] {
				proto = p.ProtocolVersion
			}
		}
		return rpcResponse{
			JSONRPC: "2.0",
			ID:      req.id,
			Result: map[string]any{
				"protocolVersion": proto,
				"capabilities":    map[string]any{"tools": map[string]any{}},
				"serverInfo":      map[string]any{"name": "mz-cli", "version": s.version},
			},
		}
	case "ping":
		return rpcResponse{JSONRPC: "2.0", ID: req.id, Result: map[string]any{}}
	case "tools/list":
		return rpcResponse{JSONRPC: "2.0", ID: req.id, Result: map[string]any{"tools": toolDefinitions()}}
	case "tools/call":
		if len(req.params) == 0 || req.params[0] != '{' {
			return rpcResponse{JSONRPC: "2.0", ID: req.id, Error: &rpcError{Code: -32602, Message: "tools/call params must be an object"}}
		}
		var p callParams
		if err := json.Unmarshal(req.params, &p); err != nil || p.Name == "" {
			return rpcResponse{JSONRPC: "2.0", ID: req.id, Error: &rpcError{Code: -32602, Message: "invalid params"}}
		}
		text, isErr, protocolErr := s.callTool(ctx, p.Name, bytes.TrimSpace(p.Arguments))
		if protocolErr != nil {
			return rpcResponse{JSONRPC: "2.0", ID: req.id, Error: protocolErr}
		}
		return rpcResponse{
			JSONRPC: "2.0",
			ID:      req.id,
			Result: map[string]any{
				"content": []map[string]any{{"type": "text", "text": text}},
				"isError": isErr,
			},
		}
	default:
		return rpcResponse{JSONRPC: "2.0", ID: req.id, Error: &rpcError{Code: -32601, Message: "method not found: " + req.method}}
	}
}

func (s *Server) callTool(ctx context.Context, name string, rawArgs json.RawMessage) (string, bool, *rpcError) {
	var args struct {
		ID            *int64 `json:"id"`
		CommentID     *int64 `json:"comment_id"`
		Page          *int   `json:"page"`
		Pages         *int   `json:"pages"`
		ExpandThreads *int   `json:"expand_threads"`
		All           bool   `json:"all"`
		Since         *int64 `json:"since"`
		Resume        bool   `json:"resume"`
		Flat          bool   `json:"flat"`
		RSS           bool   `json:"rss"`
		Name          string `json:"name"`
		SortNew       bool   `json:"sort_new"`
		Username      string `json:"username"`
		Query         string `json:"query"`
		Scope         string `json:"scope"`
		Action        string `json:"action"`
		LastSeq       *int64 `json:"last_seq"`
		Title         string `json:"title"`
		Link          string `json:"link"`
		Format        string `json:"format"`
	}
	if len(rawArgs) > 0 && !bytes.Equal(rawArgs, []byte("null")) {
		if rawArgs[0] != '{' {
			return "", false, &rpcError{Code: -32602, Message: "tool arguments must be an object"}
		}
		if err := json.Unmarshal(rawArgs, &args); err != nil {
			return "", false, &rpcError{Code: -32602, Message: fmt.Sprintf("invalid arguments: %v", err)}
		}
	}

	if args.Format != "" && args.Format != "markdown" && args.Format != "json" {
		return "", false, &rpcError{Code: -32602, Message: fmt.Sprintf("invalid format %q: expected \"markdown\" or \"json\"", args.Format)}
	}
	page := 1
	if args.Page != nil {
		if *args.Page < 1 {
			return "", false, &rpcError{Code: -32602, Message: "page must be >= 1"}
		}
		page = *args.Page
	}
	var since int64
	if args.Since != nil {
		if *args.Since < 0 {
			return "", false, &rpcError{Code: -32602, Message: "since must be >= 0"}
		}
		since = *args.Since
	}
	var commentID int64
	if args.CommentID != nil {
		if *args.CommentID < 1 {
			return "", false, &rpcError{Code: -32602, Message: "comment_id must be >= 1"}
		}
		commentID = *args.CommentID
	}
	asJSON := args.Format == "json"

	switch name {
	case "mz_trending":
		if args.RSS && page > 1 {
			return "", false, &rpcError{Code: -32602, Message: "rss feeds do not support pagination; omit page or set page=1"}
		}
		var (
			fp  *mz.FeedPage
			err error
		)
		if args.RSS {
			fp, err = s.client.TopRSS(ctx)
		} else {
			fp, err = s.client.Top(ctx, page)
		}
		if err != nil {
			return formatToolError("mz_trending", err), true, nil
		}
		text, isErr := renderResult(fp, asJSON, func() string { return mz.FormatFeedMarkdown(fp) })
		return text, isErr, nil

	case "mz_new":
		if args.RSS && page > 1 {
			return "", false, &rpcError{Code: -32602, Message: "rss feeds do not support pagination; omit page or set page=1"}
		}
		var (
			fp  *mz.FeedPage
			err error
		)
		if args.RSS {
			fp, err = s.client.NewRSS(ctx)
		} else {
			fp, err = s.client.New(ctx, page)
		}
		if err != nil {
			return formatToolError("mz_new", err), true, nil
		}
		text, isErr := renderResult(fp, asJSON, func() string { return mz.FormatFeedMarkdown(fp) })
		return text, isErr, nil

	case "mz_thread":
		if args.ID == nil || *args.ID < 1 {
			return "", false, &rpcError{Code: -32602, Message: "id is required and must be >= 1"}
		}
		if commentID > 0 && (args.Since != nil || args.All || args.Resume) {
			return "", false, &rpcError{Code: -32602, Message: "comment_id cannot be combined with since, all, or resume"}
		}
		if args.Resume && args.Since != nil {
			return "", false, &rpcError{Code: -32602, Message: "resume cannot be combined with since"}
		}

		opts := mz.ThreadOptions{
			Page:      page,
			All:       args.All,
			MaxPages:  5,
			Since:     since,
			CommentID: commentID,
			Flat:      args.Flat,
		}
		var resumedFrom int64
		if args.Resume {
			store, err := mz.DefaultBookmarkStore()
			if err != nil {
				return formatToolError("mz_thread", err), true, nil
			}
			bm, found, err := store.Get(*args.ID)
			if err != nil {
				return formatToolError("mz_thread", err), true, nil
			}
			if found && bm.LastSeq > 0 {
				opts.Since = bm.LastSeq
				resumedFrom = bm.LastSeq
			}
		}

		th, err := s.client.FetchThread(ctx, *args.ID, opts)
		if err != nil {
			return formatToolError("mz_thread", err), true, nil
		}
		if resumedFrom > 0 {
			th.ResumedFrom = resumedFrom
		}
		text, isErr := renderResult(th, asJSON, func() string { return mz.FormatThreadMarkdown(th) })
		return text, isErr, nil

	case "mz_comments":
		if args.RSS && page > 1 {
			return "", false, &rpcError{Code: -32602, Message: "rss feeds do not support pagination; omit page or set page=1"}
		}
		var (
			cp  *mz.CommentsPage
			err error
		)
		if args.RSS {
			cp, err = s.client.CommentsRSS(ctx)
		} else {
			cp, err = s.client.Comments(ctx, page)
		}
		if err != nil {
			return formatToolError("mz_comments", err), true, nil
		}
		text, isErr := renderResult(cp, asJSON, func() string { return mz.FormatCommentsMarkdown(cp) })
		return text, isErr, nil

	case "mz_communities":
		cp, err := s.client.Communities(ctx)
		if err != nil {
			return formatToolError("mz_communities", err), true, nil
		}
		text, isErr := renderResult(cp, asJSON, func() string { return mz.FormatCommunitiesMarkdown(cp) })
		return text, isErr, nil

	case "mz_community":
		if strings.TrimSpace(args.Name) == "" {
			return "", false, &rpcError{Code: -32602, Message: "name is required"}
		}
		fp, err := s.client.Community(ctx, args.Name, args.SortNew, page)
		if err != nil {
			return formatToolError("mz_community", err), true, nil
		}
		text, isErr := renderResult(fp, asJSON, func() string { return mz.FormatFeedMarkdown(fp) })
		return text, isErr, nil

	case "mz_user":
		if strings.TrimSpace(args.Username) == "" {
			return "", false, &rpcError{Code: -32602, Message: "username is required"}
		}
		up, err := s.client.User(ctx, args.Username, page)
		if err != nil {
			return formatToolError("mz_user", err), true, nil
		}
		text, isErr := renderResult(up, asJSON, func() string { return mz.FormatUserMarkdown(up) })
		return text, isErr, nil

	case "mz_search":
		if strings.TrimSpace(args.Query) == "" {
			return "", false, &rpcError{Code: -32602, Message: "query is required"}
		}
		scope := args.Scope
		if scope == "" {
			scope = "titles"
		}
		if scope != "titles" && scope != "comments" && scope != "all" {
			return "", false, &rpcError{Code: -32602, Message: fmt.Sprintf("invalid scope %q: expected \"titles\", \"comments\", or \"all\"", scope)}
		}
		scanPages := 3
		if args.Pages != nil {
			if *args.Pages < 1 || *args.Pages > 5 {
				return "", false, &rpcError{Code: -32602, Message: "pages must be between 1 and 5"}
			}
			scanPages = *args.Pages
		}
		expandThreads := 3
		if args.ExpandThreads != nil {
			if *args.ExpandThreads < 0 || *args.ExpandThreads > 5 {
				return "", false, &rpcError{Code: -32602, Message: "expand_threads must be between 0 and 5"}
			}
			expandThreads = *args.ExpandThreads
			if expandThreads == 0 {
				expandThreads = -1
			}
		}
		searchOpts := mz.CommentSearchOptions{
			Pages:         scanPages,
			ExpandThreads: expandThreads,
		}

		switch scope {
		case "comments":
			res, err := s.client.SearchComments(ctx, args.Query, searchOpts)
			if err != nil {
				return formatToolError("mz_search", err), true, nil
			}
			text, isErr := renderResult(res, asJSON, func() string { return mz.FormatCommentSearchMarkdown(res) })
			return text, isErr, nil
		case "all":
			res, err := s.client.SearchAll(ctx, args.Query, page, searchOpts)
			if err != nil {
				return formatToolError("mz_search", err), true, nil
			}
			text, isErr := renderResult(res, asJSON, func() string { return mz.FormatAllSearchMarkdown(res) })
			return text, isErr, nil
		default:
			fp, err := s.client.Search(ctx, args.Query, page)
			if err != nil {
				return formatToolError("mz_search", err), true, nil
			}
			text, isErr := renderResult(fp, asJSON, func() string { return mz.FormatFeedMarkdown(fp) })
			return text, isErr, nil
		}

	case "mz_bookmarks":
		store, err := mz.DefaultBookmarkStore()
		if err != nil {
			return formatToolError("mz_bookmarks", err), true, nil
		}
		list, err := store.List()
		if err != nil {
			return formatToolError("mz_bookmarks", err), true, nil
		}
		text, isErr := renderResult(list, asJSON, func() string { return mz.FormatBookmarksMarkdown(list) })
		return text, isErr, nil

	case "mz_bookmark":
		if args.Action != "set" && args.Action != "delete" {
			return "", false, &rpcError{Code: -32602, Message: "action is required and must be \"set\" or \"delete\""}
		}
		if args.ID == nil || *args.ID < 1 {
			return "", false, &rpcError{Code: -32602, Message: "id is required and must be >= 1"}
		}
		if args.LastSeq != nil && *args.LastSeq < 0 {
			return "", false, &rpcError{Code: -32602, Message: "last_seq must be >= 0"}
		}
		store, err := mz.DefaultBookmarkStore()
		if err != nil {
			return formatToolError("mz_bookmark", err), true, nil
		}
		if args.Action == "delete" {
			deleted, err := store.Delete(*args.ID)
			if err != nil {
				return formatToolError("mz_bookmark", err), true, nil
			}
			res := map[string]any{"thread_id": *args.ID, "deleted": deleted}
			text, isErr := renderResult(res, asJSON, func() string {
				if deleted {
					return fmt.Sprintf("Deleted bookmark for thread #%d.\n", *args.ID)
				}
				return fmt.Sprintf("No bookmark found for thread #%d.\n", *args.ID)
			})
			return text, isErr, nil
		}

		existing, _, err := store.Get(*args.ID)
		if err != nil {
			return formatToolError("mz_bookmark", err), true, nil
		}
		bm := mz.Bookmark{
			ThreadID: *args.ID,
			Title:    existing.Title,
			Link:     existing.Link,
			LastSeq:  existing.LastSeq,
		}
		if args.LastSeq != nil {
			bm.LastSeq = *args.LastSeq
		}
		if t := strings.TrimSpace(args.Title); t != "" {
			bm.Title = t
		}
		if l := strings.TrimSpace(args.Link); l != "" {
			bm.Link = l
		}
		if bm.Link == "" {
			bm.Link = fmt.Sprintf("%s/item/%d", s.client.BaseURL(), *args.ID)
		}
		if err := store.Upsert(bm); err != nil {
			return formatToolError("mz_bookmark", err), true, nil
		}
		saved, _, err := store.Get(*args.ID)
		if err != nil {
			return formatToolError("mz_bookmark", err), true, nil
		}
		text, isErr := renderResult(saved, asJSON, func() string {
			return fmt.Sprintf("Saved bookmark for thread #%d (last_seq=%d).\n", saved.ThreadID, saved.LastSeq)
		})
		return text, isErr, nil

	default:
		return "", false, &rpcError{Code: -32602, Message: "unknown tool: " + name}
	}
}

func formatToolError(tool string, err error) string {
	msg := err.Error()
	switch {
	case strings.Contains(msg, "HTTP 404"):
		return fmt.Sprintf("%s failed: resource not found (%s). Verify the ID, username, or community with mz_trending, mz_communities, or mz_search.", tool, msg)
	case strings.Contains(msg, "HTTP 429"):
		return fmt.Sprintf("%s failed: upstream rate limit reached (%s). Wait briefly before retrying.", tool, msg)
	default:
		return fmt.Sprintf("%s failed: %s", tool, msg)
	}
}

func renderResult(v any, asJSON bool, md func() string) (string, bool) {
	if !asJSON {
		return md(), false
	}
	raw, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err.Error(), true
	}
	return string(raw), false
}

func objectSchema(extra map[string]any, required ...string) map[string]any {
	props := map[string]any{
		"format": map[string]any{"type": "string", "enum": []string{"markdown", "json"}, "description": "Output format (default markdown)."},
	}
	for k, v := range extra {
		props[k] = v
	}
	s := map[string]any{"type": "object", "properties": props}
	if len(required) > 0 {
		s["required"] = required
	}
	return s
}

func readOnly(title string) toolAnnotations {
	return toolAnnotations{Title: title, ReadOnlyHint: true, OpenWorldHint: true}
}

func toolDefinitions() []toolDef {
	feedProps := map[string]any{
		"page": map[string]any{"type": "integer", "minimum": 1, "description": "Page number (default 1; cannot be > 1 when rss=true)."},
		"rss":  map[string]any{"type": "boolean", "description": "Read the official RSS XML feed instead of HTML (page 1 only)."},
	}
	return []toolDef{
		{
			Name:        "mz_trending",
			Description: "Fetch front-page trending stories from Macchina Zero.",
			InputSchema: objectSchema(feedProps),
			Annotations: readOnly("Read Macchina Zero front page"),
		},
		{
			Name:        "mz_new",
			Description: "Fetch newest stories from Macchina Zero.",
			InputSchema: objectSchema(feedProps),
			Annotations: readOnly("Read newest Macchina Zero stories"),
		},
		{
			Name:        "mz_thread",
			Description: "Fetch a discussion thread and its comment tree by story ID, focus a specific comment branch, or resume from a saved local bookmark.",
			InputSchema: objectSchema(map[string]any{
				"id":         map[string]any{"type": "integer", "minimum": 1, "description": "Numeric story ID."},
				"page":       map[string]any{"type": "integer", "minimum": 1, "description": "Comment page number (default 1)."},
				"all":        map[string]any{"type": "boolean", "description": "Fetch up to 5 comment pages and reattach cross-page replies."},
				"since":      map[string]any{"type": "integer", "minimum": 0, "description": "Return only comments newer than this sequence number."},
				"comment_id": map[string]any{"type": "integer", "minimum": 1, "description": "Focus a specific comment with its ancestor path and reply subtree (cannot combine with since, all, or resume)."},
				"resume":     map[string]any{"type": "boolean", "description": "Read-only resume from the saved local bookmark's last_seq (cannot combine with since or comment_id)."},
				"flat":       map[string]any{"type": "boolean", "description": "Flatten nested comments into a single list."},
			}, "id"),
			Annotations: readOnly("Read Macchina Zero thread"),
		},
		{
			Name:        "mz_comments",
			Description: "Fetch latest global comments from Macchina Zero.",
			InputSchema: objectSchema(feedProps),
			Annotations: readOnly("Read recent Macchina Zero comments"),
		},
		{
			Name:        "mz_communities",
			Description: "List active communities and open proposals on Macchina Zero.",
			InputSchema: objectSchema(nil),
			Annotations: readOnly("List Macchina Zero communities"),
		},
		{
			Name:        "mz_community",
			Description: "Fetch stories from a specific Macchina Zero community.",
			InputSchema: objectSchema(map[string]any{
				"name":     map[string]any{"type": "string", "minLength": 1, "description": "Community name without #."},
				"sort_new": map[string]any{"type": "boolean", "description": "Sort by newest instead of top."},
				"page":     map[string]any{"type": "integer", "minimum": 1, "description": "Page number (default 1)."},
			}, "name"),
			Annotations: readOnly("Read Macchina Zero community feed"),
		},
		{
			Name:        "mz_user",
			Description: "Fetch a Macchina Zero user profile and recent activity.",
			InputSchema: objectSchema(map[string]any{
				"username": map[string]any{"type": "string", "minLength": 1, "description": "Username."},
				"page":     map[string]any{"type": "integer", "minimum": 1, "description": "Page number (default 1)."},
			}, "username"),
			Annotations: readOnly("Read Macchina Zero user profile"),
		},
		{
			Name:        "mz_search",
			Description: "Search recent Macchina Zero story titles, recent comments (with variant matching and thread expansion), or both.",
			InputSchema: objectSchema(map[string]any{
				"query":          map[string]any{"type": "string", "minLength": 1, "description": "Search query (one word for scope=titles; multi-word phrases supported for scope=comments and scope=all)."},
				"scope":          map[string]any{"type": "string", "enum": []string{"titles", "comments", "all"}, "description": "Search scope: titles (default), comments, or all."},
				"page":           map[string]any{"type": "integer", "minimum": 1, "description": "Title search page number (default 1)."},
				"pages":          map[string]any{"type": "integer", "minimum": 1, "maximum": 5, "description": "Global comment pages to scan when scope is comments or all (1-5, default 3)."},
				"expand_threads": map[string]any{"type": "integer", "minimum": 0, "maximum": 5, "description": "Matching threads to expand when scope is comments or all (0-5, default 3)."},
			}, "query"),
			Annotations: readOnly("Search Macchina Zero titles and comments"),
		},
		{
			Name:        "mz_bookmarks",
			Description: "List saved local reading bookmarks for Macchina Zero threads.",
			InputSchema: objectSchema(nil),
			Annotations: toolAnnotations{Title: "List local reading bookmarks", ReadOnlyHint: true, OpenWorldHint: false},
		},
		{
			Name:        "mz_bookmark",
			Description: "Save or delete a local reading bookmark for a Macchina Zero thread.",
			InputSchema: objectSchema(map[string]any{
				"action":   map[string]any{"type": "string", "enum": []string{"set", "delete"}, "description": "Action to perform: set or delete."},
				"id":       map[string]any{"type": "integer", "minimum": 1, "description": "Numeric thread ID."},
				"last_seq": map[string]any{"type": "integer", "minimum": 0, "description": "Last read comment sequence number (for action=set)."},
				"title":    map[string]any{"type": "string", "description": "Optional thread title (for action=set)."},
				"link":     map[string]any{"type": "string", "description": "Optional thread URL (for action=set)."},
			}, "action", "id"),
			Annotations: toolAnnotations{Title: "Update local reading bookmark", ReadOnlyHint: false, OpenWorldHint: false},
		},
	}
}
