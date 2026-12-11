package mz

import (
	"bytes"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"golang.org/x/net/html"
)

const mzDateLayout = "2 Jan 2006, 15:04 UTC"

var (
	reItemID    = regexp.MustCompile(`/item/(\d+)`)
	reFocusID   = regexp.MustCompile(`focus=(\d+)`)
	reVotesPair = regexp.MustCompile(`(\d+)\s*/\s*(\d+)\s*votes`)
	rePublished = regexp.MustCompile(`(\d+)\s+published`)
	reDigits    = regexp.MustCompile(`\d+`)
)

// ParseFeedHTML parses "/", "/new", "/s/<community>", or "/search?q=..." HTML pages.
func ParseFeedHTML(raw []byte, baseURL, source, path string, page int) (*FeedPage, error) {
	doc, err := html.Parse(bytes.NewReader(raw))
	if err != nil {
		return nil, fmt.Errorf("parse html: %w", err)
	}
	baseURL = strings.TrimRight(baseURL, "/")
	fp := &FeedPage{
		Source:    source,
		Path:      path,
		Page:      max(page, 1),
		Stories:   []Story{},
		ScrapedAt: time.Now().UTC(),
	}

	if titleNode := findFirst(doc, func(n *html.Node) bool {
		return n.Type == html.ElementNode && n.Data == "title"
	}); titleNode != nil {
		t := strings.TrimSpace(textContent(titleNode))
		fp.Title = strings.TrimSuffix(t, " · Macchina Zero")
	}

	mainNode := findMain(doc)
	if mainNode == nil {
		return nil, fmt.Errorf("unexpected HTML response: missing <main id=\"main\">")
	}

	if subInfo := findFirst(mainNode, func(n *html.Node) bool {
		return isElem(n, "details") && hasClass(n, "sub-info")
	}); subInfo != nil {
		info := &CommunityInfo{}
		if strings.HasPrefix(path, "/s/") {
			name := strings.TrimPrefix(path, "/s/")
			if idx := strings.IndexByte(name, '?'); idx >= 0 {
				name = name[:idx]
			}
			info.Name = name
			info.URL = baseURL + "/s/" + name
		}
		if p := findFirst(subInfo, func(n *html.Node) bool { return isElem(n, "p") }); p != nil {
			info.Opened = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(textContent(p)), "Opened"))
		}
		for _, a := range findAll(subInfo, func(n *html.Node) bool {
			return isElem(n, "a") && hasClass(n, "author")
		}) {
			name, _, _ := parseAuthorNode(a)
			if name != "" {
				info.Founders = append(info.Founders, name)
			}
		}
		fp.Community = info
	}

	if freshDiv := findFirst(mainNode, func(n *html.Node) bool {
		return isElem(n, "div") && hasClass(n, "fresh")
	}); freshDiv != nil {
		for _, a := range findAll(freshDiv, func(n *html.Node) bool { return isElem(n, "a") }) {
			href := attr(a, "href")
			id := extractItemID(href)
			if id == 0 {
				continue
			}
			fp.Fresh = append(fp.Fresh, Story{
				ID:    id,
				Title: strings.TrimSpace(textContent(a)),
				Link:  absURL(baseURL, href),
			})
		}
	}

	for _, art := range findAll(mainNode, func(n *html.Node) bool {
		return isElem(n, "article") && hasClass(n, "story")
	}) {
		st := parseStoryArticle(art, baseURL)
		if st.ID != 0 {
			fp.Stories = append(fp.Stories, st)
		}
	}

	fp.HasPrev, fp.PrevPage, fp.HasNext, fp.NextPage = parsePager(mainNode)
	return fp, nil
}

