package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/matteodante/mz-cli/internal/mcp"
	"github.com/matteodante/mz-cli/pkg/mz"
)

var version = "0.2.0"

type commonFlags struct {
	baseURL string
	delay   time.Duration
	format  string
	asJSON  bool
	ua      string
}

func defaultCommon() commonFlags {
	return commonFlags{
		baseURL: mz.DefaultBaseURL,
		delay:   mz.DefaultDelay,
		ua:      mz.DefaultUserAgent,
	}
}

func (c *commonFlags) bind(fs *flag.FlagSet) {
	fs.StringVar(&c.baseURL, "base-url", c.baseURL, "Macchina Zero base URL")
	fs.DurationVar(&c.delay, "delay", c.delay, "Minimum delay between upstream requests")
	fs.StringVar(&c.format, "format", c.format, "Output format: human, md, json, jsonl")
	fs.BoolVar(&c.asJSON, "json", c.asJSON, "Shorthand for --format json")
	fs.StringVar(&c.ua, "user-agent", c.ua, "Custom HTTP User-Agent")
}

func (c *commonFlags) bindHTTP(fs *flag.FlagSet) {
	fs.StringVar(&c.baseURL, "base-url", c.baseURL, "Macchina Zero base URL")
	fs.DurationVar(&c.delay, "delay", c.delay, "Minimum delay between upstream requests")
	fs.StringVar(&c.ua, "user-agent", c.ua, "Custom HTTP User-Agent")
}

func (c *commonFlags) resolveFormat() (string, error) {
	f := strings.ToLower(strings.TrimSpace(c.format))
	if c.asJSON {
		if f != "" && f != "json" {
			return "", fmt.Errorf("conflicting output flags: --json and --format %s", f)
		}
		return "json", nil
	}
	if f == "" {
		return "human", nil
	}
	switch f {
	case "human", "md", "markdown", "json", "jsonl":
		return f, nil
	default:
		return "", fmt.Errorf("invalid --format %q (expected human, md, json, or jsonl)", c.format)
	}
}

func (c *commonFlags) clientOpts() mz.Options {
	return mz.Options{
		BaseURL:   c.baseURL,
		UserAgent: c.ua,
		Delay:     c.delay,
	}
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := run(ctx, os.Args[1:], os.Stdout, os.Stderr); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return
		}
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	cf := defaultCommon()
	rootFS := flag.NewFlagSet("mz", flag.ContinueOnError)
	rootFS.SetOutput(stderr)
	cf.bind(rootFS)
	showVer := rootFS.Bool("version", false, "Print version")
	showVerShort := rootFS.Bool("v", false, "Print version")
	rootFS.Usage = func() { printUsage(stderr) }

	if err := rootFS.Parse(args); err != nil {
		return err
	}
	if *showVer || *showVerShort {
		fmt.Fprintf(stdout, "mz %s\n", version)
		return nil
	}

	rest := rootFS.Args()
	if len(rest) == 0 {
		printUsage(stdout)
		return nil
	}

	cmd, subArgs := rest[0], rest[1:]
	switch cmd {
	case "version":
		fmt.Fprintf(stdout, "mz %s\n", version)
		return nil
	case "help":
		printUsage(stdout)
		return nil
	case "trending", "top":
		return cmdFeed(ctx, cf, "top", subArgs, stdout, stderr)
	case "new":
		return cmdFeed(ctx, cf, "new", subArgs, stdout, stderr)
	case "comments":
		return cmdComments(ctx, cf, subArgs, stdout, stderr)
	case "communities":
		return cmdCommunities(ctx, cf, subArgs, stdout, stderr)
	case "community", "sub":
		return cmdCommunity(ctx, cf, subArgs, stdout, stderr)
	case "thread", "item":
		return cmdThread(ctx, cf, subArgs, stdout, stderr)
	case "user":
		return cmdUser(ctx, cf, subArgs, stdout, stderr)
	case "search":
		return cmdSearch(ctx, cf, subArgs, stdout, stderr)
	case "bookmarks":
		return cmdBookmarks(cf, subArgs, stdout, stderr)
	case "mcp":
		return cmdMCP(ctx, cf, subArgs, stderr)
	default:
		return fmt.Errorf("unknown command %q (run 'mz help')", cmd)
	}
}

