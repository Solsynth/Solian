package ui

import (
	"context"
	"sync"
	"testing"

	"solian/internal/network"
	"solian/locales"

	"src.solsynth.dev/islandui/iuf/ui"
)

type chatDetailStub struct {
	*richChatStub
	dmu         sync.Mutex
	room        network.ChatRoom
	members     []network.ChatMember
	identity    network.ChatMember
	fullUpdated []network.ChatRoomFullUpdate
	created     []network.ChatRoomDraft
	notifyLevel int
	notifySet   bool
	nick        string
	nickSet     bool
	invited     string
	removed     string
	deleted     bool
	left        bool
}

func newChatDetailStub() *chatDetailStub {
	owner := "u-me"
	room := network.ChatRoom{
		ID: "r-dev", Name: "Dev Chat", Slug: "dev", Description: "Talk about code",
		Type: network.ChatRoomTypeGroup, IsPublic: true, AccountID: &owner,
		IsReadReceiptsPublic: new(bool), CreatedAt: testNow, UpdatedAt: testNow,
	}
	*room.IsReadReceiptsPublic = true
	base := sampleRichChatStub()
	base.rooms = []network.ChatRoom{room}
	return &chatDetailStub{
		richChatStub: base,
		room:         room,
		identity:     network.ChatMember{ID: "mem-me", ChatRoomID: "r-dev", AccountID: "u-me", Notify: 0, Account: &network.Account{ID: "u-me", Name: "me", Nick: "Sheep"}},
		members: []network.ChatMember{
			{ID: "mem-me", ChatRoomID: "r-dev", AccountID: "u-me", Account: &network.Account{ID: "u-me", Name: "me", Nick: "Sheep"}},
			{ID: "mem-alice", ChatRoomID: "r-dev", AccountID: "u-alice", Account: &network.Account{ID: "u-alice", Name: "alice", Nick: "Alice"}},
		},
	}
}

func (s *chatDetailStub) GetChatRoom(ctx context.Context, id string) (network.ChatRoom, error) {
	s.dmu.Lock()
	defer s.dmu.Unlock()
	return s.room, nil
}
func (s *chatDetailStub) CreateChatRoomFull(ctx context.Context, draft network.ChatRoomDraft) (network.ChatRoom, error) {
	s.dmu.Lock()
	defer s.dmu.Unlock()
	s.created = append(s.created, draft)
	return network.ChatRoom{
		ID: "r-created", Name: draft.Name, Description: draft.Description, Slug: draft.Slug,
		Type: network.ChatRoomTypeGroup, IsPublic: draft.IsPublic, IsCommunity: draft.IsCommunity,
	}, nil
}
func (s *chatDetailStub) UpdateChatRoomFull(ctx context.Context, id string, update network.ChatRoomFullUpdate) (network.ChatRoom, error) {
	s.dmu.Lock()
	defer s.dmu.Unlock()
	s.fullUpdated = append(s.fullUpdated, update)
	if update.Name != nil {
		s.room.Name = *update.Name
	}
	if update.Description != nil {
		s.room.Description = *update.Description
	}
	if update.Slug != nil {
		s.room.Slug = *update.Slug
	}
	if update.IsPublic != nil {
		s.room.IsPublic = *update.IsPublic
	}
	if update.IsCommunity != nil {
		s.room.IsCommunity = *update.IsCommunity
	}
	if update.IsReadReceiptsPublic != nil {
		v := *update.IsReadReceiptsPublic
		s.room.IsReadReceiptsPublic = &v
	}
	return s.room, nil
}
func (s *chatDetailStub) ListChatInvites(ctx context.Context) ([]network.ChatMember, error) {
	return nil, nil
}
func (s *chatDetailStub) AcceptChatInvite(ctx context.Context, roomID string) error  { return nil }
func (s *chatDetailStub) DeclineChatInvite(ctx context.Context, roomID string) error { return nil }
func (s *chatDetailStub) DeleteChatRoom(ctx context.Context, id string) error {
	s.dmu.Lock()
	defer s.dmu.Unlock()
	s.deleted = true
	return nil
}
func (s *chatDetailStub) LeaveChatRoom(ctx context.Context, id string) error {
	s.dmu.Lock()
	defer s.dmu.Unlock()
	s.left = true
	return nil
}
func (s *chatDetailStub) ListChatRoomMembers(ctx context.Context, id string, offset, take int) ([]network.ChatMember, int, error) {
	s.dmu.Lock()
	defer s.dmu.Unlock()
	return append([]network.ChatMember(nil), s.members...), len(s.members), nil
}
func (s *chatDetailStub) RemoveChatRoomMember(ctx context.Context, roomID, accountID string) error {
	s.dmu.Lock()
	defer s.dmu.Unlock()
	s.removed = accountID
	return nil
}
func (s *chatDetailStub) UpdateChatMemberNotify(ctx context.Context, roomID string, level int) (network.ChatMember, error) {
	s.dmu.Lock()
	defer s.dmu.Unlock()
	s.notifyLevel = level
	s.notifySet = true
	s.identity.Notify = level
	return s.identity, nil
}
func (s *chatDetailStub) UpdateChatMemberProfile(ctx context.Context, roomID, nick string) (network.ChatMember, error) {
	s.dmu.Lock()
	defer s.dmu.Unlock()
	s.nick = nick
	s.nickSet = true
	s.identity.Nick = nick
	return s.identity, nil
}
func (s *chatDetailStub) InviteChatMember(ctx context.Context, roomID, accountID string) (network.ChatMember, error) {
	s.dmu.Lock()
	defer s.dmu.Unlock()
	s.invited = accountID
	bob := network.ChatMember{ID: "mem-bob", ChatRoomID: roomID, AccountID: accountID, Account: &network.Account{ID: accountID, Name: "bob", Nick: "Bob"}}
	s.members = append(s.members, bob)
	return bob, nil
}
func (s *chatDetailStub) SearchAccounts(ctx context.Context, query string, offset, take int) (network.AccountSearchPage, error) {
	if query == "" {
		return network.AccountSearchPage{}, nil
	}
	return network.AccountSearchPage{Accounts: []network.Account{{ID: "u-bob", Name: "bob", Nick: "Bob"}}, Total: 1}, nil
}

