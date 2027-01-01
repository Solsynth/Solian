package app

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"solian/internal/network"
	"solian/locales"

	"src.solsynth.dev/islandui/iuf/ui"
)

// creatorTestRouteView renders the creator page for the app's current router
// path so creator tests exercise the pages without depending on routes.go.
func creatorTestRouteView(app *App, wide func() bool) {
	path := app.nav.router.Path()
	parts := strings.Split(strings.Trim(path, "/"), "/")
	switch {
	case len(parts) == 3 && parts[0] == "creators" && parts[2] == "domains":
		app.publisherDomainsPage(parts[1], wide)
	case len(parts) == 3 && parts[0] == "creators" && parts[2] == "tags":
		app.publisherTagsPage(parts[1], wide)
	case len(parts) == 2 && parts[0] == "publisher-form":
		app.publisherFormPage(parts[1], wide)
	case len(parts) == 1 && parts[0] == "publisher-form":
		app.publisherFormPage("", wide)
	case len(parts) >= 2 && parts[0] == "creators":
		app.creatorHubPage(parts[1], wide)
	default:
		app.creatorHubPage("", wide)
	}
}

// newCreatorTestApp renders creator pages for the current router path so the
// creator tests exercise the pages without depending on routes.go.
func newCreatorTestApp(src Source) (*App, *ui.Tester) {
	app := NewApp(src, network.DefaultServer)
	tt := ui.NewTesterWith(func() {
		ui.Dynamic(func() {
			creatorTestRouteView(app, func() bool { return true })
		})
	}, 1280, 900, ui.TesterOptions{Now: testNow})
	return app, tt
}

type creatorDomainAdd struct {
	publisher string
	domain    string
}

type creatorTagCreate struct {
	publisher   string
	slug        string
	name        string
	description string
}

type creatorTagUpdate struct {
	publisher   string
	slug        string
	name        string
	description string
}

type creatorTagRelease struct {
	publisher string
	slug      string
}

type creatorStubSource struct {
	*fakeSource
	mu sync.Mutex

	managed     []network.Publisher
	listErr     error
	getCalls    map[string]int
	created     []network.PublisherInput
	updated     map[string]network.PublisherInput
	deleted     []string
	domains     map[string][]network.PublisherDomain
	added       []creatorDomainAdd
	deletedIDs  []string
	rechecked   []string
	quota       network.PublisherTagQuota
	createdTags []creatorTagCreate
	updatedTags []creatorTagUpdate
	released    []creatorTagRelease

	pubQuota     network.PublisherQuota
	pubStats     network.PublisherStats
	contentStats network.PublisherContentStats
	rating       *network.PublisherRatingOverview
	features     map[string]bool
	members      []network.PublisherMember
	subscribers  []network.PublisherSubscriber
	invites      []network.PublisherInvite
	accepted     []string
	declined     []string
	fedi         network.FediverseStatus
	fediUpdates  []network.PublisherFediverseSettings
}

func newCreatorStub() *creatorStubSource {
	return &creatorStubSource{
		fakeSource: &fakeSource{},
		getCalls:   map[string]int{},
		updated:    map[string]network.PublisherInput{},
		domains:    map[string][]network.PublisherDomain{},
	}
}

func (s *creatorStubSource) ListManagedPublishers(ctx context.Context) ([]network.Publisher, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.listErr != nil {
		return nil, s.listErr
	}
	return append([]network.Publisher(nil), s.managed...), nil
}

func (s *creatorStubSource) GetPublisher(ctx context.Context, name string) (network.Publisher, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.getCalls[name]++
	for _, pub := range s.managed {
		if strings.EqualFold(pub.Name, name) {
			return pub, nil
		}
	}
	return network.Publisher{Name: name, Nick: name}, nil
}

func (s *creatorStubSource) CreatePublisher(ctx context.Context, in network.PublisherInput) (network.Publisher, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.created = append(s.created, in)
	pub := network.Publisher{ID: "p-new", Name: in.Name, Nick: in.Nick, Bio: in.Bio}
	s.managed = append(s.managed, pub)
	return pub, nil
}

func (s *creatorStubSource) UpdatePublisher(ctx context.Context, name string, in network.PublisherInput) (network.Publisher, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.updated[name] = in
	for i := range s.managed {
		if strings.EqualFold(s.managed[i].Name, name) {
			s.managed[i].Nick = in.Nick
			s.managed[i].Bio = in.Bio
			return s.managed[i], nil
		}
	}
	pub := network.Publisher{ID: "p-" + name, Name: name, Nick: in.Nick, Bio: in.Bio}
	s.managed = append(s.managed, pub)
	return pub, nil
}

func (s *creatorStubSource) DeletePublisher(ctx context.Context, name string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.deleted = append(s.deleted, name)
	next := s.managed[:0]
	for _, pub := range s.managed {
		if !strings.EqualFold(pub.Name, name) {
			next = append(next, pub)
		}
	}
	s.managed = next
	return nil
}

