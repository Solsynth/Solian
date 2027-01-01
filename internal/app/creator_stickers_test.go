package app

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"testing"

	"solian/internal/network"
	"solian/locales"

	"src.solsynth.dev/islandui/iuf"
	"src.solsynth.dev/islandui/iuf/ui"
)

type creatorStickerListCall struct {
	publisher string
	query     network.StickerPackQuery
}

type creatorStickerPackWrite struct {
	publisher string
	packID    string
	input     network.StickerPackInput
}

type creatorStickerWrite struct {
	packID    string
	stickerID string
	input     network.StickerInput
}

type creatorStickerTarget struct {
	packID    string
	stickerID string
}

type creatorStickerReorder struct {
	packID string
	items  []network.StickerOrderItem
}

// creatorStickerStub serves a publisher's sticker packs in memory so the
// creator pages can be exercised without a server.
type creatorStickerStub struct {
	*fakeSource
	mu sync.Mutex

	packs   map[string]network.StickerPack
	order   []string
	listErr error

	listCalls       []creatorStickerListCall
	getCalls        []string
	createdPacks    []creatorStickerPackWrite
	updatedPacks    []creatorStickerPackWrite
	deletedPacks    []string
	createdStickers []creatorStickerWrite
	updatedStickers []creatorStickerWrite
	deletedStickers []creatorStickerTarget
	reorders        []creatorStickerReorder
	uploads         []network.FileUpload
}

func newCreatorStickerStub() *creatorStickerStub {
	return &creatorStickerStub{
		fakeSource: &fakeSource{},
		packs:      map[string]network.StickerPack{},
	}
}

func (s *creatorStickerStub) seedPack(pack network.StickerPack) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.packs[pack.ID] = pack
	s.order = append(s.order, pack.ID)
}

func (s *creatorStickerStub) UploadFile(ctx context.Context, up network.FileUpload, report network.UploadReport) (network.CloudFile, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.uploads = append(s.uploads, up)
	return network.CloudFile{
		ID:       "f-" + up.Name,
		Name:     up.Name,
		MimeType: up.MimeType,
		Usage:    up.Usage,
		Object:   &network.CloudFileObject{Size: up.Size()},
	}, nil
}

func (s *creatorStickerStub) ListPublisherStickerPacks(ctx context.Context, pubName string, q network.StickerPackQuery) (network.StickerPackPage, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.listCalls = append(s.listCalls, creatorStickerListCall{publisher: pubName, query: q})
	if s.listErr != nil {
		return network.StickerPackPage{}, s.listErr
	}
	all := make([]network.StickerPack, 0, len(s.order))
	for _, id := range s.order {
		pack, ok := s.packs[id]
		if !ok {
			continue
		}
		stickers := append([]network.Sticker(nil), pack.Stickers...)
		if len(stickers) > creatorStickerPreviewCap {
			stickers = stickers[:creatorStickerPreviewCap]
		}
		pack.Stickers = stickers
		all = append(all, pack)
	}
	total := len(all)
	start := min(max(q.Offset, 0), total)
	take := q.Take
	if take <= 0 {
		take = creatorStickerPageSize
	}
	end := min(start+take, total)
	return network.StickerPackPage{Packs: all[start:end], Total: total}, nil
}

func (s *creatorStickerStub) GetPublisherStickerPack(ctx context.Context, packID string) (network.CreatorStickerPack, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.getCalls = append(s.getCalls, packID)
	pack, ok := s.packs[packID]
	if !ok {
		return network.CreatorStickerPack{}, errors.New("sticker pack not found")
	}
	stickers := append([]network.Sticker(nil), pack.Stickers...)
	pack.Stickers = stickers
	return network.CreatorStickerPack{Pack: pack, Stickers: stickers}, nil
}

func (s *creatorStickerStub) CreateStickerPack(ctx context.Context, pubName string, in network.StickerPackInput) (network.StickerPack, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.createdPacks = append(s.createdPacks, creatorStickerPackWrite{publisher: pubName, input: in})
	pack := network.StickerPack{
		ID:          fmt.Sprintf("pack-new-%d", len(s.createdPacks)),
		Name:        in.Name,
		Description: in.Description,
		Prefix:      in.Prefix,
		PublisherID: "pub-acme",
	}
	if in.IconID != "" {
		pack.Icon = &network.File{ID: in.IconID}
	}
	s.packs[pack.ID] = pack
	s.order = append(s.order, pack.ID)
	return pack, nil
}