func cmdFeed(ctx context.Context, cf commonFlags, kind string, args []string, stdout, stderr io.Writer) error {
	fs := newSubFS(kind, stderr)
	cf.bind(fs)
	page := fs.Int("page", 1, "Page number")
	useRSS := fs.Bool("rss", false, "Read the official RSS XML feed instead of HTML (page 1 only)")
	if err := parseNoPositional(fs, args); err != nil {
		return err
	}
	format, err := cf.resolveFormat()
	if err != nil {
		return err
	}
	if *page < 1 {
		return fmt.Errorf("page must be >= 1")
	}
	if *useRSS && *page > 1 {
		return fmt.Errorf("--rss does not support pagination (--page %d); omit --page or set --page 1", *page)
	}

	cl := mz.NewClient(cf.clientOpts())
	var fp *mz.FeedPage
	switch {
	case kind == "new" && *useRSS:
		fp, err = cl.NewRSS(ctx)
	case kind == "new":
		fp, err = cl.New(ctx, *page)
	case *useRSS:
		fp, err = cl.TopRSS(ctx)
	default:
		fp, err = cl.Top(ctx, *page)
	}
	if err != nil {
		return err
	}
	return outputFeed(fp, format, stdout)
}

func cmdComments(ctx context.Context, cf commonFlags, args []string, stdout, stderr io.Writer) error {
	fs := newSubFS("comments", stderr)
	cf.bind(fs)
	page := fs.Int("page", 1, "Page number")
	useRSS := fs.Bool("rss", false, "Read /comments/rss instead of HTML (page 1 only)")
	if err := parseNoPositional(fs, args); err != nil {
		return err
	}
	format, err := cf.resolveFormat()
	if err != nil {
		return err
	}
	if *page < 1 {
		return fmt.Errorf("page must be >= 1")
	}
	if *useRSS && *page > 1 {
		return fmt.Errorf("--rss does not support pagination (--page %d); omit --page or set --page 1", *page)
	}

	cl := mz.NewClient(cf.clientOpts())
	var cp *mz.CommentsPage
	if *useRSS {
		cp, err = cl.CommentsRSS(ctx)
	} else {
		cp, err = cl.Comments(ctx, *page)
	}
	if err != nil {
		return err
	}
	switch format {
	case "json":
		return writeJSON(stdout, cp)
	case "jsonl":
		return writeJSONL(stdout, cp.Comments)
	default:
		_, err := io.WriteString(stdout, mz.FormatCommentsMarkdown(cp))
		return err
	}
}

func cmdCommunities(ctx context.Context, cf commonFlags, args []string, stdout, stderr io.Writer) error {
	fs := newSubFS("communities", stderr)
	cf.bind(fs)
	if err := parseNoPositional(fs, args); err != nil {
		return err
	}
	format, err := cf.resolveFormat()
	if err != nil {
		return err
	}
	cl := mz.NewClient(cf.clientOpts())
	cp, err := cl.Communities(ctx)
	if err != nil {
		return err
	}
	switch format {
	case "json":
		return writeJSON(stdout, cp)
	case "jsonl":
		return writeJSONL(stdout, cp.Communities)
	default:
		_, err := io.WriteString(stdout, mz.FormatCommunitiesMarkdown(cp))
		return err
	}
}

func cmdCommunity(ctx context.Context, cf commonFlags, args []string, stdout, stderr io.Writer) error {
	fs := newSubFS("community", stderr)
	cf.bind(fs)
	sortNew := fs.Bool("new", false, "Sort by newest instead of top")
	page := fs.Int("page", 1, "Page number")
	name, err := parseOnePositional(fs, args, "mz community <name> [--new] [--page N]")
	if err != nil {
		return err
	}
	format, err := cf.resolveFormat()
	if err != nil {
		return err
	}
	if *page < 1 {
		return fmt.Errorf("page must be >= 1")
	}
	cl := mz.NewClient(cf.clientOpts())
	fp, err := cl.Community(ctx, name, *sortNew, *page)
	if err != nil {
		return err
	}
	return outputFeed(fp, format, stdout)
}

