package app

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"solian/internal/network"
	"solian/locales"

	"src.solsynth.dev/islandui/iuf/ui"
)

func abs32(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}

type stickerAPI struct {
	mu            sync.Mutex
	packs         []network.StickerPack
	owned         []network.StickerOwnership
	lookups       map[string]network.Sticker
	contents      map[string][]network.Sticker
	lookupCalls   []string
	acquired      []string
	released      []string
	reorders      [][]network.StickerOrderItem
	lastPackQ     network.StickerPackQuery
	lastPackQuery string
}

func newStickerAPI() *stickerAPI {
	return &stickerAPI{
		lookups:  map[string]network.Sticker{},
		contents: map[string][]network.Sticker{},
	}
}

func (s *stickerAPI) ListOwnedStickerPacks(ctx context.Context) ([]network.StickerOwnership, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]network.StickerOwnership, len(s.owned))
	copy(out, s.owned)
	return out, nil
}

func (s *stickerAPI) ListStickerPacks(ctx context.Context, q network.StickerPackQuery) (network.StickerPackPage, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.lastPackQ = q
	s.lastPackQuery = q.Query
	list := append([]network.StickerPack(nil), s.packs...)
	if q.Query != "" {
		filtered := make([]network.StickerPack, 0, len(list))
		for _, p := range list {
			if strings.Contains(strings.ToLower(p.Name), strings.ToLower(q.Query)) ||
				strings.Contains(strings.ToLower(p.Description), strings.ToLower(q.Query)) {
				filtered = append(filtered, p)
			}
		}
		list = filtered
	}
	if q.Order == "usage" {
		sort.SliceStable(list, func(i, j int) bool { return list[i].Name < list[j].Name })
	}
	total := len(list)
	if q.Offset >= len(list) {
		return network.StickerPackPage{Total: total}, nil
	}
	end := min(q.Offset+q.Take, len(list))
	if q.Take <= 0 {
		end = len(list)
	}
	return network.StickerPackPage{Packs: list[q.Offset:end], Total: total}, nil
}

func (s *stickerAPI) GetStickerPack(ctx context.Context, packID string) (network.StickerPack, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, p := range s.packs {
		if p.ID == packID {
			return p, nil
		}
	}
	return network.StickerPack{}, &network.APIError{Status: 404, Code: "STICKER_PACK_NOT_FOUND", Message: "Sticker pack not found"}
}

func (s *stickerAPI) GetStickerPackByPrefix(ctx context.Context, prefix string) (network.StickerPack, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, p := range s.packs {
		if p.Prefix == prefix {
			return p, nil
		}
	}
	return network.StickerPack{}, &network.APIError{Status: 404, Code: "STICKER_PACK_NOT_FOUND", Message: "Sticker pack not found"}
}

func (s *stickerAPI) ListStickerContent(ctx context.Context, packID string) ([]network.Sticker, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if list, ok := s.contents[packID]; ok {
		return append([]network.Sticker(nil), list...), nil
	}
	for _, p := range s.packs {
		if p.ID == packID {
			return append([]network.Sticker(nil), p.Stickers...), nil
		}
	}
	return nil, nil
}

func (s *stickerAPI) GetStickerByIdentifier(ctx context.Context, identifier string) (network.Sticker, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.lookupCalls = append(s.lookupCalls, identifier)
	if st, ok := s.lookups[identifier]; ok {
		return st, nil
	}
	return network.Sticker{}, &network.APIError{Status: 404, Message: "Sticker not found"}
}

func (s *stickerAPI) AcquireStickerPack(ctx context.Context, packID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.acquired = append(s.acquired, packID)
	for _, own := range s.owned {
		if own.PackID == packID {
			return nil
		}
	}
	for i := range s.packs {
		if s.packs[i].ID == packID {
			pack := s.packs[i]
			s.owned = append(s.owned, network.StickerOwnership{
				ID: "own-" + packID, PackID: packID, Pack: &pack, Order: len(s.owned),
			})
			return nil
		}
	}
	return fmt.Errorf("pack %s not found", packID)
}

func (s *stickerAPI) ReleaseStickerPack(ctx context.Context, packID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.released = append(s.released, packID)
	next := make([]network.StickerOwnership, 0, len(s.owned))
	for _, own := range s.owned {
		if own.PackID != packID {
			next = append(next, own)
		}
	}
	s.owned = next
	return nil
}