// ParseCommentsHTML parses the global "/comments" page.
func ParseCommentsHTML(raw []byte, baseURL, path string, page int) (*CommentsPage, error) {
	doc, err := html.Parse(bytes.NewReader(raw))
	if err != nil {
		return nil, fmt.Errorf("parse html: %w", err)
	}
	baseURL = strings.TrimRight(baseURL, "/")
	cp := &CommentsPage{
		Source:    "comments",
		Path:      path,
		Page:      max(page, 1),
		Title:     "Comments",
		Comments:  []Comment{},
		ScrapedAt: time.Now().UTC(),
	}
	mainNode := findMain(doc)
	if mainNode == nil {
		return nil, fmt.Errorf("unexpected HTML response: missing <main id=\"main\">")
	}
	for c := mainNode.FirstChild; c != nil; c = c.NextSibling {
		if isElem(c, "article") && hasClass(c, "comment") {
			cp.Comments = append(cp.Comments, parseCommentArticle(c, baseURL, 0, 0, 0))
		}
	}
	cp.HasPrev, cp.PrevPage, cp.HasNext, cp.NextPage = parsePager(mainNode)
	return cp, nil
}

// ParseThreadHTML parses "/item/<id>" (both nested thread view and ?show=new view).
func ParseThreadHTML(raw []byte, baseURL string, page int) (*Thread, error) {
	doc, err := html.Parse(bytes.NewReader(raw))
	if err != nil {
		return nil, fmt.Errorf("parse html: %w", err)
	}
	baseURL = strings.TrimRight(baseURL, "/")
	th := &Thread{
		Page:      max(page, 1),
		Comments:  []Comment{},
		ScrapedAt: time.Now().UTC(),
	}
	mainNode := findMain(doc)
	if mainNode == nil {
		return nil, fmt.Errorf("missing <main> element")
	}

	if lead := findFirst(mainNode, func(n *html.Node) bool {
		return isElem(n, "section") && hasClass(n, "lead")
	}); lead != nil {
		if art := findFirst(lead, func(n *html.Node) bool {
			return isElem(n, "article") && hasClass(n, "story")
		}); art != nil {
			th.Story = parseStoryArticle(art, baseURL)
		}
		if bodyDiv := findDirectChild(lead, func(n *html.Node) bool {
			return isElem(n, "div") && hasClass(n, "body")
		}); bodyDiv != nil {
			th.Story.BodyText = renderBodyText(bodyDiv)
		}
	}

	if tabs := findFirst(mainNode, func(n *html.Node) bool {
		return isElem(n, "div") && hasClass(n, "thread-tabs")
	}); tabs != nil {
		if v, err := strconv.ParseInt(attr(tabs, "data-latest"), 10, 64); err == nil {
			th.LatestSeq = v
		}
		if v, err := strconv.ParseInt(attr(tabs, "data-since"), 10, 64); err == nil {
			th.Since = v
		}
		if th.Story.ID == 0 {
			if v, err := strconv.ParseInt(attr(tabs, "data-thread"), 10, 64); err == nil {
				th.Story.ID = v
			}
		}
	}

	if comp := findFirst(mainNode, func(n *html.Node) bool {
		return isElem(n, "div") && hasClass(n, "thread-compose")
	}); comp != nil {
		if strings.Contains(strings.ToLower(textContent(comp)), "discussion is closed") {
			th.Closed = true
		}
	}

	if sec := findFirst(mainNode, func(n *html.Node) bool {
		return isElem(n, "section") && hasClass(n, "comments")
	}); sec != nil {
		for c := sec.FirstChild; c != nil; c = c.NextSibling {
			if isElem(c, "article") && hasClass(c, "comment") {
				cm := parseCommentArticle(c, baseURL, th.Story.ID, th.Story.ID, 0)
				th.Comments = append(th.Comments, cm)
			}
		}
	}

	th.CommentTotal, th.MaxSeq = countAndMaxSeq(th.Comments)
	th.HasPrev, th.PrevPage, th.HasNext, th.NextPage = parsePager(mainNode)
	return th, nil
}