func (s *creatorStubSource) ListPublisherDomains(ctx context.Context, name string) ([]network.PublisherDomain, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]network.PublisherDomain(nil), s.domains[name]...), nil
}

func (s *creatorStubSource) AddPublisherDomain(ctx context.Context, name, domain string) (network.PublisherDomain, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.added = append(s.added, creatorDomainAdd{publisher: name, domain: domain})
	record := network.PublisherDomain{
		ID:          fmt.Sprintf("d-new-%d", len(s.added)),
		PublisherID: "p-" + name,
		Domain:      strings.ToLower(strings.TrimSpace(domain)),
		Status:      network.PublisherDomainPending,
	}
	s.domains[name] = append(s.domains[name], record)
	return record, nil
}

func (s *creatorStubSource) DeletePublisherDomain(ctx context.Context, name, domainID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.deletedIDs = append(s.deletedIDs, domainID)
	list := s.domains[name]
	next := make([]network.PublisherDomain, 0, len(list))
	for _, d := range list {
		if d.ID != domainID {
			next = append(next, d)
		}
	}
	s.domains[name] = next
	return nil
}

func (s *creatorStubSource) RecheckPublisherDomain(ctx context.Context, name, domainID string) (network.PublisherDomain, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.rechecked = append(s.rechecked, domainID)
	list := s.domains[name]
	verifiedAt := testNow
	for i := range list {
		if list[i].ID == domainID {
			list[i].Status = network.PublisherDomainVerified
			list[i].VerifiedAt = &verifiedAt
			list[i].LastCheckedAt = &verifiedAt
			return list[i], nil
		}
	}
	return network.PublisherDomain{}, errors.New("domain not found")
}

func (s *creatorStubSource) ListPublisherTags(ctx context.Context, name string) (network.PublisherTagQuota, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	q := s.quota
	q.Records = append([]network.PublisherTagRecord(nil), s.quota.Records...)
	return q, nil
}

func (s *creatorStubSource) CreatePublisherTag(ctx context.Context, name, slug, displayName, description string) (network.PublisherTag, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.createdTags = append(s.createdTags, creatorTagCreate{
		publisher: name, slug: slug, name: displayName, description: description,
	})
	rec := network.PublisherTagRecord{ID: "t-" + slug, Slug: slug}
	if displayName != "" {
		rec.Name = new(displayName)
	}
	if description != "" {
		rec.Description = new(description)
	}
	s.quota.Records = append([]network.PublisherTagRecord{rec}, s.quota.Records...)
	tag := network.PublisherTag{ID: rec.ID, Slug: slug, Name: rec.Name, Description: rec.Description}
	return tag, nil
}

func (s *creatorStubSource) UpdatePublisherTag(ctx context.Context, name, slug, displayName, description string) (network.PublisherTag, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.updatedTags = append(s.updatedTags, creatorTagUpdate{
		publisher: name, slug: slug, name: displayName, description: description,
	})
	for i := range s.quota.Records {
		if s.quota.Records[i].Slug == slug {
			if displayName != "" {
				s.quota.Records[i].Name = new(displayName)
			}
			s.quota.Records[i].Description = new(description)
			rec := s.quota.Records[i]
			return network.PublisherTag{ID: rec.ID, Slug: rec.Slug, Name: rec.Name, Description: rec.Description}, nil
		}
	}
	return network.PublisherTag{Slug: slug}, nil
}

func (s *creatorStubSource) ReleasePublisherTag(ctx context.Context, name, slug string) (network.PublisherTag, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.released = append(s.released, creatorTagRelease{publisher: name, slug: slug})
	next := make([]network.PublisherTagRecord, 0, len(s.quota.Records))
	for _, rec := range s.quota.Records {
		if rec.Slug == slug {
			if rec.IsProtected && s.quota.Used > 0 {
				s.quota.Used--
				s.quota.Remaining++
			}
			continue
		}
		next = append(next, rec)
	}
	s.quota.Records = next
	return network.PublisherTag{Slug: slug}, nil
}

func (s *creatorStubSource) GetPublisherQuota(ctx context.Context) (network.PublisherQuota, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.pubQuota, nil
}

func (s *creatorStubSource) ListPublisherInvites(ctx context.Context) ([]network.PublisherInvite, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]network.PublisherInvite(nil), s.invites...), nil
}

func (s *creatorStubSource) AcceptPublisherInvite(ctx context.Context, name string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.accepted = append(s.accepted, name)
	next := s.invites[:0]
	for _, inv := range s.invites {
		if inv.Publisher != nil && strings.EqualFold(inv.Publisher.Name, name) {
			continue
		}
		next = append(next, inv)
	}
	s.invites = next
	return nil
}