func cmdThread(ctx context.Context, cf commonFlags, args []string, stdout, stderr io.Writer) error {
	fs := newSubFS("thread", stderr)
	cf.bind(fs)
	page := fs.Int("page", 1, "Comment page number")
	all := fs.Bool("all", false, "Fetch comment pages up to --max-pages and reattach cross-page replies")
	maxPages := fs.Int("max-pages", 10, "Maximum pages when --all is set")
	since := fs.Int64("since", 0, "Fetch only comments newer than sequence number")
	comment := fs.Int64("comment", 0, "Focus a specific comment with its ancestor path and replies")
	resume := fs.Bool("resume", false, "Resume from saved local bookmark and update it")
	flat := fs.Bool("flat", false, "Flatten nested comment tree")
	rawTarget, err := parseOnePositional(fs, args, "mz thread <id|url> [--page N] [--all] [--since SEQ] [--comment ID] [--resume] [--flat]")
	if err != nil {
		return err
	}
	format, err := cf.resolveFormat()
	if err != nil {
		return err
	}
	if *page < 1 {
		return fmt.Errorf("page must be >= 1")
	}

	visited := visitedFlags(fs)
	if visited["since"] && *since < 0 {
		return fmt.Errorf("since must be >= 0")
	}
	if visited["comment"] && *comment < 1 {
		return fmt.Errorf("comment id must be >= 1")
	}

	id, urlCommentID, err := mz.ParseThreadTarget(rawTarget)
	if err != nil {
		return err
	}
	if urlCommentID > 0 && *comment > 0 && urlCommentID != *comment {
		return fmt.Errorf("conflicting comment IDs: URL specifies %d, --comment specifies %d", urlCommentID, *comment)
	}
	commentID := *comment
	if commentID == 0 {
		commentID = urlCommentID
	}

	if commentID > 0 && (visited["since"] || *all || *resume) {
		return fmt.Errorf("--comment cannot be combined with --since, --all, or --resume")
	}
	if *resume && visited["since"] {
		return fmt.Errorf("--resume cannot be combined with --since")
	}

	cl := mz.NewClient(cf.clientOpts())
	var th *mz.Thread
	if *resume {
		store, err := mz.DefaultBookmarkStore()
		if err != nil {
			return err
		}
		bm, found, err := store.Get(id)
		if err != nil {
			return err
		}
		if found && bm.LastSeq > 0 {
			if *all {
				th, err = cl.ThreadSinceAll(ctx, id, bm.LastSeq, *maxPages)
			} else {
				th, err = cl.ThreadSince(ctx, id, bm.LastSeq, *page)
			}
			if err != nil {
				return err
			}
			if *flat {
				th.Comments = mz.FlattenComments(th.Comments)
			}
			th.ResumedFrom = bm.LastSeq
		} else {
			th, err = cl.FetchThread(ctx, id, mz.ThreadOptions{
				Page:     *page,
				All:      *all,
				MaxPages: *maxPages,
				Flat:     *flat,
			})
			if err != nil {
				return err
			}
		}

		if th.HasNext || *page > 1 {
			fmt.Fprintf(stderr, "note: bookmark for thread #%d not advanced (stays at seq=%d) because unread replies span multiple pages; rerun with --resume --all\n",
				id, bm.LastSeq)
		} else {
			newSeq := max(bm.LastSeq, max(th.MaxSeq, th.LatestSeq))
			title := th.Story.Title
			if title == "" {
				title = bm.Title
			}
			link := th.Story.Link
			if link == "" {
				link = bm.Link
			}
			if link == "" {
				link = fmt.Sprintf("%s/item/%d", cl.BaseURL(), id)
			}
			if err := store.Upsert(mz.Bookmark{
				ThreadID:  id,
				Title:     title,
				Link:      link,
				LastSeq:   newSeq,
				UpdatedAt: time.Now().UTC(),
			}); err != nil {
				return err
			}
		}
	} else {
		th, err = cl.FetchThread(ctx, id, mz.ThreadOptions{
			Page:      *page,
			All:       *all,
			MaxPages:  *maxPages,
			Since:     *since,
			CommentID: commentID,
			Flat:      *flat,
		})
		if err != nil {
			return err
		}
	}

	if th.HasNext && (format == "jsonl" || *all) {
		fmt.Fprintf(stderr, "note: thread #%d has more comments starting at page %d (use --page %d or raise --max-pages)\n",
			th.Story.ID, th.NextPage, th.NextPage)
	}

	switch format {
	case "json":
		return writeJSON(stdout, th)
	case "jsonl":
		enc := json.NewEncoder(stdout)
		if err := enc.Encode(map[string]any{"kind": "story", "story": th.Story}); err != nil {
			return err
		}
		for _, c := range mz.FlattenComments(th.Comments) {
			if err := enc.Encode(map[string]any{"kind": "comment", "thread_id": th.Story.ID, "comment": c}); err != nil {
				return err
			}
		}
		return nil
	default:
		_, err := io.WriteString(stdout, mz.FormatThreadMarkdown(th))
		return err
	}
}