func (s *creatorStickerStub) UpdateStickerPack(ctx context.Context, packID string, in network.StickerPackInput) (network.StickerPack, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.updatedPacks = append(s.updatedPacks, creatorStickerPackWrite{packID: packID, input: in})
	pack, ok := s.packs[packID]
	if !ok {
		return network.StickerPack{}, errors.New("sticker pack not found")
	}
	if in.Name != "" {
		pack.Name = in.Name
	}
	pack.Description = in.Description
	if in.Prefix != "" {
		pack.Prefix = in.Prefix
	}
	if in.IconID != "" {
		pack.Icon = &network.File{ID: in.IconID}
	}
	s.packs[packID] = pack
	return pack, nil
}

func (s *creatorStickerStub) DeleteStickerPack(ctx context.Context, packID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.deletedPacks = append(s.deletedPacks, packID)
	delete(s.packs, packID)
	next := s.order[:0]
	for _, id := range s.order {
		if id != packID {
			next = append(next, id)
		}
	}
	s.order = next
	return nil
}

func (s *creatorStickerStub) CreateSticker(ctx context.Context, packID string, in network.StickerInput) (network.Sticker, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.createdStickers = append(s.createdStickers, creatorStickerWrite{packID: packID, input: in})
	pack, ok := s.packs[packID]
	if !ok {
		return network.Sticker{}, errors.New("sticker pack not found")
	}
	name := in.Name
	if name == "" {
		name = in.Slug
	}
	sticker := network.Sticker{
		ID:     fmt.Sprintf("s-new-%d", len(s.createdStickers)),
		Slug:   in.Slug,
		Name:   name,
		Image:  &network.File{ID: in.ImageID},
		Size:   in.Size,
		Mode:   in.Mode,
		Order:  len(pack.Stickers),
		PackID: packID,
	}
	pack.Stickers = append(pack.Stickers, sticker)
	s.packs[packID] = pack
	sticker.Pack = &network.StickerPack{ID: pack.ID, Prefix: pack.Prefix}
	return sticker, nil
}

func (s *creatorStickerStub) UpdateSticker(ctx context.Context, packID, stickerID string, in network.StickerInput) (network.Sticker, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.updatedStickers = append(s.updatedStickers, creatorStickerWrite{packID: packID, stickerID: stickerID, input: in})
	pack, ok := s.packs[packID]
	if !ok {
		return network.Sticker{}, errors.New("sticker pack not found")
	}
	for i := range pack.Stickers {
		st := &pack.Stickers[i]
		if st.ID != stickerID {
			continue
		}
		st.Slug = in.Slug
		st.Name = in.Name
		if in.ImageID != "" {
			st.Image = &network.File{ID: in.ImageID}
		}
		st.Size = in.Size
		st.Mode = in.Mode
		s.packs[packID] = pack
		updated := *st
		updated.Pack = &network.StickerPack{ID: pack.ID, Prefix: pack.Prefix}
		return updated, nil
	}
	return network.Sticker{}, errors.New("sticker not found")
}

func (s *creatorStickerStub) DeleteSticker(ctx context.Context, packID, stickerID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.deletedStickers = append(s.deletedStickers, creatorStickerTarget{packID: packID, stickerID: stickerID})
	pack, ok := s.packs[packID]
	if !ok {
		return errors.New("sticker pack not found")
	}
	next := make([]network.Sticker, 0, len(pack.Stickers))
	for _, st := range pack.Stickers {
		if st.ID != stickerID {
			next = append(next, st)
		}
	}
	pack.Stickers = next
	s.packs[packID] = pack
	return nil
}

func (s *creatorStickerStub) ReorderStickers(ctx context.Context, packID string, items []network.StickerOrderItem) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.reorders = append(s.reorders, creatorStickerReorder{packID: packID, items: append([]network.StickerOrderItem(nil), items...)})
	pack, ok := s.packs[packID]
	if !ok {
		return errors.New("sticker pack not found")
	}
	orders := make(map[string]int, len(items))
	for _, item := range items {
		orders[item.ID] = item.Order
	}
	for i := range pack.Stickers {
		if order, ok := orders[pack.Stickers[i].ID]; ok {
			pack.Stickers[i].Order = order
		}
	}
	sort.SliceStable(pack.Stickers, func(i, j int) bool {
		return pack.Stickers[i].Order < pack.Stickers[j].Order
	})
	s.packs[packID] = pack
	return nil
}

