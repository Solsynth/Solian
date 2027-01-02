package ui

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"solian/internal/network"
	"solian/locales"

	"src.solsynth.dev/islandui/iuf/ui"
)

// pulsarStubSource is an in-memory PulsarSource for the manage and work
// detail page tests. Every mutation is recorded so assertions can check the
// exact request the page sent.
type pulsarStubSource struct {
	*fakeSource
	mu sync.Mutex

	collections     map[string]network.PulsarCollection
	collectionOrder []string
	favourites      map[string][]network.PulsarCollectionItem
	sessions        []network.PulsarActiveSession
	stats           *network.PulsarMediaStats
	history         []network.PulsarScrobble
	catalog         map[string]network.PulsarCatalogItem
	reviewStats     network.PulsarReviewStats
	reviews         []network.PulsarReview
	friendReviews   []network.PulsarReview
	myReview        *network.PulsarReview
	accounts        map[string]network.PublicAccount
	bangumi         network.PulsarBangumiConnection

	collectionsErr error
	historyErr     error
	catalogErr     error

	nextID int

	favDomainCalls  []string
	historyDomains  []string
	created         []network.PulsarCollectionInput
	updatedColl     []network.PulsarCollectionUpdate
	updatedCollIDs  []string
	deletedColl     []string
	addedItems      []network.PulsarCollectionItemInput
	addedCollIDs    []string
	updatedItem     []network.PulsarCollectionItemUpdate
	updatedItemRefs []string
	removedItems    []string
	favSet          []network.PulsarFavouriteInput
	favUnset        []string
	scrobbles       []network.PulsarScrobbleInput
	deletedScrobble []string
	reviewsSet      []network.PulsarReviewInput
	reviewsDeleted  []string
	bangumiUpdated  []network.PulsarBangumiUpdate
	bangumiSynced   int
}

func newPulsarStub() *pulsarStubSource {
	return &pulsarStubSource{
		fakeSource:  &fakeSource{},
		collections: map[string]network.PulsarCollection{},
		favourites:  map[string][]network.PulsarCollectionItem{},
		catalog:     map[string]network.PulsarCatalogItem{},
		accounts:    map[string]network.PublicAccount{},
	}
}

func (s *pulsarStubSource) addCollection(coll network.PulsarCollection) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.collections[coll.ID] = coll
	s.collectionOrder = append(s.collectionOrder, coll.ID)
}

// check runs fn under the stub's lock and returns its result.
func (s *pulsarStubSource) check(fn func() bool) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return fn()
}

func (s *pulsarStubSource) ListPulsarCollections(ctx context.Context, q network.PulsarCollectionQuery) ([]network.PulsarCollection, int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.collectionsErr != nil {
		return nil, 0, s.collectionsErr
	}
	out := make([]network.PulsarCollection, 0, len(s.collectionOrder))
	for _, id := range s.collectionOrder {
		coll, ok := s.collections[id]
		if !ok {
			continue
		}
		if q.Domain != "" && coll.Domain != q.Domain {
			continue
		}
		if q.Kind != "" && coll.Kind != q.Kind {
			continue
		}
		summary := coll
		summary.Items = nil
		out = append(out, summary)
	}
	return out, len(out), nil
}

func (s *pulsarStubSource) ListPulsarDefaultCollections(ctx context.Context, domain string) ([]network.PulsarCollection, error) {
	return nil, nil
}

func (s *pulsarStubSource) GetPulsarCollection(ctx context.Context, id string) (network.PulsarCollection, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	coll, ok := s.collections[id]
	if !ok {
		return network.PulsarCollection{}, &network.APIError{Status: 404, Message: "collection not found"}
	}
	return coll, nil
}

func (s *pulsarStubSource) CreatePulsarCollection(ctx context.Context, in network.PulsarCollectionInput) (network.PulsarCollection, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.nextID++
	id := fmt.Sprintf("new-%d", s.nextID)
	domain := in.Domain
	if domain == "" {
		domain = network.PulsarDomainMusic
	}
	kind := in.Kind
	if kind == "" {
		kind = network.PulsarKindPlaylist
	}
	public := true
	if in.IsPublic != nil {
		public = *in.IsPublic
	}
	coll := network.PulsarCollection{
		ID: id, AccountID: "me", Domain: domain, Kind: kind, Name: in.Name,
		Description: in.Description, IsPublic: public, ArtworkURL: in.ArtworkURL,
	}
	s.collections[id] = coll
	s.collectionOrder = append(s.collectionOrder, id)
	s.created = append(s.created, in)
	return coll, nil
}

func (s *pulsarStubSource) UpdatePulsarCollection(ctx context.Context, id string, upd network.PulsarCollectionUpdate) (network.PulsarCollection, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	coll, ok := s.collections[id]
	if !ok {
		return network.PulsarCollection{}, &network.APIError{Status: 404, Message: "collection not found"}
	}
	s.updatedColl = append(s.updatedColl, upd)
	s.updatedCollIDs = append(s.updatedCollIDs, id)
	if upd.Name != "" {
		coll.Name = upd.Name
	}
	if upd.Description != nil {
		coll.Description = *upd.Description
	}
	if upd.IsPublic != nil {
		coll.IsPublic = *upd.IsPublic
	}
	if upd.ArtworkURL != nil {
		coll.ArtworkURL = *upd.ArtworkURL
	}
	s.collections[id] = coll
	return coll, nil
}

func (s *pulsarStubSource) DeletePulsarCollection(ctx context.Context, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.deletedColl = append(s.deletedColl, id)
	delete(s.collections, id)
	next := s.collectionOrder[:0]
	for _, cid := range s.collectionOrder {
		if cid != id {
			next = append(next, cid)
		}
	}
	s.collectionOrder = next
	return nil
}

func (s *pulsarStubSource) AddPulsarCollectionItem(ctx context.Context, collectionID string, in network.PulsarCollectionItemInput) (network.PulsarCollectionItem, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	coll, ok := s.collections[collectionID]
	if !ok {
		return network.PulsarCollectionItem{}, &network.APIError{Status: 404, Message: "collection not found"}
	}
	s.nextID++
	item := network.PulsarCollectionItem{
		ID: fmt.Sprintf("item-%d", s.nextID), CollectionID: collectionID, CatalogID: in.CatalogID,
		Note: in.Note, Rating: in.Rating, Status: in.Status, Progress: in.Progress, VolumeProgress: in.VolumeProgress,
	}
	if in.CatalogID != "" {
		if cat, ok := s.catalog[in.CatalogID]; ok {
			c := cat
			item.CatalogItem = &c
		}
	} else if strings.TrimSpace(in.Title) != "" {
		s.nextID++
		catID := fmt.Sprintf("cat-%d", s.nextID)
		cat := network.PulsarCatalogItem{
			ID: catID, Domain: coll.Domain, Title: in.Title, Subtitle: in.Subtitle,
			ArtworkURL: in.ArtworkURL, Provider: "inline",
		}
		s.catalog[catID] = cat
		item.CatalogID = catID
		item.CatalogItem = &cat
	}
	coll.Items = append(coll.Items, item)
	s.collections[collectionID] = coll
	s.addedItems = append(s.addedItems, in)
	s.addedCollIDs = append(s.addedCollIDs, collectionID)
	return item, nil
}