func cmdUser(ctx context.Context, cf commonFlags, args []string, stdout, stderr io.Writer) error {
	fs := newSubFS("user", stderr)
	cf.bind(fs)
	page := fs.Int("page", 1, "Page number")
	username, err := parseOnePositional(fs, args, "mz user <username> [--page N]")
	if err != nil {
		return err
	}
	format, err := cf.resolveFormat()
	if err != nil {
		return err
	}
	if *page < 1 {
		return fmt.Errorf("page must be >= 1")
	}
	cl := mz.NewClient(cf.clientOpts())
	up, err := cl.User(ctx, username, *page)
	if err != nil {
		return err
	}
	switch format {
	case "json":
		return writeJSON(stdout, up)
	case "jsonl":
		return writeJSONL(stdout, up.Entries)
	default:
		_, err := io.WriteString(stdout, mz.FormatUserMarkdown(up))
		return err
	}
}

func cmdSearch(ctx context.Context, cf commonFlags, args []string, stdout, stderr io.Writer) error {
	fs := newSubFS("search", stderr)
	cf.bind(fs)
	page := fs.Int("page", 1, "Page number (for title search)")
	comments := fs.Bool("comments", false, "Search recent comments with variant matching and thread expansion")
	all := fs.Bool("all", false, "Search both story titles and recent comments")
	pages := fs.Int("pages", 3, "Comment pages to scan (1-10, with --comments or --all)")
	expand := fs.Int("expand", 3, "Matching threads to expand (0-5, with --comments or --all)")
	q, err := parseOnePositional(fs, args, "mz search <query> [--comments|--all] [--page N] [--pages N] [--expand N]")
	if err != nil {
		return err
	}
	format, err := cf.resolveFormat()
	if err != nil {
		return err
	}
	if *comments && *all {
		return fmt.Errorf("--comments and --all cannot be combined")
	}
	if *page < 1 {
		return fmt.Errorf("page must be >= 1")
	}
	if *pages < 1 || *pages > 10 {
		return fmt.Errorf("pages must be between 1 and 10")
	}
	if *expand < 0 || *expand > 5 {
		return fmt.Errorf("expand must be between 0 and 5")
	}

	cl := mz.NewClient(cf.clientOpts())
	expandArg := *expand
	if expandArg == 0 {
		expandArg = -1
	}
	opts := mz.CommentSearchOptions{
		Pages:         *pages,
		ExpandThreads: expandArg,
	}

	switch {
	case *all:
		res, err := cl.SearchAll(ctx, q, *page, opts)
		if err != nil {
			return err
		}
		switch format {
		case "json":
			return writeJSON(stdout, res)
		case "jsonl":
			if (res.Titles == nil || len(res.Titles.Stories) == 0) && (res.Comments == nil || res.Comments.TotalMatches == 0) && res.Comments != nil {
				fmt.Fprintf(stderr, "note: 0 matches (scanned %d comments across %d pages, expanded %d threads)\n",
					res.Comments.CommentsScanned, res.Comments.PagesScanned, res.Comments.ThreadsExpanded)
				return nil
			}
			enc := json.NewEncoder(stdout)
			if res.Titles != nil {
				for _, st := range res.Titles.Stories {
					if err := enc.Encode(map[string]any{"kind": "story", "story": st}); err != nil {
						return err
					}
				}
			}
			if res.Comments != nil {
				for _, th := range res.Comments.Threads {
					for _, cm := range th.Matches {
						if err := enc.Encode(map[string]any{
							"kind":         "comment",
							"thread_id":    th.ThreadID,
							"thread_title": th.ThreadTitle,
							"expanded":     th.Expanded,
							"comment":      cm,
						}); err != nil {
							return err
						}
					}
				}
			}
			return nil
		case "md", "markdown":
			_, err := io.WriteString(stdout, mz.FormatAllSearchMarkdown(res))
			return err
		default:
			_, err := io.WriteString(stdout, mz.FormatAllSearchHuman(res))
			return err
		}

	case *comments:
		res, err := cl.SearchComments(ctx, q, opts)
		if err != nil {
			return err
		}
		switch format {
		case "json":
			return writeJSON(stdout, res)
		case "jsonl":
			if res.TotalMatches == 0 {
				fmt.Fprintf(stderr, "note: 0 matches (scanned %d comments across %d pages, expanded %d threads)\n",
					res.CommentsScanned, res.PagesScanned, res.ThreadsExpanded)
				return nil
			}
			enc := json.NewEncoder(stdout)
			for _, th := range res.Threads {
				for _, cm := range th.Matches {
					if err := enc.Encode(map[string]any{
						"thread_id":    th.ThreadID,
						"thread_title": th.ThreadTitle,
						"expanded":     th.Expanded,
						"comment":      cm,
					}); err != nil {
						return err
					}
				}
			}
			return nil
		case "md", "markdown":
			_, err := io.WriteString(stdout, mz.FormatCommentSearchMarkdown(res))
			return err
		default:
			_, err := io.WriteString(stdout, mz.FormatCommentSearchHuman(res))
			return err
		}

	default:
		fp, err := cl.Search(ctx, q, *page)
		if err != nil {
			return err
		}
		return outputFeed(fp, format, stdout)
	}
}