func (s *creatorStubSource) DeclinePublisherInvite(ctx context.Context, name string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.declined = append(s.declined, name)
	next := s.invites[:0]
	for _, inv := range s.invites {
		if inv.Publisher != nil && strings.EqualFold(inv.Publisher.Name, name) {
			continue
		}
		next = append(next, inv)
	}
	s.invites = next
	return nil
}

func (s *creatorStubSource) GetPublisherStats(ctx context.Context, name string) (network.PublisherStats, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.pubStats, nil
}

func (s *creatorStubSource) GetPublisherContentStats(ctx context.Context, name string) (network.PublisherContentStats, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.contentStats, nil
}

func (s *creatorStubSource) GetPublisherRatingOverview(ctx context.Context, name string) (*network.PublisherRatingOverview, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.rating == nil {
		return nil, nil
	}
	copied := *s.rating
	return &copied, nil
}

func (s *creatorStubSource) GetPublisherFeatures(ctx context.Context, name string) (map[string]bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := map[string]bool{}
	for k, v := range s.features {
		out[k] = v
	}
	return out, nil
}

func (s *creatorStubSource) EnablePublisherFeature(ctx context.Context, name, flag string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.features == nil {
		s.features = map[string]bool{}
	}
	s.features[flag] = true
	return nil
}

func (s *creatorStubSource) DisablePublisherFeature(ctx context.Context, name, flag string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.features == nil {
		s.features = map[string]bool{}
	}
	s.features[flag] = false
	return nil
}

func (s *creatorStubSource) ListPublisherMembers(ctx context.Context, name string, offset, take int) ([]network.PublisherMember, int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]network.PublisherMember(nil), s.members...), len(s.members), nil
}

func (s *creatorStubSource) ListPublisherSubscribers(ctx context.Context, name string, offset, take int) ([]network.PublisherSubscriber, int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]network.PublisherSubscriber(nil), s.subscribers...), len(s.subscribers), nil
}

func (s *creatorStubSource) RemovePublisherSubscriber(ctx context.Context, name, accountID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	next := s.subscribers[:0]
	for _, row := range s.subscribers {
		if row.Subscription.AccountID != nil && *row.Subscription.AccountID == accountID {
			continue
		}
		next = append(next, row)
	}
	s.subscribers = next
	return nil
}

func (s *creatorStubSource) GetPublisherFediverseStatus(ctx context.Context, name string) (network.FediverseStatus, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.fedi, nil
}

func (s *creatorStubSource) UpdatePublisherFediverseSettings(ctx context.Context, name string, in network.PublisherFediverseSettings) (network.FediverseStatus, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.fediUpdates = append(s.fediUpdates, in)
	if s.fedi.Actor != nil && s.fedi.Actor.Actor != nil {
		if in.IsLocked != nil {
			s.fedi.Actor.Actor.IsLocked = *in.IsLocked
		}
		if in.IsDiscoverable != nil {
			s.fedi.Actor.Actor.IsDiscoverable = *in.IsDiscoverable
		}
	}
	return s.fedi, nil
}

