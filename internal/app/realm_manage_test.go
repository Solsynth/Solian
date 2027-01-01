package app

import (
	"context"
	"sync"
	"testing"

	"solian/internal/network"
	"solian/locales"

	"src.solsynth.dev/islandui/iuf/ui"
)

var (
	_ RealmManageSource = (*network.Client)(nil)
	_ RealmManageSource = (*realmManageStubSource)(nil)
)

type realmRoleUpdate struct {
	accountID string
	role      int
}

type realmLabelUpdate struct {
	labelID string
	req     network.RealmLabelRequest
}

type realmLabelAssign struct {
	accountID string
	labelID   *string
}

type realmManageStubSource struct {
	*fakeSource

	mu       sync.Mutex
	realm    network.Realm
	members  []network.RealmMemberDetail
	labels   []network.RealmLabel
	boost    network.RealmBoostStatus
	updates  []network.RealmUpdateRequest
	roles    []realmRoleUpdate
	removed  []string
	assigned []realmLabelAssign
	created  []network.RealmLabelRequest
	edited   []realmLabelUpdate
	deleted  []string
}

func (s *realmManageStubSource) GetRealm(ctx context.Context, slug string) (network.Realm, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.realm, nil
}

func (s *realmManageStubSource) UpdateRealm(ctx context.Context, slug string, req network.RealmUpdateRequest) (network.Realm, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.updates = append(s.updates, req)
	r := s.realm
	if req.Slug != nil {
		r.Slug = *req.Slug
	}
	if req.Name != nil {
		r.Name = *req.Name
	}
	if req.Description != nil {
		r.Description = *req.Description
	}
	if req.IsPublic != nil {
		r.IsPublic = *req.IsPublic
	}
	if req.IsCommunity != nil {
		r.IsCommunity = *req.IsCommunity
	}
	s.realm = r
	return r, nil
}

func (s *realmManageStubSource) DeleteRealm(ctx context.Context, slug string) error {
	return nil
}

func (s *realmManageStubSource) QueryRealmMembers(ctx context.Context, slug string, q network.RealmMemberQuery) (network.RealmMemberPage, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]network.RealmMemberDetail, len(s.members))
	for i, m := range s.members {
		out[i] = m
		if m.LabelID != nil {
			cp := *m.LabelID
			out[i].LabelID = &cp
		}
		if q.LabelID != "" && (out[i].LabelID == nil || *out[i].LabelID != q.LabelID) {
			out[i] = network.RealmMemberDetail{}
		}
	}
	filtered := out[:0]
	for _, m := range out {
		if m.AccountID != "" {
			filtered = append(filtered, m)
		}
	}
	return network.RealmMemberPage{Members: filtered, Total: len(filtered)}, nil
}

func (s *realmManageStubSource) UpdateRealmMemberRole(ctx context.Context, slug, accountID string, role int) (network.RealmMember, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.roles = append(s.roles, realmRoleUpdate{accountID: accountID, role: role})
	for i := range s.members {
		if s.members[i].AccountID == accountID {
			s.members[i].Role = role
		}
	}
	return network.RealmMember{AccountID: accountID, Role: role}, nil
}

func (s *realmManageStubSource) RemoveRealmMember(ctx context.Context, slug, accountID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.removed = append(s.removed, accountID)
	out := s.members[:0]
	for _, m := range s.members {
		if m.AccountID != accountID {
			out = append(out, m)
		}
	}
	s.members = out
	return nil
}

func (s *realmManageStubSource) UpdateRealmMemberLabel(ctx context.Context, slug, accountID string, labelID *string) (network.RealmMemberDetail, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.assigned = append(s.assigned, realmLabelAssign{accountID: accountID, labelID: labelID})
	var updated network.RealmMemberDetail
	for i := range s.members {
		if s.members[i].AccountID != accountID {
			continue
		}
		if labelID != nil {
			cp := *labelID
			s.members[i].LabelID = &cp
		} else {
			s.members[i].LabelID = nil
		}
		updated = s.members[i]
	}
	return updated, nil
}

func (s *realmManageStubSource) ListRealmLabels(ctx context.Context, slug string) ([]network.RealmLabel, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]network.RealmLabel(nil), s.labels...), nil
}

func (s *realmManageStubSource) CreateRealmLabel(ctx context.Context, slug string, req network.RealmLabelRequest) (network.RealmLabel, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.created = append(s.created, req)
	lb := network.RealmLabel{ID: "label-" + req.Name, Name: req.Name}
	if req.Description != nil {
		lb.Description = *req.Description
	}
	if req.Color != nil {
		lb.Color = *req.Color
	}
	if req.Icon != nil {
		lb.Icon = *req.Icon
	}
	s.labels = append(s.labels, lb)
	return lb, nil
}