func cmdBookmarks(cf commonFlags, args []string, stdout, stderr io.Writer) error {
	fs := newSubFS("bookmarks", stderr)
	cf.bind(fs)
	delID := fs.Int64("delete", 0, "Delete saved bookmark for thread ID")
	if err := parseNoPositional(fs, args); err != nil {
		return err
	}
	format, err := cf.resolveFormat()
	if err != nil {
		return err
	}
	store, err := mz.DefaultBookmarkStore()
	if err != nil {
		return err
	}
	visited := visitedFlags(fs)
	if visited["delete"] {
		if *delID < 1 {
			return fmt.Errorf("--delete requires a thread id >= 1")
		}
		deleted, err := store.Delete(*delID)
		if err != nil {
			return err
		}
		switch format {
		case "json":
			return writeJSON(stdout, map[string]any{"thread_id": *delID, "deleted": deleted})
		case "jsonl":
			return json.NewEncoder(stdout).Encode(map[string]any{"thread_id": *delID, "deleted": deleted})
		default:
			if deleted {
				_, err := fmt.Fprintf(stdout, "Deleted bookmark for thread #%d.\n", *delID)
				return err
			}
			_, err := fmt.Fprintf(stdout, "No bookmark found for thread #%d.\n", *delID)
			return err
		}
	}

	list, err := store.List()
	if err != nil {
		return err
	}
	switch format {
	case "json":
		return writeJSON(stdout, list)
	case "jsonl":
		return writeJSONL(stdout, list)
	case "md", "markdown":
		_, err := io.WriteString(stdout, mz.FormatBookmarksMarkdown(list))
		return err
	default:
		_, err := io.WriteString(stdout, mz.FormatBookmarksHuman(list))
		return err
	}
}

func visitedFlags(fs *flag.FlagSet) map[string]bool {
	seen := map[string]bool{}
	fs.Visit(func(f *flag.Flag) {
		seen[f.Name] = true
	})
	return seen
}

func cmdMCP(ctx context.Context, cf commonFlags, args []string, stderr io.Writer) error {
	fs := newSubFS("mcp", stderr)
	cf.bindHTTP(fs)
	if err := parseNoPositional(fs, args); err != nil {
		return err
	}
	return mcp.New(cf.clientOpts(), version).ServeStdio(ctx, os.Stdin, os.Stdout)
}

