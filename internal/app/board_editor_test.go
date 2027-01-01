package app

import (
	"context"
	"sync"
	"testing"

	"solian/internal/network"
	"solian/locales"
)

type boardStubSource struct {
	*fakeSource
	mu       sync.Mutex
	items    []network.AccountBoardItem
	saved    []network.AccountBoardItem
	saveCall int
}

func (s *boardStubSource) GetMyAccountBoard(ctx context.Context) ([]network.AccountBoardItem, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]network.AccountBoardItem(nil), s.items...), nil
}
func (s *boardStubSource) UpdateMyAccountBoard(ctx context.Context, items []network.AccountBoardItem) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.saved = append([]network.AccountBoardItem(nil), items...)
	s.saveCall++
	return nil
}

func TestAccountBoardEditorToggleAddAndSave(t *testing.T) {
	src := &boardStubSource{
		fakeSource: &fakeSource{},
		items: []network.AccountBoardItem{
			{ID: "b1", Order: 0, Kind: 0, WidgetKey: "activity", IsEnabled: true, Payload: map[string]any{}},
			{ID: "b2", Order: 1, Kind: 0, WidgetKey: "badges", IsEnabled: false, Payload: map[string]any{}},
		},
	}
	app, tt := newTestApp(src, 1280, 900)
	tt.Frame()
	app.session.me.Set(&network.CurrentAccount{ID: "u1", Name: "me", Nick: "Me"})
	tt.Frame()
	app.replaceRoute(pathAccountHub)
	tt.Frame()
	app.openAccountSettings()
	pumpUntil(t, tt, "settings", func() bool { return tt.HasText(locales.EditBoard()) })
	if err := tt.Click(locales.EditBoard()); err != nil {
		t.Fatalf("open board editor: %v", err)
	}
	pumpUntil(t, tt, "board editor", func() bool {
		return app.nav.router.Path() == pathAccountBoard &&
			tt.HasText(locales.ActivityPresence()) && tt.HasText(locales.Badges()) &&
			tt.HasText(locales.SignOut())
	})

	// Toggle the badges widget on.
	if err := tt.Click(locales.Badges()); err != nil {
		t.Fatalf("toggle badges: %v", err)
	}
	// Add a text widget through the chooser and editor dialog.
	if err := tt.Click(locales.BoardAddCustomWidget()); err != nil {
		t.Fatalf("open add widget: %v", err)
	}
	pumpUntil(t, tt, "add chooser", func() bool { return tt.HasText(locales.BoardTextWidgetTitle()) })
	if err := tt.Click(locales.BoardTextWidgetTitle()); err != nil {
		t.Fatalf("choose text widget: %v", err)
	}
	pumpUntil(t, tt, "text editor", func() bool { return tt.HasText(locales.BoardTextContent()) })
	if err := tt.Focus(locales.BoardTextContent()); err != nil {
		t.Fatalf("focus text content: %v", err)
	}
	tt.Type("Hello board")
	if err := tt.Click(locales.Save()); err != nil {
		t.Fatalf("save text widget: %v", err)
	}
	pumpUntil(t, tt, "text widget added", func() bool {
		return !tt.HasText(locales.BoardTextContent()) && tt.HasText("Hello board")
	})

	// Save the board.
	if err := tt.Click(locales.SaveChanges()); err != nil {
		t.Fatalf("save board: %v", err)
	}
	pumpUntil(t, tt, "board saved", func() bool {
		src.mu.Lock()
		defer src.mu.Unlock()
		if src.saveCall != 1 {
			return false
		}
		badgesOn, textFound := false, false
		for _, it := range src.saved {
			if it.WidgetKey == "badges" && it.IsEnabled {
				badgesOn = true
			}
			if it.WidgetKey == "text" {
				if c, _ := it.Payload["content"].(string); c == "Hello board" {
					textFound = true
				}
			}
		}
		return badgesOn && textFound
	})
}