func (s *pulsarStubSource) UpdatePulsarCollectionItem(ctx context.Context, collectionID, itemID string, upd network.PulsarCollectionItemUpdate) (network.PulsarCollectionItem, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	coll, ok := s.collections[collectionID]
	if !ok {
		return network.PulsarCollectionItem{}, &network.APIError{Status: 404, Message: "collection not found"}
	}
	for i := range coll.Items {
		if coll.Items[i].ID != itemID {
			continue
		}
		item := coll.Items[i]
		if upd.Note != nil {
			item.Note = *upd.Note
		}
		if upd.Rating != nil {
			rating := *upd.Rating
			item.Rating = &rating
		}
		if upd.Status != nil {
			item.Status = *upd.Status
		}
		if upd.Progress != nil {
			progress := *upd.Progress
			item.Progress = &progress
		}
		if upd.VolumeProgress != nil {
			volume := *upd.VolumeProgress
			item.VolumeProgress = &volume
		}
		coll.Items[i] = item
		s.collections[collectionID] = coll
		s.updatedItem = append(s.updatedItem, upd)
		s.updatedItemRefs = append(s.updatedItemRefs, collectionID+":"+itemID)
		return item, nil
	}
	return network.PulsarCollectionItem{}, &network.APIError{Status: 404, Message: "item not found"}
}

func (s *pulsarStubSource) RemovePulsarCollectionItem(ctx context.Context, collectionID, itemID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	coll, ok := s.collections[collectionID]
	if !ok {
		return &network.APIError{Status: 404, Message: "collection not found"}
	}
	next := coll.Items[:0]
	for _, item := range coll.Items {
		if item.ID != itemID {
			next = append(next, item)
		}
	}
	coll.Items = next
	s.collections[collectionID] = coll
	s.removedItems = append(s.removedItems, collectionID+":"+itemID)
	return nil
}

func (s *pulsarStubSource) ListPulsarFavourites(ctx context.Context, domain string) ([]network.PulsarCollectionItem, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.favDomainCalls = append(s.favDomainCalls, domain)
	return append([]network.PulsarCollectionItem(nil), s.favourites[domain]...), nil
}

func (s *pulsarStubSource) SetPulsarFavourite(ctx context.Context, in network.PulsarFavouriteInput) (network.PulsarCollectionItem, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.favSet = append(s.favSet, in)
	domain := in.Domain
	if domain == "" {
		domain = network.PulsarDomainMusic
	}
	s.nextID++
	item := network.PulsarCollectionItem{
		ID: fmt.Sprintf("fav-%d", s.nextID), CollectionID: "favorites-" + domain, CatalogID: in.CatalogID, Kind: in.Kind,
	}
	if item.CatalogID == "" {
		s.nextID++
		catID := fmt.Sprintf("cat-%d", s.nextID)
		s.catalog[catID] = network.PulsarCatalogItem{
			ID: catID, Domain: domain, Title: in.Title, Subtitle: in.Subtitle, ArtworkURL: in.ArtworkURL,
		}
		item.CatalogID = catID
	}
	if cat, ok := s.catalog[item.CatalogID]; ok {
		c := cat
		item.CatalogItem = &c
	}
	s.favourites[domain] = append([]network.PulsarCollectionItem{item}, s.favourites[domain]...)
	return item, nil
}

func (s *pulsarStubSource) UnsetPulsarFavourite(ctx context.Context, domain, catalogID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if domain == "" {
		domain = network.PulsarDomainMusic
	}
	s.favUnset = append(s.favUnset, domain+":"+catalogID)
	items := s.favourites[domain]
	next := items[:0]
	for _, item := range items {
		if item.CatalogID != catalogID {
			next = append(next, item)
		}
	}
	s.favourites[domain] = next
	return nil
}

func (s *pulsarStubSource) ListPulsarUserShelves(ctx context.Context, identifier string) ([]network.PulsarCollection, error) {
	return nil, nil
}

func (s *pulsarStubSource) ListPulsarUserCollections(ctx context.Context, identifier, domain, kind string, offset, take int) ([]network.PulsarCollection, int, error) {
	return nil, 0, nil
}

func (s *pulsarStubSource) ListPulsarUserFavourites(ctx context.Context, identifier, domain string) ([]network.PulsarCollectionItem, error) {
	return nil, nil
}

func (s *pulsarStubSource) ListPulsarMyHistory(ctx context.Context, domain string, offset, take int) ([]network.PulsarScrobble, int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.historyDomains = append(s.historyDomains, domain)
	if s.historyErr != nil {
		return nil, 0, s.historyErr
	}
	filtered := make([]network.PulsarScrobble, 0, len(s.history))
	for _, sc := range s.history {
		if domain != "" && sc.Domain != domain {
			continue
		}
		filtered = append(filtered, sc)
	}
	total := len(filtered)
	if offset >= total {
		return nil, total, nil
	}
	end := offset + take
	if take <= 0 || end > total {
		end = total
	}
	return append([]network.PulsarScrobble(nil), filtered[offset:end]...), total, nil
}

func (s *pulsarStubSource) ListPulsarUserHistory(ctx context.Context, identifier, domain string, offset, take int) ([]network.PulsarScrobble, int, error) {
	return nil, 0, nil
}

func (s *pulsarStubSource) SubmitPulsarScrobble(ctx context.Context, in network.PulsarScrobbleInput) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.scrobbles = append(s.scrobbles, in)
	s.nextID++
	domain := in.Domain
	if domain == "" {
		domain = network.PulsarDomainMusic
	}
	s.history = append([]network.PulsarScrobble{{
		ID: fmt.Sprintf("sc-%d", s.nextID), Domain: domain, Title: in.Title, Subtitle: in.Subtitle,
		Caption: in.Caption, ListenedSeconds: in.ListenedSeconds, DurationSeconds: in.DurationSeconds,
		PlayedAt: testNow,
	}}, s.history...)
	return nil
}

func (s *pulsarStubSource) DeletePulsarScrobble(ctx context.Context, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.deletedScrobble = append(s.deletedScrobble, id)
	next := s.history[:0]
	for _, sc := range s.history {
		if sc.ID != id {
			next = append(next, sc)
		}
	}
	s.history = next
	return nil
}

func (s *pulsarStubSource) GetPulsarMyStats(ctx context.Context, domain string) (*network.PulsarMediaStats, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.stats == nil {
		return nil, nil
	}
	stats := *s.stats
	return &stats, nil
}

func (s *pulsarStubSource) GetPulsarUserStats(ctx context.Context, identifier, domain string) (*network.PulsarMediaStats, error) {
	return nil, nil
}

func (s *pulsarStubSource) ListPulsarActiveSessions(ctx context.Context) ([]network.PulsarActiveSession, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]network.PulsarActiveSession(nil), s.sessions...), nil
}

func (s *pulsarStubSource) ListPulsarUserNowPlaying(ctx context.Context, identifier string) ([]network.PulsarActiveSession, error) {
	return nil, nil
}

func (s *pulsarStubSource) GetPulsarCatalogItem(ctx context.Context, id string) (network.PulsarCatalogItem, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.catalogErr != nil {
		return network.PulsarCatalogItem{}, s.catalogErr
	}
	item, ok := s.catalog[id]
	if !ok {
		return network.PulsarCatalogItem{}, &network.APIError{Status: 404, Message: "catalog item not found"}
	}
	return item, nil
}

