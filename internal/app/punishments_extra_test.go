package app

import (
	"context"
	"fmt"
	"net/http"
	"sync"
	"testing"
	"time"

	"solian/internal/network"
	"solian/locales"

	"src.solsynth.dev/islandui/iuf/blueprints/iui"
	s "src.solsynth.dev/islandui/iuf/style"
	"src.solsynth.dev/islandui/iuf/ui"
)

type punishmentStubSource struct {
	*fakeSource
	mu             sync.Mutex
	overview       map[string]*network.Punishment
	lists          map[string][]network.Punishment
	createdReqs    []network.CreatePunishmentRequest
	created        []network.Punishment
	deleted        []string
	deleteAttempts int
	createErr      error
	deleteErr      error
	listErr        error
	createSeq      int
}

func (s *punishmentStubSource) GetAccountPunishmentOverview(ctx context.Context, username string) (*network.Punishment, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	ov := s.overview[username]
	if ov == nil {
		return nil, nil
	}
	cp := *ov
	cp.BlockedPermissions = append([]string(nil), ov.BlockedPermissions...)
	return &cp, nil
}

func (s *punishmentStubSource) ListAccountPunishments(ctx context.Context, name string, offset, take int) ([]network.Punishment, int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.listErr != nil {
		return nil, 0, s.listErr
	}
	all := s.lists[name]
	if offset > len(all) {
		offset = len(all)
	}
	end := offset + take
	if end > len(all) {
		end = len(all)
	}
	return append([]network.Punishment(nil), all[offset:end]...), len(all), nil
}

func (s *punishmentStubSource) CreatePunishment(ctx context.Context, req network.CreatePunishmentRequest) (network.Punishment, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.createdReqs = append(s.createdReqs, req)
	if s.createErr != nil {
		return network.Punishment{}, s.createErr
	}
	s.createSeq++
	p := network.Punishment{
		ID:                 fmt.Sprintf("created-%d", s.createSeq),
		Reason:             req.Reason,
		Type:               req.Type,
		ExpiredAt:          req.ExpiredAt,
		BlockedPermissions: append([]string(nil), req.BlockedPermissions...),
		AccountID:          "u-" + req.Username,
		CreatedAt:          testNow,
		UpdatedAt:          testNow,
	}
	s.created = append(s.created, p)
	if s.lists == nil {
		s.lists = map[string][]network.Punishment{}
	}
	s.lists[req.Username] = append([]network.Punishment{p}, s.lists[req.Username]...)
	return p, nil
}

func (s *punishmentStubSource) UpdatePunishment(ctx context.Context, req network.UpdatePunishmentRequest) (network.Punishment, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.lists[req.Username] {
		p := &s.lists[req.Username][i]
		if p.ID != req.PunishmentID {
			continue
		}
		if req.Reason != nil {
			p.Reason = *req.Reason
		}
		if req.Type != nil {
			p.Type = *req.Type
		}
		if req.ExpiredAt != nil {
			p.ExpiredAt = req.ExpiredAt
		}
		if req.BlockedPermissions != nil {
			p.BlockedPermissions = append([]string(nil), (*req.BlockedPermissions)...)
		}
		return *p, nil
	}
	return network.Punishment{}, &network.APIError{Status: http.StatusNotFound}
}

func (s *punishmentStubSource) ListCreatedPunishments(ctx context.Context, offset, take int) ([]network.Punishment, int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]network.Punishment(nil), s.created...), len(s.created), nil
}

func (s *punishmentStubSource) DeletePunishment(ctx context.Context, username, punishmentID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.deleteAttempts++
	if s.deleteErr != nil {
		return s.deleteErr
	}
	s.deleted = append(s.deleted, username+"/"+punishmentID)
	list := s.lists[username]
	kept := make([]network.Punishment, 0, len(list))
	for _, p := range list {
		if p.ID != punishmentID {
			kept = append(kept, p)
		}
	}
	s.lists[username] = kept
	if ov := s.overview[username]; ov != nil && ov.ID == punishmentID {
		delete(s.overview, username)
	}
	return nil
}