func (s *realmManageStubSource) UpdateRealmLabel(ctx context.Context, slug, labelID string, req network.RealmLabelRequest) (network.RealmLabel, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.edited = append(s.edited, realmLabelUpdate{labelID: labelID, req: req})
	lb := network.RealmLabel{ID: labelID, Name: req.Name}
	for i := range s.labels {
		if s.labels[i].ID == labelID {
			s.labels[i].Name = req.Name
			if req.Description != nil {
				s.labels[i].Description = *req.Description
			}
			if req.Color != nil {
				s.labels[i].Color = *req.Color
			}
			if req.Icon != nil {
				s.labels[i].Icon = *req.Icon
			}
			lb = s.labels[i]
		}
	}
	return lb, nil
}

func (s *realmManageStubSource) DeleteRealmLabel(ctx context.Context, slug, labelID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.deleted = append(s.deleted, labelID)
	out := s.labels[:0]
	for _, lb := range s.labels {
		if lb.ID != labelID {
			out = append(out, lb)
		}
	}
	s.labels = out
	return nil
}

func (s *realmManageStubSource) GetRealmBoostStatus(ctx context.Context, slug string) (network.RealmBoostStatus, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.boost, nil
}

func (s *realmManageStubSource) BoostRealm(ctx context.Context, slug string, shares int, currency string) (network.RealmBoostOrder, error) {
	return network.RealmBoostOrder{}, nil
}

func (s *realmManageStubSource) ListRealmBoostLeaderboard(ctx context.Context, slug string, take int) ([]network.RealmBoostLeader, error) {
	return nil, nil
}

func (s *realmManageStubSource) ListRealmChatRooms(ctx context.Context, slug string) ([]network.ChatRoom, error) {
	return nil, nil
}