func (s *stickerAPI) IsStickerPackOwned(ctx context.Context, packID string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, own := range s.owned {
		if own.PackID == packID {
			return true, nil
		}
	}
	return false, nil
}

func (s *stickerAPI) ReorderOwnedStickerPacks(ctx context.Context, items []network.StickerOrderItem) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.reorders = append(s.reorders, append([]network.StickerOrderItem(nil), items...))
	byID := map[string]network.StickerOwnership{}
	for _, own := range s.owned {
		byID[own.ID] = own
	}
	next := make([]network.StickerOwnership, 0, len(items))
	for _, it := range items {
		if own, ok := byID[it.ID]; ok {
			own.Order = it.Order
			next = append(next, own)
		}
	}
	s.owned = next
	return nil
}

func (s *stickerAPI) acquireCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.acquired)
}

func (s *stickerAPI) releaseCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.released)
}

func (s *stickerAPI) lookupCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.lookupCalls)
}

func (s *stickerAPI) reorderCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.reorders)
}

func (s *stickerAPI) query() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.lastPackQuery
}

func stickerCatPack() network.StickerPack {
	wave := network.Sticker{
		ID: "s-wave", Slug: "wave", Name: "Wave", Order: 0,
		Image: &network.File{ID: "f-wave"},
		Size:  network.StickerSizeLarge, Mode: network.StickerModeSticker, PackID: "p1",
	}
	smile := network.Sticker{
		ID: "s-smile", Slug: "smile", Name: "Smile", Order: 1,
		Image: &network.File{ID: "f-smile"},
		Size:  network.StickerSizeAuto, Mode: network.StickerModeEmote, PackID: "p1",
	}
	pack := network.StickerPack{
		ID: "p1", Name: "Cats", Description: "Fun cats", Prefix: "cat",
		Icon:     &network.File{ID: "f-icon"},
		Stickers: []network.Sticker{wave, smile},
	}
	wave.Pack = &network.StickerPack{ID: "p1", Prefix: "cat"}
	smile.Pack = &network.StickerPack{ID: "p1", Prefix: "cat"}
	return pack
}

type stickerSource struct {
	*fakeSource
	*stickerAPI
}

func TestStickerMarkdownPackSheetAndOwnership(t *testing.T) {
	api := newStickerAPI()
	pack := stickerCatPack()
	api.packs = []network.StickerPack{pack}
	api.contents["p1"] = pack.Stickers
	api.lookups["cat+wave"] = pack.Stickers[0]

	src := &stickerSource{fakeSource: &fakeSource{}, stickerAPI: api}
	src.setTimeline(func(network.TimelineQuery) (network.TimelinePage, error) {
		return network.TimelinePage{Items: timelineEventsOf([]network.Post{
			makePost("p1", "Sticker post", ":cat+wave:", time.Minute),
		})}, nil
	})
	app, tt := newTestApp(src, 1280, 900)
	defer tt.Close()

	pumpUntil(t, tt, "sticker label after lookup", func() bool {
		return tt.HasText("Wave") && api.lookupCount() == 1
	})
	if _, ok := tt.AccessNamed("Wave"); !ok {
		t.Fatalf("sticker element not accessible as Wave: %q", tt.Texts())
	}
	for _, ai := range tt.AccessAll() {
		if ai.Name == "Wave" && ai.Role == ui.RoleImage {
			if abs32(ai.Bounds.W-96) > 0.5 || abs32(ai.Bounds.H-96) > 0.5 {
				t.Fatalf("standalone sticker image bounds = %+v, want 96x96", ai.Bounds)
			}
		}
	}

	if err := tt.Click("Wave"); err != nil {
		t.Fatalf("click sticker: %v", err)
	}
	pumpUntil(t, tt, "pack sheet", func() bool {
		return tt.HasText(locales.StickerPackTitle()) && tt.HasText("Cats") &&
			tt.HasText("Fun cats") && tt.HasText(locales.StickerPackAdd())
	})
	if err := tt.Click(locales.StickerPackAdd()); err != nil {
		t.Fatalf("add pack: %v", err)
	}
	pumpUntil(t, tt, "pack added", func() bool {
		return api.acquireCount() == 1 && tt.HasText(locales.StickerPackRemove())
	})
	pumpUntil(t, tt, "owned pack store refreshed", func() bool {
		return app.stickers.ownedLoaded.Peek() && len(app.stickers.owned.Peek()) == 1
	})
}