func TestCreatorHubPublisherListCreateUpdateDelete(t *testing.T) {
	src := newCreatorStub()
	src.managed = []network.Publisher{{ID: "p1", Name: "acme", Nick: "Acme", Bio: "Studio"}}
	app, tt := newCreatorTestApp(src)
	defer tt.Close()

	app.replaceRoute(pathCreators)
	tt.Frame()
	pumpUntil(t, tt, "creator hub list", func() bool {
		return tt.HasText("Acme") && tt.HasText(locales.SelectPublisher()) && tt.HasText(locales.CreatePublisher())
	})

	// Create publisher from the hub.
	if err := tt.Click(locales.CreatePublisher()); err != nil {
		t.Fatalf("open publisher form: %v", err)
	}
	pumpUntil(t, tt, "create publisher form", func() bool {
		return app.nav.router.Path() == pathPublisherForm && tt.HasText(locales.CreatePublisherTitle()) &&
			tt.HasText(locales.Username()) && tt.HasText(locales.Nickname()) && tt.HasText(locales.Bio())
	})
	if err := tt.Focus(locales.Username()); err != nil {
		t.Fatalf("focus username: %v", err)
	}
	tt.Type("newpub")
	if err := tt.Focus(locales.Nickname()); err != nil {
		t.Fatalf("focus nickname: %v", err)
	}
	tt.Type("New Pub")
	if err := tt.Focus(locales.Bio()); err != nil {
		t.Fatalf("focus bio: %v", err)
	}
	tt.Type("About the creator")
	tt.Frame()
	if err := tt.Click(locales.Save()); err != nil {
		t.Fatalf("save publisher: %v", err)
	}
	pumpUntil(t, tt, "publisher created", func() bool {
		src.mu.Lock()
		defer src.mu.Unlock()
		return len(src.created) == 1 && app.nav.router.Path() == pathCreators &&
			tt.HasText("New Pub") && tt.HasText(locales.PublisherCreated())
	})
	src.mu.Lock()
	created := src.created[0]
	src.mu.Unlock()
	if created.Name != "newpub" || created.Nick != "New Pub" || created.Bio != "About the creator" {
		t.Fatalf("created publisher input = %+v", created)
	}

	// Select Acme: the wide shell pushes the selected publisher's hub.
	if err := tt.Click("Acme"); err != nil {
		t.Fatalf("select publisher: %v", err)
	}
	pumpUntil(t, tt, "publisher overview", func() bool {
		src.mu.Lock()
		defer src.mu.Unlock()
		return app.nav.router.Path() == creatorHubPath("acme") && src.getCalls["acme"] == 1 &&
			tt.HasText(locales.EditPublisher()) && tt.HasText(locales.VerifiedDomains()) &&
			tt.HasText(locales.PublisherTags()) && tt.HasText(locales.DeletePublisher())
	})
	// The selected publisher's sidebar keeps the shell split with an empty
	// right card; no nested page is open yet.
	settleMotion(tt)
	row, ok := tt.Find(locales.EditPublisher())
	if !ok || row.X+row.W > 640 {
		t.Fatalf("selected publisher sidebar is not the left shell pane: row=%+v ok=%v", row, ok)
	}
	tt.Scroll(ui.Point{X: 300, Y: 500}, 0, 1400)
	tt.Frame()
	if err := tt.Click(locales.EditPublisher()); err != nil {
		t.Fatalf("open edit form: %v", err)
	}
	pumpUntil(t, tt, "edit publisher form", func() bool {
		src.mu.Lock()
		defer src.mu.Unlock()
		return app.nav.router.Path() == publisherFormPath("acme") &&
			src.getCalls["acme"] >= 2 && tt.HasText(locales.Username()) && tt.HasText(locales.Bio())
	})
	if err := tt.Focus(locales.Nickname()); err != nil {
		t.Fatalf("focus nickname for edit: %v", err)
	}
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("Acme Updated")
	tt.Frame()
	if err := tt.Click(locales.Save()); err != nil {
		t.Fatalf("save edited publisher: %v", err)
	}
	pumpUntil(t, tt, "publisher updated", func() bool {
		src.mu.Lock()
		defer src.mu.Unlock()
		return src.updated["acme"].Nick == "Acme Updated" && app.nav.router.Path() == creatorHubPath("acme") &&
			tt.HasText("Acme Updated")
	})
	src.mu.Lock()
	updated := src.updated["acme"]
	src.mu.Unlock()
	if updated.Nick != "Acme Updated" || updated.Bio != "Studio" {
		t.Fatalf("updated publisher input = %+v", updated)
	}

	// Delete Acme from the selected sidebar and return to the root hub.
	tt.Scroll(ui.Point{X: 300, Y: 500}, 0, 1400)
	tt.Frame()
	if err := tt.Click(locales.DeletePublisher()); err != nil {
		t.Fatalf("open delete confirm: %v", err)
	}
	pumpUntil(t, tt, "delete publisher confirm", func() bool {
		return tt.HasText(locales.PublisherDeleteConfirm("acme"))
	})
	if err := tt.Click(locales.Delete()); err != nil {
		t.Fatalf("confirm delete publisher: %v", err)
	}
	pumpUntil(t, tt, "publisher deleted", func() bool {
		src.mu.Lock()
		defer src.mu.Unlock()
		return len(src.deleted) == 1 && src.deleted[0] == "acme" &&
			app.nav.router.Path() == pathCreators &&
			!tt.HasText("Acme Updated") && tt.HasText("New Pub") &&
			tt.HasText(locales.SelectPublisher())
	})
}

func TestCreatorHubRailTabEntry(t *testing.T) {
	src := newCreatorStub()
	src.managed = []network.Publisher{{ID: "p1", Name: "acme", Nick: "Acme"}}
	app, tt := newTestApp(src, 1280, 900)
	defer tt.Close()

	app.replaceRoute(pathWallet)
	tt.Frame()
	if err := tt.Click(locales.CreatorHubTitle()); err != nil {
		t.Fatalf("open creator hub tab: %v", err)
	}
	pumpUntil(t, tt, "creator hub from rail", func() bool {
		return app.nav.router.Path() == pathCreators && tt.HasText("Acme") &&
			tt.HasText(locales.SelectPublisher()) && tt.HasText(locales.CreatePublisher())
	})
	if app.nav.router.CanGoBack() {
		t.Fatal("creator hub rail tab left history behind, want a fresh root")
	}
	if tt.HasText(locales.Back()) {
		t.Error("expected Back button hidden on non-popable top-level Creator Hub page")
	}
}

