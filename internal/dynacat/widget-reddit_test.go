package dynacat

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

const redditShredditFixture = `<html>
<head><style>body{margin:0}</style></head>
<body>
	<div id="app">
		<shreddit-post
			permalink="/r/golang/comments/1abc2de/a-link-post/"
			post-title="A &amp; link post"
			comment-count="42"
			score="128"
			created-timestamp="2026-05-01T10:00:00.000000-0700"
			post-type="link"
			content-href="https://example.com/article"
		>
			<div slot="thumbnail"><img src="https://thr.example/thumb.jpg" alt=""></div>
			<shreddit-post-flair slot="post-flair"><span>Meta</span> <span>&amp; extra</span></shreddit-post-flair>
		</shreddit-post>

		<shreddit-post
			permalink="/r/golang/comments/1abc2df/a-stickied-post/"
			post-title="A stickied post"
			comment-count="1"
			score="2"
			created-timestamp="2026-05-02T11:00:00.000000-0700"
			post-type="text"
			stickied
		></shreddit-post>

		<shreddit-post
			permalink="/r/golang/comments/1abc2dg/a-crosspost/"
			post-title="A crosspost"
			comment-count="3"
			score="9"
			created-timestamp="2026-05-03T12:00:00.000000-0700"
			post-type="link"
			is-crosspost
			content-href="/r/programming/comments/1xyz123/target/"
		>
			<div slot="thumbnail"><img src="https://thr.example/cross.jpg"></div>
		</shreddit-post>

		<shreddit-post
			permalink="/r/golang/comments/1abc2dh/post-without-title/"
			post-title=""
			comment-count="0"
			score="0"
			post-type="text"
		></shreddit-post>
	</div>
</body>
</html>`

func TestExtractPostsFromSubredditHTML(t *testing.T) {
	widget := &redditWidget{Subreddit: "golang", ShowFlairs: true}

	posts, err := widget.extractPostsFromSubredditHTML([]byte(redditShredditFixture))
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}

	if len(posts) != 2 {
		t.Fatalf("Expected 2 posts, skipping the stickied and untitled ones, got %d", len(posts))
	}

	link := posts[0]
	if link.Title != "A & link post" {
		t.Fatalf("Expected unescaped title, got %q", link.Title)
	}
	if link.Subreddit != "golang" {
		t.Fatalf("Expected the widget subreddit, got %q", link.Subreddit)
	}
	if link.DiscussionUrl != "https://www.reddit.com/r/golang/comments/1abc2de/a-link-post/" {
		t.Fatalf("Expected the permalink as discussion URL, got %q", link.DiscussionUrl)
	}
	if link.CommentCount != 42 || link.Score != 128 {
		t.Fatalf("Expected 42 comments and 128 score, got %d and %d", link.CommentCount, link.Score)
	}
	if link.ThumbnailUrl != "https://thr.example/thumb.jpg" {
		t.Fatalf("Expected the thumbnail image, got %q", link.ThumbnailUrl)
	}
	if link.TargetUrl != "https://example.com/article" || link.TargetUrlDomain != "example.com" {
		t.Fatalf("Expected the link target and domain, got %q and %q", link.TargetUrl, link.TargetUrlDomain)
	}
	if link.IsCrosspost {
		t.Fatalf("Expected a regular post, got a crosspost")
	}
	if len(link.Tags) != 1 || link.Tags[0] != "Meta & extra" {
		t.Fatalf("Expected the collected flair text, got %v", link.Tags)
	}

	expectedTime, err := time.Parse("2006-01-02T15:04:05.000000-0700", "2026-05-01T10:00:00.000000-0700")
	if err != nil {
		t.Fatalf("Failed parsing the expected time: %v", err)
	}
	if !link.TimePosted.Equal(expectedTime) {
		t.Fatalf("Expected the created timestamp, got %v", link.TimePosted)
	}

	crosspost := posts[1]
	if !crosspost.IsCrosspost {
		t.Fatalf("Expected a crosspost")
	}
	if crosspost.TargetUrl != "https://www.reddit.com/r/programming/comments/1xyz123/target/" {
		t.Fatalf("Expected the crosspost target permalink, got %q", crosspost.TargetUrl)
	}
	if crosspost.TargetUrlDomain != "r/programming" {
		t.Fatalf("Expected the source subreddit as domain, got %q", crosspost.TargetUrlDomain)
	}
	if crosspost.DiscussionUrl != "https://www.reddit.com/r/golang/comments/1abc2dg/a-crosspost/" {
		t.Fatalf("Expected the crosspost own permalink as discussion URL, got %q", crosspost.DiscussionUrl)
	}
	if crosspost.ThumbnailUrl != "https://thr.example/cross.jpg" {
		t.Fatalf("Expected the crosspost to keep its thumbnail, got %q", crosspost.ThumbnailUrl)
	}
}

