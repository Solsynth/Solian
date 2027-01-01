package ui

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"testing"
	"time"

	"solian/internal/network"
	"solian/locales"

	"src.solsynth.dev/islandui/iuf/ui"
)

// chatExtrasStub implements every chat-extras source interface over
// richChatStub so the form, invites, groups, search and storage pages can be
// exercised without the network.
type chatExtrasStub struct {
	*richChatStub
	room     network.ChatRoom
	created  []network.ChatRoomDraft
	updated  []network.ChatRoomFullUpdate
	updateID string

	invites         []network.ChatMember
	inviteListCalls int
	accepted        []string
	declined        []string

	groupCreated []network.ChatGroupInput
	groupUpdated map[string]network.ChatGroupUpdate
	groupDeleted []string
	movedRoom    string
	movedGroup   *string
	moveCalls    int

	searchQueries []network.ChatSearchQuery
}

func newChatExtrasStub() *chatExtrasStub {
	return &chatExtrasStub{
		richChatStub: sampleRichChatStub(),
		groupUpdated: map[string]network.ChatGroupUpdate{},
	}
}

func (s *chatExtrasStub) GetChatRoom(ctx context.Context, id string) (network.ChatRoom, error) {
	return s.room, nil
}

func (s *chatExtrasStub) CreateChatRoomFull(ctx context.Context, draft network.ChatRoomDraft) (network.ChatRoom, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.created = append(s.created, draft)
	return network.ChatRoom{
		ID: "r-created", Name: draft.Name, Description: draft.Description, Slug: draft.Slug,
		Type: network.ChatRoomTypeGroup, IsPublic: draft.IsPublic, IsCommunity: draft.IsCommunity,
	}, nil
}

func (s *chatExtrasStub) UpdateChatRoomFull(ctx context.Context, id string, update network.ChatRoomFullUpdate) (network.ChatRoom, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.updateID = id
	s.updated = append(s.updated, update)
	room := s.room
	room.ID = id
	if update.Name != nil {
		room.Name = *update.Name
	}
	if update.Description != nil {
		room.Description = *update.Description
	}
	if update.Slug != nil {
		room.Slug = *update.Slug
	}
	if update.IsPublic != nil {
		room.IsPublic = *update.IsPublic
	}
	if update.IsCommunity != nil {
		room.IsCommunity = *update.IsCommunity
	}
	if update.IsReadReceiptsPublic != nil {
		v := *update.IsReadReceiptsPublic
		room.IsReadReceiptsPublic = &v
	}
	return room, nil
}

func (s *chatExtrasStub) ListChatInvites(ctx context.Context) ([]network.ChatMember, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.inviteListCalls++
	return append([]network.ChatMember(nil), s.invites...), nil
}

func (s *chatExtrasStub) removeInviteLocked(roomID string) {
	kept := make([]network.ChatMember, 0, len(s.invites))
	for _, inv := range s.invites {
		if chatInviteRoomID(inv) != roomID {
			kept = append(kept, inv)
		}
	}
	s.invites = kept
}

func (s *chatExtrasStub) AcceptChatInvite(ctx context.Context, roomID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.accepted = append(s.accepted, roomID)
	s.removeInviteLocked(roomID)
	return nil
}

func (s *chatExtrasStub) DeclineChatInvite(ctx context.Context, roomID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.declined = append(s.declined, roomID)
	s.removeInviteLocked(roomID)
	return nil
}

func (s *chatExtrasStub) CreateChatGroup(ctx context.Context, input network.ChatGroupInput) (network.ChatGroup, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.groupCreated = append(s.groupCreated, input)
	group := network.ChatGroup{
		ID: "g-created", Name: input.Name, Color: input.Color, Icon: input.Icon,
		RoomIDs: []string{},
	}
	if input.Order != nil {
		group.Order = *input.Order
	}
	s.groups = append(s.groups, group)
	return group, nil
}

func (s *chatExtrasStub) UpdateChatGroup(ctx context.Context, groupID string, update network.ChatGroupUpdate) (network.ChatGroup, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.groupUpdated[groupID] = update
	for i := range s.groups {
		if s.groups[i].ID != groupID {
			continue
		}
		if update.Name != nil {
			s.groups[i].Name = *update.Name
		}
		if update.Color != nil {
			s.groups[i].Color = *update.Color
		}
		if update.Icon != nil {
			s.groups[i].Icon = *update.Icon
		}
		if update.Order != nil {
			s.groups[i].Order = *update.Order
		}
		return s.groups[i], nil
	}
	return network.ChatGroup{}, nil
}