func (s *creatorStickerStub) listSnapshot() []creatorStickerListCall {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]creatorStickerListCall(nil), s.listCalls...)
}

func (s *creatorStickerStub) getCallsSnapshot() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.getCalls...)
}

func (s *creatorStickerStub) createdPackWrites() []creatorStickerPackWrite {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]creatorStickerPackWrite(nil), s.createdPacks...)
}

func (s *creatorStickerStub) updatedPackWrites() []creatorStickerPackWrite {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]creatorStickerPackWrite(nil), s.updatedPacks...)
}

func (s *creatorStickerStub) deletedPackIDs() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.deletedPacks...)
}

func (s *creatorStickerStub) createdStickerWrites() []creatorStickerWrite {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]creatorStickerWrite(nil), s.createdStickers...)
}

func (s *creatorStickerStub) updatedStickerWrites() []creatorStickerWrite {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]creatorStickerWrite(nil), s.updatedStickers...)
}

func (s *creatorStickerStub) deletedStickerTargets() []creatorStickerTarget {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]creatorStickerTarget(nil), s.deletedStickers...)
}

func (s *creatorStickerStub) reorderSnapshot() []creatorStickerReorder {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]creatorStickerReorder(nil), s.reorders...)
}

func (s *creatorStickerStub) uploadSnapshot() []network.FileUpload {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]network.FileUpload(nil), s.uploads...)
}

// packOrder returns the stub's current sticker order of a pack by slug.
func (s *creatorStickerStub) packSlugs(packID string) []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	pack := s.packs[packID]
	out := make([]string, 0, len(pack.Stickers))
	for _, st := range pack.Stickers {
		out = append(out, st.Slug)
	}
	return out
}

// newCreatorStickerTestApp renders the creator sticker pages straight from
// the router's path, so the tests do not depend on routes.go's page switch.
func newCreatorStickerTestApp(src Source) (*App, *ui.Tester) {
	app := NewApp(src, network.DefaultServer)
	wide := func() bool { return false }
	listPath := creatorStickersPath("acme")
	tt := ui.NewTesterWith(func() {
		ui.Dynamic(func() {
			switch path := app.nav.router.Path(); {
			case path == listPath:
				app.creatorStickersPage("acme", wide)
			case strings.HasPrefix(path, listPath+"/"):
				app.creatorStickerPackPage("acme", strings.TrimPrefix(path, listPath+"/"), wide)
			}
		})
	}, 1280, 900, ui.TesterOptions{Now: testNow})
	return app, tt
}