// clickRoleTab clicks the first tab-role element whose accessible name is
// name, avoiding same-named buttons such as the room header's "more" action.
func clickRoleTab(t *testing.T, tt *ui.Tester, name string) {
	t.Helper()
	for _, ai := range tt.AccessAll() {
		if ai.Name == name && ai.Role == ui.RoleTab {
			tt.ClickAt(ai.Bounds.Center())
			return
		}
	}
	t.Fatalf("tab %q not found", name)
}

func TestChatRoomDetailSettingsInviteAndDelete(t *testing.T) {
	src := newChatDetailStub()
	app := NewApp(src, network.DefaultServer)
	app.session.Me.Set(&network.CurrentAccount{ID: "u-me", Name: "me", Nick: "Sheep"})
	app.replaceRoute(chatRoomPath("r-dev"))
	tt := ui.NewTesterWith(app.View, 1280, 900, ui.TesterOptions{Now: testNow})
	defer tt.Close()
	pumpUntil(t, tt, "room messages", func() bool {
		return tt.HasText("Chat port is ready for review.") && tt.HasText(locales.ChatRoomInfo())
	})
	settleMotion(tt)

	// The header's more button opens the right sidebar, which shows the room
	// info directly.
	if err := tt.Click(locales.ChatRoomInfo()); err != nil {
		t.Fatalf("open info sidebar: %v", err)
	}
	pumpUntil(t, tt, "sidebar info", func() bool {
		return tt.HasText("Talk about code") && tt.HasText(locales.EditChatRoom())
	})
	settleMotion(tt)

	// Edit dialog: preferences and room settings.
	if err := tt.Click(locales.EditChatRoom()); err != nil {
		t.Fatalf("open edit dialog: %v", err)
	}
	pumpUntil(t, tt, "edit dialog loaded", func() bool {
		return tt.HasText(locales.ChatNotifyLevel()) && tt.HasText(locales.ChatRoomName())
	})
	settleMotion(tt)

	// Notification level.
	if err := tt.Click(locales.ChatNotifyLevelMention()); err != nil {
		t.Fatalf("set notify level: %v", err)
	}
	pumpUntil(t, tt, "notify updated", func() bool {
		src.dmu.Lock()
		defer src.dmu.Unlock()
		return src.notifySet && src.notifyLevel == 1 && tt.HasText(locales.ChatNotifyLevelSaved())
	})

	// Chat nickname.
	if err := tt.Focus(locales.Nickname()); err != nil {
		t.Fatalf("focus nickname: %v", err)
	}
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("Boss")
	if err := tt.Click(locales.Save()); err != nil {
		t.Fatalf("save nickname: %v", err)
	}
	pumpUntil(t, tt, "nickname saved", func() bool {
		src.dmu.Lock()
		defer src.dmu.Unlock()
		return src.nickSet && src.nick == "Boss" && tt.HasText(locales.ChatNicknameSaved())
	})

	// Read receipts switch and room save at the bottom of the dialog.
	before := *src.room.IsReadReceiptsPublic
	tt.Scroll(ui.Point{X: 640, Y: 450}, 0, 700)
	tt.Frame()
	if err := tt.Click(locales.ReadReceiptsPublic()); err != nil {
		t.Fatalf("toggle read receipts: %v", err)
	}
	tt.Frame()
	tt.Scroll(ui.Point{X: 640, Y: 450}, 0, 700)
	tt.Frame()
	if err := tt.Click(locales.Save()); err != nil {
		t.Fatalf("save room: %v", err)
	}
	pumpUntil(t, tt, "room updated", func() bool {
		src.dmu.Lock()
		defer src.dmu.Unlock()
		if len(src.fullUpdated) == 0 {
			return false
		}
		last := src.fullUpdated[len(src.fullUpdated)-1]
		return last.IsReadReceiptsPublic != nil && *last.IsReadReceiptsPublic == !before &&
			tt.HasText(locales.ChatRoomUpdated())
	})
	settleMotion(tt)

	// Reopen the sidebar and switch to the Members tab: full member list.
	if err := tt.Click(locales.ChatRoomInfo()); err != nil {
		t.Fatalf("reopen info sidebar: %v", err)
	}
	pumpUntil(t, tt, "sidebar reopened", func() bool { return tt.HasText(locales.EditChatRoom()) })
	settleMotion(tt)
	if err := tt.Click(locales.ChatMembers()); err != nil {
		t.Fatalf("switch to Members tab: %v", err)
	}
	pumpUntil(t, tt, "full member list", func() bool {
		return tt.HasText(locales.ChatMembers()+" (2)") && tt.HasText("@alice") && tt.HasText("@me")
	})
	settleMotion(tt)

	// Invite a member through account search.
	if err := tt.Click(locales.ChatInviteMember()); err != nil {
		t.Fatalf("open invite: %v", err)
	}
	pumpUntil(t, tt, "invite dialog", func() bool { return tt.HasText(locales.ChatInviteMemberPlaceholder()) })
	if err := tt.Focus(locales.ChatInviteMemberPlaceholder()); err != nil {
		t.Fatalf("focus invite search: %v", err)
	}
	tt.Type("bob")
	pumpUntil(t, tt, "search results", func() bool { return tt.HasText("Bob") })
	if err := tt.Click("Bob"); err != nil {
		t.Fatalf("invite bob: %v", err)
	}
	pumpUntil(t, tt, "invited", func() bool {
		src.dmu.Lock()
		defer src.dmu.Unlock()
		return src.invited == "u-bob" && tt.HasText(locales.ChatInviteSent())
	})
	settleMotion(tt)
	pumpUntil(t, tt, "members reloaded", func() bool {
		return tt.HasText(locales.ChatMembers() + " (3)")
	})
	settleMotion(tt)

	// Delete the room (owner) from the edit dialog.
	clickRoleTab(t, tt, locales.ChatRoomInfo())
	settleMotion(tt)
	if err := tt.Click(locales.EditChatRoom()); err != nil {
		t.Fatalf("open edit dialog for delete: %v", err)
	}
	pumpUntil(t, tt, "edit dialog reopened", func() bool {
		return tt.HasText(locales.ChatNotifyLevel()) && tt.HasText(locales.ChatRoomName())
	})
	settleMotion(tt)
	tt.Scroll(ui.Point{X: 640, Y: 450}, 0, 1600)
	tt.Frame()
	for i := 0; i < 300 && tt.HasText(locales.ChatInviteSent()); i++ {
		tt.Frame()
	}
	if err := tt.Click(locales.DeleteChatRoom()); err != nil {
		t.Fatalf("open delete confirm: %v", err)
	}
	pumpUntil(t, tt, "delete confirm", func() bool { return tt.HasText(locales.DeleteChatRoomHint()) })
	if err := tt.Click(locales.DeleteChatRoom()); err != nil {
		t.Fatalf("confirm delete: %v", err)
	}
	pumpUntil(t, tt, "room deleted", func() bool {
		src.dmu.Lock()
		defer src.dmu.Unlock()
		return src.deleted && !tt.HasText(locales.ChatRoomDetails()) && tt.HasText(locales.ChatRoomDeleted())
	})
}