func (s *pulsarStubSource) SearchPulsarCatalog(ctx context.Context, q network.PulsarCatalogQuery) ([]network.PulsarCatalogItem, int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	query := strings.ToLower(strings.TrimSpace(q.Query))
	out := make([]network.PulsarCatalogItem, 0)
	for _, item := range s.catalog {
		if query != "" && !strings.Contains(strings.ToLower(item.Title), query) {
			continue
		}
		if q.Domain != "" && item.Domain != q.Domain {
			continue
		}
		out = append(out, item)
	}
	return out, len(out), nil
}

func (s *pulsarStubSource) GetPulsarReviewStats(ctx context.Context, catalogID string) (network.PulsarReviewStats, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.reviewStats, nil
}

func (s *pulsarStubSource) ListPulsarReviews(ctx context.Context, q network.PulsarReviewQuery) ([]network.PulsarReview, int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if q.FriendsOnly {
		return append([]network.PulsarReview(nil), s.friendReviews...), len(s.friendReviews), nil
	}
	return append([]network.PulsarReview(nil), s.reviews...), len(s.reviews), nil
}

func (s *pulsarStubSource) GetAccountByID(ctx context.Context, id string) (network.PublicAccount, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	acct, ok := s.accounts[id]
	if !ok {
		return network.PublicAccount{}, &network.APIError{Status: 404, Message: "account not found"}
	}
	return acct, nil
}

func (s *pulsarStubSource) GetPulsarMyReview(ctx context.Context, catalogID string) (*network.PulsarReview, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.myReview == nil {
		return nil, nil
	}
	review := *s.myReview
	return &review, nil
}

func (s *pulsarStubSource) SetPulsarReview(ctx context.Context, in network.PulsarReviewInput) (network.PulsarReview, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.reviewsSet = append(s.reviewsSet, in)
	review := network.PulsarReview{ID: "rev-new", AccountID: "me", CatalogID: in.CatalogID, Rating: in.Rating}
	if in.Body != nil {
		review.Body = *in.Body
	}
	if s.myReview != nil {
		review = *s.myReview
		if in.Rating != nil {
			review.Rating = in.Rating
		}
		if in.Body != nil {
			review.Body = *in.Body
		}
	}
	s.myReview = &review
	replaced := false
	for i := range s.reviews {
		if s.reviews[i].AccountID == "me" {
			s.reviews[i] = review
			replaced = true
		}
	}
	if !replaced {
		s.reviews = append([]network.PulsarReview{review}, s.reviews...)
	}
	return review, nil
}

func (s *pulsarStubSource) DeletePulsarReview(ctx context.Context, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.reviewsDeleted = append(s.reviewsDeleted, id)
	if s.myReview != nil && s.myReview.ID == id {
		s.myReview = nil
	}
	next := s.reviews[:0]
	for _, review := range s.reviews {
		if review.ID != id {
			next = append(next, review)
		}
	}
	s.reviews = next
	return nil
}

func (s *pulsarStubSource) GetPulsarBangumiConnection(ctx context.Context) (network.PulsarBangumiConnection, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.bangumi, nil
}

func (s *pulsarStubSource) UpdatePulsarBangumiConnection(ctx context.Context, upd network.PulsarBangumiUpdate) (network.PulsarBangumiConnection, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.bangumiUpdated = append(s.bangumiUpdated, upd)
	if upd.SyncEnabled != nil {
		s.bangumi.SyncEnabled = *upd.SyncEnabled
	}
	if upd.ConflictPolicy != nil {
		s.bangumi.ConflictPolicy = *upd.ConflictPolicy
	}
	return s.bangumi, nil
}

func (s *pulsarStubSource) SyncPulsarBangumi(ctx context.Context) (network.PulsarBangumiSyncResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.bangumiSynced++
	return network.PulsarBangumiSyncResult{Pulled: 2, Pushed: 1}, nil
}

func pulsarTestCollection(collID string) network.PulsarCollection {
	return network.PulsarCollection{
		ID: collID, AccountID: "me", Domain: network.PulsarDomainAnime, Kind: network.PulsarKindWatchlist,
		Name: "Winter", Description: "Seasonals", IsPublic: true,
		Items: []network.PulsarCollectionItem{{
			ID: "i1", CollectionID: collID, CatalogID: "cat1", Status: network.PulsarStatusWatching,
			Rating: new(9), Progress: new(3), Note: "good",
			CatalogItem: &network.PulsarCatalogItem{ID: "cat1", Domain: network.PulsarDomainAnime, Title: "Frieren", Subtitle: "Madhouse"},
		}},
	}
}

func pulsarTestBangumi() network.PulsarBangumiConnection {
	synced := testNow.Add(-2 * time.Hour)
	return network.PulsarBangumiConnection{
		Linked: true, Configured: true, Provider: "bangumi", RemoteUserID: "42",
		RemoteUsername: "icat", Nickname: "iCat", SyncEnabled: true, ConflictPolicy: "remote",
		LastSyncedAt: &synced,
		Collections: []network.PulsarBangumiCollection{
			{Domain: "anime", CollectionID: "c1", Name: "在看", Scope: "watching", Items: 2},
		},
	}
}

func newPulsarManageTester(src Source) (*App, *ui.Tester) {
	app := NewApp(src, network.DefaultServer)
	tt := ui.NewTesterWith(func() {
		app.pulsarManagePage(func() bool { return false })
	}, 1000, 1600, ui.TesterOptions{Now: testNow})
	return app, tt
}

func newPulsarWorkTester(src Source, id string) (*App, *ui.Tester) {
	app := NewApp(src, network.DefaultServer)
	tt := ui.NewTesterWith(func() {
		app.pulsarWorkDetailPage(id, func() bool { return false })
	}, 1000, 1600, ui.TesterOptions{Now: testNow})
	return app, tt
}

// clickNth clicks the n-th (0-indexed) accessible button/element named label
// in tree order, for pages with multiple filter rows sharing domain labels.
func clickNth(t *testing.T, tt *ui.Tester, label string, n int) {
	t.Helper()
	var matches []ui.AccessInfo
	for _, info := range tt.AccessAll() {
		if info.Name == label && info.Bounds.W > 0 && info.Bounds.H > 0 && info.Role == ui.RoleButton {
			matches = append(matches, info)
		}
	}
	if n >= len(matches) {
		t.Fatalf("clickNth(%q, %d): only found %d matching buttons", label, n, len(matches))
	}
	r := matches[n].Bounds
	tt.ClickAt(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2})
}