func TestCreatorStickersListCreateEditDelete(t *testing.T) {
	src := newCreatorStickerStub()
	src.seedPack(network.StickerPack{
		ID: "pack-cats", Name: "Cats", Description: "Cat stickers", Prefix: "cat",
		PublisherID: "pub-acme", Icon: &network.File{ID: "f-cover"},
		Stickers: []network.Sticker{{
			ID: "s-wave", Slug: "wave", Name: "Wave", Image: &network.File{ID: "f-wave"}, PackID: "pack-cats",
		}},
	})
	src.seedPack(network.StickerPack{
		ID: "pack-dogs", Name: "Dogs", Description: "Dog stickers", Prefix: "dog", PublisherID: "pub-acme",
	})
	app, tt := newCreatorStickerTestApp(src)
	defer tt.Close()

	app.replaceRoute(creatorStickersPath("acme"))
	tt.Frame()
	pumpUntil(t, tt, "sticker packs listed", func() bool {
		return tt.HasText("Cats") && tt.HasText("Dogs") && tt.HasText("cat") && tt.HasText("dog") &&
			tt.HasText(locales.StickerPackStatusPublished()) && tt.HasText(locales.StickerPackStatusEmpty()) &&
			tt.HasText(locales.StickerPackCount(1)) && tt.HasText(locales.StickerPackCount(0)) &&
			tt.HasText(locales.CreatorStickers()) && tt.HasText(locales.StickerPackListHint("acme")) &&
			tt.HasText(locales.CreateStickerPack()) &&
			tt.HasText(locales.OpenStickerPackNamed("Cats")) &&
			tt.HasText(locales.EditStickerPackNamed("Cats")) &&
			tt.HasText(locales.DeleteStickerPackNamed("Cats"))
	})
	calls := src.listSnapshot()
	if len(calls) != 1 || calls[0].publisher != "acme" ||
		calls[0].query.Offset != 0 || calls[0].query.Take != creatorStickerPageSize {
		t.Fatalf("list calls = %+v", calls)
	}

	// Create: empty name, then invalid prefix, then a valid pack.
	if err := tt.Click(locales.CreateStickerPack()); err != nil {
		t.Fatalf("open create pack dialog: %v", err)
	}
	pumpUntil(t, tt, "create pack dialog", func() bool {
		return tt.HasText(locales.StickerPackPrefix()) && tt.HasText(locales.StickerPackPrefixHint()) &&
			tt.HasText(locales.StickerChooseImage()) && tt.HasText(locales.StickerPackCover()) &&
			tt.HasText(locales.Create())
	})
	tt.Frame()
	if err := tt.Click(locales.Create()); err != nil {
		t.Fatalf("submit empty pack: %v", err)
	}
	pumpUntil(t, tt, "pack name required", func() bool { return tt.HasText(locales.NameRequired()) })
	if err := tt.Focus(locales.Name()); err != nil {
		t.Fatalf("focus pack name: %v", err)
	}
	tt.Type("Birds")
	if err := tt.Focus(locales.StickerPackPrefix()); err != nil {
		t.Fatalf("focus pack prefix: %v", err)
	}
	tt.Type("bad prefix!")
	tt.Frame()
	if err := tt.Click(locales.Create()); err != nil {
		t.Fatalf("submit invalid prefix: %v", err)
	}
	pumpUntil(t, tt, "pack prefix invalid", func() bool { return tt.HasText(locales.StickerPackPrefixInvalid()) })
	if len(src.createdPackWrites()) != 0 {
		t.Fatalf("invalid pack was created: %+v", src.createdPackWrites())
	}
	if err := tt.Focus(locales.StickerPackPrefix()); err != nil {
		t.Fatalf("focus pack prefix again: %v", err)
	}
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("bird")
	if err := tt.Focus(locales.Description()); err != nil {
		t.Fatalf("focus pack description: %v", err)
	}
	tt.Type("Bird stickers")
	// Upload a cover with the sticker usage.
	coverPath := filepath.Join(t.TempDir(), "cover.png")
	if err := os.WriteFile(coverPath, []byte("\x89PNG\r\n\x1a\nfake"), 0o600); err != nil {
		t.Fatal(err)
	}
	app.shell.pickFiles = func(multiple bool, filters []iuf.FileFilter) ([]string, error) {
		if multiple {
			t.Error("pack cover picker should pick one file")
		}
		if len(filters) == 0 || len(filters[0].MIMETypes) == 0 || filters[0].MIMETypes[0] != "image/*" {
			t.Errorf("pack cover picker filters = %+v", filters)
		}
		return []string{coverPath}, nil
	}
	tt.Frame()
	if err := tt.Click(locales.StickerChooseImage()); err != nil {
		t.Fatalf("choose pack cover: %v", err)
	}
	pumpUntil(t, tt, "pack cover uploaded", func() bool {
		ups := src.uploadSnapshot()
		return len(ups) == 1 && ups[0].Usage == "sticker" && ups[0].Name == "cover.png" &&
			ups[0].MimeType == "image/png" && !tt.HasText(locales.Processing()) &&
			tt.HasText(locales.StickerChooseImage())
	})
	if err := tt.Click(locales.Create()); err != nil {
		t.Fatalf("create pack: %v", err)
	}
	pumpUntil(t, tt, "pack created", func() bool {
		created := src.createdPackWrites()
		return len(created) == 1 && created[0].publisher == "acme" &&
			created[0].input.Name == "Birds" && created[0].input.Prefix == "bird" &&
			created[0].input.Description == "Bird stickers" && created[0].input.IconID == "f-cover.png" &&
			tt.HasText("Birds") && tt.HasText("bird") && tt.HasText(locales.StickerPackCreated()) &&
			tt.HasText(locales.StickerPackCount(0))
	})

	// Edit: the dialog carries the pack's current fields and cover.
	if err := tt.Click(locales.EditStickerPackNamed("Cats")); err != nil {
		t.Fatalf("open edit pack dialog: %v", err)
	}
	pumpUntil(t, tt, "edit pack dialog", func() bool {
		return tt.HasText(locales.EditStickerPack()) && tt.HasText(locales.SaveChanges())
	})
	if err := tt.Focus(locales.Name()); err != nil {
		t.Fatalf("focus edit pack name: %v", err)
	}
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("Cats Updated")
	tt.Frame()
	if err := tt.Click(locales.SaveChanges()); err != nil {
		t.Fatalf("save pack changes: %v", err)
	}
	pumpUntil(t, tt, "pack updated", func() bool {
		updated := src.updatedPackWrites()
		return len(updated) == 1 && updated[0].packID == "pack-cats" &&
			updated[0].input.Name == "Cats Updated" && updated[0].input.Prefix == "cat" &&
			updated[0].input.Description == "Cat stickers" && updated[0].input.IconID == "f-cover" &&
			tt.HasText("Cats Updated") && tt.HasText(locales.StickerPackUpdated())
	})

	// Delete: confirmation names the pack, then the row goes away.
	if err := tt.Click(locales.DeleteStickerPackNamed("Dogs")); err != nil {
		t.Fatalf("open delete pack confirm: %v", err)
	}
	pumpUntil(t, tt, "delete pack confirm", func() bool {
		return tt.HasText(locales.DeleteStickerPackConfirm("Dogs")) && tt.HasText(locales.Delete())
	})
	if err := tt.Click(locales.Delete()); err != nil {
		t.Fatalf("confirm delete pack: %v", err)
	}
	pumpUntil(t, tt, "pack deleted", func() bool {
		deleted := src.deletedPackIDs()
		return len(deleted) == 1 && deleted[0] == "pack-dogs" &&
			!tt.HasText("Dogs") && tt.HasText("Cats Updated") &&
			tt.HasText(locales.StickerPackDeleted())
	})
}