// ParseCommunitiesHTML parses "/communities".
func ParseCommunitiesHTML(raw []byte, baseURL string) (*CommunitiesPage, error) {
	doc, err := html.Parse(bytes.NewReader(raw))
	if err != nil {
		return nil, fmt.Errorf("parse html: %w", err)
	}
	baseURL = strings.TrimRight(baseURL, "/")
	cp := &CommunitiesPage{
		Communities: []CommunityInfo{},
		Proposals:   []CommunityProposal{},
		ScrapedAt:   time.Now().UTC(),
	}
	mainNode := findMain(doc)
	if mainNode == nil {
		return nil, fmt.Errorf("unexpected HTML response: missing <main id=\"main\">")
	}

	if inline := findFirst(mainNode, func(n *html.Node) bool {
		return isElem(n, "div") && hasClass(n, "inline")
	}); inline != nil {
		for _, a := range findAll(inline, func(n *html.Node) bool { return isElem(n, "a") }) {
			href := attr(a, "href")
			if strings.HasPrefix(href, "/s/") {
				name := strings.TrimPrefix(href, "/s/")
				cp.Communities = append(cp.Communities, CommunityInfo{
					Name: name,
					URL:  baseURL + href,
				})
			}
		}
	}

	for _, prop := range findAll(mainNode, func(n *html.Node) bool {
		return isElem(n, "div") && hasClass(n, "proposal")
	}) {
		p := CommunityProposal{}
		for _, a := range findAll(prop, func(n *html.Node) bool { return isElem(n, "a") }) {
			href := attr(a, "href")
			if strings.HasPrefix(href, "/s/") && p.Name == "" {
				p.Name = strings.TrimPrefix(href, "/s/")
				p.URL = baseURL + href
			} else if strings.HasPrefix(href, "/u/") && p.Creator == "" {
				p.Creator = strings.TrimPrefix(href, "/u/")
			}
		}
		if sm := findFirst(prop, func(n *html.Node) bool { return isElem(n, "small") }); sm != nil {
			txt := textContent(sm)
			if m := reVotesPair.FindStringSubmatch(txt); len(m) == 3 {
				p.Votes, _ = strconv.Atoi(m[1])
				p.Required, _ = strconv.Atoi(m[2])
			}
			if sp := findFirst(sm, func(n *html.Node) bool { return isElem(n, "span") && attr(n, "title") != "" }); sp != nil {
				p.Remaining = strings.TrimSpace(textContent(sp))
				p.ExpiresAt = parseDate(attr(sp, "title"))
			}
		}
		if p.Name != "" {
			cp.Proposals = append(cp.Proposals, p)
		}
	}

	return cp, nil
}

// ParseUserHTML parses "/u/<username>".
func ParseUserHTML(raw []byte, baseURL, username string, page int) (*UserProfile, error) {
	doc, err := html.Parse(bytes.NewReader(raw))
	if err != nil {
		return nil, fmt.Errorf("parse html: %w", err)
	}
	baseURL = strings.TrimRight(baseURL, "/")
	up := &UserProfile{
		Username:  username,
		URL:       baseURL + "/u/" + url.PathEscape(username),
		Page:      max(page, 1),
		Entries:   []UserActivityEntry{},
		ScrapedAt: time.Now().UTC(),
	}
	mainNode := findMain(doc)
	if mainNode == nil {
		return nil, fmt.Errorf("unexpected HTML response: missing <main id=\"main\">")
	}

	if bar := findFirst(mainNode, func(n *html.Node) bool {
		return isElem(n, "div") && hasClass(n, "profile")
	}); bar != nil {
		if h1 := findFirst(bar, func(n *html.Node) bool { return isElem(n, "h1") }); h1 != nil {
			if findFirst(h1, func(n *html.Node) bool { return hasClass(n, "mod-badge") }) != nil {
				up.IsMod = true
			}
			if name := directText(h1); name != "" {
				up.Username = name
			} else if sp := findFirst(h1, func(n *html.Node) bool {
				return isElem(n, "span") && !hasClass(n, "mod-badge")
			}); sp != nil {
				if name := strings.TrimSpace(textContent(sp)); name != "" {
					up.Username = name
				}
			}
		}
		for _, sp := range findAll(bar, func(n *html.Node) bool { return isElem(n, "span") }) {
			txt := strings.TrimSpace(strings.ReplaceAll(textContent(sp), "\u00a0", " "))
			if !strings.HasPrefix(txt, "Joined ") {
				continue
			}
			parts := strings.Split(txt, "·")
			joinedStr := strings.TrimSpace(strings.TrimPrefix(parts[0], "Joined "))
			up.JoinedText = joinedStr
			if timeEl := findFirst(sp, func(n *html.Node) bool { return isElem(n, "time") && attr(n, "title") != "" }); timeEl != nil {
				up.JoinedAt = parseDate(attr(timeEl, "title"))
				if up.JoinedText == "" {
					up.JoinedText = strings.TrimSpace(textContent(timeEl))
				}
			}
			if up.JoinedAt == nil {
				up.JoinedAt = parseDate(joinedStr)
			}
			if m := rePublished.FindStringSubmatch(txt); len(m) == 2 {
				up.PublishedCount, _ = strconv.Atoi(m[1])
			}
			break
		}
	}

	for c := mainNode.FirstChild; c != nil; c = c.NextSibling {
		if !isElem(c, "article") {
			continue
		}
		if hasClass(c, "story") {
			st := parseStoryArticle(c, baseURL)
			if st.ID != 0 {
				up.Entries = append(up.Entries, UserActivityEntry{Kind: "story", Story: &st})
			}
		} else if hasClass(c, "comment") {
			cm := parseCommentArticle(c, baseURL, 0, 0, 0)
			if cm.ID != 0 {
				up.Entries = append(up.Entries, UserActivityEntry{Kind: "comment", Comment: &cm})
			}
		}
	}

	up.HasPrev, up.PrevPage, up.HasNext, up.NextPage = parsePager(mainNode)
	return up, nil
}

