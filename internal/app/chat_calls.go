package app

import (
	"context"
	"maps"
	"strings"
	"sync/atomic"
	"time"

	"solian/internal/network"
	"solian/locales"

	"src.solsynth.dev/islandui/iuf/blueprints/iui"
	s "src.solsynth.dev/islandui/iuf/style"
	"src.solsynth.dev/islandui/iuf/ui"
)

// ChatCallSource is the room call management API surface: LightHouse's
// messager realtime module under /messager/chat/realtime. It covers call
// records, participants, invites and moderation (mute/unmute/kick).
//
// SolianNext has no WebRTC media transport. JoinChatCall registers this
// account with the room's call session (LightHouse broadcasts the join and
// returns a provider token), but nothing in this app opens a media connection:
// audio and video are not streamed, and local microphone/camera switches are
// preference state only. *network.Client implements it.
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
	// the call page stays open.
	chatCallPollInterval = 8 * time.Second
	// chatCallBannerInterval refreshes the room banner's active-call status.
	chatCallBannerInterval = 15 * time.Second
	chatCallMemberTake     = 100
	chatCallInviteQueryKey = "invite"
)

// chatCallPath is the route of roomID's call management page.
func chatCallPath(roomID string) string {
	return pathChat + "/rooms/" + pathSegment(strings.TrimSpace(roomID)) + "/call"
}

// openChatCall opens the call management page for roomID.
func (a *App) openChatCall(roomID string) {
	a.pushRoute(chatCallPath(roomID))
}

// openChatCallInvite opens the call management page for roomID with the
// invite picker already showing.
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
// participants plus a local self row once this session joined the call
// (LightHouse only lists participants connected to the media provider, and
// the app opens no media connection).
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

// chatCallView holds the signals and actions of one call page instance.
type chatCallView struct {
	app    *App
	c      *ui.Context
	src    ChatCallSource
	roomID string
	ctx    context.Context
	myID   string
	myName string

	call         *ui.Signal[*network.ChatCall]
	room         *ui.Signal[*network.ChatRoom]
	participants *ui.Signal[[]network.ChatCallParticipant]
	loading      *ui.Signal[bool]
	loadErr      *ui.Signal[string]
	joined       *ui.Signal[bool]
	isAdmin      *ui.Signal[bool]
	micOn        *ui.Signal[bool]
	cameraOn     *ui.Signal[bool]
	muted        *ui.Signal[map[string]bool]
	busy         *ui.Signal[string]

	inviteOpen     *ui.Signal[bool]
	members        *ui.Signal[[]network.ChatMember]
	membersErr     *ui.Signal[string]
	membersLoading *ui.Signal[bool]
	inviteQuery    *ui.Signal[string]
	inviteErr      *ui.Signal[string]
	inviting       *ui.Signal[string]
	invited        *ui.Signal[map[string]bool]

	load         func(showLoading bool)
	join         func(start bool)
	leave        func()
	toggleMute   func(p network.ChatCallParticipant)
	kick         func(p network.ChatCallParticipant)
	openInvite   func()
	loadMembers  func()
	inviteMember func(member network.ChatMember)
}