func TestCreatorStickersEmptyAndCappedCount(t *testing.T) {
	src := newCreatorStickerStub()
	app, tt := newCreatorStickerTestApp(src)
	defer tt.Close()

	app.replaceRoute(creatorStickersPath("acme"))
	tt.Frame()
	pumpUntil(t, tt, "pack list empty", func() bool {
		return tt.HasText(locales.StickerPackEmpty()) && tt.HasText(locales.StickerPackEmptyHint()) &&
			tt.HasText(locales.CreateStickerPack())
	})

	// A pack whose preview is capped at eight stickers reads as "8+".
	src2 := newCreatorStickerStub()
	for i := range creatorStickerPreviewCap + 2 {
		pack := network.StickerPack{ID: fmt.Sprintf("pack-big-%d", i), Name: "Big", Prefix: "big"}
		if i == 0 {
			for j := range creatorStickerPreviewCap + 2 {
				pack.Stickers = append(pack.Stickers, network.Sticker{
					ID: fmt.Sprintf("s-big-%d", j), Slug: fmt.Sprintf("s%d", j), PackID: pack.ID,
				})
			}
		}
		src2.seedPack(pack)
	}
	app2, tt2 := newCreatorStickerTestApp(src2)
	defer tt2.Close()
	app2.replaceRoute(creatorStickersPath("acme"))
	tt2.Frame()
	pumpUntil(t, tt2, "capped count shown", func() bool {
		return tt2.HasText(locales.StickerPackCountMany(creatorStickerPreviewCap)) && tt2.HasText("Big") &&
			tt2.HasText(locales.StickerPackStatusPublished())
	})
}