func (s *chatExtrasStub) DeleteChatGroup(ctx context.Context, groupID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.groupDeleted = append(s.groupDeleted, groupID)
	kept := make([]network.ChatGroup, 0, len(s.groups))
	for _, g := range s.groups {
		if g.ID != groupID {
			kept = append(kept, g)
		}
	}
	s.groups = kept
	return nil
}

func (s *chatExtrasStub) MoveChatRoomToGroup(ctx context.Context, roomID string, groupID *string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.moveCalls++
	s.movedRoom = roomID
	if groupID != nil {
		v := *groupID
		s.movedGroup = &v
	} else {
		s.movedGroup = nil
	}
	for i := range s.groups {
		kept := make([]string, 0, len(s.groups[i].RoomIDs))
		for _, id := range s.groups[i].RoomIDs {
			if id != roomID {
				kept = append(kept, id)
			}
		}
		if groupID != nil && s.groups[i].ID == *groupID {
			kept = append(kept, roomID)
		}
		s.groups[i].RoomIDs = kept
	}
	return nil
}

func (s *chatExtrasStub) SearchChatMessages(ctx context.Context, q network.ChatSearchQuery) (network.ChatSearchPage, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.searchQueries = append(s.searchQueries, q)
	needle := strings.ToLower(strings.TrimSpace(q.Query))
	allowed := map[string]bool{}
	for _, id := range q.RoomIDs {
		allowed[id] = true
	}
	var hits []network.ChatMessage
	for roomID, list := range s.messages {
		if len(allowed) > 0 && !allowed[roomID] {
			continue
		}
		for _, m := range list {
			if strings.Contains(strings.ToLower(m.Content), needle) {
				hits = append(hits, m)
			}
		}
	}
	sort.SliceStable(hits, func(i, j int) bool {
		if !hits[i].CreatedAt.Equal(hits[j].CreatedAt) {
			return hits[i].CreatedAt.After(hits[j].CreatedAt)
		}
		return hits[i].ID > hits[j].ID
	})
	total := len(hits)
	if q.Take <= 0 || q.Offset >= total {
		return network.ChatSearchPage{Total: total}, nil
	}
	end := min(q.Offset+q.Take, total)
	pageHits := hits[q.Offset:end]
	order := []string{}
	grouped := map[string][]network.ChatMessage{}
	for _, m := range pageHits {
		id := m.EffectiveRoomID()
		if _, ok := grouped[id]; !ok {
			order = append(order, id)
		}
		grouped[id] = append(grouped[id], m)
	}
	byID := map[string]network.ChatRoom{}
	for _, r := range s.rooms {
		byID[r.ID] = r
	}
	groups := make([]network.ChatSearchRoomGroup, 0, len(order))
	for _, id := range order {
		groups = append(groups, network.ChatSearchRoomGroup{Room: byID[id], Messages: grouped[id]})
	}
	return network.ChatSearchPage{Groups: groups, Total: total}, nil
}

// The network client implements every chat-extras source interface.
var (
	_ ChatExtrasSource  = (*network.Client)(nil)
	_ ChatGroupSource   = (*network.Client)(nil)
	_ ChatSearchSource  = (*network.Client)(nil)
	_ ChatStorageSource = (*network.Client)(nil)
)

// chatTestTextCount counts how many visible texts equal s.
func chatTestTextCount(tt *ui.Tester, s string) int {
	n := 0
	for _, text := range tt.Texts() {
		if text == s {
			n++
		}
	}
	return n
}

// newChatExtraPageTester renders page directly in a tester root so the page
// can be exercised before route wiring exists.
func newChatExtraPageTester(src *chatExtrasStub, width, height float32, page func(app *App)) (*App, *ui.Tester) {
	app := NewApp(src, network.DefaultServer)
	app.session.Me.Set(&network.CurrentAccount{ID: "u-me", Name: "me", Nick: "Sheep"})
	tt := ui.NewTesterWith(func() { page(app) }, width, height, ui.TesterOptions{Now: testNow})
	return app, tt
}

