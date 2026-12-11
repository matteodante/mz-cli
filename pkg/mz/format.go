package mz

import (
	"fmt"
	"strings"
)

// FormatFeedHuman formats a FeedPage for terminal reading.
func FormatFeedHuman(fp *FeedPage) string {
	var b strings.Builder
	title := strings.TrimPrefix(fp.Title, "Macchina Zero · ")
	fmt.Fprintf(&b, "Macchina Zero: %s (page %d, %d stories)\n", title, fp.Page, len(fp.Stories))
	b.WriteString(strings.Repeat("-", 72) + "\n")
	for i, st := range fp.Stories {
		pin := ""
		if st.Pinned {
			pin = "[PIN] "
		}
		sub := ""
		if st.Community != "" {
			sub = " #" + st.Community
		}
		dom := ""
		if st.Domain != "" {
			dom = " (" + st.Domain + ")"
		}
		age := st.AgeText
		if age == "" && st.CreatedAt != nil {
			age = st.CreatedAt.Format("2006-01-02 15:04Z")
		}
		if strings.HasSuffix(fp.Source, "-rss") {
			fmt.Fprintf(&b, "%2d. #%d %s%s%s\n", i+1, st.ID, pin, st.Title, dom)
			fmt.Fprintf(&b, "    by %s%s | %s | %s\n", st.Author, sub, age, st.Link)
		} else {
			fmt.Fprintf(&b, "%2d. [%d pts, %d comments] %s%s%s\n", i+1, st.Score, st.CommentCount, pin, st.Title, dom)
			fmt.Fprintf(&b, "    id=%d | by %s%s | %s | %s\n", st.ID, st.Author, sub, age, st.Link)
		}
		if st.URL != "" {
			fmt.Fprintf(&b, "    url=%s\n", st.URL)
		}
	}
	if len(fp.Fresh) > 0 {
		b.WriteString("\nJust posted:\n")
		for _, f := range fp.Fresh {
			fmt.Fprintf(&b, "  - #%d %s (%s)\n", f.ID, f.Title, f.Link)
		}
	}
	if fp.HasNext {
		fmt.Fprintf(&b, "\nNext page: --page %d\n", fp.NextPage)
	}
	return b.String()
}

// FormatFeedMarkdown formats a FeedPage in Markdown.
func FormatFeedMarkdown(fp *FeedPage) string {
	var b strings.Builder
	title := strings.TrimPrefix(fp.Title, "Macchina Zero · ")
	fmt.Fprintf(&b, "# Macchina Zero: %s (page %d)\n\n", title, fp.Page)
	for i, st := range fp.Stories {
		sub := ""
		if st.Community != "" {
			sub = " `#" + st.Community + "`"
		}
		dom := ""
		if st.Domain != "" {
			dom = " (" + st.Domain + ")"
		}
		if strings.HasSuffix(fp.Source, "-rss") {
			fmt.Fprintf(&b, "%d. **%s**%s%s, by `%s`, id `%d`\n", i+1, st.Title, dom, sub, st.Author, st.ID)
		} else {
			fmt.Fprintf(&b, "%d. **%s**%s%s, score `%d`, comments `%d`, by `%s`, id `%d`\n",
				i+1, st.Title, dom, sub, st.Score, st.CommentCount, st.Author, st.ID)
		}
		if st.URL != "" {
			fmt.Fprintf(&b, "   - URL: %s\n", st.URL)
		}
		fmt.Fprintf(&b, "   - Thread: %s\n", st.Link)
	}
	if fp.HasNext {
		fmt.Fprintf(&b, "\nMore stories available on page %d.\n", fp.NextPage)
	}
	return b.String()
}