func (s *punishmentStubSource) setCreateErr(err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.createErr = err
}

func (s *punishmentStubSource) setDeleteErr(err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.deleteErr = err
}

func (s *punishmentStubSource) requests() []network.CreatePunishmentRequest {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]network.CreatePunishmentRequest(nil), s.createdReqs...)
}

func (s *punishmentStubSource) deletedIDs() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.deleted...)
}

func (s *punishmentStubSource) attempts() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.deleteAttempts
}

type punishmentHarness struct {
	app *App
	tt  *ui.Tester
	pd  *punishmentDialogs
	c   *ui.Context
}

func newPunishmentHarness(t *testing.T, src *punishmentStubSource, admin bool) *punishmentHarness {
	t.Helper()
	app := NewApp(src, network.DefaultServer)
	me := &network.CurrentAccount{ID: "u-me", Name: "me", Nick: "Me", IsSuperuser: admin}
	app.session.me.Set(me)
	pd := newPunishmentDialogs()
	h := &punishmentHarness{app: app, pd: pd}
	h.tt = ui.NewTesterWith(func() {
		c := ui.Current()
		h.c = c
		page := ui.Column().Style(s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Background(iui.Base100)))
		page.Children(func() { ui.Text("Punishment test host") })
		app.punishmentDialogViews(pd, c)
	}, 1280, 900, ui.TesterOptions{Now: testNow})
	h.tt.Frame()
	return h
}

func TestPunishmentUserSheetListsAndDeletes(t *testing.T) {
	expires := testNow.Add(48 * time.Hour)
	overview := &network.Punishment{
		ID: "p1", Reason: "Spam links", Type: network.PunishmentTypeBlockLogin,
		ExpiredAt: &expires, AccountID: "u-alice",
		CreatedAt: testNow.Add(-24 * time.Hour), UpdatedAt: testNow.Add(-24 * time.Hour),
	}
	src := &punishmentStubSource{
		fakeSource: &fakeSource{},
		overview:   map[string]*network.Punishment{"alice": overview},
		lists: map[string][]network.Punishment{
			"alice": {
				*overview,
				{
					ID: "p2", Reason: "Warned", Type: network.PunishmentTypeStrike,
					AccountID: "u-alice", CreatedAt: testNow.Add(-72 * time.Hour),
					UpdatedAt: testNow.Add(-72 * time.Hour),
				},
			},
		},
	}
	h := newPunishmentHarness(t, src, true)
	changed := 0
	h.pd.setOnChanged(func() { changed++ })
	h.app.openUserPunishments(h.pd, h.c, "alice", overview)
	pumpUntil(t, h.tt, "user punishments loaded", func() bool {
		return h.tt.HasText("Spam links") && h.tt.HasText("Warned") &&
			h.tt.HasText(punishmentText("punishmentOverviewBlockLogin")) &&
			h.tt.HasText(locales.PunishmentTypeStrike())
	})
	for _, want := range []string{
		"@alice", "#p1", "#p2",
		locales.PunishmentTypeBlockLogin(),
		punishmentFormat("punishmentTotalCount", map[string]any{"count": 2}),
		punishmentText("createPunishment"), punishmentText("deletePunishment"),
	} {
		if !h.tt.HasText(want) {
			t.Fatalf("user sheet missing %q; texts=%q", want, h.tt.Texts())
		}
	}

	if err := h.tt.Click(punishmentText("deletePunishment")); err != nil {
		t.Fatalf("open delete confirm: %v", err)
	}
	pumpUntil(t, h.tt, "delete confirm", func() bool {
		return h.tt.HasText(punishmentText("deletePunishmentConfirm"))
	})
	if err := h.tt.Click(punishmentText("deletePunishment")); err != nil {
		t.Fatalf("confirm delete: %v", err)
	}
	pumpUntil(t, h.tt, "delete sent", func() bool {
		ids := src.deletedIDs()
		return len(ids) == 1 && ids[0] == "alice/p1" && h.tt.HasText(punishmentText("punishmentDeleted"))
	})
	pumpUntil(t, h.tt, "sheet reloaded", func() bool {
		return h.tt.HasText("Warned") && !h.tt.HasText("Spam links") &&
			!h.tt.HasText(punishmentText("punishmentOverviewBlockLogin")) &&
			h.tt.HasText(punishmentFormat("punishmentTotalCount", map[string]any{"count": 1}))
	})
	if changed == 0 {
		t.Fatal("onChanged was not called after delete")
	}
}