func TestChatExtrasOpenMethodsPushRoutes(t *testing.T) {
	src := newChatExtrasStub()
	app := NewApp(src, network.DefaultServer)
	app.openChatInvites()
	app.openChatGroups()
	app.openChatSearch("r-dev")
	app.openChatStorage()
	got := app.nav.Router.History()
	want := []string{
		pathExplore, pathChatInvites,
		pathChatGroups, chatSearchPath("r-dev"), pathChatStorage,
	}
	if len(got) != len(want) {
		t.Fatalf("route history = %q, want %q", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("route[%d] = %q, want %q", i, got[i], want[i])
		}
	}
	if got[3] != "/spaces/rooms/r-dev/search" {
		t.Fatalf("search route = %q, want r-dev search path", got[3])
	}
}

// openChatFormInTester mounts the chat shell and opens the create/edit room
// dialog on its store.
func openChatFormInTester(t *testing.T, src *chatExtrasStub, editID string) (*App, *ui.Tester, *chatStore) {
	t.Helper()
	app := NewApp(src, network.DefaultServer)
	app.session.Me.Set(&network.CurrentAccount{ID: "u-me", Name: "me", Nick: "Sheep"})
	tt := ui.NewTesterWith(app.View, 1000, 1100, ui.TesterOptions{Now: testNow})
	t.Cleanup(tt.Close)
	app.openChat()
	pumpUntil(t, tt, "chat shell", func() bool {
		return app.shell.activeChat != nil && tt.HasText("Alice")
	})
	st := app.shell.activeChat
	app.openChatRoomForm(st, editID)
	tt.Frame()
	return app, tt, st
}

func TestChatRoomFormValidationAndCreate(t *testing.T) {
	src := newChatExtrasStub()
	_, tt, st := openChatFormInTester(t, src, "")
	pumpUntil(t, tt, "create dialog", func() bool {
		return st.formOpen.Peek() && tt.HasText(locales.CreateChatRoom()) && tt.HasText(locales.ChatRoomName())
	})
	settleMotion(tt)
	scroll := func(dy float32) {
		tt.Scroll(ui.Point{X: 500, Y: 550}, 0, dy)
		tt.Frame()
	}

	// Empty name is rejected before any request.
	scroll(600)
	if err := tt.Click(locales.Save()); err != nil {
		t.Fatalf("save empty name: %v", err)
	}
	pumpUntil(t, tt, "name required", func() bool { return tt.HasText(locales.ChatRoomNameRequired()) })
	if got := len(src.created); got != 0 {
		t.Fatalf("empty name created %d rooms", got)
	}

	// Fill name and an invalid slug; the slug must be rejected.
	scroll(-600)
	if err := tt.Focus(locales.ChatRoomName()); err != nil {
		t.Fatalf("focus name: %v", err)
	}
	tt.Type("Book Club")
	if err := tt.Focus(locales.ChatRoomSlug()); err != nil {
		t.Fatalf("focus slug: %v", err)
	}
	tt.Type("Bad Slug!")
	scroll(600)
	if err := tt.Click(locales.Save()); err != nil {
		t.Fatalf("save invalid slug: %v", err)
	}
	pumpUntil(t, tt, "slug invalid", func() bool { return tt.HasText(locales.ChatRoomSlugInvalid()) })
	if got := len(src.created); got != 0 {
		t.Fatalf("invalid slug created %d rooms", got)
	}

	// Fix the slug, add a description, flip two visibility switches.
	scroll(-600)
	if err := tt.Focus(locales.ChatRoomSlug()); err != nil {
		t.Fatalf("refocus slug: %v", err)
	}
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("book-club")
	if err := tt.Focus(locales.ChatRoomDescription()); err != nil {
		t.Fatalf("focus description: %v", err)
	}
	tt.Type("Weekly reading")
	scroll(300)
	if err := tt.Click(locales.PublicChat()); err != nil {
		t.Fatalf("toggle public: %v", err)
	}
	if err := tt.Click(locales.CommunityChat()); err != nil {
		t.Fatalf("toggle community: %v", err)
	}
	tt.Frame()
	scroll(600)
	if err := tt.Click(locales.Save()); err != nil {
		t.Fatalf("save valid form: %v", err)
	}
	pumpUntil(t, tt, "room created", func() bool {
		src.mu.Lock()
		defer src.mu.Unlock()
		return len(src.created) == 1 && !st.formOpen.Peek()
	})
	src.mu.Lock()
	draft := src.created[0]
	src.mu.Unlock()
	if draft.Name != "Book Club" || draft.Slug != "book-club" || draft.Description != "Weekly reading" ||
		draft.IsPublic || !draft.IsCommunity || !draft.IsReadReceiptsPublic {
		t.Fatalf("created draft = %+v", draft)
	}
}