// FormatThreadMarkdown formats a Thread and its comment tree in Markdown.
func FormatThreadMarkdown(th *Thread) string {
	var b strings.Builder
	st := th.Story
	fmt.Fprintf(&b, "# #%d: %s\n\n", st.ID, st.Title)
	meta := fmt.Sprintf("by `%s` | score `%d` | comments `%d`", st.Author, st.Score, st.CommentCount)
	if st.Community != "" {
		meta += fmt.Sprintf(" | `#%s`", st.Community)
	}
	if st.CreatedAt != nil {
		meta += " | " + st.CreatedAt.Format("2006-01-02 15:04Z")
	}
	b.WriteString(meta + "\n")
	if st.URL != "" {
		fmt.Fprintf(&b, "URL: %s\n", st.URL)
	}
	fmt.Fprintf(&b, "Thread: %s\n", st.Link)
	if st.BodyText != "" {
		b.WriteString("\n" + st.BodyText + "\n")
	}
	b.WriteString("\n## Comments\n\n")
	if len(th.Comments) == 0 {
		if th.ResumedFrom > 0 {
			fmt.Fprintf(&b, "_No new comments since seq %d._\n", th.ResumedFrom)
		} else {
			b.WriteString("_No comments._\n")
		}
	} else {
		var walk func([]Comment)
		walk = func(list []Comment) {
			for _, c := range list {
				indent := strings.Repeat("  ", c.Depth)
				focused := th.FocusedCommentID > 0 && c.ID == th.FocusedCommentID
				if c.Deleted {
					fTag := ""
					if focused {
						fTag = " [FOCUSED]"
					}
					fmt.Fprintf(&b, "%s- _[deleted by user]_%s (id=%d)\n", indent, fTag, c.ID)
				} else if c.Hidden {
					fTag := ""
					if focused {
						fTag = " [FOCUSED]"
					}
					fmt.Fprintf(&b, "%s- _[hidden by moderator]_%s (id=%d)\n", indent, fTag, c.ID)
				} else {
					badges := ""
					if c.IsOP {
						badges += " [OP]"
					}
					if c.AuthorIsMod {
						badges += " [MOD]"
					}
					if focused {
						badges += " [FOCUSED]"
					}
					rx := ""
					if c.Reactions != nil && c.Reactions.Total() > 0 {
						rx = fmt.Sprintf(" (love:%d fun:%d insightful:%d wtf:%d)",
							c.Reactions.Love, c.Reactions.Fun, c.Reactions.Insightful, c.Reactions.WTF)
					}
					body := strings.ReplaceAll(strings.TrimSpace(c.BodyText), "\n", "\n"+indent+"  ")
					fmt.Fprintf(&b, "%s- **%s**%s | %d pts | seq=%d | #%d%s\n%s  %s\n",
						indent, c.Author, badges, c.Score, c.Seq, c.ID, rx, indent, body)
				}
				if len(c.Children) > 0 {
					walk(c.Children)
				}
			}
		}
		walk(th.Comments)
	}
	if th.ResumedFrom > 0 {
		latest := max(th.ResumedFrom, max(th.MaxSeq, th.LatestSeq))
		if th.MaxSeq > 0 {
			fmt.Fprintf(&b, "\nResumed from seq %d. Latest sequence in this output: %d (pass since=%d to fetch only newer replies).\n", th.ResumedFrom, th.MaxSeq, latest)
		} else {
			fmt.Fprintf(&b, "\nResumed from seq %d. Latest sequence: %d.\n", th.ResumedFrom, latest)
		}
	} else if th.MaxSeq > 0 {
		fmt.Fprintf(&b, "\nLatest sequence in this output: %d (pass since=%d to fetch only newer replies).\n", th.MaxSeq, th.MaxSeq)
	}
	if th.HasNext {
		fmt.Fprintf(&b, "More comments available on page %d (pass page=%d or all=true).\n", th.NextPage, th.NextPage)
	}
	return b.String()
}