func TestCreatorHubWideShellNestedPages(t *testing.T) {
	first := testNow.Add(-700 * time.Hour)
	last := testNow.Add(-2 * time.Hour)
	src := newCreatorStub()
	src.managed = []network.Publisher{{ID: "p1", Name: "acme", Nick: "Acme"}}
	src.pubQuota = network.PublisherQuota{Total: 9, Used: 5, Remaining: 4, Level: 12, PerkLevel: 2}
	src.pubStats = network.PublisherStats{PostsCreated: 795, SubscribersCount: 127}
	src.contentStats = network.PublisherContentStats{
		PostsCount: 795, WordsCount: 12000, AttachmentsCount: 45,
		DaysPostedCount: 127, LongestStreakDays: 31,
		FirstPostedAt: &first, LastPostedAt: &last,
	}
	src.rating = &network.PublisherRatingOverview{
		Rating: 1755, Rank: 1, TotalPublishers: 800, Percentile: 99.9, Grade: "S++",
	}
	app, tt := newTestApp(src, 1280, 900)
	defer tt.Close()

	app.replaceRoute(pathCreators)
	tt.Frame()
	pumpUntil(t, tt, "creator hub root shell", func() bool {
		return app.nav.router.Path() == pathCreators && tt.HasText("Acme") &&
			tt.HasText(locales.PublisherQuotaSlotUsed()) &&
			tt.HasText(locales.PublisherCollabInvitation()) &&
			tt.HasText(locales.CreatePublisher())
	})
	settleMotion(tt)
	// The root hub sits in the left shell pane and the right card is empty:
	// no "select publisher" placeholder fills the nested router pane.
	row, ok := tt.Find("Acme")
	if !ok || row.X+row.W > 640 {
		t.Fatalf("root publisher row is not in the left pane: %+v ok=%v", row, ok)
	}
	if tt.HasText(locales.CreatorHubSelectPublisherHint()) {
		t.Fatal("wide creator hub root rendered a nested placeholder panel")
	}

	// Selecting a publisher shows its overview sidebar and keeps the split.
	if err := tt.Click("Acme"); err != nil {
		t.Fatalf("select publisher: %v", err)
	}
	pumpUntil(t, tt, "selected publisher sidebar", func() bool {
		return app.nav.router.Path() == creatorHubPath("acme") &&
			tt.HasText(locales.RatingTooltip("1755.0")) &&
			tt.HasText("S++") &&
			tt.HasText(locales.PublisherContentStatsFirstPosted()) &&
			tt.HasText(locales.PublisherContentStatsLastPosted())
	})
	settleMotion(tt)
	if sideRow, ok := tt.Find(locales.EditPublisher()); !ok || sideRow.X+sideRow.W > 640 {
		t.Fatalf("selected publisher sidebar row is not left: %+v ok=%v", sideRow, ok)
	}

	// Nested creator routes render in the right pane beside the same sidebar.
	app.pushRoute(publisherPostsPath("acme"))
	pumpUntil(t, tt, "publisher posts in shell", func() bool {
		return app.nav.router.Path() == publisherPostsPath("acme") &&
			tt.HasText(locales.PublisherPostsEmpty())
	})
	settleMotion(tt)
	if sideRow, ok := tt.Find(locales.EditPublisher()); !ok || sideRow.X+sideRow.W > 640 {
		t.Fatalf("nested creator page lost the sidebar: %+v ok=%v", sideRow, ok)
	}
	if body, ok := tt.Find(locales.PublisherPostsEmpty()); !ok || body.X < 600 {
		t.Fatalf("nested posts page is not in the right pane: %+v ok=%v", body, ok)
	}
	if err := tt.Click(locales.Back()); err != nil {
		t.Fatalf("back to selected hub: %v", err)
	}
	pumpUntil(t, tt, "back to selected hub", func() bool {
		return app.nav.router.Path() == creatorHubPath("acme") && !tt.HasText(locales.PublisherPostsEmpty()) &&
			tt.HasText(locales.EditPublisher())
	})
}

