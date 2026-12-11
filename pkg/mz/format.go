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
		b.WriteString("_No comments._\n")
		return b.String()
	}
	var walk func([]Comment)
	walk = func(list []Comment) {
		for _, c := range list {
			indent := strings.Repeat("  ", c.Depth)
			if c.Deleted {
				fmt.Fprintf(&b, "%s- _[deleted by user]_ (id=%d)\n", indent, c.ID)
			} else if c.Hidden {
				fmt.Fprintf(&b, "%s- _[hidden by moderator]_ (id=%d)\n", indent, c.ID)
			} else {
				badges := ""
				if c.IsOP {
					badges += " [OP]"
				}
				if c.AuthorIsMod {
					badges += " [MOD]"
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
	if th.MaxSeq > 0 {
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