func TestChatRoomFormEditLoadsAndPatches(t *testing.T) {
	src := newChatExtrasStub()
	receipts := false
	owner := "u-me"
	src.room = network.ChatRoom{
		ID: "r-dev", Name: "Dev Chat", Slug: "dev", Description: "Old text",
		Type: network.ChatRoomTypeGroup, IsPublic: true, IsCommunity: false,
		AccountID: &owner, IsReadReceiptsPublic: &receipts, Picture: &network.File{ID: "f-pic"},
	}
	_, tt, st := openChatFormInTester(t, src, "r-dev")
	pumpUntil(t, tt, "edit dialog loaded", func() bool {
		return st.formOpen.Peek() && tt.HasText(locales.EditChatRoom()) && tt.HasText("Dev Chat") && tt.HasText("dev")
	})
	settleMotion(tt)

	if err := tt.Focus(locales.ChatRoomName()); err != nil {
		t.Fatalf("focus name: %v", err)
	}
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("Dev Chat 2")
	// Clear the slug entirely.
	if err := tt.Focus(locales.ChatRoomSlug()); err != nil {
		t.Fatalf("focus slug: %v", err)
	}
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Key(0, ui.KeyBackspace)
	tt.Frame()
	tt.Scroll(ui.Point{X: 500, Y: 550}, 0, 700)
	tt.Frame()
	if err := tt.Click(locales.Save()); err != nil {
		t.Fatalf("save edit: %v", err)
	}
	pumpUntil(t, tt, "room updated", func() bool {
		src.mu.Lock()
		defer src.mu.Unlock()
		return len(src.updated) == 1 && !st.formOpen.Peek()
	})
	src.mu.Lock()
	update := src.updated[0]
	id := src.updateID
	src.mu.Unlock()
	if id != "r-dev" {
		t.Fatalf("updated room id = %q", id)
	}
	if update.Name == nil || *update.Name != "Dev Chat 2" {
		t.Fatalf("name update = %v", update.Name)
	}
	if update.Slug == nil || *update.Slug != "" {
		t.Fatalf("slug should be cleared, got %v", update.Slug)
	}
	if update.PictureID == nil || *update.PictureID != "f-pic" {
		t.Fatalf("picture ID should be preserved, got %v", update.PictureID)
	}
	if update.IsPublic == nil || !*update.IsPublic || update.IsCommunity == nil || *update.IsCommunity ||
		update.IsReadReceiptsPublic == nil || *update.IsReadReceiptsPublic {
		t.Fatalf("flag updates = %+v", update)
	}
	if update.Description == nil || *update.Description != "Old text" {
		t.Fatalf("description update = %v", update.Description)
	}
}