func TestCreatorHubRootSelectorAndInvitesDialog(t *testing.T) {
	src := newCreatorStub()
	src.managed = []network.Publisher{{ID: "p1", Name: "acme", Nick: "Acme"}}
	src.pubQuota = network.PublisherQuota{Total: 9, Used: 5, Remaining: 4}
	src.invites = []network.PublisherInvite{{
		PublisherID: "p2", AccountID: "a1", Role: network.PublisherRoleEditor,
		Publisher: &network.Publisher{ID: "p2", Name: "petal", Nick: "Petal"},
	}}
	app, tt := newTestApp(src, 1280, 900)
	defer tt.Close()

	app.replaceRoute(pathCreators)
	tt.Frame()
	pumpUntil(t, tt, "root hub with invite", func() bool {
		return tt.HasText("Acme") && tt.HasText(locales.PublisherCollabInvitationCount(1)) &&
			tt.HasText(locales.PublisherQuotaSlotUsed())
	})

	// Header pill opens the publisher picker.
	if err := tt.Click(locales.SelectPublisher()); err != nil {
		t.Fatalf("open publisher selector: %v", err)
	}
	pumpUntil(t, tt, "publisher selector dialog", func() bool {
		return tt.HasText(locales.ClearSelection()) && tt.HasText("Petal") == false
	})
	if err := tt.Click("Acme"); err != nil {
		t.Fatalf("pick publisher from dialog: %v", err)
	}
	pumpUntil(t, tt, "selected via selector", func() bool {
		return app.nav.router.Path() == creatorHubPath("acme") && tt.HasText("Acme") &&
			tt.HasText(locales.EditPublisher())
	})
	// Switching back to the root through the selector closes the nested page.
	if err := tt.Click("Acme"); err != nil {
		t.Fatalf("open selector from selected hub: %v", err)
	}
	pumpUntil(t, tt, "selector dialog from selected hub", func() bool {
		return tt.HasText(locales.ClearSelection())
	})
	if err := tt.Click(locales.ClearSelection()); err != nil {
		t.Fatalf("clear selection: %v", err)
	}
	pumpUntil(t, tt, "cleared selection", func() bool {
		return app.nav.router.Path() == pathCreators && tt.HasText(locales.CreatePublisher())
	})

	// The invitations row opens the invites dialog; approving accepts it.
	if err := tt.Click(locales.PublisherCollabInvitation()); err != nil {
		t.Fatalf("open invites: %v", err)
	}
	pumpUntil(t, tt, "invites dialog", func() bool {
		return tt.HasText("Petal") && tt.HasText(locales.Approve()) && tt.HasText(locales.Decline())
	})
	if err := tt.Click(locales.Approve()); err != nil {
		t.Fatalf("approve invite: %v", err)
	}
	pumpUntil(t, tt, "invite accepted", func() bool {
		src.mu.Lock()
		defer src.mu.Unlock()
		return len(src.accepted) == 1 && src.accepted[0] == "petal" && tt.HasText(locales.InvitesEmpty())
	})
}

func TestCreatorNestedPushKeepsShellStill(t *testing.T) {
	src := newCreatorStub()
	src.managed = []network.Publisher{{ID: "p1", Name: "acme", Nick: "Acme"}}
	app, tt := newTestApp(src, 1280, 900)
	defer tt.Close()

	app.replaceRoute(creatorHubPath("acme"))
	pumpUntil(t, tt, "selected publisher sidebar", func() bool {
		return app.nav.router.Path() == creatorHubPath("acme") && tt.HasText(locales.EditPublisher())
	})
	settleMotion(tt)
	before, ok := tt.Find(locales.EditPublisher())
	if !ok {
		t.Fatalf("sidebar row missing; texts=%q", tt.Texts())
	}
	app.pushRoute(publisherPostsPath("acme"))
	tt.Advance(120 * time.Millisecond)
	if !app.nav.router.Transitioning() {
		t.Fatal("nested creator push did not transition")
	}
	mid, ok := tt.Find(locales.EditPublisher())
	if !ok || mid != before {
		t.Fatalf("creator shell moved while nested page pushed: before=%+v mid=%+v ok=%v", before, mid, ok)
	}
	tt.Advance(time.Second)
	after, ok := tt.Find(locales.EditPublisher())
	if !ok || after != before {
		t.Fatalf("creator shell moved after nested push: before=%+v after=%+v ok=%v", before, after, ok)
	}
}

func TestCreatorHubNarrowShellHidesSidebarOnNestedPage(t *testing.T) {
	src := newCreatorStub()
	src.managed = []network.Publisher{{ID: "p1", Name: "acme", Nick: "Acme"}}
	app, tt := newTestApp(src, 430, 900)
	defer tt.Close()

	app.replaceRoute(pathCreators)
	tt.Frame()
	pumpUntil(t, tt, "narrow hub", func() bool {
		return app.nav.router.Path() == pathCreators && tt.HasText("Acme") &&
			tt.HasText(locales.CreatePublisher())
	})
	if err := tt.Click("Acme"); err != nil {
		t.Fatalf("select publisher narrow: %v", err)
	}
	pumpUntil(t, tt, "narrow selected hub", func() bool {
		return app.nav.router.Path() == creatorHubPath("acme") && tt.HasText(locales.Back())
	})
	app.pushRoute(publisherPostsPath("acme"))
	pumpUntil(t, tt, "narrow nested page", func() bool {
		return app.nav.router.Path() == publisherPostsPath("acme") &&
			tt.HasText(locales.PublisherPostsEmpty())
	})
	settleMotion(tt)
	if tt.HasText(locales.EditPublisher()) {
		t.Fatal("narrow nested creator page still rendered the hub sidebar")
	}
	if err := tt.Click(locales.Back()); err != nil {
		t.Fatalf("back from narrow nested page: %v", err)
	}
	pumpUntil(t, tt, "narrow back to selected hub", func() bool {
		return app.nav.router.Path() == creatorHubPath("acme") && tt.HasText(locales.EditPublisher())
	})
}