type stickerChatSource struct {
	*richChatStub
	*stickerAPI
}

func TestChatStickerPickerSendsStickerAndInsertsEmote(t *testing.T) {
	api := newStickerAPI()
	pack := stickerCatPack()
	api.packs = []network.StickerPack{pack}
	api.contents["p1"] = pack.Stickers
	api.owned = []network.StickerOwnership{{
		ID: "own-p1", PackID: "p1", Pack: &pack, Order: 0,
	}}
	base := sampleRichChatStub()
	src := &stickerChatSource{richChatStub: base, stickerAPI: api}
	a := NewApp(src, "https://api.solian.app")
	a.session.token = "test-tok"
	a.openChat()
	now := time.Date(2026, 12, 31, 14, 20, 0, 0, time.UTC)
	tt := ui.NewTesterWith(a.View, 1200, 800, ui.TesterOptions{Now: now})
	defer tt.Close()

	pumpUntil(t, tt, "chat loaded", func() bool { return tt.HasText("Alice") })
	if err := tt.Click("Alice"); err != nil {
		t.Fatalf("open Alice room: %v", err)
	}
	pumpUntil(t, tt, "DM messages", func() bool { return tt.HasText("Hey! How is SolianNext coming along?") })
	if err := tt.Click(locales.MoreOptions()); err != nil {
		t.Fatalf("expand composer: %v", err)
	}
	pumpUntil(t, tt, "composer tabs", func() bool { return tt.HasText(locales.Stickers()) })
	settleMotion(tt)
	if err := tt.Click(locales.Stickers()); err != nil {
		t.Fatalf("open stickers tab: %v", err)
	}
	pumpUntil(t, tt, "owned pack picker", func() bool { return tt.HasText("Cats") && tt.HasText("Wave") })

	// A sticker-mode sticker sends immediately.
	if err := tt.Click("Wave"); err != nil {
		t.Fatalf("pick sticker: %v", err)
	}
	pumpUntil(t, tt, "sticker sent", func() bool {
		base.mu.Lock()
		defer base.mu.Unlock()
		for _, m := range base.messages["r-dm"] {
			if m.Content == ":cat+wave:" {
				return true
			}
		}
		return false
	})

	// An emote is inserted into the draft instead.
	if err := tt.Click(locales.MoreOptions()); err != nil {
		t.Fatalf("reopen composer: %v", err)
	}
	if err := tt.Click(locales.Stickers()); err != nil {
		t.Fatalf("reopen stickers tab: %v", err)
	}
	pumpUntil(t, tt, "picker again", func() bool { return tt.HasText("Smile") })
	if err := tt.Click("Smile"); err != nil {
		t.Fatalf("pick emote: %v", err)
	}
	if err := tt.Click(locales.ChatSend()); err != nil {
		t.Fatalf("send emote draft: %v", err)
	}
	pumpUntil(t, tt, "emote sent", func() bool {
		base.mu.Lock()
		defer base.mu.Unlock()
		for _, m := range base.messages["r-dm"] {
			if strings.Contains(m.Content, ":cat+smile:") {
				return true
			}
		}
		return false
	})
}

