package ui

import (
	"strings"
	"testing"
	"time"

	"solian/internal/network"

	"src.solsynth.dev/islandui/iuf/ui"
)

// selectText clicks the text and copies the selection of its Selectable scope.
func copySelectedText(t *testing.T, tt *ui.Tester, label string) string {
	t.Helper()
	if err := tt.Click(label); err != nil {
		t.Fatalf("click %q: %v", label, err)
	}
	tt.Frame()
	if !tt.Command("selectAll") {
		t.Fatalf("select all %q", label)
	}
	tt.Frame()
	if !tt.Command("copy") {
		t.Fatalf("copy %q", label)
	}
	return tt.Clipboard()
}

func TestPostDetailTextsAreSelectable(t *testing.T) {
	post := makePost("p1", "Selectable detail title", "Selectable **detail** body", 5*time.Minute)
	post.Description = "Selectable detail description"
	base := &fakeSource{}
	base.setTimeline(func(network.TimelineQuery) (network.TimelinePage, error) {
		return network.TimelinePage{Items: timelineEventsOf([]network.Post{post})}, nil
	})
	_, tt := newTestApp(base, 1510, 949)
	defer tt.Close()

	pumpUntil(t, tt, "post loaded", func() bool { return tt.HasText("Selectable detail title") })
	if err := tt.Click("Post by iCat: Selectable detail title"); err != nil {
		t.Fatalf("open detail pane: %v", err)
	}
	pumpUntil(t, tt, "post detail pane", func() bool { return tt.HasText("Selectable detail body") })
	if err := tt.Click("Open in new page"); err != nil {
		t.Fatalf("open full post detail: %v", err)
	}
	pumpUntil(t, tt, "full post detail", func() bool { return tt.HasText("Back") && tt.HasText("Selectable detail body") })
	settleMotion(tt)

	cardText := copySelectedText(t, tt, "Selectable detail title")
	for _, want := range []string{"Selectable detail title", "Selectable detail description"} {
		if !strings.Contains(cardText, want) {
			t.Errorf("detail card selection %q lacks %q", cardText, want)
		}
	}
	bodyText := copySelectedText(t, tt, "Selectable detail body")
	if bodyText != "Selectable detail body" {
		t.Errorf("detail body selection = %q", bodyText)
	}
}

func TestChatMessageTextsAreSelectable(t *testing.T) {
	now := time.Date(2026, 12, 31, 14, 20, 0, 0, time.UTC)
	stub := sampleRichChatStub()
	a := NewApp(stub, "https://api.solian.app")
	a.session.Token = "test-token"
	a.openChat()

	tt := ui.NewTesterWith(a.View, 1200, 800, ui.TesterOptions{Now: now, Dark: true})
	defer tt.Close()

	pumpUntil(t, tt, "chat rooms", func() bool { return tt.HasText("Alice") })
	if err := tt.Click("Alice"); err != nil {
		t.Fatalf("open Alice room: %v", err)
	}
	pumpUntil(t, tt, "DM messages", func() bool {
		return tt.HasText("Working on the 1:1 Solian chat port now.")
	})
	if got := copySelectedText(t, tt, "Working on the 1:1 Solian chat port now."); got != "Working on the 1:1 Solian chat port now." {
		t.Errorf("chat message selection = %q", got)
	}
}
