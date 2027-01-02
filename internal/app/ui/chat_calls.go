package ui

import (
	"context"
	"strings"
	"time"

	"solian/internal/network"
	"solian/locales"

	"src.solsynth.dev/islandui/iuf/blueprints/iui"
	"src.solsynth.dev/islandui/iuf/icons"
	s "src.solsynth.dev/islandui/iuf/style"
	"src.solsynth.dev/islandui/iuf/ui"
)

// ChatCallSource is the room call management API surface: LightHouse's
// messager realtime module under /messager/chat/realtime. It covers call
// records, participants, invites and moderation (mute/unmute/kick); the
// media itself runs over LiveKit using the credentials JoinChatCall returns
// (see callManager). *network.Client implements it.
type ChatCallSource interface {
	GetChatCall(ctx context.Context, roomID string) (network.ChatCall, error)
	StartChatCall(ctx context.Context, roomID string) (network.ChatCall, error)
	JoinChatCall(ctx context.Context, roomID string) (network.ChatCallJoin, error)
	LeaveChatCall(ctx context.Context, roomID string) error
	ListChatCallParticipants(ctx context.Context, roomID string) ([]network.ChatCallParticipant, error)
	ListActiveChatCalls(ctx context.Context) (map[string]network.ChatCallSummary, error)
	InviteToChatCall(ctx context.Context, roomID, accountID string) error
	KickFromChatCall(ctx context.Context, roomID, accountID string, req *network.ChatCallKickRequest) error
	MuteChatCallParticipant(ctx context.Context, roomID, accountID string) error
	UnmuteChatCallParticipant(ctx context.Context, roomID, accountID string) error
}

// ChatCallMembersSource lists a room's members for the call invite picker.
// *network.Client implements it through ChatDetailSource.
type ChatCallMembersSource interface {
	ListChatRoomMembers(ctx context.Context, id string, offset, take int) ([]network.ChatMember, int, error)
}

// ChatCallRoomSource resolves a room's title and avatar for the call page.
type ChatCallRoomSource interface {
	GetChatRoom(ctx context.Context, id string) (network.ChatRoom, error)
}

// Compile-time proof the production client satisfies the call sources.
var (
	_ ChatCallSource        = (*network.Client)(nil)
	_ ChatCallMembersSource = (*network.Client)(nil)
	_ ChatCallRoomSource    = (*network.Client)(nil)
)

const (
	// chatCallPollInterval refreshes the open call and its participants while
	// the call page shows the room's server-side call state before joining.
	chatCallPollInterval = 8 * time.Second
	// chatCallBannerInterval refreshes the room banner's active-call status.
	chatCallBannerInterval = 15 * time.Second
	chatCallMemberTake     = 100
	chatCallInviteQueryKey = "invite"
)

// chatCallPath is the route of roomID's call page.
func chatCallPath(roomID string) string {
	return pathChat + "/rooms/" + pathSegment(strings.TrimSpace(roomID)) + "/call"
}

// openChatCall opens roomID's call: the call page when this session is
// already joining or in that call, otherwise the Join Call sheet over the
// current page.
func (a *App) openChatCall(roomID string) {
	roomID = strings.TrimSpace(roomID)
	if roomID == "" {
		return
	}
	if a.calls.starting(roomID) {
		a.pushRoute(chatCallPath(roomID))
		return
	}
	a.openChatCallJoin(roomID)
}

// openChatCallInvite opens the call page for roomID with the invite picker
// already showing.
func (a *App) openChatCallInvite(roomID string) {
	a.pushRoute(chatCallPath(roomID) + "?" + chatCallInviteQueryKey + "=1")
}

// chatCallParticipantAccountID returns the participant's account ID, from the
// explicit field or the hydrated profile.
func chatCallParticipantAccountID(p network.ChatCallParticipant) string {
	if p.AccountID != nil && strings.TrimSpace(*p.AccountID) != "" {
		return strings.TrimSpace(*p.AccountID)
	}
	if p.Profile != nil && strings.TrimSpace(p.Profile.AccountID) != "" {
		return strings.TrimSpace(p.Profile.AccountID)
	}
	return ""
}