func TestCreatorHubEmptyErrorAndRetry(t *testing.T) {
	src := newCreatorStub()
	src.listErr = errors.New("hub offline")
	app, tt := newCreatorTestApp(src)
	defer tt.Close()

	app.replaceRoute(pathCreators)
	tt.Frame()
	pumpUntil(t, tt, "hub load error", func() bool {
		return tt.HasText(locales.PublisherLoadFailed()) && tt.HasText("hub offline")
	})
	src.mu.Lock()
	src.listErr = nil
	src.mu.Unlock()
	if err := tt.Click(locales.Retry()); err != nil {
		t.Fatalf("retry hub: %v", err)
	}
	pumpUntil(t, tt, "hub empty", func() bool {
		return tt.HasText(locales.CreatorHubUnselectedHint()) &&
			tt.HasText(locales.CreatePublisher())
	})
}

func TestCreatorDomainsPageAddRecheckCopyDelete(t *testing.T) {
	verified := testNow.Add(-time.Hour)
	src := newCreatorStub()
	src.managed = []network.Publisher{{ID: "p1", Name: "acme", Nick: "Acme"}}
	src.domains["acme"] = []network.PublisherDomain{{
		ID: "d1", PublisherID: "p1", Domain: "blog.example.com",
		Status: network.PublisherDomainVerified, VerifiedAt: &verified, LastCheckedAt: &verified,
	}}
	app, tt := newCreatorTestApp(src)
	defer tt.Close()

	app.replaceRoute(publisherDomainsPath("acme"))
	tt.Frame()
	pumpUntil(t, tt, "domains loaded", func() bool {
		return tt.HasText("blog.example.com") && tt.HasText(locales.VerifiedDomains()) &&
			tt.HasText(locales.DomainStatusVerified()) && tt.HasText(locales.DomainVerificationTitle())
	})
	if !tt.HasText(locales.DomainVerificationHint("acme")) {
		t.Fatalf("missing verification hint; texts = %q", tt.Texts())
	}

	// Copy the verification record.
	if err := tt.Click(locales.CopyDomainRecord("blog.example.com")); err != nil {
		t.Fatalf("copy verification record: %v", err)
	}
	pumpUntil(t, tt, "verification record copied", func() bool {
		clip := tt.Clipboard()
		return strings.Contains(clip, "publisher=acme") && strings.Contains(clip, "domain=blog.example.com") &&
			strings.Contains(clip, "status=1")
	})

	// Recheck the domain.
	if err := tt.Click(locales.RecheckDomainNamed("blog.example.com")); err != nil {
		t.Fatalf("recheck domain: %v", err)
	}
	pumpUntil(t, tt, "domain rechecked", func() bool {
		src.mu.Lock()
		defer src.mu.Unlock()
		return len(src.rechecked) == 1 && src.rechecked[0] == "d1" &&
			tt.HasText(locales.DomainRechecked())
	})

	// Add a domain.
	if err := tt.Click(locales.AddDomain()); err != nil {
		t.Fatalf("open add domain dialog: %v", err)
	}
	pumpUntil(t, tt, "add domain dialog", func() bool {
		return tt.HasText(locales.DomainFieldLabel())
	})
	if err := tt.Focus(locales.DomainFieldLabel()); err != nil {
		t.Fatalf("focus domain field: %v", err)
	}
	tt.Type("news.example.com")
	tt.Frame()
	if err := tt.Click(locales.Confirm()); err != nil {
		t.Fatalf("confirm add domain: %v", err)
	}
	pumpUntil(t, tt, "domain added", func() bool {
		src.mu.Lock()
		defer src.mu.Unlock()
		return len(src.added) == 1 && src.added[0].publisher == "acme" &&
			src.added[0].domain == "news.example.com" && tt.HasText("news.example.com") &&
			tt.HasText(locales.DomainAdded())
	})

	// Remove the original domain.
	if err := tt.Click(locales.RemoveDomainNamed("blog.example.com")); err != nil {
		t.Fatalf("open remove domain confirm: %v", err)
	}
	pumpUntil(t, tt, "remove domain confirm", func() bool {
		return tt.HasText(locales.DomainRemoveConfirm("blog.example.com"))
	})
	if err := tt.Click(locales.Delete()); err != nil {
		t.Fatalf("confirm remove domain: %v", err)
	}
	pumpUntil(t, tt, "domain removed", func() bool {
		src.mu.Lock()
		defer src.mu.Unlock()
		return len(src.deletedIDs) == 1 && src.deletedIDs[0] == "d1" &&
			!tt.HasText("blog.example.com") && tt.HasText("news.example.com")
	})
}