func TestChatInvitesAcceptDeclineAndRefresh(t *testing.T) {
	src := newChatExtrasStub()
	src.invites = []network.ChatMember{
		{
			ID: "inv-1", ChatRoomID: "r-dev",
			ChatRoom: &network.ChatRoom{ID: "r-dev", Name: "Solar Dev", Description: "Core chat", Type: network.ChatRoomTypeGroup},
		},
		{
			ID: "inv-2", ChatRoomID: "r-dm",
			ChatRoom: &network.ChatRoom{
				ID: "r-dm", Type: network.ChatRoomTypeDirect,
				Members: []network.ChatMember{
					{AccountID: "u-me"},
					{AccountID: "u-alice", Account: &network.Account{ID: "u-alice", Name: "alice", Nick: "Alice"}},
				},
			},
		},
	}
	_, tt := newChatExtraPageTester(src, 1000, 900, func(app *App) {
		app.chatInvitesPage(func() bool { return false })
	})
	tt.Frame()
	pumpUntil(t, tt, "invites loaded", func() bool {
		return tt.HasText(locales.Invites()) && tt.HasText("Solar Dev") && tt.HasText("Alice") && tt.HasText("Core chat")
	})

	// Refresh re-fetches the list.
	before := src.inviteListCalls
	if err := tt.Click(locales.Refresh()); err != nil {
		t.Fatalf("refresh invites: %v", err)
	}
	pumpUntil(t, tt, "invites refreshed", func() bool { return src.inviteListCalls > before })

	// Accept the first invite (Solar Dev).
	if err := tt.Click(locales.Confirm()); err != nil {
		t.Fatalf("accept invite: %v", err)
	}
	pumpUntil(t, tt, "invite accepted", func() bool {
		src.mu.Lock()
		defer src.mu.Unlock()
		return len(src.accepted) == 1 && src.accepted[0] == "r-dev" &&
			tt.HasText(locales.ChatInviteAccepted()) && !tt.HasText("Solar Dev")
	})

	// Decline the remaining direct-message invite.
	if err := tt.Click(locales.Cancel()); err != nil {
		t.Fatalf("decline invite: %v", err)
	}
	pumpUntil(t, tt, "invite declined", func() bool {
		src.mu.Lock()
		defer src.mu.Unlock()
		return len(src.declined) == 1 && src.declined[0] == "r-dm" &&
			tt.HasText(locales.ChatInviteDeclined()) && tt.HasText(locales.InvitesEmpty())
	})
}