func TestRealmManageEditsRealmMembersAndLabels(t *testing.T) {
	src := &realmManageStubSource{
		fakeSource: &fakeSource{},
		realm: network.Realm{
			ID: "r1", Slug: "solar", Name: "Solar Hub", Description: "Old description",
			IsPublic: true, IsCommunity: true, BoostLevel: 2,
		},
		labels: []network.RealmLabel{
			{ID: "l1", Name: "Updates", Description: "Releases", Color: "#ff8800", Icon: "📰"},
		},
		members: []network.RealmMemberDetail{
			{
				RealmMember: network.RealmMember{
					AccountID: "acc-1", Role: 50,
					Account: &network.Account{ID: "acc-1", Name: "alice", Nick: "Alice"},
				},
				RealmID: "r1",
			},
			{
				RealmMember: network.RealmMember{
					AccountID: "acc-2", Role: 0,
					Account: &network.Account{ID: "acc-2", Name: "bob", Nick: "Bob"},
				},
				RealmID: "r1",
			},
		},
		boost: network.RealmBoostStatus{BoostLevel: 2, LabelCap: 5, DefaultCurrency: "golds"},
	}
	app := NewApp(src, network.DefaultServer)
	app.session.token = "tok"
	tt := ui.NewTesterWith(func() {
		app.realmManagePage("solar", func() bool { return true })
	}, 1280, 900, ui.TesterOptions{Now: testNow})
	defer tt.Close()

	pumpUntil(t, tt, "manage settings loaded", func() bool {
		return tt.HasText(locales.SaveChanges()) && tt.HasText(locales.DeleteRealm())
	})

	// Update realm: name + public toggle.
	if err := tt.Focus(locales.Name()); err != nil {
		t.Fatalf("focus realm name: %v", err)
	}
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("Solar Hub 2")
	if err := tt.Click(locales.PublicRealm()); err != nil {
		t.Fatalf("toggle public: %v", err)
	}
	if err := tt.Click(locales.SaveChanges()); err != nil {
		t.Fatalf("save realm: %v", err)
	}
	pumpUntil(t, tt, "realm updated", func() bool {
		src.mu.Lock()
		defer src.mu.Unlock()
		return len(src.updates) == 1
	})
	src.mu.Lock()
	upd := src.updates[0]
	src.mu.Unlock()
	if upd.Name == nil || *upd.Name != "Solar Hub 2" {
		t.Fatalf("update name = %v, want Solar Hub 2", upd.Name)
	}
	if upd.Slug == nil || *upd.Slug != "solar" {
		t.Fatalf("update slug = %v, want solar", upd.Slug)
	}
	if upd.Description == nil || *upd.Description != "Old description" {
		t.Fatalf("update description = %v, want Old description", upd.Description)
	}
	if upd.IsPublic == nil || *upd.IsPublic {
		t.Fatalf("update is_public = %v, want false", upd.IsPublic)
	}
	if upd.IsCommunity == nil || !*upd.IsCommunity {
		t.Fatalf("update is_community = %v, want true", upd.IsCommunity)
	}

	// Members tab: change Alice's role, then remove her.
	if err := tt.Click(locales.RealmMembersTitle()); err != nil {
		t.Fatalf("open members tab: %v", err)
	}
	pumpUntil(t, tt, "members listed", func() bool {
		return tt.HasText("Alice") && tt.HasText("Bob") && tt.HasText(locales.RealmRoleAdmin())
	})
	if err := tt.Click(locales.ChangeRole()); err != nil {
		t.Fatalf("open role dialog: %v", err)
	}
	pumpUntil(t, tt, "role dialog", func() bool { return tt.HasText(locales.MemberRoleEdit("Alice")) })
	if err := tt.Focus(locales.MemberRole()); err != nil {
		t.Fatalf("focus member role: %v", err)
	}
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("0")
	if err := tt.Click(locales.SaveChanges()); err != nil {
		t.Fatalf("submit role: %v", err)
	}
	pumpUntil(t, tt, "role updated", func() bool {
		src.mu.Lock()
		defer src.mu.Unlock()
		return len(src.roles) == 1
	})
	src.mu.Lock()
	role := src.roles[0]
	src.mu.Unlock()
	if role.accountID != "acc-1" || role.role != 0 {
		t.Fatalf("role update = %+v, want acc-1 role 0", role)
	}
	pumpUntil(t, tt, "role dialog closed", func() bool { return !tt.HasText(locales.MemberRoleEdit("Alice")) })

	if err := tt.Click(locales.RemoveRealmMember()); err != nil {
		t.Fatalf("open remove dialog: %v", err)
	}
	pumpUntil(t, tt, "remove confirmation", func() bool { return tt.HasText(locales.RemoveRealmMemberHint()) })
	if err := tt.Click(locales.RemoveRealmMember()); err != nil {
		t.Fatalf("confirm remove: %v", err)
	}
	pumpUntil(t, tt, "member removed", func() bool {
		src.mu.Lock()
		defer src.mu.Unlock()
		return len(src.removed) == 1 && src.removed[0] == "acc-1"
	})
	pumpUntil(t, tt, "removed member gone", func() bool { return !tt.HasText("Alice") && tt.HasText("Bob") })

	// Labels tab: create a label, then delete the first one.
	if err := tt.Click(locales.RealmLabelsTitle()); err != nil {
		t.Fatalf("open labels tab: %v", err)
	}
	pumpUntil(t, tt, "labels listed", func() bool {
		return tt.HasText("Updates") && tt.HasText(locales.CreateLabel()) && tt.HasText(locales.LabelsUsage(1, 5))
	})
	if err := tt.Click(locales.CreateLabel()); err != nil {
		t.Fatalf("open label editor: %v", err)
	}
	pumpUntil(t, tt, "label editor", func() bool {
		return tt.HasText(locales.Name()) && tt.HasText(locales.Color())
	})
	if err := tt.Focus(locales.Name()); err != nil {
		t.Fatalf("focus label name: %v", err)
	}
	tt.Type("News")
	if err := tt.Focus(locales.Color()); err != nil {
		t.Fatalf("focus label color: %v", err)
	}
	tt.Type("#00aa88")
	if err := tt.Click(locales.SaveChanges()); err != nil {
		t.Fatalf("save label: %v", err)
	}
	pumpUntil(t, tt, "label created", func() bool {
		src.mu.Lock()
		defer src.mu.Unlock()
		return len(src.created) == 1
	})
	src.mu.Lock()
	created := src.created[0]
	src.mu.Unlock()
	if created.Name != "News" || created.Color == nil || *created.Color != "#00aa88" {
		t.Fatalf("created label = %+v, want News/#00aa88", created)
	}
	pumpUntil(t, tt, "new label shown", func() bool { return tt.HasText("News") && tt.HasText(locales.LabelsUsage(2, 5)) })

	if err := tt.Click(locales.ActionDeleteLabel()); err != nil {
		t.Fatalf("open label delete: %v", err)
	}
	pumpUntil(t, tt, "label delete confirmation", func() bool {
		return tt.HasText(locales.DeleteLabelHint("Updates"))
	})
	if err := tt.Click(locales.Delete()); err != nil {
		t.Fatalf("confirm label delete: %v", err)
	}
	pumpUntil(t, tt, "label deleted", func() bool {
		src.mu.Lock()
		defer src.mu.Unlock()
		return len(src.deleted) == 1 && src.deleted[0] == "l1"
	})
	pumpUntil(t, tt, "deleted label gone", func() bool {
		return !tt.HasText("Updates") && tt.HasText("News")
	})
}
