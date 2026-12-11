package mz

import "time"

// Reactions holds the reaction counts on a comment.
type Reactions struct {
	Love       int `json:"love,omitempty"`
	Fun        int `json:"fun,omitempty"`
	Insightful int `json:"insightful,omitempty"`
	WTF        int `json:"wtf,omitempty"`
}

// Total returns the sum of all reactions.
func (r Reactions) Total() int {
	return r.Love + r.Fun + r.Insightful + r.WTF
}

// Story represents a submitted link or discussion story on Macchina Zero.
type Story struct {
	ID           int64      `json:"id"`
	Title        string     `json:"title"`
	URL          string     `json:"url,omitempty"`
	Domain       string     `json:"domain,omitempty"`
	Link         string     `json:"link"`
	Author       string     `json:"author,omitempty"`
	AuthorIsMod  bool       `json:"author_is_mod,omitempty"`
	Anonymous    bool       `json:"anonymous,omitempty"`
	Community    string     `json:"community,omitempty"`
	Score        int        `json:"score"`
	CommentCount int        `json:"comment_count"`
	CreatedAt    *time.Time `json:"created_at,omitempty"`
	AgeText      string     `json:"age_text,omitempty"`
	Pinned       bool       `json:"pinned,omitempty"`
	Edited       bool       `json:"edited,omitempty"`
	BodyText     string     `json:"body_text,omitempty"`
}

// Comment represents a comment in a thread, global comments feed, or user profile.
type Comment struct {
	ID          int64      `json:"id"`
	Seq         int64      `json:"seq,omitempty"`
	RootID      int64      `json:"root_id,omitempty"`
	ParentID    int64      `json:"parent_id,omitempty"`
	Author      string     `json:"author,omitempty"`
	AuthorIsMod bool       `json:"author_is_mod,omitempty"`
	IsOP        bool       `json:"is_op,omitempty"`
	Anonymous   bool       `json:"anonymous,omitempty"`
	Score       int        `json:"score"`
	CreatedAt   *time.Time `json:"created_at,omitempty"`
	AgeText     string     `json:"age_text,omitempty"`
	BodyText    string     `json:"body_text,omitempty"`
	Link        string     `json:"link,omitempty"`
	Edited      bool       `json:"edited,omitempty"`
	Deleted     bool       `json:"deleted,omitempty"`
	Hidden      bool       `json:"hidden,omitempty"`
	Depth       int        `json:"depth"`
	SourceTitle string     `json:"source_title,omitempty"`
	SourceLink  string     `json:"source_link,omitempty"`
	Reactions   *Reactions `json:"reactions,omitempty"`
	Children    []Comment  `json:"children,omitempty"`
}

// FeedPage represents a paginated list of stories.
type FeedPage struct {
	Source    string         `json:"source"`
	Path      string         `json:"path"`
	Page      int            `json:"page"`
	Title     string         `json:"title,omitempty"`
	Community *CommunityInfo `json:"community,omitempty"`
	Query     string         `json:"query,omitempty"`
	Stories   []Story        `json:"stories"`
	Fresh     []Story        `json:"fresh,omitempty"`
	HasPrev   bool           `json:"has_prev,omitempty"`
	PrevPage  int            `json:"prev_page,omitempty"`
	HasNext   bool           `json:"has_next,omitempty"`
	NextPage  int            `json:"next_page,omitempty"`
	ScrapedAt time.Time      `json:"scraped_at"`
}

// CommentsPage represents a paginated list of comments.
type CommentsPage struct {
	Source    string    `json:"source"`
	Path      string    `json:"path"`
	Page      int       `json:"page"`
	Title     string    `json:"title,omitempty"`
	Comments  []Comment `json:"comments"`
	HasPrev   bool      `json:"has_prev,omitempty"`
	PrevPage  int       `json:"prev_page,omitempty"`
	HasNext   bool      `json:"has_next,omitempty"`
	NextPage  int       `json:"next_page,omitempty"`
	ScrapedAt time.Time `json:"scraped_at"`
}

// Thread represents a story together with its comment tree or flat comment list.
type Thread struct {
	Story            Story     `json:"story"`
	Page             int       `json:"page"`
	Mode             string    `json:"mode,omitempty"`
	Since            int64     `json:"since,omitempty"`
	ResumedFrom      int64     `json:"resumed_from,omitempty"`
	FocusedCommentID int64     `json:"focused_comment_id,omitempty"`
	LatestSeq        int64     `json:"latest_seq,omitempty"`
	MaxSeq           int64     `json:"max_seq,omitempty"`
	Closed           bool      `json:"closed,omitempty"`
	Comments         []Comment `json:"comments"`
	CommentTotal     int       `json:"comment_total"`
	HasPrev          bool      `json:"has_prev,omitempty"`
	PrevPage         int       `json:"prev_page,omitempty"`
	HasNext          bool      `json:"has_next,omitempty"`
	NextPage         int       `json:"next_page,omitempty"`
	ScrapedAt        time.Time `json:"scraped_at"`
}

