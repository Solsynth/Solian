package app

import (
	"strings"
	"testing"
	"time"

	"solian/locales"

	"src.solsynth.dev/islandui/iuf/ui"
)

func TestBlogPostDetailUsesFullPageDraggableSheet(t *testing.T) {
	blog := makePost("blog1", "见班级乱象有感", "https://iluc.cn/posts/class-chaos", 5*time.Minute)
	blog.Type = 2
	blog.Description = "未成想临近期末还有如此之场景"
	blog.Attachments = nil
	src := &extendedSource{fakeSource: timelinePost(t, blog)}
	app, tt := newTestApp(src, 1510, 1200)
	defer tt.Close()

	pumpUntil(t, tt, "blog card loaded", func() bool { return tt.HasText("见班级乱象有感") })
	if err := tt.Click(locales.PostByWithTitle("iCat", "见班级乱象有感")); err != nil {
		t.Fatalf("open blog: %v", err)
	}
	pumpUntil(t, tt, "blog detail page", func() bool {
		return app.nav.router.Path() == "/posts/blog1" && app.nav.panePost.Peek() == nil &&
			tt.HasText(strings.ToUpper(locales.PostBlog())) &&
			tt.HasText(locales.BlogWebViewUnavailable())
	})
	settleMotion(tt)
	if !tt.HasText("未成想临近期末还有如此之场景") {
		t.Fatalf("blog summary card missing description; texts=%q", tt.Texts())
	}
	if !tt.HasText(locales.PostQuickReply()) {
		t.Fatalf("quick reply missing from tall sheet; texts=%q", tt.Texts())
	}

	// Collapsing the sheet through its handle hides the sheet body and quick
	// reply, leaving only the strip.
	handle, ok := tt.Find(locales.ResizePanel())
	if !ok {
		t.Fatalf("sheet handle not found; texts=%q", tt.Texts())
	}
	from := ui.Point{X: handle.X + handle.W/2, Y: handle.Y + handle.H/2}
	tt.Drag(from, ui.Point{X: from.X, Y: from.Y + 400})
	for tt.Animating() {
		tt.Frame()
	}
	if tt.HasText(locales.PostQuickReply()) {
		t.Fatalf("quick reply survived collapsed sheet; texts=%q", tt.Texts())
	}

	// Tapping the handle expands the sheet back to its first resting height,
	// which reveals the sheet content but not yet the quick reply.
	handle, ok = tt.Find(locales.ResizePanel())
	if !ok {
		t.Fatal("collapsed sheet handle not found")
	}
	tt.ClickAt(ui.Point{X: handle.X + handle.W/2, Y: handle.Y + handle.H/2})
	for tt.Animating() {
		tt.Frame()
	}
	if !tt.HasText("未成想临近期末还有如此之场景") {
		t.Fatalf("expanded sheet content missing; texts=%q", tt.Texts())
	}
	if tt.HasText(locales.PostQuickReply()) {
		t.Fatalf("quick reply shown below its reveal height; texts=%q", tt.Texts())
	}

	// Dragging the sheet up reveals the quick reply and lets it send.
	handle, _ = tt.Find(locales.ResizePanel())
	from = ui.Point{X: handle.X + handle.W/2, Y: handle.Y + handle.H/2}
	tt.Drag(from, ui.Point{X: from.X, Y: from.Y - 500})
	for tt.Animating() {
		tt.Frame()
	}
	pumpUntil(t, tt, "quick reply revealed", func() bool { return tt.HasText(locales.PostQuickReply()) })
	if err := tt.Focus(locales.PostQuickReply()); err != nil {
		t.Fatalf("focus quick reply: %v", err)
	}
	tt.Type("blog reply")
	if err := tt.Click(locales.Send()); err != nil {
		t.Fatalf("send blog reply: %v", err)
	}
	pumpUntil(t, tt, "blog reply sent", func() bool {
		req, ok := src.lastCreatedPost()
		return ok && req.RepliedPostID == "blog1" && req.Content == "blog reply"
	})
}

func TestExploreArticleOpensFullPageNotPane(t *testing.T) {
	article := makePost("art1", "Long article", "Article body", 5*time.Minute)
	article.Type = 1
	article.Attachments = nil
	src := &extendedSource{fakeSource: timelinePost(t, article)}
	app, tt := newTestApp(src, 1510, 949)
	defer tt.Close()

	pumpUntil(t, tt, "article loaded", func() bool { return tt.HasText("Long article") })
	if err := tt.Click(locales.PostByWithTitle("iCat", "Long article")); err != nil {
		t.Fatalf("open article: %v", err)
	}
	pumpUntil(t, tt, "article full page", func() bool {
		return app.nav.router.Path() == "/posts/art1" && app.nav.panePost.Peek() == nil &&
			tt.HasText(locales.PostDetails()) && tt.HasText("Long article")
	})
	if !tt.HasText("Article body") {
		t.Fatalf("article body missing; texts=%q", tt.Texts())
	}
}
