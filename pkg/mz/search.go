package mz

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"
	"unicode"
)

func tokenizeAlnum(s string) []string {
	var tokens []string
	var cur strings.Builder
	for _, r := range strings.ToLower(s) {
		switch {
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			cur.WriteRune(r)
		case (r == '+' || r == '#') && cur.Len() > 0:
			cur.WriteRune(r)
		case cur.Len() > 0:
			tokens = append(tokens, cur.String())
			cur.Reset()
		}
	}
	if cur.Len() > 0 {
		tokens = append(tokens, cur.String())
	}
	return tokens
}

func upstreamSearchTerms(query string) []string {
	raw := tokenizeAlnum(query)
	var pure []string
	for _, tok := range raw {
		cleaned := strings.TrimRight(tok, "+#")
		if cleaned != "" {
			pure = append(pure, cleaned)
		}
	}
	best := ""
	bestLen := 0
	for _, tok := range pure {
		n := len([]rune(tok))
		if n >= 2 && n > bestLen {
			best = tok
			bestLen = n
		}
	}
	var out []string
	if best != "" {
		out = append(out, best)
	}
	if len(pure) >= 2 && len(pure) <= 3 {
		joined := strings.Join(pure, "")
		if len([]rune(joined)) >= 2 && joined != best {
			out = append(out, joined)
		}
	}
	return out
}

// MatchesQuery reports whether text matches query across case and punctuation variants
// without matching arbitrary substrings inside unrelated words.
func MatchesQuery(text, query string) bool {
	qTokens := tokenizeAlnum(query)
	if len(qTokens) == 0 {
		return false
	}
	tTokens := tokenizeAlnum(text)
	if len(tTokens) == 0 {
		return false
	}

	if len(tTokens) >= len(qTokens) {
		for i := 0; i <= len(tTokens)-len(qTokens); i++ {
			ok := true
			for j := range qTokens {
				if tTokens[i+j] != qTokens[j] {
					ok = false
					break
				}
			}
			if ok {
				return true
			}
		}
	}

	collapsed := strings.Join(qTokens, "")
	for _, tok := range tTokens {
		if tok == collapsed {
			return true
		}
	}

	if len(qTokens) == 1 {
		target := qTokens[0]
		for i := 0; i < len(tTokens); i++ {
			if i+1 < len(tTokens) && tTokens[i]+tTokens[i+1] == target {
				return true
			}
			if i+2 < len(tTokens) && tTokens[i]+tTokens[i+1]+tTokens[i+2] == target {
				return true
			}
		}
	}

	return false
}

