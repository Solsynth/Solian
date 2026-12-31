package app

import (
	"testing"

	"solian/locales"

	"src.solsynth.dev/islandui/iuf/ui"
)

func openComposeOption(t *testing.T, tt *ui.Tester, option string) {
	t.Helper()
	if err := tt.Click(locales.Compose()); err != nil {
		t.Fatalf("open compose chooser: %v", err)
	}
	pumpUntil(t, tt, "compose chooser", func() bool { return tt.HasText(locales.ComposeMenuTitle()) })
	if err := tt.Click(option); err != nil {
		t.Fatalf("choose %q: %v", option, err)
	}
}

func TestComposePostWithRichText(t *testing.T) {
	src := &extendedSource{fakeSource: &fakeSource{}}
	_, tt := newTestApp(src, 1280, 820)
	defer tt.Close()

	openComposeOption(t, tt, locales.ComposeOptionPost())
	pumpUntil(t, tt, "compose page", func() bool { return tt.HasText(locales.ComposeTitle()) })

	if err := tt.Focus(locales.ComposeBodyLabel()); err != nil {
		t.Fatalf("focus body: %v", err)
	}
	tt.Type("hello")
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Frame()
	if err := tt.Click(locales.ComposeBold()); err != nil {
		t.Fatalf("click bold: %v", err)
	}
	if err := tt.Click(locales.ComposePublish()); err != nil {
		t.Fatalf("publish: %v", err)
	}
	pumpUntil(t, tt, "post published", func() bool {
		req, ok := src.lastCreatedPost()
		return ok && req.Content == "**hello**"
	})
	req, _ := src.lastCreatedPost()
	if req.Type != 0 {
		t.Errorf("post type = %d, want 0", req.Type)
	}
}

func TestComposeLinkPost(t *testing.T) {
	src := &extendedSource{fakeSource: &fakeSource{}}
	_, tt := newTestApp(src, 1280, 820)
	defer tt.Close()

	openComposeOption(t, tt, locales.ComposeOptionLink())
	pumpUntil(t, tt, "link post sheet", func() bool { return tt.HasText(locales.ComposeLinkTitle()) })

	if err := tt.Focus(locales.ComposeLinkURL()); err != nil {
		t.Fatalf("focus url: %v", err)
	}
	tt.Type("https://example.com/writing")
	if err := tt.Focus(locales.ComposeTitleLabel()); err != nil {
		t.Fatalf("focus title: %v", err)
	}
	tt.Type("My link")
	if err := tt.Click(locales.ComposePublish()); err != nil {
		t.Fatalf("publish link: %v", err)
	}
	pumpUntil(t, tt, "link post published", func() bool {
		req, ok := src.lastCreatedPost()
		return ok && req.Type == 2 && req.Content == "https://example.com/writing" && req.Title == "My link"
	})
	pumpUntil(t, tt, "link sheet closed", func() bool { return !tt.HasText(locales.ComposeLinkTitle()) })
}

func TestComposeMomentsOverlay(t *testing.T) {
	src := &extendedSource{fakeSource: &fakeSource{}}
	_, tt := newTestApp(src, 1280, 820)
	defer tt.Close()

	openComposeOption(t, tt, locales.ComposeOptionMoment())
	pumpUntil(t, tt, "moments overlay", func() bool { return tt.HasText(locales.ComposeMomentTitle()) })
	// Minimizing hides the editor; the header stays.
	if err := tt.Click(locales.ComposeMinimize()); err != nil {
		t.Fatalf("minimize moments: %v", err)
	}
	pumpUntil(t, tt, "moments minimized", func() bool {
		_, ok := tt.Find(locales.ComposeBodyLabel())
		return !ok
	})
	if err := tt.Click(locales.ComposeMinimize()); err != nil {
		t.Fatalf("restore moments: %v", err)
	}
	pumpUntil(t, tt, "moments restored", func() bool {
		_, ok := tt.Find(locales.ComposeBodyLabel())
		return ok
	})

	if err := tt.Focus(locales.ComposeBodyLabel()); err != nil {
		t.Fatalf("focus moment body: %v", err)
	}
	tt.Type("A moment")
	if err := tt.Click(locales.ComposePublish()); err != nil {
		t.Fatalf("publish moment: %v", err)
	}
	pumpUntil(t, tt, "moment published", func() bool {
		req, ok := src.lastCreatedPost()
		return ok && req.Type == 0 && req.Content == "A moment"
	})
	pumpUntil(t, tt, "moments overlay closed", func() bool { return !tt.HasText(locales.ComposeMomentTitle()) })
}

func TestComposeArticleFullScreen(t *testing.T) {
	src := &extendedSource{fakeSource: &fakeSource{}}
	_, tt := newTestApp(src, 1280, 820)
	defer tt.Close()

	openComposeOption(t, tt, locales.ComposeOptionArticle())
	pumpUntil(t, tt, "article page", func() bool { return tt.HasText(locales.ComposeArticleTitle()) })

	// The preview pane shows an empty state until the article has text.
	if err := tt.Click(locales.ComposePreview()); err != nil {
		t.Fatalf("open preview: %v", err)
	}
	pumpUntil(t, tt, "article preview empty state", func() bool { return tt.HasText(locales.ComposePreviewEmpty()) })
	if err := tt.Click(locales.ComposePreview()); err != nil {
		t.Fatalf("close preview: %v", err)
	}
	pumpUntil(t, tt, "article preview closed", func() bool { return !tt.HasText(locales.ComposePreviewEmpty()) })

	if err := tt.Focus(locales.ComposeTitleLabel()); err != nil {
		t.Fatalf("focus article title: %v", err)
	}
	tt.Type("Long form")
	if err := tt.Focus(locales.ComposeBodyLabel()); err != nil {
		t.Fatalf("focus article body: %v", err)
	}
	tt.Type("Article body")

	// Zen mode hides the page chrome and offers the floating exit.
	if err := tt.Click(locales.ComposeArticleZen()); err != nil {
		t.Fatalf("enter zen mode: %v", err)
	}
	pumpUntil(t, tt, "zen mode", func() bool { return tt.HasText(locales.ComposeArticleExitZen()) })
	if tt.HasText(locales.ComposeArticleTitle()) {
		t.Error("article header stayed visible in zen mode")
	}
	if err := tt.Click(locales.ComposeArticleExitZen()); err != nil {
		t.Fatalf("exit zen mode: %v", err)
	}
	pumpUntil(t, tt, "left zen mode", func() bool { return tt.HasText(locales.ComposeArticleTitle()) })

	if err := tt.Click(locales.ComposePublish()); err != nil {
		t.Fatalf("publish article: %v", err)
	}
	pumpUntil(t, tt, "article published", func() bool {
		req, ok := src.lastCreatedPost()
		return ok && req.Type == 1 && req.Title == "Long form" && req.Content == "Article body"
	})
}

func TestValidLinkURL(t *testing.T) {
	cases := []struct {
		in   string
		want bool
	}{
		{"https://example.com/post", true},
		{"http://example.com", true},
		{"example.com", false},
		{"ftp://example.com", false},
		{"https://", false},
		{"", false},
	}
	for _, c := range cases {
		if got := validLinkURL(c.in); got != c.want {
			t.Errorf("validLinkURL(%q) = %v, want %v", c.in, got, c.want)
		}
	}
}