func TestChatGroupsCreateEditDeleteAndMove(t *testing.T) {
	src := newChatExtrasStub()
	src.groups = []network.ChatGroup{
		{ID: "g1", Name: "Work", Color: "#4A90D9", Icon: "work", Order: 0, RoomIDs: []string{"r-dev"}},
		{ID: "g2", Name: "Study", Color: "#7ED321", Icon: "school", Order: 1},
	}
	src.rooms = []network.ChatRoom{
		{ID: "r-dev", Name: "Solar Dev", Type: network.ChatRoomTypeGroup},
		{
			ID: "r-dm", Type: network.ChatRoomTypeDirect,
			Members: []network.ChatMember{
				{AccountID: "u-me"},
				{AccountID: "u-alice", Account: &network.Account{ID: "u-alice", Name: "alice", Nick: "Alice"}},
			},
		},
	}
	_, tt := newChatExtraPageTester(src, 1000, 900, func(app *App) {
		app.chatGroupsPage(func() bool { return false })
	})
	tt.Frame()
	pumpUntil(t, tt, "groups loaded", func() bool {
		return tt.HasText(locales.ChatGroups()) && tt.HasText("Work") && tt.HasText("Study") &&
			tt.HasText("Solar Dev") && tt.HasText(locales.ChatGroupRoomsCount(1))
	})

	// Create a group with a picked color and preset icon.
	if err := tt.Click(locales.ChatGroupCreate()); err != nil {
		t.Fatalf("open create group: %v", err)
	}
	pumpUntil(t, tt, "editor open", func() bool { return tt.HasText(locales.ChatGroupName()) })
	if err := tt.Focus(locales.ChatGroupName()); err != nil {
		t.Fatalf("focus group name: %v", err)
	}
	tt.Type("Reading")
	if err := tt.Click("#F5A623"); err != nil {
		t.Fatalf("pick color: %v", err)
	}
	if err := tt.Click("forum"); err != nil {
		t.Fatalf("pick icon: %v", err)
	}
	tt.Frame()
	if err := tt.Click(locales.Create()); err != nil {
		t.Fatalf("create group: %v", err)
	}
	pumpUntil(t, tt, "group created", func() bool {
		src.mu.Lock()
		defer src.mu.Unlock()
		return len(src.groupCreated) == 1 && tt.HasText("Reading") && !tt.HasText(locales.Cancel())
	})
	src.mu.Lock()
	created := src.groupCreated[0]
	src.mu.Unlock()
	if created.Name != "Reading" || created.Color != "#F5A623" || created.Icon != "forum" ||
		created.Order == nil || *created.Order != 2 {
		t.Fatalf("created group input = %+v", created)
	}

	// Rename and recolor Work.
	editLabel := locales.Edit() + " · Work"
	if err := tt.Click(editLabel); err != nil {
		t.Fatalf("open edit group: %v", err)
	}
	pumpUntil(t, tt, "edit dialog", func() bool { return tt.HasText(locales.ChatGroupEdit()) })
	if err := tt.Focus(locales.ChatGroupName()); err != nil {
		t.Fatalf("focus edit name: %v", err)
	}
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("Work Stuff")
	if err := tt.Click("#14B8A6"); err != nil {
		t.Fatalf("pick new color: %v", err)
	}
	tt.Frame()
	if err := tt.Click(locales.Save()); err != nil {
		t.Fatalf("save group edit: %v", err)
	}
	pumpUntil(t, tt, "group edited", func() bool {
		src.mu.Lock()
		defer src.mu.Unlock()
		_, ok := src.groupUpdated["g1"]
		return ok && tt.HasText("Work Stuff") && !tt.HasText(locales.ChatGroupEdit()) && !tt.HasText(locales.Cancel())
	})
	src.mu.Lock()
	upd := src.groupUpdated["g1"]
	src.mu.Unlock()
	if upd.Name == nil || *upd.Name != "Work Stuff" || upd.Color == nil || *upd.Color != "#14B8A6" ||
		upd.Icon == nil || *upd.Icon != "work" {
		t.Fatalf("group update = %+v", upd)
	}

	// Delete Study with confirmation.
	deleteLabel := locales.Delete() + " · Study"
	if err := tt.Click(deleteLabel); err != nil {
		t.Fatalf("open delete group: %v", err)
	}
	pumpUntil(t, tt, "delete confirm", func() bool { return tt.HasText(locales.ChatGroupDeleteHint()) })
	if err := tt.Click(locales.Delete()); err != nil {
		t.Fatalf("confirm delete group: %v", err)
	}
	pumpUntil(t, tt, "group deleted", func() bool {
		src.mu.Lock()
		defer src.mu.Unlock()
		return len(src.groupDeleted) == 1 && src.groupDeleted[0] == "g2" && !tt.HasText("Study") &&
			!tt.HasText(locales.ChatGroupDeleteHint()) && !tt.HasText(locales.Cancel())
	})

	// Move Solar Dev into Reading, then back to Ungrouped.
	if err := tt.Click(locales.ChatGroupMove()); err != nil {
		t.Fatalf("open move dialog: %v", err)
	}
	pumpUntil(t, tt, "move dialog", func() bool {
		return tt.HasText(locales.ChatGroupUngrouped()) && tt.HasText("Reading")
	})
	if err := tt.Click("Reading"); err != nil {
		t.Fatalf("move to Reading: %v", err)
	}
	pumpUntil(t, tt, "room moved", func() bool {
		src.mu.Lock()
		defer src.mu.Unlock()
		return src.moveCalls == 1 && src.movedRoom == "r-dev" &&
			src.movedGroup != nil && *src.movedGroup == "g-created"
	})
	// The dialog closes and the reloaded room row stops naming Work Stuff:
	// only the group row keeps that label.
	pumpUntil(t, tt, "move dialog closed", func() bool {
		return chatTestTextCount(tt, "Work Stuff") == 1
	})

	if err := tt.Click(locales.ChatGroupMove()); err != nil {
		t.Fatalf("reopen move dialog: %v", err)
	}
	pumpUntil(t, tt, "move dialog reopened", func() bool { return tt.HasText(locales.ChatGroupUngrouped()) })
	if err := tt.Click(locales.ChatGroupUngrouped()); err != nil {
		t.Fatalf("move to ungrouped: %v", err)
	}
	pumpUntil(t, tt, "room ungrouped", func() bool {
		src.mu.Lock()
		defer src.mu.Unlock()
		return src.moveCalls == 2 && src.movedRoom == "r-dev" && src.movedGroup == nil
	})
}