// FormatCommentsMarkdown formats a CommentsPage in Markdown.
func FormatCommentsMarkdown(cp *CommentsPage) string {
	var b strings.Builder
	title := strings.TrimPrefix(cp.Title, "Macchina Zero · ")
	fmt.Fprintf(&b, "# Macchina Zero: %s (page %d)\n\n", title, cp.Page)
	for _, c := range cp.Comments {
		src := ""
		if c.SourceTitle != "" {
			src = fmt.Sprintf(" on *%s*", c.SourceTitle)
		}
		body := strings.ReplaceAll(strings.TrimSpace(c.BodyText), "\n", "\n  ")
		if cp.Source == "comments-rss" {
			fmt.Fprintf(&b, "- **%s**%s | #%d (%s)\n  %s\n", c.Author, src, c.ID, c.Link, body)
		} else {
			fmt.Fprintf(&b, "- **%s**%s | %d pts | #%d (%s)\n  %s\n", c.Author, src, c.Score, c.ID, c.Link, body)
		}
	}
	if cp.HasNext {
		fmt.Fprintf(&b, "\nMore comments available on page %d.\n", cp.NextPage)
	}
	return b.String()
}

// FormatCommunitiesMarkdown formats the communities directory in Markdown.
func FormatCommunitiesMarkdown(cp *CommunitiesPage) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# Macchina Zero communities (%d)\n\n", len(cp.Communities))
	for _, c := range cp.Communities {
		fmt.Fprintf(&b, "- `#%s` (%s)\n", c.Name, c.URL)
	}
	if len(cp.Proposals) > 0 {
		b.WriteString("\n## Open proposals\n\n")
		for _, p := range cp.Proposals {
			fmt.Fprintf(&b, "- `#%s` by `%s`, %d/%d votes (%s)\n", p.Name, p.Creator, p.Votes, p.Required, p.Remaining)
		}
	}
	return b.String()
}

// FormatUserMarkdown formats a UserProfile in Markdown.
func FormatUserMarkdown(up *UserProfile) string {
	var b strings.Builder
	mod := ""
	if up.IsMod {
		mod = " [MOD]"
	}
	fmt.Fprintf(&b, "# User: %s%s\n\n", up.Username, mod)
	fmt.Fprintf(&b, "Joined: %s | Published: %d | URL: %s\n\n", up.JoinedText, up.PublishedCount, up.URL)
	for _, e := range up.Entries {
		if e.Story != nil {
			fmt.Fprintf(&b, "- [STORY #%d] **%s** (%d pts, %d comments) %s\n",
				e.Story.ID, e.Story.Title, e.Story.Score, e.Story.CommentCount, e.Story.Link)
		} else if e.Comment != nil {
			body := strings.ReplaceAll(strings.TrimSpace(e.Comment.BodyText), "\n", " ")
			fmt.Fprintf(&b, "- [COMMENT #%d on *%s*] (%d pts): %s\n",
				e.Comment.ID, e.Comment.SourceTitle, e.Comment.Score, body)
		}
	}
	if up.HasNext {
		fmt.Fprintf(&b, "\nMore activity available on page %d.\n", up.NextPage)
	}
	return b.String()
}

func commentSearchCoverage(res *CommentSearchResult) string {
	oldest := ""
	if res.OldestCommentAt != nil {
		oldest = fmt.Sprintf(" (oldest %s)", res.OldestCommentAt.UTC().Format("2006-01-02 15:04Z"))
	}
	return fmt.Sprintf("Scanned %d comments across %d pages%s; expanded %d threads.",
		res.CommentsScanned, res.PagesScanned, oldest, res.ThreadsExpanded)
}