func TestCreatorStickersLoadFailureRetry(t *testing.T) {
	src := newCreatorStickerStub()
	src.listErr = errors.New("sticker service offline")
	app, tt := newCreatorStickerTestApp(src)
	defer tt.Close()

	app.replaceRoute(creatorStickersPath("acme"))
	tt.Frame()
	pumpUntil(t, tt, "pack list error", func() bool {
		return tt.HasText(locales.StickerPackLoadFailed()) && tt.HasText("sticker service offline") &&
			tt.HasText(locales.Retry())
	})

	src.mu.Lock()
	src.listErr = nil
	src.mu.Unlock()
	src.seedPack(network.StickerPack{ID: "pack-cats", Name: "Cats", Prefix: "cat"})
	if err := tt.Click(locales.Retry()); err != nil {
		t.Fatalf("retry pack list: %v", err)
	}
	pumpUntil(t, tt, "pack list reloaded", func() bool {
		return tt.HasText("Cats") && !tt.HasText("sticker service offline")
	})
}

func TestCreatorStickerPackDetailUploadEditReorderDelete(t *testing.T) {
	src := newCreatorStickerStub()
	wave := network.Sticker{
		ID: "s-wave", Slug: "wave", Name: "Wave", Image: &network.File{ID: "f-wave"},
		Size: network.StickerSizeLarge, Mode: network.StickerModeEmote, PackID: "pack-cats",
	}
	sleep := network.Sticker{
		ID: "s-sleep", Slug: "sleep", Image: &network.File{ID: "f-sleep"},
		Size: network.StickerSizeAuto, Mode: network.StickerModeSticker, PackID: "pack-cats",
	}
	src.seedPack(network.StickerPack{
		ID: "pack-cats", Name: "Cats", Description: "Cat stickers", Prefix: "cat",
		PublisherID: "pub-acme", Icon: &network.File{ID: "f-cover"},
		Stickers: []network.Sticker{wave, sleep},
	})
	app, tt := newCreatorStickerTestApp(src)
	defer tt.Close()

	app.replaceRoute(creatorStickersPath("acme"))
	tt.Frame()
	pumpUntil(t, tt, "pack row", func() bool { return tt.HasText("Cats") })
	if err := tt.Click(locales.OpenStickerPackNamed("Cats")); err != nil {
		t.Fatalf("open pack detail: %v", err)
	}
	settleMotion(tt)
	pumpUntil(t, tt, "pack detail", func() bool {
		gets := src.getCallsSnapshot()
		return app.nav.router.Path() == creatorStickerPackPath("acme", "pack-cats") &&
			len(gets) == 1 && gets[0] == "pack-cats" &&
			tt.HasText("Cats") && tt.HasText("Cat stickers") && tt.HasText("cat") &&
			tt.HasText("2/24") && tt.HasText("Wave") && tt.HasText(":cat+wave:") &&
			tt.HasText(":cat+sleep:") && tt.HasText(locales.StickerPackTitle()) &&
			tt.HasText(locales.AddSticker()) && tt.HasText(locales.EditStickerPack()) &&
			tt.HasText(locales.DeleteStickerPack())
	})

	// Add a sticker: slug is checked before the image is required.
	dir := t.TempDir()
	imgPath := filepath.Join(dir, "sticker.png")
	if err := os.WriteFile(imgPath, []byte("\x89PNG\r\n\x1a\nfake"), 0o600); err != nil {
		t.Fatal(err)
	}
	app.shell.pickFiles = func(multiple bool, filters []iuf.FileFilter) ([]string, error) {
		if multiple {
			t.Error("sticker image picker should pick one file")
		}
		if len(filters) == 0 || len(filters[0].MIMETypes) == 0 || filters[0].MIMETypes[0] != "image/*" {
			t.Errorf("sticker image picker filters = %+v", filters)
		}
		return []string{imgPath}, nil
	}
	if err := tt.Click(locales.AddSticker()); err != nil {
		t.Fatalf("open add sticker dialog: %v", err)
	}
	pumpUntil(t, tt, "add sticker dialog", func() bool {
		return tt.HasText(locales.StickerSlugHint()) && tt.HasText(locales.StickerNameHint()) &&
			tt.HasText(locales.StickerChooseImage()) && tt.HasText(locales.StickerSize()) &&
			tt.HasText(locales.StickerMode())
	})
	tt.Frame()
	if err := tt.Click(locales.Create()); err != nil {
		t.Fatalf("submit empty sticker: %v", err)
	}
	pumpUntil(t, tt, "sticker slug required", func() bool { return tt.HasText(locales.StickerSlugRequired()) })
	if err := tt.Focus(locales.Slug()); err != nil {
		t.Fatalf("focus sticker slug: %v", err)
	}
	tt.Type("smile")
	tt.Frame()
	if err := tt.Click(locales.Create()); err != nil {
		t.Fatalf("submit sticker without image: %v", err)
	}
	pumpUntil(t, tt, "sticker image required", func() bool { return tt.HasText(locales.StickerImageRequired()) })
	if err := tt.Click(locales.StickerChooseImage()); err != nil {
		t.Fatalf("choose sticker image: %v", err)
	}
	pumpUntil(t, tt, "sticker image uploaded", func() bool {
		ups := src.uploadSnapshot()
		return len(ups) == 1 && ups[0].Usage == "sticker" && ups[0].Name == "sticker.png" &&
			ups[0].MimeType == "image/png" && !tt.HasText(locales.Processing()) &&
			tt.HasText(locales.StickerChooseImage())
	})
	if err := tt.Focus(locales.Name()); err != nil {
		t.Fatalf("focus sticker name: %v", err)
	}
	tt.Type("Smile")
	if err := tt.Click(locales.StickerSizeMedium()); err != nil {
		t.Fatalf("pick sticker size: %v", err)
	}
	if err := tt.Click(locales.StickerModeSticker()); err != nil {
		t.Fatalf("pick sticker mode: %v", err)
	}
	tt.Frame()
	if err := tt.Click(locales.Create()); err != nil {
		t.Fatalf("create sticker: %v", err)
	}
	pumpUntil(t, tt, "sticker created", func() bool {
		created := src.createdStickerWrites()
		return len(created) == 1 && created[0].packID == "pack-cats" &&
			created[0].input.Slug == "smile" && created[0].input.Name == "Smile" &&
			created[0].input.ImageID == "f-sticker.png" &&
			created[0].input.Size == network.StickerSizeMedium &&
			created[0].input.Mode == network.StickerModeSticker &&
			tt.HasText("Smile") && tt.HasText(":cat+smile:") && tt.HasText(locales.StickerCreated())
	})

	// Edit the first sticker: keeps its picture, new name, size, and mode.
	if err := tt.Click(locales.EditStickerNamed("wave")); err != nil {
		t.Fatalf("open edit sticker dialog: %v", err)
	}
	pumpUntil(t, tt, "edit sticker dialog", func() bool {
		return tt.HasText(locales.EditSticker()) && tt.HasText(locales.SaveChanges())
	})
	if err := tt.Focus(locales.Name()); err != nil {
		t.Fatalf("focus edit sticker name: %v", err)
	}
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("Waving")
	if err := tt.Click(locales.StickerSizeSmall()); err != nil {
		t.Fatalf("pick edit sticker size: %v", err)
	}
	if err := tt.Click(locales.StickerModeSticker()); err != nil {
		t.Fatalf("pick edit sticker mode: %v", err)
	}
	tt.Frame()
	if err := tt.Click(locales.SaveChanges()); err != nil {
		t.Fatalf("save sticker changes: %v", err)
	}
	pumpUntil(t, tt, "sticker updated", func() bool {
		updated := src.updatedStickerWrites()
		return len(updated) == 1 && updated[0].packID == "pack-cats" && updated[0].stickerID == "s-wave" &&
			updated[0].input.Slug == "wave" && updated[0].input.Name == "Waving" &&
			updated[0].input.ImageID == "f-wave" &&
			updated[0].input.Size == network.StickerSizeSmall &&
			updated[0].input.Mode == network.StickerModeSticker &&
			tt.HasText("Waving") && tt.HasText(locales.StickerUpdated())
	})

	// Reorder: move the new sticker up, then move it back to clear the bar.
	if err := tt.Click(locales.MoveStickerUpNamed("smile")); err != nil {
		t.Fatalf("move sticker up: %v", err)
	}
	pumpUntil(t, tt, "pending order bar", func() bool {
		return tt.HasText(locales.StickerOrderPending()) && tt.HasText(locales.StickerSaveOrder()) &&
			tt.HasText(locales.StickerResetOrder())
	})
	if err := tt.Click(locales.MoveStickerDownNamed("smile")); err != nil {
		t.Fatalf("move sticker back down: %v", err)
	}
	pumpUntil(t, tt, "pending order cleared", func() bool {
		return !tt.HasText(locales.StickerOrderPending())
	})
	if len(src.reorderSnapshot()) != 0 {
		t.Fatalf("reorder sent before saving: %+v", src.reorderSnapshot())
	}
	if err := tt.Click(locales.MoveStickerUpNamed("smile")); err != nil {
		t.Fatalf("move sticker up again: %v", err)
	}
	pumpUntil(t, tt, "pending order bar again", func() bool {
		return tt.HasText(locales.StickerOrderPending())
	})
	if err := tt.Click(locales.StickerSaveOrder()); err != nil {
		t.Fatalf("save order: %v", err)
	}
	pumpUntil(t, tt, "order saved", func() bool {
		reorders := src.reorderSnapshot()
		if len(reorders) != 1 || reorders[0].packID != "pack-cats" {
			return false
		}
		want := []network.StickerOrderItem{
			{ID: "s-wave", Order: 0},
			{ID: "s-new-1", Order: 1},
			{ID: "s-sleep", Order: 2},
		}
		return slices.Equal(reorders[0].items, want) &&
			tt.HasText(locales.StickerOrderSaved()) && !tt.HasText(locales.StickerOrderPending())
	})
	if got := src.packSlugs("pack-cats"); len(got) != 3 || got[0] != "wave" || got[1] != "smile" || got[2] != "sleep" {
		t.Errorf("pack order after save = %v", got)
	}

	// Delete the first sticker after its confirmation.
	if err := tt.Click(locales.DeleteStickerNamed("wave")); err != nil {
		t.Fatalf("open delete sticker confirm: %v", err)
	}
	pumpUntil(t, tt, "delete sticker confirm", func() bool {
		return tt.HasText(locales.DeleteStickerConfirm("Waving")) && tt.HasText(locales.Delete())
	})
	if err := tt.Click(locales.Delete()); err != nil {
		t.Fatalf("confirm delete sticker: %v", err)
	}
	pumpUntil(t, tt, "sticker deleted", func() bool {
		deleted := src.deletedStickerTargets()
		return len(deleted) == 1 && deleted[0].packID == "pack-cats" && deleted[0].stickerID == "s-wave" &&
			!tt.HasText(":cat+wave:") && tt.HasText(":cat+smile:") &&
			tt.HasText(locales.StickerDeleted())
	})

	// Edit the pack from its detail page.
	if err := tt.Click(locales.EditStickerPack()); err != nil {
		t.Fatalf("open edit pack dialog from detail: %v", err)
	}
	pumpUntil(t, tt, "edit pack dialog from detail", func() bool {
		return tt.HasText(locales.StickerPackPrefix()) && tt.HasText(locales.SaveChanges())
	})
	if err := tt.Focus(locales.Description()); err != nil {
		t.Fatalf("focus edit pack description: %v", err)
	}
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("Updated cats")
	tt.Frame()
	if err := tt.Click(locales.SaveChanges()); err != nil {
		t.Fatalf("save pack from detail: %v", err)
	}
	pumpUntil(t, tt, "pack updated from detail", func() bool {
		updated := src.updatedPackWrites()
		return len(updated) == 1 && updated[0].packID == "pack-cats" &&
			updated[0].input.Name == "Cats" && updated[0].input.Prefix == "cat" &&
			updated[0].input.Description == "Updated cats" && updated[0].input.IconID == "f-cover" &&
			tt.HasText("Updated cats") && tt.HasText(locales.StickerPackUpdated())
	})

	// Delete the pack from its detail page: returns to the pack list.
	if err := tt.Click(locales.DeleteStickerPack()); err != nil {
		t.Fatalf("open delete pack confirm from detail: %v", err)
	}
	pumpUntil(t, tt, "delete pack confirm from detail", func() bool {
		return tt.HasText(locales.DeleteStickerPackConfirm("Cats"))
	})
	if err := tt.Click(locales.Delete()); err != nil {
		t.Fatalf("confirm delete pack from detail: %v", err)
	}
	pumpUntil(t, tt, "pack deleted and list shown", func() bool {
		deleted := src.deletedPackIDs()
		return len(deleted) == 1 && deleted[0] == "pack-cats" &&
			app.nav.router.Path() == creatorStickersPath("acme") &&
			tt.HasText(locales.StickerPackDeleted()) && tt.HasText(locales.StickerPackEmpty())
	})
}