// SearchComments scans recent global /comments pages for query matches and expands matching threads.
func (c *Client) SearchComments(ctx context.Context, query string, opts CommentSearchOptions) (*CommentSearchResult, error) {
	query = strings.TrimSpace(query)
	if query == "" {
		return nil, fmt.Errorf("search query is required")
	}

	pages := opts.Pages
	if pages <= 0 {
		pages = 3
	} else if pages > 10 {
		pages = 10
	}
	expand := opts.ExpandThreads
	if expand == 0 {
		expand = 3
	} else if expand < 0 {
		expand = 0
	} else if expand > 5 {
		expand = 5
	}
	threadPages := opts.ThreadPages
	if threadPages <= 0 {
		threadPages = 3
	} else if threadPages > 5 {
		threadPages = 5
	}

	res := &CommentSearchResult{
		Query:     query,
		Threads:   []ThreadCommentMatches{},
		ScrapedAt: time.Now().UTC(),
	}

	var threadOrder []int64
	groups := make(map[int64]*ThreadCommentMatches)
	matchIdx := make(map[int64]map[int64]int)

	addMatch := func(rootID int64, cm Comment, title, link string) {
		grp, ok := groups[rootID]
		if !ok {
			if link == "" && rootID > 0 {
				link = fmt.Sprintf("%s/item/%d", c.baseURL, rootID)
			}
			grp = &ThreadCommentMatches{
				ThreadID:    rootID,
				ThreadTitle: title,
				ThreadLink:  link,
				Matches:     []Comment{},
			}
			groups[rootID] = grp
			matchIdx[rootID] = make(map[int64]int)
			threadOrder = append(threadOrder, rootID)
		} else {
			if grp.ThreadTitle == "" && title != "" {
				grp.ThreadTitle = title
			}
			if grp.ThreadLink == "" && link != "" {
				grp.ThreadLink = link
			}
		}

		if cm.ID != 0 {
			if idx, dup := matchIdx[rootID][cm.ID]; dup {
				grp.Matches[idx] = cm
				return
			}
			matchIdx[rootID][cm.ID] = len(grp.Matches)
		}
		grp.Matches = append(grp.Matches, cm)
	}

	for page := 1; page <= pages; page++ {
		cp, err := c.Comments(ctx, page)
		if err != nil {
			return nil, err
		}
		res.PagesScanned++
		for _, cm := range cp.Comments {
			res.CommentsScanned++
			if cm.CreatedAt != nil {
				t := cm.CreatedAt.UTC()
				if res.OldestCommentAt == nil || t.Before(*res.OldestCommentAt) {
					res.OldestCommentAt = &t
				}
			}
			if cm.Deleted || cm.Hidden {
				continue
			}
			if MatchesQuery(cm.BodyText, query) {
				addMatch(cm.RootID, cm, cm.SourceTitle, cm.SourceLink)
			}
		}
		if !cp.HasNext {
			break
		}
	}

	for _, rootID := range threadOrder {
		if res.ThreadsExpanded >= expand {
			break
		}
		if rootID <= 0 {
			continue
		}
		th, err := c.ThreadAll(ctx, rootID, threadPages)
		if err != nil {
			return nil, err
		}
		res.ThreadsExpanded++
		grp := groups[rootID]
		grp.Expanded = true
		if th.Story.Title != "" {
			grp.ThreadTitle = th.Story.Title
		}
		if th.Story.Link != "" {
			grp.ThreadLink = th.Story.Link
		}
		for _, fc := range FlattenComments(th.Comments) {
			if fc.Deleted || fc.Hidden {
				continue
			}
			if MatchesQuery(fc.BodyText, query) {
				if fc.SourceTitle == "" {
					fc.SourceTitle = grp.ThreadTitle
				}
				if fc.SourceLink == "" {
					fc.SourceLink = grp.ThreadLink
				}
				addMatch(rootID, fc, grp.ThreadTitle, grp.ThreadLink)
			}
		}
	}

	for _, rootID := range threadOrder {
		grp := groups[rootID]
		sort.Slice(grp.Matches, func(i, j int) bool {
			a, b := grp.Matches[i], grp.Matches[j]
			if a.Seq != b.Seq && a.Seq > 0 && b.Seq > 0 {
				return a.Seq < b.Seq
			}
			return a.ID < b.ID
		})
		res.TotalMatches += len(grp.Matches)
		res.Threads = append(res.Threads, *grp)
	}

	return res, nil
}

// SearchAll searches both story titles (filtering multi-word variants locally) and recent comments.
func (c *Client) SearchAll(ctx context.Context, query string, titlePage int, opts CommentSearchOptions) (*AllSearchResult, error) {
	query = strings.TrimSpace(query)
	if query == "" {
		return nil, fmt.Errorf("search query is required")
	}

	titles := &FeedPage{
		Source:    "search",
		Page:      max(titlePage, 1),
		Query:     query,
		Stories:   []Story{},
		ScrapedAt: time.Now().UTC(),
	}
	terms := upstreamSearchTerms(query)
	seenStory := map[int64]bool{}
	for _, term := range terms {
		fp, err := c.Search(ctx, term, titlePage)
		if err != nil {
			return nil, err
		}
		if titles.Path == "" {
			titles.Path = fp.Path
			titles.Title = fp.Title
		}
		if fp.HasNext {
			titles.HasNext = true
			if titles.NextPage == 0 || fp.NextPage < titles.NextPage {
				titles.NextPage = fp.NextPage
			}
		}
		if fp.HasPrev {
			titles.HasPrev = true
			titles.PrevPage = fp.PrevPage
		}
		for _, st := range fp.Stories {
			if seenStory[st.ID] {
				continue
			}
			if MatchesQuery(st.Title, query) {
				seenStory[st.ID] = true
				titles.Stories = append(titles.Stories, st)
			}
		}
	}
	if len(terms) == 0 && max(titlePage, 1) == 1 {
		if top, err := c.Top(ctx, 1); err == nil {
			for _, st := range top.Stories {
				if MatchesQuery(st.Title, query) {
					titles.Stories = append(titles.Stories, st)
				}
			}
		}
	}

	comments, err := c.SearchComments(ctx, query, opts)
	if err != nil {
		return nil, err
	}

	return &AllSearchResult{
		Query:    query,
		Titles:   titles,
		Comments: comments,
	}, nil
}