// chatCallPage renders the room call page against LightHouse's call
// management API: the room's open call, its participants, start/join/leave,
// the invite picker, and participant mute/unmute/kick for moderators. Local
// microphone and camera switches are UI state only: no audio or video is
// transported.
func (a *App) chatCallPage(roomID string, wide func() bool) {
	c := ui.Current()
	roomID = strings.TrimSpace(roomID)
	src, hasSource := a.source.(ChatCallSource)
	authed := strings.TrimSpace(a.token) != "" || (hasSource && a.source != nil && isStubSource(a.source))
	canFetch := hasSource && authed && roomID != ""

	ctx, cancel := context.WithCancel(context.Background())
	ui.OnCleanup(cancel)

	v := &chatCallView{
		app:    a,
		c:      c,
		src:    src,
		roomID: roomID,
		ctx:    ctx,
		call:   ui.NewSignalFunc[*network.ChatCall](nil, nil),
		room:   ui.NewSignalFunc[*network.ChatRoom](nil, nil),

		participants: ui.NewSignalFunc[[]network.ChatCallParticipant](nil, nil),
		loading:      ui.NewSignal(canFetch),
		loadErr:      ui.NewSignal(""),
		joined:       ui.NewSignal(false),
		isAdmin:      ui.NewSignal(false),
		micOn:        ui.NewSignal(true),
		cameraOn:     ui.NewSignal(false),
		muted:        ui.NewSignalFunc[map[string]bool](map[string]bool{}, nil),
		busy:         ui.NewSignal(""),

		inviteOpen:     ui.NewSignal(a.router.Query(chatCallInviteQueryKey) == "1"),
		members:        ui.NewSignalFunc[[]network.ChatMember](nil, nil),
		membersErr:     ui.NewSignal(""),
		membersLoading: ui.NewSignal(false),
		inviteQuery:    ui.NewSignal(""),
		inviteErr:      ui.NewSignal(""),
		inviting:       ui.NewSignal(""),
		invited:        ui.NewSignalFunc[map[string]bool](map[string]bool{}, nil),
	}
	if me := a.me.Peek(); me != nil {
		v.myID = me.ID
		v.myName = strings.TrimSpace(me.Nick)
		if v.myName == "" {
			v.myName = strings.TrimSpace(me.Name)
		}
	}

	var loadGen atomic.Int64
	v.load = func(showLoading bool) {
		if !canFetch {
			return
		}
		if showLoading {
			v.loading.Set(true)
			v.loadErr.Set("")
		}
		cur := loadGen.Add(1)
		go func() {
			callResult, callErr := src.GetChatCall(ctx, roomID)
			parts, partErr := src.ListChatCallParticipants(ctx, roomID)
			var roomResult *network.ChatRoom
			if roomSrc, ok := a.source.(ChatCallRoomSource); ok {
				if rm, err := roomSrc.GetChatRoom(ctx, roomID); err == nil {
					roomResult = &rm
				}
			}
			err := callErr
			if err == nil {
				err = partErr
			}
			c.Post(func() {
				if cur != loadGen.Load() || ctx.Err() != nil {
					return
				}
				v.loading.Set(false)
				if roomResult != nil {
					v.room.Set(roomResult)
				}
				if err != nil {
					if v.call.Peek() == nil {
						v.loadErr.Set(err.Error())
					}
					return
				}
				v.loadErr.Set("")
				cp := callResult
				v.call.Set(&cp)
				v.participants.Set(parts)
			})
		}()
	}

	v.join = func(start bool) {
		if !canFetch || v.busy.Peek() != "" {
			return
		}
		v.busy.Set("join")
		go func() {
			var err error
			if start {
				_, err = src.StartChatCall(ctx, roomID)
			}
			var res network.ChatCallJoin
			if err == nil {
				res, err = src.JoinChatCall(ctx, roomID)
			}
			c.Post(func() {
				if ctx.Err() != nil {
					return
				}
				v.busy.Set("")
				if err != nil {
					showSnackbar(c, err.Error())
					return
				}
				v.joined.Set(true)
				v.isAdmin.Set(res.IsAdmin)
				showSnackbar(c, locales.ChatCallJoined())
				v.load(false)
			})
		}()
	}

	v.leave = func() {
		if !canFetch || v.busy.Peek() != "" {
			return
		}
		v.busy.Set("leave")
		go func() {
			err := src.LeaveChatCall(ctx, roomID)
			c.Post(func() {
				if ctx.Err() != nil {
					return
				}
				v.busy.Set("")
				if err != nil {
					showSnackbar(c, err.Error())
					return
				}
				v.joined.Set(false)
				v.isAdmin.Set(false)
				showSnackbar(c, locales.ChatCallLeft())
				v.load(false)
			})
		}()
	}

	v.toggleMute = func(p network.ChatCallParticipant) {
		accountID := chatCallParticipantAccountID(p)
		key := chatCallParticipantKey(p)
		if !canFetch || accountID == "" || v.busy.Peek() != "" {
			return
		}
		wasMuted := v.muted.Peek()[key]
		v.busy.Set("mute:" + key)
		go func() {
			var err error
			if wasMuted {
				err = src.UnmuteChatCallParticipant(ctx, roomID, accountID)
			} else {
				err = src.MuteChatCallParticipant(ctx, roomID, accountID)
			}
			c.Post(func() {
				if ctx.Err() != nil {
					return
				}
				v.busy.Set("")
				if err != nil {
					showSnackbar(c, err.Error())
					return
				}
				next := maps.Clone(v.muted.Peek())
				if next == nil {
					next = map[string]bool{}
				}
				next[key] = !wasMuted
				v.muted.Set(next)
				name := chatCallParticipantName(p)
				if wasMuted {
					showSnackbar(c, locales.ChatCallUnmutedToast(name))
				} else {
					showSnackbar(c, locales.ChatCallMutedToast(name))
				}
			})
		}()
	}

	v.kick = func(p network.ChatCallParticipant) {
		accountID := chatCallParticipantAccountID(p)
		key := chatCallParticipantKey(p)
		if !canFetch || accountID == "" || v.busy.Peek() != "" {
			return
		}
		v.busy.Set("kick:" + key)
		go func() {
			err := src.KickFromChatCall(ctx, roomID, accountID, nil)
			c.Post(func() {
				if ctx.Err() != nil {
					return
				}
				v.busy.Set("")
				if err != nil {
					showSnackbar(c, err.Error())
					return
				}
				kept := make([]network.ChatCallParticipant, 0, len(v.participants.Peek()))
				for _, item := range v.participants.Peek() {
					if chatCallParticipantKey(item) != key {
						kept = append(kept, item)
					}
				}
				v.participants.Set(kept)
				showSnackbar(c, locales.ChatCallKickedToast(chatCallParticipantName(p)))
				v.load(false)
			})
		}()
	}

	var memberGen int
	v.loadMembers = func() {
		if !canFetch {
			return
		}
		memberSrc, ok := a.source.(ChatCallMembersSource)
		if !ok {
			v.membersLoading.Set(false)
			v.membersErr.Set(locales.ChatCallMembersUnavailable())
			return
		}
		v.membersLoading.Set(true)
		v.membersErr.Set("")
		memberGen++
		cur := memberGen
		go func() {
			list, _, err := memberSrc.ListChatRoomMembers(ctx, roomID, 0, chatCallMemberTake)
			c.Post(func() {
				if ctx.Err() != nil || cur != memberGen {
					return
				}
				v.membersLoading.Set(false)
				if err != nil {
					v.membersErr.Set(err.Error())
					return
				}
				v.members.Set(list)
			})
		}()
	}

	v.openInvite = func() {
		v.inviteQuery.Set("")
		v.inviteErr.Set("")
		v.inviteOpen.Set(true)
		v.loadMembers()
	}

	v.inviteMember = func(member network.ChatMember) {
		accountID := strings.TrimSpace(member.AccountID)
		if !canFetch || accountID == "" || v.inviting.Peek() != "" {
			return
		}
		name := member.DisplayName()
		v.inviting.Set(accountID)
		v.inviteErr.Set("")
		go func() {
			err := src.InviteToChatCall(ctx, roomID, accountID)
			c.Post(func() {
				if ctx.Err() != nil {
					return
				}
				v.inviting.Set("")
				if err != nil {
					v.inviteErr.Set(err.Error())
					return
				}
				next := maps.Clone(v.invited.Peek())
				if next == nil {
					next = map[string]bool{}
				}
				next[accountID] = true
				v.invited.Set(next)
				showSnackbar(c, locales.ChatCallInviteSent(name))
			})
		}()
	}

	if canFetch {
		v.load(true)
		if v.inviteOpen.Peek() {
			v.loadMembers()
		}
		// Poll the open call and its participants while the page is shown.
		go func() {
			ticker := time.NewTicker(chatCallPollInterval)
			defer ticker.Stop()
			for {
				select {
				case <-ctx.Done():
					return
				case <-ticker.C:
					if v.busy.Peek() != "" || v.loading.Peek() {
						continue
					}
					v.load(false)
				}
			}
		}()
	}

	page := ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Height(s.Fill), s.Background(iui.Base100),
	))
	page.Children(func() {
		a.subPageHeader(locales.ChatCallTitle(), iui.LiveTvIcon, func() {
			if canFetch {
				headerIcon(locales.ChatCallInvite(), iui.PersonAddIcon, v.openInvite)
				headerIcon(locales.Refresh(), iui.RefreshIcon, func() { v.load(true) })
			}
		})

		host := ui.Box().Style(s.Of(s.Grow(1), s.Width(s.Fill), s.MinHeight(0), s.Align(s.Center)))
		host.Children(func() {
			feedColumn(func() {
				if !canFetch {
					iui.EmptyState(iui.EmptyStateOptions{
						Icon:  iui.LiveTvIcon,
						Title: locales.ChatSignInTitle(),
						Body:  locales.ChatSignInBody(),
						Action: func() {
							iui.ButtonPrimary(locales.SettingsTitle(), iui.ButtonOptions{
								Size:    iui.SizeSmall,
								OnClick: a.openSettings,
							})
						},
					})
					return
				}
				sv := iui.ScrollView(iui.ScrollOptions{Extent: 28, Color: iui.Base100}, func() {
					ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(4, 0, 28, 0), s.Gap(8))).Children(func() {
						ui.Dynamic(func() {
							switch {
							case v.loading.Get() && v.call.Get() == nil:
								iui.LoadingSkeleton(iui.SkeletonOptions{Variant: iui.SkeletonFeed, Rows: 4})
							case v.loadErr.Get() != "" && v.call.Get() == nil:
								iui.EmptyState(iui.EmptyStateOptions{
									Icon:  iui.WarningIcon,
									Title: locales.FailedLoad(),
									Body:  v.loadErr.Get(),
									Action: func() {
										iui.ButtonPrimary(locales.Retry(), iui.ButtonOptions{
											Size:    iui.SizeSmall,
											OnClick: func() { v.load(true) },
										})
									},
								})
							default:
								v.content()
							}
						})
					})
				})
				sv.Style(s.Of(s.Grow(1), s.MinHeight(0)))
			})
		})
	})
	v.inviteDialog()
}