func TestStickerMarketplaceSearchSortDetailAndOwned(t *testing.T) {
	api := newStickerAPI()
	cats := stickerCatPack()
	dogs := network.StickerPack{
		ID: "p2", Name: "Dogs", Description: "Good dogs", Prefix: "dog",
		Stickers: []network.Sticker{{ID: "s-woof", Slug: "woof", Name: "Woof", Image: &network.File{ID: "f-woof"}, PackID: "p2"}},
	}
	api.packs = []network.StickerPack{cats, dogs}
	api.contents["p1"] = cats.Stickers
	api.contents["p2"] = dogs.Stickers

	src := &stickerSource{fakeSource: &fakeSource{}, stickerAPI: api}
	app, tt := newTestApp(src, 1280, 900)
	defer tt.Close()
	app.openStickerMarketplace()
	pumpUntil(t, tt, "marketplace packs", func() bool {
		return tt.HasText("Cats") && tt.HasText("Dogs") && tt.HasText(locales.Marketplace()) && tt.HasText(locales.MyStickers())
	})

	// Search filters packs after the debounce.
	if err := tt.Focus(locales.StickerSearch()); err != nil {
		t.Fatalf("focus search: %v", err)
	}
	tt.Type("dog")
	tt.Advance(500 * time.Millisecond)
	pumpUntil(t, tt, "search result", func() bool {
		return api.query() == "dog" && tt.HasText("Dogs") && !tt.HasText("Cats")
	})
	// Clear search.
	tt.Key(0, ui.KeyEscape)
	tt.Advance(500 * time.Millisecond)
	pumpUntil(t, tt, "search cleared", func() bool {
		return tt.HasText("Cats") && tt.HasText("Dogs")
	})

	// Sort toggle requests release-date ordering and changes its tooltip.
	if err := tt.Click(locales.OrderByPopularity()); err != nil {
		t.Fatalf("toggle sort: %v", err)
	}
	pumpUntil(t, tt, "sort toggled", func() bool {
		api.mu.Lock()
		order := api.lastPackQ.Order
		api.mu.Unlock()
		return order == "" && tt.HasText(locales.OrderByReleaseDate())
	})

	// Open a pack's detail and add it to the collection.
	if err := tt.Click("Cats"); err != nil {
		t.Fatalf("open pack: %v", err)
	}
	pumpUntil(t, tt, "pack detail", func() bool {
		return tt.HasText(locales.StickerPackTitle()) && tt.HasText("Fun cats") &&
			tt.HasText(locales.StickerPackAdd()) && tt.HasText("Smile")
	})
	if err := tt.Click(locales.StickerPackAdd()); err != nil {
		t.Fatalf("add pack: %v", err)
	}
	pumpUntil(t, tt, "pack added on detail", func() bool {
		return api.acquireCount() == 1 && tt.HasText(locales.StickerPackRemove())
	})
	if err := tt.Click(locales.Back()); err != nil {
		t.Fatalf("back to marketplace: %v", err)
	}
	pumpUntil(t, tt, "marketplace again", func() bool { return tt.HasText(locales.Marketplace()) })

	// Owned tab lists the pack; removing it confirms and clears it.
	if err := tt.Click(locales.MyStickers()); err != nil {
		t.Fatalf("owned tab: %v", err)
	}
	pumpUntil(t, tt, "owned pack", func() bool { return tt.HasText("Cats") && tt.HasText(locales.StickerPackRemove()) })
	if err := tt.Click(locales.StickerPackRemove()); err != nil {
		t.Fatalf("remove owned pack: %v", err)
	}
	pumpUntil(t, tt, "remove confirmation", func() bool {
		return tt.HasText(locales.StickerPackRemoveConfirm())
	})
	if err := tt.Click(locales.Delete()); err != nil {
		t.Fatalf("confirm remove: %v", err)
	}
	pumpUntil(t, tt, "owned pack removed", func() bool {
		return api.releaseCount() == 1 && tt.HasText(locales.NoStickerPacks())
	})
}

type stickerComposeSource struct {
	*extendedSource
	*stickerAPI
}

func TestComposeStickerInsertsPlaceholder(t *testing.T) {
	api := newStickerAPI()
	pack := stickerCatPack()
	api.packs = []network.StickerPack{pack}
	api.contents["p1"] = pack.Stickers
	api.owned = []network.StickerOwnership{{ID: "own-p1", PackID: "p1", Pack: &pack}}
	src := &stickerComposeSource{extendedSource: &extendedSource{fakeSource: &fakeSource{}}, stickerAPI: api}
	_, tt := newTestApp(src, 1280, 820)
	defer tt.Close()

	openComposeOption(t, tt, locales.ComposeOptionPost())
	pumpUntil(t, tt, "post overlay", func() bool { return tt.HasText(locales.ComposeMomentTitle()) })
	if err := tt.Click(locales.Stickers()); err != nil {
		t.Fatalf("open sticker bar: %v", err)
	}
	pumpUntil(t, tt, "sticker picker", func() bool { return tt.HasText("Cats") && tt.HasText("Wave") })
	if err := tt.Click("Wave"); err != nil {
		t.Fatalf("pick sticker: %v", err)
	}
	if err := tt.Click(locales.ComposePublish()); err != nil {
		t.Fatalf("publish: %v", err)
	}
	pumpUntil(t, tt, "post with sticker", func() bool {
		req, ok := src.lastCreatedPost()
		return ok && req.Content == ":cat+wave:"
	})
}