func TestPulsarManagePageListsSections(t *testing.T) {
	src := newPulsarStub()
	src.addCollection(pulsarTestCollection("c1"))
	src.favourites[network.PulsarDomainMusic] = []network.PulsarCollectionItem{{
		ID: "fav1", CollectionID: "favorites-music", CatalogID: "cat2", Kind: network.PulsarFavouriteTrack,
		CatalogItem: &network.PulsarCatalogItem{ID: "cat2", Domain: network.PulsarDomainMusic, Title: "Blue", Subtitle: "Yoko"},
	}}
	src.bangumi = pulsarTestBangumi()

	_, tt := newPulsarManageTester(src)
	defer tt.Close()

	pumpUntil(t, tt, "pulsar manage sections", func() bool {
		return tt.HasText(locales.AccountPulsar()) &&
			tt.HasText(locales.PulsarCollections()) &&
			tt.HasText(locales.PulsarTabManage()) &&
			tt.HasText(locales.PulsarTabActivity()) &&
			tt.HasText("Winter") &&
			tt.HasText("Anime · Watchlist · 1") &&
			tt.HasText("Blue") &&
			tt.HasText("Frieren") &&
			tt.HasText("iCat") &&
			tt.HasText(locales.PulsarBangumiSyncEnabled())
	})
	if !src.check(func() bool {
		return len(src.favDomainCalls) > 0 && src.favDomainCalls[0] == network.PulsarDomainMusic
	}) {
		t.Fatalf("favourites were not loaded for the default music domain")
	}

	// Switching the favourites domain chip (2nd Video chip, after Collections)
	// reloads that domain's favourites without filtering Collections.
	clickNth(t, tt, locales.PulsarDomainVideo(), 1)
	pumpUntil(t, tt, "video favourites loaded", func() bool {
		return src.check(func() bool {
			for _, d := range src.favDomainCalls {
				if d == network.PulsarDomainVideo {
					return true
				}
			}
			return false
		})
	})
	if !tt.HasText("Winter") {
		t.Fatalf("filtering favourites should not filter collections")
	}
}

func TestPulsarManageActivityTabAndHistoryPaging(t *testing.T) {
	src := newPulsarStub()
	src.addCollection(pulsarTestCollection("c1"))
	src.sessions = []network.PulsarActiveSession{{
		ID: "ses1", Domain: network.PulsarDomainMusic, Title: "Now Song", Subtitle: "Artist",
		ProgressSeconds: 65, DurationSeconds: 200, LeaseMinutes: 5,
	}}
	src.stats = &network.PulsarMediaStats{
		TotalScrobbles: 12, TotalSeconds: 3900, DaysActive: 4,
		TopItems:        []network.PulsarTopEntity{{Name: "Top Song", Subtitle: "Artist", Count: 3}},
		TopCreators:     []network.PulsarTopEntity{{Name: "Artist", Count: 3}},
		DomainBreakdown: map[string]int{network.PulsarDomainMusic: 10, network.PulsarDomainAnime: 2},
	}
	for i := 1; i <= 12; i++ {
		src.history = append(src.history, network.PulsarScrobble{
			ID: fmt.Sprintf("sc%d", i), Domain: network.PulsarDomainMusic, Title: fmt.Sprintf("Hist %d", i),
			Subtitle: "Artist", PlayedAt: testNow.Add(-time.Duration(i) * time.Hour),
			ListenedSeconds: 120, CatalogID: "cat1",
		})
	}

	_, tt := newPulsarManageTester(src)
	defer tt.Close()

	pumpUntil(t, tt, "pulsar manage loaded", func() bool {
		return tt.HasText(locales.PulsarCollections()) && tt.HasText("Winter")
	})
	if err := tt.Click(locales.PulsarTabActivity()); err != nil {
		t.Fatalf("open activity tab: %v", err)
	}
	pumpUntil(t, tt, "activity content", func() bool {
		return tt.HasText(locales.PulsarNowPlaying()) &&
			tt.HasText("Now Song") &&
			tt.HasText(locales.PulsarStats()) &&
			tt.HasText("Top Song") &&
			tt.HasText("1h 5m") &&
			tt.HasText("Hist 1")
	})
	if tt.HasText(locales.LoadMore()) {
		t.Fatalf("history should page by scrolling, not a button")
	}
	pumpUntil(t, tt, "second history page", func() bool {
		return tt.HasText("Hist 11") && tt.HasText("Hist 12")
	})

	if err := tt.Click(locales.PulsarDomainAnime()); err != nil {
		t.Fatalf("filter anime history: %v", err)
	}
	pumpUntil(t, tt, "history domain reload", func() bool {
		return src.check(func() bool {
			for _, d := range src.historyDomains {
				if d == network.PulsarDomainAnime {
					return true
				}
			}
			return false
		})
	})
	pumpUntil(t, tt, "empty anime history", func() bool {
		return tt.HasText(locales.PulsarHistoryEmpty())
	})
}

func TestPulsarManageEmptyStates(t *testing.T) {
	src := newPulsarStub()
	_, tt := newPulsarManageTester(src)
	defer tt.Close()

	pumpUntil(t, tt, "manage empty states", func() bool {
		return tt.HasText(locales.PulsarCollectionsEmpty()) &&
			tt.HasText(locales.PulsarFavoritesEmpty()) &&
			tt.HasText(locales.PulsarWorkStatusesEmpty()) &&
			tt.HasText(locales.PulsarBangumiNotConfigured())
	})
	if err := tt.Click(locales.PulsarTabActivity()); err != nil {
		t.Fatalf("open activity tab: %v", err)
	}
	pumpUntil(t, tt, "activity empty states", func() bool {
		return tt.HasText(locales.PulsarNowPlayingEmpty()) &&
			tt.HasText(locales.PulsarStatsEmpty()) &&
			tt.HasText(locales.PulsarHistoryEmpty())
	})
}

