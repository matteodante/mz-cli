package mz

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"golang.org/x/net/html"
)

type rssDocument struct {
	XMLName xml.Name    `xml:"rss"`
	Channel *rssChannel `xml:"channel"`
}

type rssChannel struct {
	Title       string    `xml:"title"`
	Link        string    `xml:"link"`
	Description string    `xml:"description"`
	Items       []rssItem `xml:"item"`
}

type rssItem struct {
	Title       string `xml:"title"`
	Link        string `xml:"link"`
	Comments    string `xml:"comments"`
	GUID        string `xml:"guid"`
	PubDate     string `xml:"pubDate"`
	Creator     string `xml:"creator"`
	Category    string `xml:"category"`
	Description string `xml:"description"`
}

var reCommentAnchor = regexp.MustCompile(`#c(\d+)`)

// ParseFeedRSS parses Macchina Zero's /top/rss or /rss feeds into a FeedPage.
func ParseFeedRSS(raw []byte, baseURL, source, path string) (*FeedPage, error) {
	var doc rssDocument
	if err := xml.Unmarshal(raw, &doc); err != nil {
		return nil, fmt.Errorf("parse rss: %w", err)
	}
	if doc.Channel == nil {
		return nil, fmt.Errorf("parse rss: missing <channel> element")
	}
	baseURL = strings.TrimRight(baseURL, "/")
	fp := &FeedPage{
		Source:    source,
		Path:      path,
		Page:      1,
		Title:     strings.TrimSpace(doc.Channel.Title),
		Stories:   make([]Story, 0, len(doc.Channel.Items)),
		ScrapedAt: time.Now().UTC(),
	}

	for _, it := range doc.Channel.Items {
		discLink := strings.TrimSpace(it.Comments)
		if discLink == "" {
			discLink = strings.TrimSpace(it.GUID)
		}
		id := extractItemID(discLink)
		if id == 0 {
			id = extractItemID(it.Link)
		}

		extURL := strings.TrimSpace(it.Link)
		domain := ""
		if extURL == discLink || strings.HasPrefix(extURL, baseURL+"/item/") {
			extURL = ""
		} else if extURL != "" {
			if u, err := url.Parse(extURL); err == nil {
				domain = strings.TrimPrefix(u.Hostname(), "www.")
			}
		}

		bodyText := cleanRSSDescription(it.Description)
		pub := parseRSSDate(it.PubDate)

		st := Story{
			ID:        id,
			Title:     strings.TrimSpace(it.Title),
			URL:       extURL,
			Domain:    domain,
			Link:      discLink,
			Author:    strings.TrimSpace(it.Creator),
			Community: strings.TrimSpace(it.Category),
			CreatedAt: pub,
			BodyText:  bodyText,
		}
		if st.Link == "" && st.ID != 0 {
			st.Link = fmt.Sprintf("%s/item/%d", baseURL, st.ID)
		}
		fp.Stories = append(fp.Stories, st)
	}

	return fp, nil
}

// ParseCommentsRSS parses Macchina Zero's /comments/rss feed into a CommentsPage.
func ParseCommentsRSS(raw []byte, baseURL, path string) (*CommentsPage, error) {
	var doc rssDocument
	if err := xml.Unmarshal(raw, &doc); err != nil {
		return nil, fmt.Errorf("parse comments rss: %w", err)
	}
	if doc.Channel == nil {
		return nil, fmt.Errorf("parse comments rss: missing <channel> element")
	}
	baseURL = strings.TrimRight(baseURL, "/")
	cp := &CommentsPage{
		Source:    "comments-rss",
		Path:      path,
		Page:      1,
		Title:     strings.TrimSpace(doc.Channel.Title),
		Comments:  make([]Comment, 0, len(doc.Channel.Items)),
		ScrapedAt: time.Now().UTC(),
	}

	for _, it := range doc.Channel.Items {
		link := strings.TrimSpace(it.Link)
		if link == "" {
			link = strings.TrimSpace(it.GUID)
		}
		rootID := extractItemID(link)
		var commentID int64
		if m := reFocusID.FindStringSubmatch(link); len(m) == 2 {
			commentID, _ = strconv.ParseInt(m[1], 10, 64)
		} else if m := reCommentAnchor.FindStringSubmatch(link); len(m) == 2 {
			commentID, _ = strconv.ParseInt(m[1], 10, 64)
		}

		bodyText := cleanRSSDescription(it.Description)
		cm := Comment{
			ID:          commentID,
			RootID:      rootID,
			Author:      strings.TrimSpace(it.Creator),
			CreatedAt:   parseRSSDate(it.PubDate),
			BodyText:    bodyText,
			Link:        link,
			SourceTitle: strings.TrimSpace(it.Title),
		}
		if rootID != 0 {
			cm.SourceLink = fmt.Sprintf("%s/item/%d", baseURL, rootID)
		}
		cp.Comments = append(cp.Comments, cm)
	}

	return cp, nil
}

func parseRSSDate(raw string) *time.Time {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	for _, layout := range []string{time.RFC1123Z, time.RFC1123, time.RFC3339} {
		if t, err := time.Parse(layout, raw); err == nil {
			u := t.UTC()
			return &u
		}
	}
	return nil
}

func cleanRSSDescription(desc string) string {
	desc = strings.TrimSpace(desc)
	if desc == "" {
		return ""
	}
	doc, err := html.Parse(bytes.NewBufferString("<div>" + desc + "</div>"))
	if err != nil {
		return desc
	}
	div := findFirst(doc, func(n *html.Node) bool { return isElem(n, "div") })
	if div == nil {
		return desc
	}
	txt := renderBodyText(div)
	txt = strings.TrimSpace(txt)
	txt = strings.TrimSuffix(txt, "Discussion on Macchina Zero")
	return strings.TrimSpace(txt)
}