// content renders the loaded call page: the room call card, the media notice,
// the start/join/leave and invite actions, local device switches and the
// participant list. Callers bind this inside a ui.Dynamic.
func (v *chatCallView) content() {
	ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(12))).Children(func() {
		v.hero()
		iui.Note(iui.ToneInfo, locales.ChatCallMediaNotice())
		v.actions()
		if v.joined.Get() {
			v.deviceControls()
		}
		v.participantSection()
	})
}

func (v *chatCallView) hero() {
	title := locales.ChatCallTitle()
	var pictureURL string
	if rm := v.room.Get(); rm != nil {
		if t := strings.TrimSpace(rm.TitleFor(v.myID)); t != "" {
			title = t
		}
		if file := rm.AvatarFile(v.myID); file != nil {
			pictureURL = chatFileURL(v.app.server, file)
		}
	} else if call := v.call.Get(); call != nil && call.Room != nil {
		if t := strings.TrimSpace(call.Room.TitleFor(v.myID)); t != "" {
			title = t
		}
	}
	rows := chatCallRows(v.participants.Get(), v.joined.Get(), v.myID, v.myName)
	status := locales.ChatCallEmptyTitle()
	if len(rows) > 0 {
		status = locales.ChatCallOngoingCount(len(rows))
	}

	card := ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Padding(12, 14), s.Radius(iui.RadiusCard), s.Background(iui.CardBg),
	))
	card.Children(func() {
		ui.Row().Style(s.Of(
			s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(12),
		)).Children(func() {
			av := ui.Box().Style(s.Of(s.Width(48), s.Height(48), s.NoShrink(true)))
			av.Children(func() {
				remoteAvatar(title, pictureURL, iui.AvatarOptions{Size: iui.AvatarMd})
			})
			ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(3))).Children(func() {
				ui.Text(title).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(16), s.FontWeight(s.Bold),
					s.TextColor(iui.BaseContent), s.SingleLine(true),
				))
				ui.Text(status).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(12.5), s.TextColor(iui.Dim), s.SingleLine(true),
				))
			})
			if v.joined.Get() {
				v.app.chatDetailBadge(locales.You(), iui.Primary)
			}
		})
	})
}