func TestPulsarManageCollectionLifecycle(t *testing.T) {
	src := newPulsarStub()
	_, tt := newPulsarManageTester(src)
	defer tt.Close()

	pumpUntil(t, tt, "empty collections", func() bool {
		return tt.HasText(locales.PulsarCollectionsEmpty())
	})
	if err := tt.Click(locales.PulsarCreateCollection()); err != nil {
		t.Fatalf("open create collection dialog: %v", err)
	}
	pumpUntil(t, tt, "collection dialog", func() bool {
		return tt.HasText(locales.Name()) && tt.HasText(locales.PulsarCollectionPublic())
	})
	settleMotion(tt)
	if err := tt.Click(locales.Name()); err != nil {
		t.Fatalf("focus name field: %v", err)
	}
	tt.Type("Spring")
	if err := tt.Click(locales.PulsarDomainAnime()); err != nil {
		t.Fatalf("pick anime domain: %v", err)
	}
	if err := tt.Click(locales.PulsarCollectionKindWatchlist()); err != nil {
		t.Fatalf("pick watchlist kind: %v", err)
	}
	if err := tt.Click(locales.Save()); err != nil {
		t.Fatalf("save collection: %v", err)
	}
	pumpUntil(t, tt, "collection created", func() bool {
		return src.check(func() bool {
			if len(src.created) != 1 {
				return false
			}
			in := src.created[0]
			return in.Name == "Spring" && in.Domain == network.PulsarDomainAnime &&
				in.Kind == network.PulsarKindWatchlist && in.IsPublic != nil && *in.IsPublic
		})
	})
	pumpUntil(t, tt, "new collection listed", func() bool { return tt.HasText("Spring") })

	if err := tt.Click("Spring"); err != nil {
		t.Fatalf("open collection detail: %v", err)
	}
	pumpUntil(t, tt, "collection detail", func() bool {
		return tt.HasText(locales.PulsarAddCollectionItem()) && tt.HasText(locales.PulsarCollectionEmpty())
	})
	settleMotion(tt)
	if err := tt.Click(locales.PulsarAddCollectionItem()); err != nil {
		t.Fatalf("open add item dialog: %v", err)
	}
	pumpUntil(t, tt, "add item dialog", func() bool {
		return tt.HasText(locales.PulsarOrEnterManually()) && tt.HasText(locales.PulsarSearch())
	})
	settleMotion(tt)
	if err := tt.Click(locales.PulsarWorkTitle()); err != nil {
		t.Fatalf("focus item title: %v", err)
	}
	tt.Type("Spring Song")
	if err := tt.Click(locales.WorkStatusWatching()); err != nil {
		t.Fatalf("pick watching status: %v", err)
	}
	if err := tt.Click(locales.Save()); err != nil {
		t.Fatalf("save item: %v", err)
	}
	pumpUntil(t, tt, "item added", func() bool {
		return src.check(func() bool {
			if len(src.addedItems) != 1 || len(src.addedCollIDs) != 1 {
				return false
			}
			in := src.addedItems[0]
			return in.Title == "Spring Song" && in.Status == network.PulsarStatusWatching && src.addedCollIDs[0] == "new-1"
		})
	})
	pumpUntil(t, tt, "item listed in detail", func() bool {
		return tt.HasText("Spring Song")
	})

	settleMotion(tt)
	if err := tt.Click(locales.Edit()); err != nil {
		t.Fatalf("open item editor: %v", err)
	}
	pumpUntil(t, tt, "item editor", func() bool {
		return tt.HasText(locales.PulsarProgressChapters()) && tt.HasText(locales.PulsarNote())
	})
	settleMotion(tt)
	if err := tt.Click(locales.WorkStatusCompleted()); err != nil {
		t.Fatalf("pick completed status: %v", err)
	}
	if err := tt.Click(locales.Save()); err != nil {
		t.Fatalf("save item edit: %v", err)
	}
	pumpUntil(t, tt, "item updated", func() bool {
		return src.check(func() bool {
			if len(src.updatedItem) != 1 || len(src.updatedItemRefs) != 1 {
				return false
			}
			upd := src.updatedItem[0]
			return upd.Status != nil && *upd.Status == network.PulsarStatusCompleted &&
				strings.HasSuffix(src.updatedItemRefs[0], ":item-2")
		})
	})

	settleMotion(tt)
	if err := tt.Click(locales.PulsarRemoveItem()); err != nil {
		t.Fatalf("remove item: %v", err)
	}
	pumpUntil(t, tt, "remove confirm", func() bool {
		return tt.HasText(locales.PulsarRemoveItemConfirm())
	})
	settleMotion(tt)
	if err := tt.Click(locales.Delete()); err != nil {
		t.Fatalf("confirm remove item: %v", err)
	}
	pumpUntil(t, tt, "item removed", func() bool {
		return src.check(func() bool { return len(src.removedItems) == 1 }) &&
			tt.HasText(locales.PulsarCollectionEmpty())
	})

	if err := tt.Click(locales.Delete()); err != nil {
		t.Fatalf("delete collection: %v", err)
	}
	pumpUntil(t, tt, "delete collection confirm", func() bool {
		return tt.HasText(locales.PulsarDeleteCollectionConfirm())
	})
	settleMotion(tt)
	if err := tt.Click(locales.Delete()); err != nil {
		t.Fatalf("confirm delete collection: %v", err)
	}
	pumpUntil(t, tt, "collection deleted", func() bool {
		return src.check(func() bool {
			return len(src.deletedColl) == 1 && src.deletedColl[0] == "new-1"
		}) && tt.HasText(locales.PulsarCollectionsEmpty())
	})
}

func TestPulsarManageTrackWorkAutoCreatesShelf(t *testing.T) {
	src := newPulsarStub()
	_, tt := newPulsarManageTester(src)
	defer tt.Close()

	pumpUntil(t, tt, "work statuses empty", func() bool {
		return tt.HasText(locales.PulsarWorkStatusesEmpty())
	})
	if err := tt.Click(locales.PulsarTrackWork()); err != nil {
		t.Fatalf("open track dialog: %v", err)
	}
	pumpUntil(t, tt, "track dialog", func() bool {
		return tt.HasText(locales.PulsarAutoCreateWatchlist()) && tt.HasText(locales.PulsarWorkTitle())
	})
	settleMotion(tt)
	if err := tt.Click(locales.PulsarWorkTitle()); err != nil {
		t.Fatalf("focus work title: %v", err)
	}
	tt.Type("New Work")
	if err := tt.Click(locales.WorkStatusPlanToWatch()); err != nil {
		t.Fatalf("pick plan to watch: %v", err)
	}
	if err := tt.Click(locales.Save()); err != nil {
		t.Fatalf("save tracked work: %v", err)
	}
	pumpUntil(t, tt, "work tracked", func() bool {
		return src.check(func() bool {
			if len(src.created) != 1 || len(src.addedItems) != 1 {
				return false
			}
			in := src.addedItems[0]
			return in.Title == "New Work" && in.Status == network.PulsarStatusPlanToWatch &&
				src.created[0].Domain == network.PulsarDomainAnime &&
				src.created[0].Kind == network.PulsarKindWatchlist
		})
	})
	pumpUntil(t, tt, "tracked work listed", func() bool {
		return tt.HasText("New Work")
	})
}

func TestPulsarManageFavouriteDialogAndRemove(t *testing.T) {
	src := newPulsarStub()
	_, tt := newPulsarManageTester(src)
	defer tt.Close()

	pumpUntil(t, tt, "favourites empty", func() bool {
		return tt.HasText(locales.PulsarFavoritesEmpty())
	})
	if err := tt.Click(locales.PulsarAddFavorite()); err != nil {
		t.Fatalf("open favourite dialog: %v", err)
	}
	pumpUntil(t, tt, "favourite dialog", func() bool {
		return tt.HasText(locales.PulsarCatalogID()) && tt.HasText(locales.PulsarFavKindAlbum())
	})
	settleMotion(tt)
	if err := tt.Click(locales.PulsarFavKindAlbum()); err != nil {
		t.Fatalf("pick album kind: %v", err)
	}
	if err := tt.Click(locales.PulsarWorkTitle()); err != nil {
		t.Fatalf("focus favourite title: %v", err)
	}
	tt.Type("Album Name")
	if err := tt.Click(locales.Save()); err != nil {
		t.Fatalf("save favourite: %v", err)
	}
	pumpUntil(t, tt, "favourite added", func() bool {
		return src.check(func() bool {
			if len(src.favSet) != 1 {
				return false
			}
			in := src.favSet[0]
			return in.Title == "Album Name" && in.Kind == network.PulsarFavouriteAlbum &&
				in.Domain == network.PulsarDomainMusic
		})
	})
	pumpUntil(t, tt, "favourite listed", func() bool {
		return tt.HasText("Album Name") && tt.HasText(locales.PulsarFavKindAlbum())
	})

	if err := tt.Click(locales.PulsarRemoveFavorite()); err != nil {
		t.Fatalf("remove favourite: %v", err)
	}
	pumpUntil(t, tt, "favourite removed", func() bool {
		return src.check(func() bool {
			return len(src.favUnset) == 1 && strings.HasPrefix(src.favUnset[0], "music:")
		})
	})
	pumpUntil(t, tt, "favourites empty again", func() bool {
		return tt.HasText(locales.PulsarFavoritesEmpty())
	})
}