func TestPunishmentCreateDialogValidatesAndSubmits(t *testing.T) {
	src := &punishmentStubSource{fakeSource: &fakeSource{}}
	h := newPunishmentHarness(t, src, true)
	changed := 0
	h.pd.setOnChanged(func() { changed++ })
	h.app.openPunishmentCreate(h.pd, h.c, "")
	pumpUntil(t, h.tt, "create dialog", func() bool {
		return h.tt.HasText(punishmentText("targetAccount")) &&
			h.tt.HasText(punishmentText("punishmentReason")) &&
			h.tt.HasText(locales.PunishmentTypeStrike()) &&
			h.tt.HasText(locales.Create())
	})

	// Empty reason blocks submit and shows the validation error.
	if err := h.tt.Click(locales.Create()); err != nil {
		t.Fatalf("submit empty: %v", err)
	}
	pumpUntil(t, h.tt, "reason required", func() bool {
		return h.tt.HasText(punishmentText("punishmentReasonRequired")) && len(src.requests()) == 0
	})

	if err := h.tt.Focus(punishmentText("targetAccount")); err != nil {
		t.Fatalf("focus target: %v", err)
	}
	h.tt.Type("alice")
	if err := h.tt.Focus(punishmentText("punishmentReason")); err != nil {
		t.Fatalf("focus reason: %v", err)
	}
	h.tt.Type("Abusive behavior")

	// Invalid duration and credit are rejected before any request.
	if err := h.tt.Focus(punishmentText("punishmentDurationDays")); err != nil {
		t.Fatalf("focus days: %v", err)
	}
	h.tt.Type("seven")
	if err := h.tt.Click(locales.Create()); err != nil {
		t.Fatalf("submit bad days: %v", err)
	}
	pumpUntil(t, h.tt, "duration invalid", func() bool {
		return h.tt.HasText(punishmentText("punishmentDurationInvalid")) && len(src.requests()) == 0
	})

	if err := h.tt.Click(locales.PunishmentTypePermissionModification()); err != nil {
		t.Fatalf("pick permission modification: %v", err)
	}
	pumpUntil(t, h.tt, "blocked permissions field", func() bool {
		return h.tt.HasText(punishmentText("punishmentBlockedPermissionsHint"))
	})
	for _, perm := range []string{"chat.send", "drive.*"} {
		if err := h.tt.Focus(punishmentText("punishmentPermissionKey")); err != nil {
			t.Fatalf("focus permission key: %v", err)
		}
		h.tt.Type(perm)
		if err := h.tt.Click(locales.Add()); err != nil {
			t.Fatalf("add permission %q: %v", perm, err)
		}
		pumpUntil(t, h.tt, "permission chip "+perm, func() bool { return h.tt.HasText(perm) })
	}
	// Clear the bad duration by replacing the input with a valid one.
	if err := h.tt.Focus(punishmentText("punishmentDurationDays")); err != nil {
		t.Fatalf("refocus days: %v", err)
	}
	h.tt.Key(ui.Cmd, ui.KeyA)
	h.tt.Type("7")
	if err := h.tt.Focus(punishmentText("socialCreditReduction")); err != nil {
		t.Fatalf("focus credit: %v", err)
	}
	h.tt.Type("12.5")
	if err := h.tt.Click(locales.Create()); err != nil {
		t.Fatalf("submit create: %v", err)
	}
	pumpUntil(t, h.tt, "created request", func() bool { return len(src.requests()) == 1 })
	reqs := src.requests()
	req := reqs[0]
	if req.Username != "alice" || req.Reason != "Abusive behavior" || req.Type != network.PunishmentTypePermissionModification {
		t.Fatalf("create request = %+v", req)
	}
	if len(req.BlockedPermissions) != 2 || req.BlockedPermissions[0] != "chat.send" || req.BlockedPermissions[1] != "drive.*" {
		t.Fatalf("blocked permissions = %#v", req.BlockedPermissions)
	}
	wantExpiry := testNow.Add(7 * 24 * time.Hour)
	if req.ExpiredAt == nil || req.ExpiredAt.Before(wantExpiry) || req.ExpiredAt.Sub(wantExpiry) > time.Minute {
		t.Fatalf("expired_at = %v, want about %v", req.ExpiredAt, wantExpiry)
	}
	if req.SocialCreditReduction == nil || *req.SocialCreditReduction != 12.5 {
		t.Fatalf("social credit = %v", req.SocialCreditReduction)
	}
	pumpUntil(t, h.tt, "create dialog closed", func() bool {
		return !h.tt.HasText(punishmentText("punishmentReasonHint")) &&
			h.tt.HasText(punishmentText("punishmentCreated"))
	})
	if changed == 0 {
		t.Fatal("onChanged was not called after create")
	}
}