func (v *chatCallView) actions() {
	rows := chatCallRows(v.participants.Get(), v.joined.Get(), v.myID, v.myName)
	busy := v.busy.Get() != ""
	ui.Row().Style(s.Of(
		s.Direction(s.Horizontal), s.Wrap(true), s.Align(s.Center), s.Gap(8),
	)).Children(func() {
		switch {
		case v.joined.Get():
			iui.ButtonDanger(locales.ChatCallLeave(), iui.ButtonOptions{
				Size:     iui.SizeSmall,
				Disabled: busy,
				OnClick:  v.leave,
			})
		case len(rows) > 0:
			iui.ButtonPrimary(locales.ChatCallJoin(), iui.ButtonOptions{
				Size:     iui.SizeSmall,
				Disabled: busy,
				OnClick:  func() { v.join(false) },
			})
		default:
			iui.ButtonPrimary(locales.ChatCallStart(), iui.ButtonOptions{
				Size:     iui.SizeSmall,
				Disabled: busy,
				OnClick:  func() { v.join(true) },
			})
		}
		iui.Button(locales.ChatCallInvite(), iui.ButtonOptions{
			Size:    iui.SizeSmall,
			OnClick: v.openInvite,
		})
	})
}

// deviceControls are the local microphone and camera switches. They only
// flip this page's preference state; no media track exists to publish.
func (v *chatCallView) deviceControls() {
	card := ui.Row().Style(s.Of(
		s.Direction(s.Horizontal), s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(8),
		s.Padding(8, 10), s.Radius(iui.RadiusCard), s.Background(iui.CardBg),
	))
	card.Children(func() {
		ui.Dynamic(func() {
			if v.micOn.Get() {
				iui.ButtonPrimary(locales.ChatCallMicrophoneOn(), iui.ButtonOptions{
					Size:    iui.SizeXSmall,
					OnClick: func() { v.micOn.Set(false) },
				})
			} else {
				iui.Button(locales.ChatCallMicrophoneOff(), iui.ButtonOptions{
					Size:    iui.SizeXSmall,
					OnClick: func() { v.micOn.Set(true) },
				})
			}
		})
		ui.Dynamic(func() {
			if v.cameraOn.Get() {
				iui.ButtonPrimary(locales.ChatCallCameraOn(), iui.ButtonOptions{
					Size:    iui.SizeXSmall,
					OnClick: func() { v.cameraOn.Set(false) },
				})
			} else {
				iui.Button(locales.ChatCallCameraOff(), iui.ButtonOptions{
					Size:    iui.SizeXSmall,
					OnClick: func() { v.cameraOn.Set(true) },
				})
			}
		})
	})
}