func TestPulsarManageBangumiSettingsAndSync(t *testing.T) {
	src := newPulsarStub()
	src.bangumi = pulsarTestBangumi()
	_, tt := newPulsarManageTester(src)
	defer tt.Close()

	pumpUntil(t, tt, "bangumi settings", func() bool {
		return tt.HasText(locales.PulsarBangumiSyncEnabled()) && tt.HasText(locales.PulsarBangumiSyncNow())
	})
	if err := tt.Click(locales.PulsarBangumiSyncEnabled()); err != nil {
		t.Fatalf("toggle background sync: %v", err)
	}
	pumpUntil(t, tt, "bangumi sync toggled off", func() bool {
		return src.check(func() bool {
			return len(src.bangumiUpdated) == 1 && src.bangumiUpdated[0].SyncEnabled != nil &&
				!*src.bangumiUpdated[0].SyncEnabled && !src.bangumi.SyncEnabled
		})
	})
	settleMotion(tt)
	if err := tt.Click(locales.PulsarBangumiConflictLocal()); err != nil {
		t.Fatalf("choose local conflict policy: %v", err)
	}
	pumpUntil(t, tt, "conflict policy updated", func() bool {
		return src.check(func() bool {
			if len(src.bangumiUpdated) != 2 {
				return false
			}
			upd := src.bangumiUpdated[1]
			return upd.ConflictPolicy != nil && *upd.ConflictPolicy == "local" && src.bangumi.ConflictPolicy == "local"
		})
	})
	settleMotion(tt)
	if err := tt.Click(locales.PulsarBangumiSyncNow()); err != nil {
		t.Fatalf("sync bangumi now: %v", err)
	}
	pumpUntil(t, tt, "bangumi synced", func() bool {
		return src.check(func() bool { return src.bangumiSynced == 1 })
	})
}

func TestPulsarManageManualScrobbleHistoryActions(t *testing.T) {
	src := newPulsarStub()
	src.addCollection(pulsarTestCollection("c1"))
	src.history = []network.PulsarScrobble{{
		ID: "old1", Domain: network.PulsarDomainMusic, Title: "Old Song", Subtitle: "Artist",
		CatalogID: "cat1", PlayedAt: testNow.Add(-time.Hour), ListenedSeconds: 120,
	}}
	src.catalog["cat1"] = network.PulsarCatalogItem{ID: "cat1", Domain: network.PulsarDomainMusic, Title: "Old Song"}

	_, tt := newPulsarManageTester(src)
	defer tt.Close()

	pumpUntil(t, tt, "manage loaded", func() bool { return tt.HasText("Winter") })
	if err := tt.Click(locales.PulsarTabActivity()); err != nil {
		t.Fatalf("open activity tab: %v", err)
	}
	pumpUntil(t, tt, "history listed", func() bool {
		return tt.HasText("Old Song") && tt.HasText(locales.PulsarHistory())
	})

	// Favourite a history record by its catalog ID.
	if err := tt.Click(locales.PulsarAddFavorite()); err != nil {
		t.Fatalf("favourite from history: %v", err)
	}
	pumpUntil(t, tt, "history favourite set", func() bool {
		return src.check(func() bool {
			return len(src.favSet) == 1 && src.favSet[0].CatalogID == "cat1" &&
				src.favSet[0].Domain == network.PulsarDomainMusic
		})
	})

	// Manual scrobble dialog records a new playback.
	settleMotion(tt)
	if err := tt.Click(locales.PulsarManualScrobble()); err != nil {
		t.Fatalf("open manual scrobble: %v", err)
	}
	pumpUntil(t, tt, "scrobble dialog", func() bool {
		return tt.HasText(locales.PulsarDurationMinutes()) && tt.HasText(locales.PulsarWorkTitle())
	})
	settleMotion(tt)
	if err := tt.Click(locales.PulsarWorkTitle()); err != nil {
		t.Fatalf("focus scrobble title: %v", err)
	}
	tt.Type("Fresh Song")
	if err := tt.Click(locales.PulsarDurationMinutes()); err != nil {
		t.Fatalf("focus scrobble minutes: %v", err)
	}
	tt.Type("3")
	if err := tt.Click(locales.Save()); err != nil {
		t.Fatalf("save scrobble: %v", err)
	}
	pumpUntil(t, tt, "scrobble submitted", func() bool {
		return src.check(func() bool {
			if len(src.scrobbles) != 1 {
				return false
			}
			in := src.scrobbles[0]
			return in.Title == "Fresh Song" && in.Domain == network.PulsarDomainMusic &&
				in.ListenedSeconds == 180 && in.DurationSeconds == 180
		})
	})
	pumpUntil(t, tt, "scrobble listed", func() bool {
		return tt.HasText("Fresh Song") && tt.HasText("Old Song")
	})

	// Tracking a work from a history row auto-picks the domain shelf.
	settleMotion(tt)
	if err := tt.Click(locales.PulsarTrackWork()); err != nil {
		t.Fatalf("track from history: %v", err)
	}
	pumpUntil(t, tt, "track dialog from history", func() bool {
		return tt.HasText(locales.PulsarAutoCreateWatchlist())
	})
	settleMotion(tt)
	if err := tt.Click(locales.WorkStatusWatching()); err != nil {
		t.Fatalf("pick watching: %v", err)
	}
	if err := tt.Click(locales.Save()); err != nil {
		t.Fatalf("save tracked work from history: %v", err)
	}
	pumpUntil(t, tt, "history work tracked", func() bool {
		return src.check(func() bool {
			if len(src.addedItems) != 1 {
				return false
			}
			in := src.addedItems[0]
			// The manual scrobble has no catalog record, so tracking it adds an
			// inline item titled after the history row.
			return in.Title == "Fresh Song" && in.CatalogID == "" && in.Status == network.PulsarStatusWatching
		})
	})

	// Deleting a history record confirms first.
	settleMotion(tt)
	if err := tt.Click(locales.Delete()); err != nil {
		t.Fatalf("delete history record: %v", err)
	}
	pumpUntil(t, tt, "delete scrobble confirm", func() bool {
		return tt.HasText(locales.PulsarScrobbleDelete()) && tt.HasText(locales.PulsarScrobbleDeleteConfirm())
	})
	settleMotion(tt)
	if err := tt.Click(locales.Delete()); err != nil {
		t.Fatalf("confirm delete scrobble: %v", err)
	}
	pumpUntil(t, tt, "scrobble deleted", func() bool {
		return src.check(func() bool { return len(src.deletedScrobble) == 1 })
	})
}

func TestPulsarManageErrorAndSignInStates(t *testing.T) {
	// No source: the page shows the sign-in empty state.
	app := NewApp(nil, network.DefaultServer)
	tt := ui.NewTesterWith(func() {
		app.pulsarManagePage(func() bool { return false })
	}, 900, 900, ui.TesterOptions{Now: testNow})
	pumpUntil(t, tt, "pulsar sign-in empty state", func() bool {
		return tt.HasText(locales.SignIn()) && tt.HasText(locales.PulsarSignInHint())
	})
	tt.Close()

	// Failed shelf load shows the error and Retry re-fetches.
	src := newPulsarStub()
	src.addCollection(pulsarTestCollection("c1"))
	src.collectionsErr = &network.APIError{Status: 500, Message: "shelves down"}
	_, tt2 := newPulsarManageTester(src)
	defer tt2.Close()
	pumpUntil(t, tt2, "shelf error state", func() bool {
		return tt2.HasText("shelves down") && tt2.HasText(locales.Retry())
	})
	src.mu.Lock()
	src.collectionsErr = nil
	src.mu.Unlock()
	if err := tt2.Click(locales.Retry()); err != nil {
		t.Fatalf("retry shelves: %v", err)
	}
	pumpUntil(t, tt2, "shelves recovered", func() bool {
		return tt2.HasText("Winter") && !tt2.HasText("shelves down")
	})
}