func parseStoryArticle(art *html.Node, baseURL string) Story {
	st := Story{
		Pinned: hasClass(art, "pinned"),
	}
	if idAttr := attr(art, "id"); strings.HasPrefix(idAttr, "i") {
		st.ID, _ = strconv.ParseInt(strings.TrimPrefix(idAttr, "i"), 10, 64)
	}

	if scoreDiv := findFirst(art, func(n *html.Node) bool {
		return isElem(n, "div") && hasClass(n, "score")
	}); scoreDiv != nil {
		if b := findFirst(scoreDiv, func(n *html.Node) bool { return isElem(n, "b") }); b != nil {
			st.Score, _ = strconv.Atoi(strings.TrimSpace(textContent(b)))
		}
	}

	if mainDiv := findFirst(art, func(n *html.Node) bool {
		return isElem(n, "div") && hasClass(n, "story-main")
	}); mainDiv != nil {
		if h2 := findFirst(mainDiv, func(n *html.Node) bool { return isElem(n, "h2") }); h2 != nil {
			if findFirst(h2, func(n *html.Node) bool { return hasClass(n, "pin-badge") }) != nil {
				st.Pinned = true
			}
			if a := findFirst(h2, func(n *html.Node) bool { return isElem(n, "a") && hasClass(n, "headline") }); a != nil {
				st.Title = strings.TrimSpace(textContent(a))
				href := attr(a, "href")
				if strings.HasPrefix(href, "/item/") {
					st.Link = absURL(baseURL, href)
					if st.ID == 0 {
						st.ID = extractItemID(href)
					}
				} else if href != "" {
					st.URL = href
				}
			}
			if dom := findFirst(h2, func(n *html.Node) bool { return isElem(n, "span") && hasClass(n, "domain") }); dom != nil {
				st.Domain = strings.TrimSpace(textContent(dom))
			}
		}
		if meta := findFirst(mainDiv, func(n *html.Node) bool {
			return isElem(n, "div") && hasClass(n, "meta")
		}); meta != nil {
			for c := meta.FirstChild; c != nil; c = c.NextSibling {
				if c.Type != html.ElementNode {
					continue
				}
				switch {
				case hasClass(c, "author"):
					st.Author, st.AuthorIsMod, st.Anonymous = parseAuthorNode(c)
				case c.Data == "a" && hasClass(c, "tag"):
					st.Community = strings.TrimPrefix(strings.TrimSpace(textContent(c)), "#")
				case c.Data == "a" && strings.HasPrefix(attr(c, "href"), "/item/"):
					href := attr(c, "href")
					if st.Link == "" {
						st.Link = absURL(baseURL, href)
					}
					if st.ID == 0 {
						st.ID = extractItemID(href)
					}
					if titleAttr := attr(c, "title"); titleAttr != "" {
						st.CreatedAt = parseDate(titleAttr)
					}
					st.AgeText = strings.TrimSpace(textContent(c))
				case c.Data == "span" && strings.EqualFold(strings.TrimSpace(textContent(c)), "edited"):
					st.Edited = true
				}
			}
		}
	}

	if disc := findFirst(art, func(n *html.Node) bool {
		return isElem(n, "a") && hasClass(n, "discussion")
	}); disc != nil {
		if st.Link == "" {
			st.Link = absURL(baseURL, attr(disc, "href"))
		}
		if m := reDigits.FindString(textContent(disc)); m != "" {
			st.CommentCount, _ = strconv.Atoi(m)
		} else if m := reDigits.FindString(attr(disc, "aria-label")); m != "" {
			st.CommentCount, _ = strconv.Atoi(m)
		}
	}

	if st.Link == "" && st.ID != 0 {
		st.Link = fmt.Sprintf("%s/item/%d", baseURL, st.ID)
	}
	return st
}