// chatCallParticipantKey is the stable local key for one participant:
// identity first, then account ID, then name.
func chatCallParticipantKey(p network.ChatCallParticipant) string {
	if id := strings.TrimSpace(p.Identity); id != "" {
		return id
	}
	if acct := chatCallParticipantAccountID(p); acct != "" {
		return "account:" + acct
	}
	return "name:" + chatCallNormalize(p.Name)
}

func chatCallNormalize(value string) string {
	return strings.ToLower(strings.TrimSpace(value))
}

// chatCallParticipantName resolves the participant's visible name: hydrated
// room-member display name first, then the provider's participant name.
func chatCallParticipantName(p network.ChatCallParticipant) string {
	if p.Profile != nil {
		if name := strings.TrimSpace(p.Profile.DisplayName()); name != "" {
			return name
		}
	}
	if name := strings.TrimSpace(p.Name); name != "" {
		return name
	}
	if acct := chatCallParticipantAccountID(p); acct != "" {
		return acct
	}
	if id := strings.TrimSpace(p.Identity); id != "" {
		return id
	}
	return locales.UnknownPublisher()
}

func chatCallParticipantHandle(p network.ChatCallParticipant) string {
	if p.Profile != nil {
		return p.Profile.Handle()
	}
	return ""
}

func chatCallParticipantPictureURL(server string, p network.ChatCallParticipant) string {
	if p.Profile == nil {
		return ""
	}
	return chatMemberPictureURL(server, p.Profile)
}

// chatCallParticipantIsHost reports whether the participant is the room's
// host, matching the server's isRoomAdmin rule: the room owner, or the call's
// sender when no owner applies.
func chatCallParticipantIsHost(p network.ChatCallParticipant, call *network.ChatCall, room *network.ChatRoom) bool {
	acct := chatCallParticipantAccountID(p)
	if acct == "" {
		return false
	}
	if room != nil && room.AccountID != nil && strings.TrimSpace(*room.AccountID) == acct {
		return true
	}
	if call != nil && call.Sender != nil && strings.TrimSpace(call.Sender.AccountID) == acct {
		return true
	}
	return false
}

// chatCallRows returns the participant rows to draw: the server's active
// participants plus a local self row once this session joined the call.
func chatCallRows(participants []network.ChatCallParticipant, joined bool, myID, myName string) []network.ChatCallParticipant {
	rows := append([]network.ChatCallParticipant(nil), participants...)
	if !joined || myID == "" {
		return rows
	}
	for _, p := range rows {
		if chatCallParticipantAccountID(p) == myID {
			return rows
		}
	}
	acct := myID
	name := strings.TrimSpace(myName)
	if name == "" {
		name = locales.You()
	}
	return append(rows, network.ChatCallParticipant{
		Identity:  "local:" + myID,
		Name:      name,
		AccountID: &acct,
	})
}

// chatCallMemberInCall mirrors Solian's _isMemberAlreadyInCall: a room member
// counts as in the call when their account, username or nickname matches a
// participant's identity, name or account ID.
func chatCallMemberInCall(member network.ChatMember, participants []network.ChatCallParticipant) bool {
	active := make(map[string]bool, len(participants)*3)
	for _, p := range participants {
		for _, value := range []string{p.Identity, p.Name, chatCallParticipantAccountID(p)} {
			if n := chatCallNormalize(value); n != "" {
				active[n] = true
			}
		}
	}
	candidates := []string{member.AccountID, member.Username, member.Nick}
	if member.Account != nil {
		candidates = append(candidates, member.Account.ID, member.Account.Name, member.Account.Nick)
	}
	for _, value := range candidates {
		if n := chatCallNormalize(value); n != "" && active[n] {
			return true
		}
	}
	return false
}

// chatCallInviteCandidates lists the room's joined members that may still be
// invited: not me, not gone, and not already in the call.
func chatCallInviteCandidates(members []network.ChatMember, participants []network.ChatCallParticipant, myID string) []network.ChatMember {
	out := make([]network.ChatMember, 0, len(members))
	for i := range members {
		member := members[i]
		if strings.TrimSpace(member.AccountID) == "" || member.AccountID == myID {
			continue
		}
		if member.LeaveAt != nil || member.JoinedAt == nil {
			continue
		}
		if chatCallMemberInCall(member, participants) {
			continue
		}
		out = append(out, member)
	}
	return out
}