func TestPunishmentUserSheetCreateAction(t *testing.T) {
	src := &punishmentStubSource{
		fakeSource: &fakeSource{},
		overview:   map[string]*network.Punishment{},
		lists:      map[string][]network.Punishment{"alice": {}},
	}
	h := newPunishmentHarness(t, src, true)
	changed := 0
	h.pd.setOnChanged(func() { changed++ })
	h.app.openUserPunishments(h.pd, h.c, "alice", nil)
	pumpUntil(t, h.tt, "empty sheet", func() bool {
		return h.tt.HasText(locales.NoPunishmentsFound()) && h.tt.HasText(punishmentText("createPunishment"))
	})

	if err := h.tt.Click(punishmentText("createPunishment")); err != nil {
		t.Fatalf("open create from sheet: %v", err)
	}
	pumpUntil(t, h.tt, "locked target create dialog", func() bool {
		return h.tt.HasText(punishmentText("punishmentReason")) && h.tt.HasText("@"+"alice") &&
			h.tt.HasText(punishmentText("targetAccount"))
	})
	if err := h.tt.Focus(punishmentText("punishmentReason")); err != nil {
		t.Fatalf("focus reason: %v", err)
	}
	h.tt.Type("First warning")
	if err := h.tt.Click(locales.Create()); err != nil {
		t.Fatalf("submit create: %v", err)
	}
	pumpUntil(t, h.tt, "created for sheet user", func() bool { return len(src.requests()) == 1 })
	req := src.requests()[0]
	if req.Username != "alice" || req.Reason != "First warning" || req.Type != network.PunishmentTypeStrike {
		t.Fatalf("create request = %+v", req)
	}
	if req.ExpiredAt != nil || req.BlockedPermissions != nil || req.SocialCreditReduction != nil {
		t.Fatalf("default create request should carry only reason/type: %+v", req)
	}
	pumpUntil(t, h.tt, "sheet shows created punishment", func() bool {
		return h.tt.HasText("First warning") &&
			h.tt.HasText(punishmentFormat("punishmentTotalCount", map[string]any{"count": 1}))
	})
	if changed == 0 {
		t.Fatal("onChanged was not called after create")
	}
}

func TestPunishmentUserSheetReadOnlyWithoutAdmin(t *testing.T) {
	src := &punishmentStubSource{
		fakeSource: &fakeSource{},
		overview:   map[string]*network.Punishment{},
		lists: map[string][]network.Punishment{
			"alice": {{
				ID: "p9", Reason: "Warned", Type: network.PunishmentTypeStrike,
				AccountID: "u-alice", CreatedAt: testNow.Add(-time.Hour), UpdatedAt: testNow.Add(-time.Hour),
			}},
		},
	}
	h := newPunishmentHarness(t, src, false)
	h.app.openUserPunishments(h.pd, h.c, "alice", nil)
	pumpUntil(t, h.tt, "read only sheet loaded", func() bool { return h.tt.HasText("Warned") })
	if !h.tt.HasText(punishmentFormat("punishmentTotalCount", map[string]any{"count": 1})) {
		t.Fatalf("total count missing; texts=%q", h.tt.Texts())
	}
	if h.tt.HasText(punishmentText("createPunishment")) {
		t.Fatalf("non-admin should not see create action; texts=%q", h.tt.Texts())
	}
	if h.tt.HasText(punishmentText("deletePunishment")) {
		t.Fatalf("non-admin should not see delete action; texts=%q", h.tt.Texts())
	}
}