func TestExtractPostsFromSubredditHTMLWithCommentsURLTemplate(t *testing.T) {
	widget := &redditWidget{
		Subreddit:           "golang",
		CommentsURLTemplate: "https://redlib.example/r/{SUBREDDIT}/comments/{POST-ID}",
	}

	posts, err := widget.extractPostsFromSubredditHTML([]byte(redditShredditFixture))
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}

	if posts[0].DiscussionUrl != "https://redlib.example/r/golang/comments/1abc2de" {
		t.Fatalf("Expected the templated comments URL, got %q", posts[0].DiscussionUrl)
	}
	if posts[1].TargetUrl != "https://redlib.example/r/programming/comments/1xyz123" {
		t.Fatalf("Expected the templated crosspost target URL, got %q", posts[1].TargetUrl)
	}
}

func TestExtractPostsFromSubredditHTMLWithoutFlairs(t *testing.T) {
	widget := &redditWidget{Subreddit: "golang"}

	posts, err := widget.extractPostsFromSubredditHTML([]byte(redditShredditFixture))
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}

	if len(posts[0].Tags) != 0 {
		t.Fatalf("Expected no flair tags, got %v", posts[0].Tags)
	}
}

func TestExtractPostsFromSubredditHTMLWithoutPosts(t *testing.T) {
	widget := &redditWidget{Subreddit: "golang"}

	if _, err := widget.extractPostsFromSubredditHTML([]byte("<html><body><div>nothing here</div></body></html>")); err == nil {
		t.Fatalf("Expected an error for a page without posts")
	}
}

func TestParseRedditPermalink(t *testing.T) {
	for _, tc := range []struct {
		permalink string
		subreddit string
		postID    string
	}{
		{permalink: "/r/golang/comments/1abc2de/a-slug/", subreddit: "golang", postID: "1abc2de"},
		{permalink: "/r/golang/comments/1abc2de/", subreddit: "golang", postID: "1abc2de"},
		{permalink: "/comments/1abc2de/", subreddit: "", postID: ""},
	} {
		subreddit, postID := parseRedditPermalink(tc.permalink)
		if subreddit != tc.subreddit || postID != tc.postID {
			t.Fatalf("Expected %q and %q for %q, got %q and %q", tc.subreddit, tc.postID, tc.permalink, subreddit, postID)
		}
	}
}

func TestCheckRedditRedirect(t *testing.T) {
	for _, tc := range []struct {
		name        string
		initialURL  string
		targetURL   string
		via         int
		expectError bool
	}{
		{
			name:        "reddit https request redirected to plaintext",
			initialURL:  "https://www.reddit.com/r/golang/hot",
			targetURL:   "http://www.reddit.com/r/golang/hot",
			expectError: true,
		},
		{
			name:       "reddit https request redirected to https",
			initialURL: "https://www.reddit.com/r/golang/hot",
			targetURL:  "https://www.reddit.com/r/golang/top",
		},
		{
			name:       "request-url-template host keeps the default policy",
			initialURL: "https://redlib.example/r/golang",
			targetURL:  "http://redlib.example/r/golang",
		},
		{
			name:        "too many redirects",
			initialURL:  "https://www.reddit.com/r/golang/hot",
			targetURL:   "https://www.reddit.com/r/golang/hot",
			via:         10,
			expectError: true,
		},
	} {
		via := []*http.Request{httptest.NewRequest("GET", tc.initialURL, nil)}
		for range tc.via - 1 {
			via = append(via, via[0])
		}

		err := checkRedditRedirect(httptest.NewRequest("GET", tc.targetURL, nil), via)
		if tc.expectError && err == nil {
			t.Fatalf("%s: expected an error", tc.name)
		}

		if !tc.expectError && err != nil {
			t.Fatalf("%s: expected no error, got %v", tc.name, err)
		}
	}
}

// A request-url-template host must work on its own: Reddit's challenge endpoints are unreachable
// for many users, so a widget pointing at a mirror must not depend on them.
func TestFetchSubredditPostsFromHTMLWithRequestURLTemplate(t *testing.T) {
	requested := make(chan string, 1)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// {REQUEST-URL} is substituted raw, so the request target is what the host receives.
		requested <- r.URL.RequestURI()
		io.WriteString(w, redditShredditFixture)
	}))
	defer server.Close()

	widget := &redditWidget{
		Subreddit:          "golang",
		SortBy:             "hot",
		ShowFlairs:         true,
		RequestURLTemplate: server.URL + "/more-posts?url={REQUEST-URL}",
	}

	posts, err := widget.fetchSubredditPostsFromHTML()
	if err != nil {
		t.Fatalf("Expected the template host to work without the guest token, got %v", err)
	}

	if len(posts) != 2 {
		t.Fatalf("Expected 2 posts from the template host, got %d", len(posts))
	}

	forwarded := <-requested
	if !strings.Contains(forwarded, "/svc/shreddit/community-more-posts/hot/") {
		t.Fatalf("Expected the shreddit request URL to be forwarded, got %q", forwarded)
	}

	if !strings.Contains(forwarded, "name=golang") {
		t.Fatalf("Expected the subreddit to be in the forwarded request URL, got %q", forwarded)
	}
}