func (v *chatCallView) participantSection() {
	call := v.call.Get()
	room := v.room.Get()
	rows := chatCallRows(v.participants.Get(), v.joined.Get(), v.myID, v.myName)
	muted := v.muted.Get()
	joined := v.joined.Get()
	canModerate := joined && v.isAdmin.Get()
	busy := v.busy.Get() != ""

	head := ui.Row().Style(s.Of(
		s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(8),
	))
	head.Children(func() {
		ui.Text(locales.ChatCallParticipants()).Style(s.Of(
			s.Font(iui.FontSans), s.FontSize(13), s.FontWeight(s.Bold), s.TextColor(iui.Dim), s.Grow(1),
		))
		ui.Text(locales.ChatMembersCount(len(rows))).Style(s.Of(
			s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Faint),
		))
	})

	if len(rows) == 0 {
		iui.EmptyState(iui.EmptyStateOptions{
			Icon: iui.UsersIcon,
			Body: locales.ChatCallEmptyBody(),
		})
		return
	}
	for _, p := range rows {
		key := chatCallParticipantKey(p)
		accountID := chatCallParticipantAccountID(p)
		isMe := accountID != "" && accountID == v.myID
		name := chatCallParticipantName(p)
		handle := chatCallParticipantHandle(p)
		isMuted := muted[key]
		isHost := chatCallParticipantIsHost(p, call, room)

		row := ui.Row().Style(s.Of(
			s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(10),
			s.Padding(8, 10), s.Radius(iui.RadiusCard), s.Background(iui.CardBg),
		))
		row.Children(func() {
			av := ui.Box().Style(s.Of(s.Width(36), s.Height(36), s.NoShrink(true)))
			av.Children(func() {
				remoteAvatar(name, chatCallParticipantPictureURL(v.app.server, p), iui.AvatarOptions{Size: iui.AvatarSm})
			})
			ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(2))).Children(func() {
				ui.Row().Style(s.Of(
					s.Direction(s.Horizontal), s.Wrap(true), s.Align(s.Center), s.Gap(6),
				)).Children(func() {
					ui.Text(name).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(13.5), s.FontWeight(s.Semibold),
						s.TextColor(iui.BaseContent), s.SingleLine(true),
					))
					if isMe {
						v.app.chatDetailBadge(locales.You(), iui.Primary)
					}
					if isHost {
						v.app.chatDetailBadge(locales.ChatCallHost(), iui.Secondary)
					}
					if isMuted {
						v.app.chatDetailBadge(locales.ChatCallMutedBadge(), iui.Warning)
					}
				})
				if handle != "" {
					ui.Text(handle).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(11.5), s.TextColor(iui.Dim), s.SingleLine(true),
					))
				}
			})
			if canModerate && !isMe && accountID != "" {
				muteLabel := locales.ChatCallMuteMember(name)
				if isMuted {
					muteLabel = locales.ChatCallUnmuteMember(name)
				}
				p := p
				iui.ButtonQuiet(muteLabel, iui.ButtonOptions{
					Size:     iui.SizeXSmall,
					Disabled: busy,
					OnClick:  func() { v.toggleMute(p) },
				})
				iui.ButtonQuiet(locales.ChatCallKickMember(name), iui.ButtonOptions{
					Size:     iui.SizeXSmall,
					Disabled: busy,
					OnClick:  func() { v.kick(p) },
				}).Style(s.Of(s.TextColor(iui.Error)))
			}
		})
	}
}