func TestPublisherTagsPageCreateEditRelease(t *testing.T) {
	src := newCreatorStub()
	src.managed = []network.Publisher{{ID: "p1", Name: "acme", Nick: "Acme"}}
	src.quota = network.PublisherTagQuota{
		Total: 5, Used: 1, Remaining: 4, PerkLevel: 1,
		Records: []network.PublisherTagRecord{{
			ID: "t1", Slug: "golang", Name: new("Go"),
			Description: new("Go language"), IsProtected: true,
		}},
	}
	app, tt := newCreatorTestApp(src)
	defer tt.Close()

	app.replaceRoute(publisherTagsPath("acme"))
	tt.Frame()
	pumpUntil(t, tt, "tags loaded", func() bool {
		return tt.HasText("Go") && tt.HasText("#golang") && tt.HasText(locales.ProtectedTagQuota()) &&
			tt.HasText("1/5") && tt.HasText(locales.PublisherTags()) &&
			tt.HasText(locales.PublisherTagProtected()) && tt.HasText(locales.CreatePublisherTag())
	})

	// Create a tag.
	if err := tt.Click(locales.CreatePublisherTag()); err != nil {
		t.Fatalf("open create tag dialog: %v", err)
	}
	pumpUntil(t, tt, "create tag dialog", func() bool {
		return tt.HasText(locales.CreatePublisherTagTitle()) && tt.HasText(locales.PublisherTagSlug())
	})
	if err := tt.Focus(locales.PublisherTagSlug()); err != nil {
		t.Fatalf("focus tag slug: %v", err)
	}
	tt.Type("rust")
	if err := tt.Focus(locales.PublisherTagName()); err != nil {
		t.Fatalf("focus tag name: %v", err)
	}
	tt.Type("Rust")
	if err := tt.Focus(locales.PublisherTagDescription()); err != nil {
		t.Fatalf("focus tag description: %v", err)
	}
	tt.Type("Rust lang")
	tt.Frame()
	if err := tt.Click(locales.Create()); err != nil {
		t.Fatalf("create tag: %v", err)
	}
	pumpUntil(t, tt, "tag created", func() bool {
		src.mu.Lock()
		defer src.mu.Unlock()
		return len(src.createdTags) == 1 && src.createdTags[0].publisher == "acme" &&
			src.createdTags[0].slug == "rust" && src.createdTags[0].name == "Rust" &&
			src.createdTags[0].description == "Rust lang" &&
			tt.HasText("#rust") && tt.HasText(locales.PublisherTagCreated())
	})

	// Edit the existing tag.
	if err := tt.Click(locales.EditPublisherTagNamed("golang")); err != nil {
		t.Fatalf("open edit tag dialog: %v", err)
	}
	pumpUntil(t, tt, "edit tag dialog", func() bool {
		return tt.HasText(locales.EditPublisherTag()) && tt.HasText("#golang")
	})
	if err := tt.Focus(locales.PublisherTagName()); err != nil {
		t.Fatalf("focus edit tag name: %v", err)
	}
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("Golang")
	tt.Frame()
	if err := tt.Click(locales.Save()); err != nil {
		t.Fatalf("save tag: %v", err)
	}
	pumpUntil(t, tt, "tag updated", func() bool {
		src.mu.Lock()
		defer src.mu.Unlock()
		return len(src.updatedTags) == 1 && src.updatedTags[0].slug == "golang" &&
			src.updatedTags[0].name == "Golang" && tt.HasText("Golang") &&
			tt.HasText(locales.PublisherTagUpdated())
	})

	// Release the tag.
	if err := tt.Click(locales.ReleasePublisherTagNamed("golang")); err != nil {
		t.Fatalf("open release tag confirm: %v", err)
	}
	pumpUntil(t, tt, "release tag confirm", func() bool {
		return tt.HasText(locales.PublisherTagReleaseConfirm("golang"))
	})
	if err := tt.Click(locales.ReleasePublisherTag()); err != nil {
		t.Fatalf("confirm release tag: %v", err)
	}
	pumpUntil(t, tt, "tag released", func() bool {
		src.mu.Lock()
		defer src.mu.Unlock()
		return len(src.released) == 1 && src.released[0].publisher == "acme" &&
			src.released[0].slug == "golang" && !tt.HasText("#golang") &&
			tt.HasText("#rust") && tt.HasText(locales.PublisherTagReleased())
	})
}

func TestCreatorDomainsAndTagsEmptyStates(t *testing.T) {
	src := newCreatorStub()
	src.managed = []network.Publisher{{ID: "p1", Name: "acme", Nick: "Acme"}}
	app, tt := newCreatorTestApp(src)
	defer tt.Close()

	app.replaceRoute(publisherDomainsPath("acme"))
	tt.Frame()
	pumpUntil(t, tt, "domains empty", func() bool {
		return tt.HasText(locales.DomainEmpty()) && tt.HasText(locales.DomainEmptyHint())
	})

	app.replaceRoute(publisherTagsPath("acme"))
	tt.Frame()
	pumpUntil(t, tt, "tags empty", func() bool {
		return tt.HasText(locales.PublisherTagsEmpty()) && tt.HasText(locales.PublisherTagsEmptyHint())
	})
}