func parseCommentArticle(art *html.Node, baseURL string, rootID, parentID int64, depth int) Comment {
	cm := Comment{
		RootID:   rootID,
		ParentID: parentID,
		Depth:    depth,
	}
	if idAttr := attr(art, "id"); strings.HasPrefix(idAttr, "c") {
		cm.ID, _ = strconv.ParseInt(strings.TrimPrefix(idAttr, "c"), 10, 64)
	}
	if seqAttr := attr(art, "data-seq"); seqAttr != "" {
		cm.Seq, _ = strconv.ParseInt(seqAttr, 10, 64)
	}

	if tomb := findDirectChild(art, func(n *html.Node) bool {
		return isElem(n, "div") && hasClass(n, "tombstone")
	}); tomb != nil {
		txt := strings.ToLower(strings.TrimSpace(textContent(tomb)))
		if strings.Contains(txt, "deleted") {
			cm.Deleted = true
		} else {
			cm.Hidden = true
		}
	}

	if src := findDirectChild(art, func(n *html.Node) bool {
		return (isElem(n, "a") || isElem(n, "span")) && hasClass(n, "source")
	}); src != nil {
		cm.SourceTitle = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(textContent(src)), "↳"))
		if href := attr(src, "href"); href != "" {
			cm.SourceLink = absURL(baseURL, href)
			if cm.RootID == 0 {
				cm.RootID = extractItemID(href)
			}
		}
	}

	if row := findDirectChild(art, func(n *html.Node) bool {
		return isElem(n, "div") && hasClass(n, "comment-row")
	}); row != nil {
		if scoreDiv := findFirst(row, func(n *html.Node) bool {
			return isElem(n, "div") && hasClass(n, "score")
		}); scoreDiv != nil {
			if b := findFirst(scoreDiv, func(n *html.Node) bool { return isElem(n, "b") }); b != nil {
				cm.Score, _ = strconv.Atoi(strings.TrimSpace(textContent(b)))
			}
		}
		if content := findFirst(row, func(n *html.Node) bool {
			return isElem(n, "div") && hasClass(n, "comment-content")
		}); content != nil {
			if meta := findDirectChild(content, func(n *html.Node) bool {
				return isElem(n, "div") && hasClass(n, "meta")
			}); meta != nil {
				for c := meta.FirstChild; c != nil; c = c.NextSibling {
					if c.Type != html.ElementNode {
						continue
					}
					switch {
					case hasClass(c, "author"):
						cm.Author, cm.AuthorIsMod, cm.Anonymous = parseAuthorNode(c)
					case c.Data == "span" && hasClass(c, "tag") && strings.TrimSpace(textContent(c)) == "OP":
						cm.IsOP = true
					case c.Data == "span" && strings.EqualFold(strings.TrimSpace(textContent(c)), "edited"):
						cm.Edited = true
					case c.Data == "a":
						txt := strings.TrimSpace(textContent(c))
						href := attr(c, "href")
						if txt == "parent" {
							if m := reFocusID.FindStringSubmatch(href); len(m) == 2 {
								cm.ParentID, _ = strconv.ParseInt(m[1], 10, 64)
							}
						} else if attr(c, "title") != "" && strings.HasPrefix(href, "/item/") {
							cm.Link = absURL(baseURL, href)
							if cm.RootID == 0 {
								cm.RootID = extractItemID(href)
							}
							cm.CreatedAt = parseDate(attr(c, "title"))
							cm.AgeText = txt
						}
					}
				}
			}

			if bodyDiv := findDirectChild(content, func(n *html.Node) bool {
				return isElem(n, "div") && hasClass(n, "body")
			}); bodyDiv != nil {
				cm.BodyText = renderBodyText(bodyDiv)
			}

			if controls := findDirectChild(content, func(n *html.Node) bool {
				return isElem(n, "div") && hasClass(n, "comment-controls")
			}); controls != nil {
				cm.Reactions = parseReactions(controls)
			}
		}
	}

	if cm.Link == "" && cm.RootID != 0 && cm.ID != 0 {
		cm.Link = fmt.Sprintf("%s/item/%d?focus=%d#c%d", baseURL, cm.RootID, cm.ID, cm.ID)
	}

	if branch := findDirectChild(art, func(n *html.Node) bool {
		return isElem(n, "div") && hasClass(n, "branch")
	}); branch != nil {
		for c := branch.FirstChild; c != nil; c = c.NextSibling {
			if isElem(c, "article") && hasClass(c, "comment") {
				child := parseCommentArticle(c, baseURL, cm.RootID, cm.ID, depth+1)
				cm.Children = append(cm.Children, child)
			}
		}
	}

	return cm
}