func (v *chatCallView) inviteDialog() {
	iui.Dialog(v.inviteOpen, iui.DialogOptions{
		Title:      locales.ChatCallInvite(),
		CloseLabel: locales.Close(),
		MaxWidth:   440,
		Height:     480,
	}, func() {
		ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(12, 14, 16, 16), s.Gap(10))).Children(func() {
			se := iui.SearchField(v.inviteQuery, iui.SearchOptions{
				Placeholder: locales.ChatInviteMemberPlaceholder(),
				Label:       locales.ChatInviteMemberPlaceholder(),
				ClearLabel:  locales.ClearSearch(),
			})
			se.Style(s.Of(s.Width(s.Fill)))
			ui.Dynamic(func() {
				if msg := v.membersErr.Get(); msg != "" {
					ui.Text(msg).Style(s.Of(s.Font(iui.FontSans), s.FontSize(12.5), s.TextColor(iui.Error)))
				}
				if msg := v.inviteErr.Get(); msg != "" {
					ui.Text(msg).Style(s.Of(s.Font(iui.FontSans), s.FontSize(12.5), s.TextColor(iui.Error)))
				}
				if v.membersLoading.Get() {
					iui.LoadingSkeleton(iui.SkeletonOptions{Variant: iui.SkeletonRows, Rows: 3})
					return
				}
				if v.membersErr.Get() != "" {
					return
				}
				candidates := chatCallInviteCandidates(v.members.Get(), v.participants.Get(), v.myID)
				candidates = filterChatCallMembers(candidates, v.inviteQuery.Get())
				invited := v.invited.Get()
				inviting := v.inviting.Get()
				if len(candidates) == 0 {
					iui.EmptyState(iui.EmptyStateOptions{
						Icon:  iui.SearchOffIcon,
						Title: locales.ChatCallNoInviteCandidates(),
					})
					return
				}
				for i := range candidates {
					member := candidates[i]
					name := member.DisplayName()
					isInvited := invited[member.AccountID]
					row := ui.Row().Style(s.Of(
						s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(10),
						s.Padding(6, 8), s.Radius(iui.RadiusControl), s.Hover(s.Background(iui.CardBgHover)), cardMotion,
					))
					row.Children(func() {
						av := ui.Box().Style(s.Of(s.Width(32), s.Height(32), s.NoShrink(true)))
						av.Children(func() {
							remoteAvatar(name, chatMemberPictureURL(v.app.server, &member), iui.AvatarOptions{Size: iui.AvatarXs})
						})
						ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(1))).Children(func() {
							ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6))).Children(func() {
								ui.Text(name).Style(s.Of(
									s.Font(iui.FontSans), s.FontSize(13), s.FontWeight(s.Semibold),
									s.TextColor(iui.BaseContent), s.SingleLine(true),
								))
								if isInvited {
									v.app.chatDetailBadge(locales.ChatCallInvited(), iui.Success)
								}
							})
							if handle := member.Handle(); handle != "" {
								ui.Text(handle).Style(s.Of(
									s.Font(iui.FontSans), s.FontSize(11.5), s.TextColor(iui.Dim), s.SingleLine(true),
								))
							}
						})
						m := member
						iui.Button(locales.ChatCallInviteMember(name), iui.ButtonOptions{
							Size:     iui.SizeXSmall,
							Disabled: isInvited || inviting != "",
							OnClick:  func() { v.inviteMember(m) },
						})
					})
				}
			})
		})
	})
}