// filterChatCallMembers filters invite candidates by a case-insensitive
// match on display name, handle or username.
func filterChatCallMembers(members []network.ChatMember, query string) []network.ChatMember {
	q := chatCallNormalize(query)
	if q == "" {
		return members
	}
	out := make([]network.ChatMember, 0, len(members))
	for i := range members {
		member := members[i]
		haystack := []string{member.DisplayName(), member.Username, member.Nick}
		if member.Account != nil {
			haystack = append(haystack, member.Account.Name, member.Account.Nick, member.Account.DisplayName())
		}
		for _, value := range haystack {
			if strings.Contains(chatCallNormalize(value), q) {
				out = append(out, member)
				break
			}
		}
	}
	return out
}

// chatCallRoomBanner renders a floating call strip over the room pane while
// the room has participants in its call, with a Join (or Return) button. It
// polls LightHouse's active-call summary; errors and the absence of an active
// call hide the strip.
func (a *App) chatCallRoomBanner(roomID string) {
	host := ui.Box().Style(s.Of(
		s.Position(s.Absolute), s.Top(70), s.Left(0), s.Right(0), s.ZIndex(35),
		s.Align(s.Center),
	)).PassThrough(true)
	host.Children(func() {
		a.chatCallBannerContent(roomID)
	})
}

func (a *App) chatCallBannerContent(roomID string) {
	roomID = strings.TrimSpace(roomID)
	src, ok := a.session.Source.(ChatCallSource)
	authed := strings.TrimSpace(a.session.Token) != "" || (ok && a.session.Source != nil && isStubSource(a.session.Source))
	if !ok || !authed || roomID == "" {
		return
	}
	c := ui.Current()
	summary := ui.NewSignalFunc[*network.ChatCallSummary](nil, nil)

	ctx, cancel := context.WithCancel(context.Background())
	ui.OnCleanup(cancel)

	refresh := func() {
		go func() {
			active, err := src.ListActiveChatCalls(ctx)
			if err != nil {
				return
			}
			var found *network.ChatCallSummary
			if s, ok := active[roomID]; ok && s.ParticipantCount > 0 {
				cp := s
				found = &cp
			}
			c.Post(func() {
				if ctx.Err() != nil {
					return
				}
				summary.Set(found)
			})
		}()
	}
	refresh()
	go func() {
		ticker := time.NewTicker(chatCallBannerInterval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				refresh()
			}
		}
	}()

	ui.Dynamic(func() {
		active := summary.Get()
		if active == nil {
			return
		}
		snap := a.calls.state.Get()
		if snap != nil && snap.RoomID == roomID && snap.Active() {
			// The minimized call dock already carries the Return action.
			return
		}
		host := ui.Box().Style(s.Of(
			s.Width(s.Fill), s.Align(s.Center),
		)).PassThrough(true)
		host.Children(func() {
			pill := ui.Row().Style(s.Of(
				s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(10),
				s.Padding(6, 8, 6, 12), s.Radius(iui.RadiusCapsule),
				s.Background(iui.FrameBg),
				s.Shadow(s.BoxShadow{Y: 12, Blur: 32, Spread: -12, Color: s.RGBA(0, 0, 0, 0.42)}),
				floatMotion, s.Enter(s.Opacity(0), s.Y(-6)), s.Exit(s.Opacity(0), s.Y(-6)),
			))
			pill.Children(func() {
				iui.GlyphIcon(icons.MaterialGroup).Element(18).Style(s.Of(s.Width(18), s.Height(18), s.TextColor(iui.Primary)))
				ui.Text(locales.ChatCallOngoingCount(active.ParticipantCount)).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(12.5), s.FontWeight(s.Semibold),
					s.TextColor(iui.BaseContent), s.SingleLine(true),
				))
				iui.ButtonPrimary(locales.ChatCallJoin(), iui.ButtonOptions{
					Size:    iui.SizeXSmall,
					OnClick: func() { a.openChatCall(roomID) },
				})
			})
		})
	})
}