func TestChatSearchQueryFilterAndPaging(t *testing.T) {
	src := newChatExtrasStub()
	src.rooms = []network.ChatRoom{
		{ID: "r-dev", Name: "Solar Dev", Type: network.ChatRoomTypeGroup},
		{ID: "r-game", Name: "Game Room", Type: network.ChatRoomTypeGroup},
	}
	alice := &network.ChatMember{ID: "mem-alice", AccountID: "u-alice", Account: &network.Account{ID: "u-alice", Name: "alice", Nick: "Alice"}}
	bob := &network.ChatMember{ID: "mem-bob", AccountID: "u-bob", Account: &network.Account{ID: "u-bob", Name: "bob", Nick: "Bob"}}
	base := time.Date(2027, 1, 1, 10, 0, 0, 0, time.UTC)
	for i := range 23 {
		src.messages["r-dev"] = append(src.messages["r-dev"], network.ChatMessage{
			ID: fmt.Sprintf("dev-%02d", i), ChatRoomID: "r-dev", Type: "text",
			Content: fmt.Sprintf("hello dev %d", i), Sender: alice,
			CreatedAt: base.Add(time.Duration(i) * time.Minute),
		})
	}
	for i := range 3 {
		src.messages["r-game"] = append(src.messages["r-game"], network.ChatMessage{
			ID: fmt.Sprintf("game-%02d", i), ChatRoomID: "r-game", Type: "text",
			Content: fmt.Sprintf("hello game %d", i), Sender: bob,
			CreatedAt: base.Add(time.Duration(30+i) * time.Minute),
		})
	}

	_, tt := newChatExtraPageTester(src, 1000, 2200, func(app *App) {
		app.chatSearchPage("", func() bool { return false })
	})
	tt.Frame()
	pumpUntil(t, tt, "search idle", func() bool {
		return tt.HasText(locales.ChatSearchTitle()) && tt.HasText(locales.ChatSearchIdleTitle())
	})

	if err := tt.Focus(locales.ChatSearchPlaceholder()); err != nil {
		t.Fatalf("focus search: %v", err)
	}
	tt.Type("hello")
	if err := tt.Click(locales.NavSearch()); err != nil {
		t.Fatalf("run search: %v", err)
	}
	pumpUntil(t, tt, "results paged to the end", func() bool {
		src.mu.Lock()
		defer src.mu.Unlock()
		return len(src.searchQueries) == 2 &&
			tt.HasText(locales.ChatSearchMatches(26)) && tt.HasText("hello dev 22") &&
			tt.HasText("hello game 2") && tt.HasText("Alice") && tt.HasText("Bob") &&
			tt.HasText("Game Room") && tt.HasText("hello dev 0")
	})
	src.mu.Lock()
	if len(src.searchQueries) != 2 {
		src.mu.Unlock()
		t.Fatalf("search queries = %d, want 2", len(src.searchQueries))
	}
	q := src.searchQueries[0]
	second := src.searchQueries[1]
	src.mu.Unlock()
	if q.Query != "hello" || q.Offset != 0 || q.Take != chatSearchPageSize || len(q.RoomIDs) != 0 {
		t.Fatalf("first search query = %+v", q)
	}
	if second.Offset != 20 || tt.HasText(locales.ChatLoadOlder()) {
		t.Fatalf("second search query = %+v; load-more button should be gone", second)
	}

	// Restrict to one room through the filter chip; the query re-runs.
	if err := tt.Click("Game Room"); err != nil {
		t.Fatalf("filter room: %v", err)
	}
	pumpUntil(t, tt, "room-filtered results", func() bool {
		src.mu.Lock()
		defer src.mu.Unlock()
		if len(src.searchQueries) != 3 {
			return false
		}
		last := src.searchQueries[2]
		return len(last.RoomIDs) == 1 && last.RoomIDs[0] == "r-game" && last.Offset == 0 &&
			tt.HasText(locales.ChatSearchMatches(3)) && tt.HasText("hello game 0") &&
			!tt.HasText("hello dev 22")
	})

	// A query with no matches shows the empty state.
	if err := tt.Focus(locales.ChatSearchPlaceholder()); err != nil {
		t.Fatalf("refocus search: %v", err)
	}
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("zzzz")
	if err := tt.Click(locales.NavSearch()); err != nil {
		t.Fatalf("run empty search: %v", err)
	}
	pumpUntil(t, tt, "no results", func() bool {
		return tt.HasText(locales.NoMessagesFound()) && tt.HasText(locales.ChatSearchNoResultsBody())
	})
}