// chatCallRoomBanner renders a floating call strip over the room pane while
// the room has participants in its call, with a Join button that opens the
// room's call page. It polls LightHouse's active-call summary; errors and the
// absence of an active call hide the strip.
func (a *App) chatCallRoomBanner(roomID string) {
	roomID = strings.TrimSpace(roomID)
	src, ok := a.source.(ChatCallSource)
	authed := strings.TrimSpace(a.token) != "" || (ok && a.source != nil && isStubSource(a.source))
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
		host := ui.Box().Style(s.Of(
			s.Position(s.Absolute), s.Top(70), s.Left(0), s.Right(0), s.ZIndex(35),
			s.Align(s.Center),
		)).PassThrough(true)
		host.Children(func() {
			pill := ui.Row().Style(s.Of(
				s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(10),
				s.Padding(6, 8, 6, 12), s.Radius(iui.RadiusCapsule),
				s.Background(iui.FrameBg), s.BorderWidth(1), s.BorderColor(iui.LineSoft),
				s.Shadow(s.BoxShadow{Y: 12, Blur: 32, Spread: -12, Color: s.RGBA(0, 0, 0, 0.42)}),
				floatMotion, s.Enter(s.Opacity(0), s.Y(-6)), s.Exit(s.Opacity(0), s.Y(-6)),
			))
			pill.Children(func() {
				iui.UsersIcon.Element(18).Style(s.Of(s.Width(18), s.Height(18), s.TextColor(iui.Primary)))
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