type stickerReactionSource struct {
	*reactionFakeSource
	*stickerAPI
}

func TestCustomStickerReaction(t *testing.T) {
	api := newStickerAPI()
	pack := stickerCatPack()
	api.packs = []network.StickerPack{pack}
	api.contents["p1"] = pack.Stickers
	api.owned = []network.StickerOwnership{{ID: "own-p1", PackID: "p1", Pack: &pack}}

	p := makePost("p1", "Reaction test", "Hello reactions", 5*time.Minute)
	base := &fakeSource{}
	base.setTimeline(func(network.TimelineQuery) (network.TimelinePage, error) {
		return network.TimelinePage{Items: timelineEventsOf([]network.Post{p})}, nil
	})
	src := &stickerReactionSource{
		reactionFakeSource: &reactionFakeSource{fakeSource: base},
		stickerAPI:         api,
	}
	_, tt := newTestApp(src, 1280, 900)
	defer tt.Close()

	pumpUntil(t, tt, "post", func() bool { return tt.HasText("Reaction test") })
	if err := tt.Click("React"); err != nil {
		t.Fatalf("open reactions: %v", err)
	}
	pumpUntil(t, tt, "reaction dialog", func() bool { return tt.HasText(locales.CustomReaction()) })
	if err := tt.Click(locales.CustomReaction()); err != nil {
		t.Fatalf("custom tab: %v", err)
	}
	pumpUntil(t, tt, "custom form picker", func() bool { return tt.HasText("Cats") && tt.HasText("Wave") })
	if err := tt.Click("Wave"); err != nil {
		t.Fatalf("pick sticker reaction: %v", err)
	}
	tt.Scroll(ui.Point{X: 640, Y: 480}, 0, 400)
	tt.Frame()
	if err := tt.Click(locales.AddReaction()); err != nil {
		t.Fatalf("add reaction: %v", err)
	}
	pumpUntil(t, tt, "custom reaction submitted", func() bool {
		src.rmu.Lock()
		defer src.rmu.Unlock()
		for _, c := range src.reactCalls {
			if c.postID == "p1" && c.symbol == "cat+wave" && c.attitude == 1 {
				return true
			}
		}
		return false
	})
}

func TestOwnedStickerReorder(t *testing.T) {
	api := newStickerAPI()
	cats := stickerCatPack()
	dogs := network.StickerPack{
		ID: "p2", Name: "Dogs", Description: "Good dogs", Prefix: "dog",
		Stickers: []network.Sticker{{ID: "s-woof", Slug: "woof", Name: "Woof", Image: &network.File{ID: "f-woof"}, PackID: "p2"}},
	}
	api.packs = []network.StickerPack{cats, dogs}
	api.owned = []network.StickerOwnership{
		{ID: "own-p1", PackID: "p1", Pack: &cats, Order: 0},
		{ID: "own-p2", PackID: "p2", Pack: &dogs, Order: 1},
	}
	src := &stickerSource{fakeSource: &fakeSource{}, stickerAPI: api}
	app, tt := newTestApp(src, 1280, 900)
	defer tt.Close()
	app.openStickerMarketplace()
	pumpUntil(t, tt, "marketplace", func() bool { return tt.HasText(locales.MyStickers()) })
	if err := tt.Click(locales.MyStickers()); err != nil {
		t.Fatalf("owned tab: %v", err)
	}
	pumpUntil(t, tt, "owned packs", func() bool {
		return tt.HasText("Cats") && tt.HasText("Dogs") && tt.HasText(locales.MoveDown())
	})
	if err := tt.Click(locales.MoveDown()); err != nil {
		t.Fatalf("move first pack down: %v", err)
	}
	pumpUntil(t, tt, "reorder saved", func() bool { return api.reorderCount() == 1 })
	api.mu.Lock()
	items := append([]network.StickerOrderItem(nil), api.reorders[0]...)
	api.mu.Unlock()
	if len(items) != 2 || items[0].ID != "own-p2" || items[0].Order != 0 || items[1].ID != "own-p1" || items[1].Order != 1 {
		t.Fatalf("reorder items = %+v, want own-p2 then own-p1", items)
	}
}