func TestPunishmentErrorsSurfaceGracefully(t *testing.T) {
	src := &punishmentStubSource{
		fakeSource: &fakeSource{},
		overview:   map[string]*network.Punishment{},
		lists: map[string][]network.Punishment{
			"alice": {{
				ID: "p1", Reason: "Warned", Type: network.PunishmentTypeStrike,
				AccountID: "u-alice", CreatedAt: testNow.Add(-time.Hour), UpdatedAt: testNow.Add(-time.Hour),
			}},
		},
	}
	h := newPunishmentHarness(t, src, true)
	h.app.openPunishmentCreate(h.pd, h.c, "alice")
	pumpUntil(t, h.tt, "create dialog", func() bool {
		return h.tt.HasText(punishmentText("punishmentReason")) && h.tt.HasText("@"+"alice")
	})
	if err := h.tt.Focus(punishmentText("punishmentReason")); err != nil {
		t.Fatalf("focus reason: %v", err)
	}
	h.tt.Type("Test")

	// 403 from the server: permission copy, dialog stays open.
	src.setCreateErr(&network.APIError{Status: http.StatusForbidden, Message: "Missing permission"})
	if err := h.tt.Click(locales.Create()); err != nil {
		t.Fatalf("submit create: %v", err)
	}
	pumpUntil(t, h.tt, "forbidden create", func() bool {
		return h.tt.HasText(punishmentText("permissionDenied")) &&
			!h.tt.HasText(punishmentText("punishmentCreated")) &&
			h.tt.HasText(punishmentText("punishmentReason"))
	})

	// 404 without a payload (route absent on the server): friendly unavailable copy.
	src.setCreateErr(&network.APIError{Status: http.StatusNotFound})
	if err := h.tt.Click(locales.Create()); err != nil {
		t.Fatalf("submit create again: %v", err)
	}
	pumpUntil(t, h.tt, "missing route create", func() bool {
		return h.tt.HasText(punishmentText("punishmentActionUnavailable"))
	})
	if err := h.tt.Click(locales.Cancel()); err != nil {
		t.Fatalf("close create dialog: %v", err)
	}
	pumpUntil(t, h.tt, "create dialog closed", func() bool {
		return !h.tt.HasText(punishmentText("punishmentReasonHint"))
	})

	// Delete 403 in the user sheet: error note, punishment stays listed.
	src.setCreateErr(nil)
	src.setDeleteErr(&network.APIError{Status: http.StatusForbidden})
	h.app.openUserPunishments(h.pd, h.c, "alice", nil)
	pumpUntil(t, h.tt, "sheet loaded", func() bool { return h.tt.HasText("Warned") })
	if err := h.tt.Click(punishmentText("deletePunishment")); err != nil {
		t.Fatalf("open delete confirm: %v", err)
	}
	pumpUntil(t, h.tt, "confirm open", func() bool {
		return h.tt.HasText(punishmentText("deletePunishmentConfirm"))
	})
	if err := h.tt.Click(punishmentText("deletePunishment")); err != nil {
		t.Fatalf("confirm delete: %v", err)
	}
	pumpUntil(t, h.tt, "delete forbidden surfaced", func() bool {
		return src.attempts() == 1 &&
			h.tt.HasText(punishmentText("permissionDenied")) &&
			h.tt.HasText("Warned") &&
			!h.tt.HasText(punishmentText("deletePunishmentConfirm"))
	})
	if ids := src.deletedIDs(); len(ids) != 0 {
		t.Fatalf("delete should not have succeeded: %v", ids)
	}
}