func parseReactions(controls *html.Node) *Reactions {
	group := findFirst(controls, func(n *html.Node) bool {
		return isElem(n, "span") && hasClass(n, "reaction-counts")
	})
	if group == nil {
		return nil
	}
	var r Reactions
	for c := group.FirstChild; c != nil; c = c.NextSibling {
		if !isElem(c, "span") {
			continue
		}
		tip := strings.ToLower(strings.TrimSpace(attr(c, "data-tip")))
		if tip == "" {
			aria := strings.ToLower(attr(c, "aria-label"))
			if parts := strings.SplitN(aria, ",", 2); len(parts) == 2 {
				tip = strings.TrimSpace(parts[0])
			}
		}
		cnt := 0
		if m := reDigits.FindString(textContent(c)); m != "" {
			cnt, _ = strconv.Atoi(m)
		} else if m := reDigits.FindString(attr(c, "aria-label")); m != "" {
			cnt, _ = strconv.Atoi(m)
		}
		switch tip {
		case "love":
			r.Love = cnt
		case "fun":
			r.Fun = cnt
		case "insightful":
			r.Insightful = cnt
		case "wtf":
			r.WTF = cnt
		}
	}
	if r.Total() == 0 {
		return nil
	}
	return &r
}

func parseAuthorNode(n *html.Node) (name string, isMod bool, anonymous bool) {
	anonymous = n.Data == "span"
	if findFirst(n, func(c *html.Node) bool { return hasClass(c, "mod-badge") }) != nil {
		isMod = true
	}
	name = directText(n)
	if name == "" && n.Data == "a" {
		if href := attr(n, "href"); strings.HasPrefix(href, "/u/") {
			name = strings.TrimPrefix(href, "/u/")
		}
	}
	return name, isMod, anonymous
}

func parsePager(root *html.Node) (hasPrev bool, prevPage int, hasNext bool, nextPage int) {
	pager := findFirst(root, func(n *html.Node) bool {
		return isElem(n, "div") && hasClass(n, "pager")
	})
	if pager == nil {
		return false, 0, false, 0
	}
	for _, a := range findAll(pager, func(n *html.Node) bool { return isElem(n, "a") }) {
		txt := strings.ToLower(strings.TrimSpace(textContent(a)))
		href := attr(a, "href")
		p := extractPageParam(href)
		if strings.Contains(txt, "previous") {
			hasPrev = true
			if p == 0 {
				p = 1
			}
			prevPage = p
		} else if strings.Contains(txt, "more") || strings.Contains(txt, "next") {
			hasNext = true
			nextPage = p
		}
	}
	return hasPrev, prevPage, hasNext, nextPage
}

func extractPageParam(href string) int {
	u, err := url.Parse(href)
	if err != nil {
		return 0
	}
	p, _ := strconv.Atoi(u.Query().Get("page"))
	return p
}