func TestPulsarWorkDetailPageActions(t *testing.T) {
	src := newPulsarStub()
	src.catalog["cat1"] = network.PulsarCatalogItem{
		ID: "cat1", Domain: network.PulsarDomainAnime, Provider: "anilist", Title: "Frieren",
		Subtitle: "Madhouse", Caption: "Season 1", Description: "Journey", DurationSeconds: 1440,
		ReleaseDate: "2023-09-29",
	}
	src.reviewStats = network.PulsarReviewStats{
		Average: 8.5, Count: 4, ReviewCount: 5,
		Distribution: map[int]int{8: 3, 10: 1}, StatusCounts: map[string]int{"watching": 2, "completed": 7},
		TrackerCount: 9, ScrobbleCount: 20,
	}
	src.reviews = []network.PulsarReview{{ID: "r1", AccountID: "other", CatalogID: "cat1", Rating: new(8), Body: "Nice"}}
	src.friendReviews = []network.PulsarReview{{ID: "r2", AccountID: "friend1", CatalogID: "cat1", Rating: new(10), Body: "Masterpiece"}}
	src.accounts["other"] = network.PublicAccount{ID: "other", Name: "alice", Nick: "Alice"}
	src.accounts["friend1"] = network.PublicAccount{ID: "friend1", Name: "bob", Nick: "Bob"}
	empty := network.PulsarCollection{
		ID: "c1", AccountID: "me", Domain: network.PulsarDomainAnime, Kind: network.PulsarKindWatchlist,
		Name: "Winter", IsPublic: true,
	}
	src.addCollection(empty)

	_, tt := newPulsarWorkTester(src, "cat1")
	defer tt.Close()

	pumpUntil(t, tt, "work detail loaded", func() bool {
		return tt.HasText("Frieren") &&
			tt.HasText("Madhouse") &&
			tt.HasText("Journey") &&
			tt.HasText(locales.PulsarRatingsCount()) &&
			tt.HasText("8.5") &&
			tt.HasText("Nice") &&
			tt.HasText(locales.WorkDetailFriendsReviews()) &&
			tt.HasText("Masterpiece") &&
			tt.HasText("Alice") &&
			tt.HasText("Bob")
	})

	// A review needs a rating or body before saving.
	if err := tt.Click(locales.Save()); err != nil {
		t.Fatalf("save empty review: %v", err)
	}
	pumpUntil(t, tt, "review validation", func() bool {
		return tt.HasText(locales.PulsarReviewRequired())
	})

	// Quick status tracks the work in the existing anime shelf.
	settleMotion(tt)
	if err := tt.Click(locales.WorkStatusWatching()); err != nil {
		t.Fatalf("quick status watching: %v", err)
	}
	pumpUntil(t, tt, "work tracked from quick status", func() bool {
		return src.check(func() bool {
			if len(src.addedItems) != 1 || len(src.addedCollIDs) != 1 {
				return false
			}
			in := src.addedItems[0]
			return src.addedCollIDs[0] == "c1" && in.CatalogID == "cat1" && in.Status == network.PulsarStatusWatching
		})
	})

	// Favourite toggles on and back off.
	settleMotion(tt)
	if err := tt.Click(locales.PulsarAddFavorite()); err != nil {
		t.Fatalf("favourite work: %v", err)
	}
	pumpUntil(t, tt, "work favourited", func() bool {
		return src.check(func() bool {
			return len(src.favSet) == 1 && src.favSet[0].CatalogID == "cat1" && src.favSet[0].Domain == network.PulsarDomainAnime
		})
	})
	pumpUntil(t, tt, "unfavourite button shown", func() bool {
		return tt.HasText(locales.PulsarRemoveFavorite())
	})
	settleMotion(tt)
	if err := tt.Click(locales.PulsarRemoveFavorite()); err != nil {
		t.Fatalf("unfavourite work: %v", err)
	}
	pumpUntil(t, tt, "work unfavourited", func() bool {
		return src.check(func() bool {
			return len(src.favUnset) == 1 && src.favUnset[0] == "anime:cat1"
		})
	})

	// Save a rating + review, then delete it through the confirmation.
	settleMotion(tt)
	if err := tt.Click("★ 9"); err != nil {
		t.Fatalf("pick rating 9: %v", err)
	}
	if err := tt.Click(locales.WorkDetailReviewHint()); err != nil {
		t.Fatalf("focus review body: %v", err)
	}
	tt.Type("Great show")
	if err := tt.Click(locales.Save()); err != nil {
		t.Fatalf("save review: %v", err)
	}
	pumpUntil(t, tt, "review saved", func() bool {
		return src.check(func() bool {
			if len(src.reviewsSet) != 1 {
				return false
			}
			in := src.reviewsSet[0]
			return in.CatalogID == "cat1" && in.Rating != nil && *in.Rating == 9 &&
				in.Body != nil && *in.Body == "Great show"
		})
	})
	pumpUntil(t, tt, "delete review button shown", func() bool {
		return tt.HasText(locales.WorkDetailDeleteReview())
	})
	settleMotion(tt)
	if err := tt.Click(locales.WorkDetailDeleteReview()); err != nil {
		t.Fatalf("open delete review confirm: %v", err)
	}
	settleMotion(tt)
	if err := tt.Click(locales.WorkDetailDeleteReview()); err != nil {
		t.Fatalf("confirm delete review: %v", err)
	}
	pumpUntil(t, tt, "review deleted", func() bool {
		return src.check(func() bool {
			return len(src.reviewsDeleted) == 1 && src.reviewsDeleted[0] == "rev-new" && src.myReview == nil
		})
	})
}

func TestPulsarWorkDetailTrackDialogUpdatesStatus(t *testing.T) {
	src := newPulsarStub()
	src.catalog["cat1"] = network.PulsarCatalogItem{ID: "cat1", Domain: network.PulsarDomainAnime, Title: "Frieren", Subtitle: "Madhouse"}
	src.reviewStats = network.PulsarReviewStats{Average: 9, Count: 1, ReviewCount: 1, TrackerCount: 1, ScrobbleCount: 1,
		Distribution: map[int]int{9: 1}, StatusCounts: map[string]int{"watching": 1}}
	src.addCollection(pulsarTestCollection("c1"))

	_, tt := newPulsarWorkTester(src, "cat1")
	defer tt.Close()

	pumpUntil(t, tt, "work detail tracked", func() bool {
		return tt.HasText("Frieren") && tt.HasText(locales.WorkStatusWatching()) && tt.HasText(locales.PulsarProgressChapters())
	})
	settleMotion(tt)
	if err := tt.Click(locales.Edit()); err != nil {
		t.Fatalf("open track editor: %v", err)
	}
	pumpUntil(t, tt, "track editor dialog", func() bool {
		return tt.HasText(locales.PulsarRating()) && tt.HasText(locales.PulsarNote())
	})
	settleMotion(tt)
	if err := tt.Click(locales.WorkStatusCompleted()); err != nil {
		t.Fatalf("pick completed status: %v", err)
	}
	if err := tt.Click(locales.Save()); err != nil {
		t.Fatalf("save tracked progress: %v", err)
	}
	pumpUntil(t, tt, "tracked item patched", func() bool {
		return src.check(func() bool {
			if len(src.updatedItem) != 1 || len(src.updatedItemRefs) != 1 {
				return false
			}
			upd := src.updatedItem[0]
			return src.updatedItemRefs[0] == "c1:i1" &&
				upd.Status != nil && *upd.Status == network.PulsarStatusCompleted &&
				upd.Progress != nil && *upd.Progress == 3 &&
				upd.Rating != nil && *upd.Rating == 9
		})
	})
}