// FormatCommentSearchHuman formats a CommentSearchResult for terminal reading.
func FormatCommentSearchHuman(res *CommentSearchResult) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Macchina Zero comment search: %q (%d matches in %d threads)\n",
		res.Query, res.TotalMatches, len(res.Threads))
	b.WriteString(commentSearchCoverage(res) + "\n")
	b.WriteString(strings.Repeat("-", 72) + "\n")
	if len(res.Threads) == 0 {
		b.WriteString("No matching comments found.\n")
		return b.String()
	}
	for _, th := range res.Threads {
		exp := ""
		if th.Expanded {
			exp = " [expanded]"
		}
		title := th.ThreadTitle
		if title == "" {
			title = fmt.Sprintf("Thread #%d", th.ThreadID)
		}
		fmt.Fprintf(&b, "\n#%d: %s%s (%s)\n", th.ThreadID, title, exp, th.ThreadLink)
		for _, c := range th.Matches {
			seq := ""
			if c.Seq > 0 {
				seq = fmt.Sprintf(" | seq=%d", c.Seq)
			}
			body := strings.ReplaceAll(strings.TrimSpace(c.BodyText), "\n", "\n    ")
			fmt.Fprintf(&b, "  - %s | %d pts%s | #%d | %s\n    %s\n",
				c.Author, c.Score, seq, c.ID, c.Link, body)
		}
	}
	return b.String()
}

// FormatCommentSearchMarkdown formats a CommentSearchResult in Markdown.
func FormatCommentSearchMarkdown(res *CommentSearchResult) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# Macchina Zero comment search: %q (%d matches)\n\n", res.Query, res.TotalMatches)
	b.WriteString(commentSearchCoverage(res) + "\n\n")
	if len(res.Threads) == 0 {
		b.WriteString("_No matching comments found._\n")
		return b.String()
	}
	for _, th := range res.Threads {
		exp := ""
		if th.Expanded {
			exp = " `[expanded]`"
		}
		title := th.ThreadTitle
		if title == "" {
			title = fmt.Sprintf("Thread #%d", th.ThreadID)
		}
		fmt.Fprintf(&b, "## #%d: %s%s\n", th.ThreadID, title, exp)
		if th.ThreadLink != "" {
			fmt.Fprintf(&b, "Thread: %s\n\n", th.ThreadLink)
		}
		for _, c := range th.Matches {
			seq := ""
			if c.Seq > 0 {
				seq = fmt.Sprintf(" | seq=%d", c.Seq)
			}
			body := strings.ReplaceAll(strings.TrimSpace(c.BodyText), "\n", "\n  ")
			fmt.Fprintf(&b, "- **%s** | %d pts%s | #%d (%s)\n  %s\n",
				c.Author, c.Score, seq, c.ID, c.Link, body)
		}
		b.WriteString("\n")
	}
	return b.String()
}

// FormatAllSearchHuman formats combined title and comment search results for terminal reading.
func FormatAllSearchHuman(res *AllSearchResult) string {
	var b strings.Builder
	if res.Titles != nil {
		if len(res.Titles.Stories) == 0 {
			fmt.Fprintf(&b, "Macchina Zero title search: %q (0 stories)\n", res.Query)
			b.WriteString(strings.Repeat("-", 72) + "\n")
			b.WriteString("No matching story titles found on this page.\n")
			if res.Titles.HasNext {
				fmt.Fprintf(&b, "\nNext page: --page %d\n", res.Titles.NextPage)
			}
		} else {
			b.WriteString(FormatFeedHuman(res.Titles))
		}
	}
	if res.Comments != nil {
		if b.Len() > 0 {
			b.WriteString("\n")
		}
		b.WriteString(FormatCommentSearchHuman(res.Comments))
	}
	return b.String()
}