func extractItemID(href string) int64 {
	m := reItemID.FindStringSubmatch(href)
	if len(m) != 2 {
		return 0
	}
	id, _ := strconv.ParseInt(m[1], 10, 64)
	return id
}

func parseDate(raw string) *time.Time {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	if t, err := time.Parse(mzDateLayout, raw); err == nil {
		u := t.UTC()
		return &u
	}
	if t, err := time.Parse("2 Jan 2006", raw); err == nil {
		u := t.UTC()
		return &u
	}
	return nil
}

func countAndMaxSeq(comments []Comment) (int, int64) {
	total := 0
	var maxSeq int64
	var walk func([]Comment)
	walk = func(list []Comment) {
		for _, c := range list {
			total++
			if c.Seq > maxSeq {
				maxSeq = c.Seq
			}
			if len(c.Children) > 0 {
				walk(c.Children)
			}
		}
	}
	walk(comments)
	return total, maxSeq
}

func findMain(doc *html.Node) *html.Node {
	return findFirst(doc, func(n *html.Node) bool { return isElem(n, "main") && attr(n, "id") == "main" })
}

func isElem(n *html.Node, tag string) bool {
	return n != nil && n.Type == html.ElementNode && n.Data == tag
}

func attr(n *html.Node, key string) string {
	for _, a := range n.Attr {
		if a.Key == key {
			return a.Val
		}
	}
	return ""
}

func hasClass(n *html.Node, class string) bool {
	for _, part := range strings.Fields(attr(n, "class")) {
		if part == class {
			return true
		}
	}
	return false
}

func findDirectChild(parent *html.Node, pred func(*html.Node) bool) *html.Node {
	for c := parent.FirstChild; c != nil; c = c.NextSibling {
		if pred(c) {
			return c
		}
	}
	return nil
}

func findFirst(root *html.Node, pred func(*html.Node) bool) *html.Node {
	var found *html.Node
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if found != nil || n == nil {
			return
		}
		if pred(n) {
			found = n
			return
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(root)
	return found
}

func findAll(root *html.Node, pred func(*html.Node) bool) []*html.Node {
	var out []*html.Node
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n == nil {
			return
		}
		if pred(n) {
			out = append(out, n)
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(root)
	return out
}

func directText(n *html.Node) string {
	var b strings.Builder
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if c.Type == html.TextNode {
			b.WriteString(c.Data)
		}
	}
	return strings.TrimSpace(b.String())
}

func textContent(n *html.Node) string {
	var b strings.Builder
	var walk func(*html.Node)
	walk = func(cur *html.Node) {
		if cur == nil {
			return
		}
		if cur.Type == html.TextNode {
			b.WriteString(cur.Data)
			return
		}
		for c := cur.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(n)
	return b.String()
}

func renderBodyText(n *html.Node) string {
	var b strings.Builder
	var walk func(*html.Node)
	walk = func(cur *html.Node) {
		if cur == nil {
			return
		}
		if cur.Type == html.TextNode {
			b.WriteString(cur.Data)
			return
		}
		if cur.Type == html.ElementNode {
			switch cur.Data {
			case "br":
				b.WriteByte('\n')
				return
			case "q":
				if b.Len() > 0 && !strings.HasSuffix(b.String(), "\n") {
					b.WriteByte('\n')
				}
				b.WriteString("> ")
				for c := cur.FirstChild; c != nil; c = c.NextSibling {
					walk(c)
				}
				b.WriteByte('\n')
				return
			case "pre":
				if b.Len() > 0 && !strings.HasSuffix(b.String(), "\n") {
					b.WriteByte('\n')
				}
				b.WriteString("```\n")
				b.WriteString(strings.TrimRight(textContent(cur), "\n"))
				b.WriteString("\n```\n")
				return
			}
		}
		for c := cur.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		walk(c)
	}
	return strings.TrimSpace(b.String())
}

func absURL(baseURL, href string) string {
	if href == "" {
		return ""
	}
	if strings.HasPrefix(href, "http://") || strings.HasPrefix(href, "https://") {
		return href
	}
	if strings.HasPrefix(href, "/") {
		return baseURL + href
	}
	return baseURL + "/" + href
}