func newSubFS(name string, stderr io.Writer) *flag.FlagSet {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(stderr)
	return fs
}

func outputFeed(fp *mz.FeedPage, format string, w io.Writer) error {
	switch format {
	case "json":
		return writeJSON(w, fp)
	case "jsonl":
		return writeJSONL(w, fp.Stories)
	case "md", "markdown":
		_, err := io.WriteString(w, mz.FormatFeedMarkdown(fp))
		return err
	default:
		_, err := io.WriteString(w, mz.FormatFeedHuman(fp))
		return err
	}
}

func writeJSON(w io.Writer, v any) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}

func writeJSONL[T any](w io.Writer, items []T) error {
	enc := json.NewEncoder(w)
	for _, it := range items {
		if err := enc.Encode(it); err != nil {
			return err
		}
	}
	return nil
}

func parseNoPositional(fs *flag.FlagSet, args []string) error {
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() > 0 {
		return fmt.Errorf("unexpected argument %q", fs.Arg(0))
	}
	return nil
}

func parseOnePositional(fs *flag.FlagSet, args []string, usage string) (string, error) {
	reordered := reorderFlagsFirst(fs, args)
	if err := fs.Parse(reordered); err != nil {
		return "", err
	}
	if fs.NArg() == 0 {
		return "", fmt.Errorf("usage: %s", usage)
	}
	if fs.NArg() > 1 {
		return "", fmt.Errorf("unexpected extra argument %q (usage: %s)", fs.Arg(1), usage)
	}
	return fs.Arg(0), nil
}

func reorderFlagsFirst(fs *flag.FlagSet, args []string) []string {
	type boolFlag interface {
		IsBoolFlag() bool
	}
	var flags, pos []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			pos = append(pos, args[i+1:]...)
			break
		}
		if !strings.HasPrefix(a, "-") || a == "-" {
			pos = append(pos, a)
			continue
		}
		flags = append(flags, a)
		if strings.Contains(a, "=") {
			continue
		}
		name := strings.TrimLeft(a, "-")
		f := fs.Lookup(name)
		if f == nil {
			continue
		}
		if bf, ok := f.Value.(boolFlag); ok && bf.IsBoolFlag() {
			continue
		}
		if i+1 < len(args) {
			i++
			flags = append(flags, args[i])
		}
	}
	if len(pos) > 0 {
		flags = append(flags, "--")
		flags = append(flags, pos...)
	}
	return flags
}

func printUsage(w io.Writer) {
	fmt.Fprint(w, `mz: read Macchina Zero from the terminal or an AI assistant (MCP)

Examples:
  mz top                                   Front-page stories
  mz new                                   Newest stories
  mz thread 27                             Read a discussion and its comments
  mz thread 29 --comment 47                Focus a specific comment and its context
  mz thread 29 --resume                    Read only new replies since last visit
  mz bookmarks                             List saved local reading bookmarks
  mz communities                           List active communities
  mz community ai                          Stories in #ai
  mz user antirez                          User profile and recent posts
  mz search redis                          Search recent titles by one word
  mz search "T3 Code" --comments           Search recent comments with thread expansion
  mz search "T3 Code" --all                Search both titles and recent comments
  mz mcp                                   Start the MCP server for AI assistants

Commands:
  top, trending    Front-page stories (--page N, --rss)
  new              Newest stories (--page N, --rss)
  thread <id|url>  Discussion and comments (--page N, --all, --since SEQ, --comment ID, --resume, --flat)
  bookmarks        List or delete local reading bookmarks (--delete ID)
  comments         Recent global comments (--page N, --rss)
  communities      Active communities and open proposals
  community <c>    Stories in community #<c> (--new, --page N)
  user <name>      User profile and recent activity (--page N)
  search <query>   Search titles or comments (--comments, --all, --page N, --pages N, --expand N)
  mcp              Run the stdio MCP server
  version          Print version

Options:
  --json         Output JSON (shorthand for --format json)
  --format       human, md, json, or jsonl (default: human)
  --delay        Minimum pause between requests (default: 1s)
  --base-url     Macchina Zero URL (default: https://macchinazero.com)
  --user-agent   Custom HTTP User-Agent
  -v, --version  Print version
`)
}