func TestPulsarWorkDetailLoadErrorRetries(t *testing.T) {
	src := newPulsarStub()
	src.catalog["cat1"] = network.PulsarCatalogItem{ID: "cat1", Domain: network.PulsarDomainAnime, Title: "Frieren"}
	src.catalogErr = &network.APIError{Status: 500, Message: "work down"}
	_, tt := newPulsarWorkTester(src, "cat1")
	defer tt.Close()

	pumpUntil(t, tt, "work error state", func() bool {
		return tt.HasText(locales.FailedLoad()) && tt.HasText("work down") && tt.HasText(locales.Retry())
	})
	src.mu.Lock()
	src.catalogErr = nil
	src.mu.Unlock()
	if err := tt.Click(locales.Retry()); err != nil {
		t.Fatalf("retry work load: %v", err)
	}
	pumpUntil(t, tt, "work loaded after retry", func() bool {
		return tt.HasText("Frieren") && !tt.HasText("work down")
	})
}

func TestPulsarManageShelvesSeeAllAndOpenWork(t *testing.T) {
	src := newPulsarStub()
	items := make([]network.PulsarCollectionItem, 0, 14)
	for i := 1; i <= 14; i++ {
		id := fmt.Sprintf("cat-%d", i)
		items = append(items, network.PulsarCollectionItem{
			ID: fmt.Sprintf("item-%d", i), CollectionID: "c1", CatalogID: id,
			Status: network.PulsarStatusWatching, Rating: new(8),
			CatalogItem: &network.PulsarCatalogItem{ID: id, Domain: network.PulsarDomainAnime, Title: fmt.Sprintf("Show %d", i)},
		})
	}
	src.addCollection(network.PulsarCollection{
		ID: "c1", AccountID: "me", Domain: network.PulsarDomainAnime, Kind: network.PulsarKindWatchlist,
		Name: "Big Shelf", IsPublic: true, Items: items,
	})
	src.addCollection(network.PulsarCollection{
		ID: "c2", AccountID: "me", Domain: network.PulsarDomainMusic, Kind: network.PulsarKindPlaylist,
		Name: "Drive Mix", IsPublic: false,
	})

	app, tt := newPulsarManageTester(src)
	defer tt.Close()

	pumpUntil(t, tt, "big shelf loaded", func() bool {
		return tt.HasText("Big Shelf") && tt.HasText("Drive Mix") && tt.HasText("Show 1")
	})

	// Domain filter on Collections keeps only matching shelves.
	clickNth(t, tt, locales.PulsarDomainMusic(), 0)
	pumpUntil(t, tt, "collections filtered to music", func() bool {
		return tt.HasText("Drive Mix") && !tt.HasText("Anime · Watchlist · 14")
	})
	clickNth(t, tt, locales.PulsarAll(), 0)
	pumpUntil(t, tt, "collections reset to all", func() bool {
		return tt.HasText("Anime · Watchlist · 14")
	})

	// See all opens the full vertical collections dialog.
	if err := tt.Click(locales.PulsarSeeAll()); err != nil {
		t.Fatalf("open collections see-all dialog: %v", err)
	}
	pumpUntil(t, tt, "see-all dialog open", func() bool {
		return tt.HasText("Big Shelf") && tt.HasText("Drive Mix")
	})
	if err := tt.Click(locales.Close()); err != nil {
		t.Fatalf("close see-all dialog: %v", err)
	}
	settleMotion(tt)

	// Clicking a work on the shelf opens the editor with an Open work button.
	if err := tt.Click("Show 1"); err != nil {
		t.Fatalf("click show 1: %v", err)
	}
	pumpUntil(t, tt, "item editor shows Open work", func() bool {
		return tt.HasText(locales.PulsarOpenWork())
	})
	if err := tt.Click(locales.PulsarOpenWork()); err != nil {
		t.Fatalf("click Open work: %v", err)
	}
	if got := app.nav.Router.Path(); got != pulsarWorkPath("cat-1") {
		t.Fatalf("expected route %q, got %q", pulsarWorkPath("cat-1"), got)
	}
}

func TestPulsarWorkDetailPublicReadOnly(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/pulsar/catalog/cat1":
			_ = json.NewEncoder(w).Encode(network.PulsarCatalogItem{
				ID: "cat1", Domain: network.PulsarDomainMusic, Provider: "spotify", Title: "Public Album",
				Subtitle: "Artist", DurationSeconds: 240,
			})
		case "/pulsar/reviews/stats":
			_ = json.NewEncoder(w).Encode(network.PulsarReviewStats{Average: 9.0, Count: 2, ReviewCount: 1})
		case "/pulsar/reviews":
			w.Header().Set("X-Total", "1")
			_ = json.NewEncoder(w).Encode([]network.PulsarReview{
				{ID: "r1", AccountID: "a1", CatalogID: "cat1", Rating: new(9), Body: "Lovely"},
			})
		case "/stargate/accounts/id/a1":
			_ = json.NewEncoder(w).Encode(network.PublicAccount{ID: "a1", Name: "listener", Nick: "Listener"})
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	client := network.NewClient(srv.URL)
	app := NewApp(client, srv.URL)
	app.session.Token = ""
	tt := ui.NewTesterWith(func() {
		app.pulsarWorkDetailPage("cat1", func() bool { return false })
	}, 1000, 1400, ui.TesterOptions{Now: testNow})
	defer tt.Close()

	pumpUntil(t, tt, "public work detail loaded", func() bool {
		return tt.HasText("Public Album") &&
			tt.HasText("Lovely") &&
			tt.HasText("Listener") &&
			tt.HasText("9.0")
	})
	if tt.HasText(locales.WorkDetailReviewHint()) {
		t.Fatalf("unauthenticated visitor should not see the review composer")
	}
}

func TestExploreWorkCardOpensWorkDetail(t *testing.T) {
	at := testNow.Add(-5 * time.Minute)
	ev := makeEvent(t, "ev1", "service.event", at, map[string]any{
		"source":     "pulsar",
		"event_type": "work.reviewed",
		"account_id": "acc-1",
		"payload": map[string]any{
			"catalog_id":  "cat-ghost",
			"work_title":  "Ghostrunner",
			"work_domain": "gaming",
			"rating":      9,
		},
	})
	src := &fakeSource{}
	src.setTimeline(func(q network.TimelineQuery) (network.TimelinePage, error) {
		return network.TimelinePage{Items: []network.TimelineEvent{ev}}, nil
	})
	app, tt := newTestApp(src, 1280, 900)
	defer tt.Close()

	pumpUntil(t, tt, "work event card visible", func() bool {
		return tt.HasText("Ghostrunner")
	})
	if err := tt.Click("Ghostrunner"); err != nil {
		t.Fatalf("click work event card: %v", err)
	}
	if got := app.nav.Router.Path(); got != pulsarWorkPath("cat-ghost") {
		t.Fatalf("expected route %q, got %q", pulsarWorkPath("cat-ghost"), got)
	}
}