// FormatAllSearchMarkdown formats combined title and comment search results in Markdown.
func FormatAllSearchMarkdown(res *AllSearchResult) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# Macchina Zero search: %q\n\n", res.Query)
	if res.Titles != nil {
		fmt.Fprintf(&b, "## Story titles (%d)\n\n", len(res.Titles.Stories))
		if len(res.Titles.Stories) == 0 {
			b.WriteString("_No matching story titles found on this page._\n")
			if res.Titles.HasNext {
				fmt.Fprintf(&b, "\nMore stories available on page %d.\n", res.Titles.NextPage)
			}
			b.WriteString("\n")
		} else {
			for i, st := range res.Titles.Stories {
				sub := ""
				if st.Community != "" {
					sub = " `#" + st.Community + "`"
				}
				dom := ""
				if st.Domain != "" {
					dom = " (" + st.Domain + ")"
				}
				fmt.Fprintf(&b, "%d. **%s**%s%s, score `%d`, comments `%d`, by `%s`, id `%d`\n",
					i+1, st.Title, dom, sub, st.Score, st.CommentCount, st.Author, st.ID)
				if st.URL != "" {
					fmt.Fprintf(&b, "   - URL: %s\n", st.URL)
				}
				fmt.Fprintf(&b, "   - Thread: %s\n", st.Link)
			}
			if res.Titles.HasNext {
				fmt.Fprintf(&b, "\nMore stories available on page %d.\n", res.Titles.NextPage)
			}
			b.WriteString("\n")
		}
	}
	if res.Comments != nil {
		fmt.Fprintf(&b, "## Comments (%d matches)\n\n", res.Comments.TotalMatches)
		b.WriteString(commentSearchCoverage(res.Comments) + "\n\n")
		if len(res.Comments.Threads) == 0 {
			b.WriteString("_No matching comments found._\n")
		} else {
			for _, th := range res.Comments.Threads {
				exp := ""
				if th.Expanded {
					exp = " `[expanded]`"
				}
				title := th.ThreadTitle
				if title == "" {
					title = fmt.Sprintf("Thread #%d", th.ThreadID)
				}
				fmt.Fprintf(&b, "### #%d: %s%s\n", th.ThreadID, title, exp)
				if th.ThreadLink != "" {
					fmt.Fprintf(&b, "Thread: %s\n\n", th.ThreadLink)
				}
				for _, c := range th.Matches {
					seq := ""
					if c.Seq > 0 {
						seq = fmt.Sprintf(" | seq=%d", c.Seq)
					}
					body := strings.ReplaceAll(strings.TrimSpace(c.BodyText), "\n", "\n  ")
					fmt.Fprintf(&b, "- **%s** | %d pts%s | #%d (%s)\n  %s\n",
						c.Author, c.Score, seq, c.ID, c.Link, body)
				}
				b.WriteString("\n")
			}
		}
	}
	return b.String()
}

// FormatBookmarksHuman formats saved local reading bookmarks for terminal reading.
func FormatBookmarksHuman(bookmarks []Bookmark) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Saved bookmarks (%d)\n", len(bookmarks))
	b.WriteString(strings.Repeat("-", 72) + "\n")
	if len(bookmarks) == 0 {
		b.WriteString("No saved bookmarks.\n")
		return b.String()
	}
	for _, bm := range bookmarks {
		title := bm.Title
		if title == "" {
			title = fmt.Sprintf("Thread #%d", bm.ThreadID)
		}
		fmt.Fprintf(&b, "#%d %s\n", bm.ThreadID, title)
		fmt.Fprintf(&b, "    last_seq=%d | updated=%s", bm.LastSeq, bm.UpdatedAt.UTC().Format("2006-01-02 15:04Z"))
		if bm.Link != "" {
			fmt.Fprintf(&b, " | %s", bm.Link)
		}
		b.WriteString("\n")
	}
	return b.String()
}

// FormatBookmarksMarkdown formats saved local reading bookmarks in Markdown.
func FormatBookmarksMarkdown(bookmarks []Bookmark) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# Saved bookmarks (%d)\n\n", len(bookmarks))
	if len(bookmarks) == 0 {
		b.WriteString("_No saved bookmarks._\n")
		return b.String()
	}
	for _, bm := range bookmarks {
		title := bm.Title
		if title == "" {
			title = fmt.Sprintf("Thread #%d", bm.ThreadID)
		}
		link := ""
		if bm.Link != "" {
			link = fmt.Sprintf(" (%s)", bm.Link)
		}
		fmt.Fprintf(&b, "- **#%d: %s** | last_seq=`%d` | updated `%s`%s\n",
			bm.ThreadID, title, bm.LastSeq, bm.UpdatedAt.UTC().Format("2006-01-02 15:04Z"), link)
	}
	return b.String()
}