func TestChatStorageCountsAndExport(t *testing.T) {
	src := newChatExtrasStub()
	src.rooms = []network.ChatRoom{
		{ID: "r-dev", Name: "Solar Dev", Type: network.ChatRoomTypeGroup, EncryptionMode: 0},
		{
			ID: "r-dm", Type: network.ChatRoomTypeDirect,
			Members: []network.ChatMember{
				{AccountID: "u-me"},
				{AccountID: "u-alice", Account: &network.Account{ID: "u-alice", Name: "alice", Nick: "Alice"}},
			},
		},
		{ID: "r-quiet", Name: "Quiet Room", Type: network.ChatRoomTypeGroup},
	}
	alice := &network.ChatMember{ID: "mem-alice", AccountID: "u-alice", Account: &network.Account{ID: "u-alice", Name: "alice", Nick: "Alice"}}
	base := time.Date(2027, 1, 1, 10, 0, 0, 0, time.UTC)
	src.messages = map[string][]network.ChatMessage{
		"r-dev": {
			{ID: "m1", ChatRoomID: "r-dev", Type: "text", Content: "alpha", SenderID: "mem-alice", Sender: alice, CreatedAt: base},
			{ID: "m2", ChatRoomID: "r-dev", Type: "text", Content: "beta \"quoted\"", SenderID: "mem-alice", Sender: alice, CreatedAt: base.Add(time.Minute)},
		},
		"r-dm": {
			{ID: "m3", ChatRoomID: "r-dm", Type: "text", Content: "gamma", SenderID: "mem-alice", Sender: alice, CreatedAt: base.Add(2 * time.Minute)},
		},
	}

	_, tt := newChatExtraPageTester(src, 1000, 900, func(app *App) {
		app.chatStoragePage(func() bool { return false })
	})
	tt.Frame()
	pumpUntil(t, tt, "storage stats loaded", func() bool {
		return tt.HasText(locales.SettingsChatRoomStorage()) && tt.HasText(locales.SettingsTotalMessages()) &&
			tt.HasText("3") && tt.HasText(locales.SettingsMessageCount(2)) &&
			tt.HasText(locales.SettingsMessageCount(1)) && tt.HasText("Solar Dev") &&
			tt.HasText("Alice") && !tt.HasText("Quiet Room")
	})

	// Export Solar Dev as JSON: rows come out chronologically.
	exportDev := locales.SettingsExportChat() + " · Solar Dev"
	if err := tt.Click(exportDev); err != nil {
		t.Fatalf("open export dialog: %v", err)
	}
	pumpUntil(t, tt, "export dialog", func() bool {
		return tt.HasText(locales.SettingsExportJsonDesc()) && tt.HasText(locales.SettingsExportCsvDesc())
	})
	if err := tt.Click("JSON"); err != nil {
		t.Fatalf("export json: %v", err)
	}
	pumpUntil(t, tt, "json copied", func() bool {
		return strings.HasPrefix(strings.TrimSpace(tt.Clipboard()), "[") && tt.HasText(locales.CopiedToClipboard())
	})
	var rows []chatStorageExportMessage
	if err := json.Unmarshal([]byte(tt.Clipboard()), &rows); err != nil {
		t.Fatalf("exported JSON invalid: %v", err)
	}
	if len(rows) != 2 || rows[0].Content != "alpha" || rows[1].Content != "beta \"quoted\"" {
		t.Fatalf("exported rows = %+v", rows)
	}
	if rows[0].Sender != "Alice" || rows[0].RoomID != "r-dev" || rows[0].ID != "m1" {
		t.Fatalf("exported row metadata = %+v", rows[0])
	}

	// Export Solar Dev as CSV.
	if err := tt.Click(exportDev); err != nil {
		t.Fatalf("open export dialog again: %v", err)
	}
	pumpUntil(t, tt, "export dialog again", func() bool {
		return tt.HasText(locales.SettingsExportCsvDesc())
	})
	if err := tt.Click("CSV"); err != nil {
		t.Fatalf("export csv: %v", err)
	}
	pumpUntil(t, tt, "csv copied", func() bool {
		return strings.HasPrefix(tt.Clipboard(), "ID,") && tt.HasText(locales.CopiedToClipboard())
	})
	csvOut := tt.Clipboard()
	if strings.Count(strings.TrimSpace(csvOut), "\n") != 2 {
		t.Fatalf("csv should have a header and two rows, got %q", csvOut)
	}
	if !strings.Contains(csvOut, "alpha") || !strings.Contains(csvOut, `"beta ""quoted"""`) {
		t.Fatalf("csv rows = %q", csvOut)
	}
}
