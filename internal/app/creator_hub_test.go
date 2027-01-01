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
	path := app.router.Path()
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

func TestCreatorHubPublisherListCreateUpdateDelete(t *testing.T) {
	src := newCreatorStub()
	src.managed = []network.Publisher{{ID: "p1", Name: "acme", Nick: "Acme", Bio: "Studio"}}
	app, tt := newCreatorTestApp(src)
	defer tt.Close()

	app.replaceRoute(pathCreators)
	tt.Frame()
	pumpUntil(t, tt, "creator hub list", func() bool {
		return tt.HasText("Acme") && tt.HasText(locales.CreatorHubSelectPublisher()) && tt.HasText(locales.CreatePublisher())
	})

	// Create publisher from the hub.
	if err := tt.Click(locales.CreatePublisher()); err != nil {
		t.Fatalf("open publisher form: %v", err)
	}
	pumpUntil(t, tt, "create publisher form", func() bool {
		return app.router.Path() == pathPublisherForm && tt.HasText(locales.CreatePublisherTitle()) &&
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
		return len(src.created) == 1 && app.router.Path() == pathCreators &&
			tt.HasText("New Pub") && tt.HasText(locales.PublisherCreated())
	})
	src.mu.Lock()
	created := src.created[0]
	src.mu.Unlock()
	if created.Name != "newpub" || created.Nick != "New Pub" || created.Bio != "About the creator" {
		t.Fatalf("created publisher input = %+v", created)
	}

	// Select Acme, edit its profile.
	if err := tt.Click("Acme"); err != nil {
		t.Fatalf("select publisher: %v", err)
	}
	pumpUntil(t, tt, "publisher overview", func() bool {
		src.mu.Lock()
		defer src.mu.Unlock()
		return src.getCalls["acme"] == 1 && tt.HasText(locales.EditPublisher()) &&
			tt.HasText(locales.PublisherDomains()) && tt.HasText(locales.PublisherTags()) &&
			tt.HasText(locales.DeletePublisher())
	})
	if err := tt.Click(locales.EditPublisher()); err != nil {
		t.Fatalf("open edit form: %v", err)
	}
	pumpUntil(t, tt, "edit publisher form", func() bool {
		src.mu.Lock()
		defer src.mu.Unlock()
		return app.router.Path() == publisherFormPath("acme") &&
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
		return src.updated["acme"].Nick == "Acme Updated" && app.router.Path() == pathCreators &&
			tt.HasText("Acme Updated")
	})
	src.mu.Lock()
	updated := src.updated["acme"]
	src.mu.Unlock()
	if updated.Nick != "Acme Updated" || updated.Bio != "Studio" {
		t.Fatalf("updated publisher input = %+v", updated)
	}

	// Delete Acme and return to the hub placeholder.
	if err := tt.Click("Acme Updated"); err != nil {
		t.Fatalf("select updated publisher: %v", err)
	}
	pumpUntil(t, tt, "updated publisher overview", func() bool {
		return tt.HasText(locales.DeletePublisher()) && tt.HasText(locales.EditPublisher())
	})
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
			!tt.HasText("Acme Updated") && tt.HasText("New Pub") &&
			tt.HasText(locales.CreatorHubSelectPublisher())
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
		return tt.HasText(locales.CreatorHubEmpty()) && tt.HasText(locales.CreatorHubEmptyHint()) &&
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