// FlattenComments returns all comments in pre-order traversal with Children cleared.
func FlattenComments(tree []Comment) []Comment {
	var out []Comment
	var walk func(items []Comment)
	walk = func(items []Comment) {
		for _, c := range items {
			kids := c.Children
			c.Children = nil
			out = append(out, c)
			if len(kids) > 0 {
				walk(kids)
			}
		}
	}
	walk(tree)
	return out
}

// CommunityInfo holds metadata shown on a community page.
type CommunityInfo struct {
	Name     string   `json:"name"`
	URL      string   `json:"url"`
	Opened   string   `json:"opened,omitempty"`
	Founders []string `json:"founders,omitempty"`
}

// CommunityProposal represents an active community proposal on /communities.
type CommunityProposal struct {
	Name      string     `json:"name"`
	URL       string     `json:"url"`
	Creator   string     `json:"creator"`
	Votes     int        `json:"votes"`
	Required  int        `json:"required"`
	Remaining string     `json:"remaining,omitempty"`
	ExpiresAt *time.Time `json:"expires_at,omitempty"`
}

// CommunitiesPage represents the /communities directory.
type CommunitiesPage struct {
	Communities []CommunityInfo     `json:"communities"`
	Proposals   []CommunityProposal `json:"proposals,omitempty"`
	ScrapedAt   time.Time           `json:"scraped_at"`
}

// UserActivityEntry holds either a Story or a Comment from a user profile page.
type UserActivityEntry struct {
	Kind    string   `json:"kind"`
	Story   *Story   `json:"story,omitempty"`
	Comment *Comment `json:"comment,omitempty"`
}

// UserProfile represents /u/<username>.
type UserProfile struct {
	Username       string              `json:"username"`
	URL            string              `json:"url"`
	IsMod          bool                `json:"is_mod,omitempty"`
	JoinedText     string              `json:"joined_text,omitempty"`
	JoinedAt       *time.Time          `json:"joined_at,omitempty"`
	PublishedCount int                 `json:"published_count"`
	Page           int                 `json:"page"`
	Entries        []UserActivityEntry `json:"entries"`
	HasPrev        bool                `json:"has_prev,omitempty"`
	PrevPage       int                 `json:"prev_page,omitempty"`
	HasNext        bool                `json:"has_next,omitempty"`
	NextPage       int                 `json:"next_page,omitempty"`
	ScrapedAt      time.Time           `json:"scraped_at"`
}

// CommentSearchOptions configures Client.SearchComments.
// Zero values use defaults (Pages=3, ExpandThreads=3, ThreadPages=3).
// A negative ExpandThreads disables thread expansion.
type CommentSearchOptions struct {
	Pages         int
	ExpandThreads int
	ThreadPages   int
}

// ThreadCommentMatches groups matching comments belonging to one thread.
type ThreadCommentMatches struct {
	ThreadID    int64     `json:"thread_id"`
	ThreadTitle string    `json:"thread_title,omitempty"`
	ThreadLink  string    `json:"thread_link,omitempty"`
	Expanded    bool      `json:"expanded,omitempty"`
	Matches     []Comment `json:"matches"`
}

// CommentSearchResult holds matching comments and scan coverage metadata.
type CommentSearchResult struct {
	Query           string                 `json:"query"`
	PagesScanned    int                    `json:"pages_scanned"`
	CommentsScanned int                    `json:"comments_scanned"`
	ThreadsExpanded int                    `json:"threads_expanded"`
	OldestCommentAt *time.Time             `json:"oldest_comment_at,omitempty"`
	Threads         []ThreadCommentMatches `json:"threads"`
	TotalMatches    int                    `json:"total_matches"`
	ScrapedAt       time.Time              `json:"scraped_at"`
}

// AllSearchResult combines story title search and comment search results.
type AllSearchResult struct {
	Query    string               `json:"query"`
	Titles   *FeedPage            `json:"titles,omitempty"`
	Comments *CommentSearchResult `json:"comments,omitempty"`
}

// Bookmark tracks the last read sequence number for a thread.
type Bookmark struct {
	ThreadID  int64     `json:"thread_id"`
	Title     string    `json:"title,omitempty"`
	Link      string    `json:"link,omitempty"`
	LastSeq   int64     `json:"last_seq"`
	UpdatedAt time.Time `json:"updated_at"`
}
