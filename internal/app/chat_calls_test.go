package app

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"solian/internal/network"
	"solian/locales"

	"src.solsynth.dev/islandui/iuf/plugins/livekit"
	"src.solsynth.dev/islandui/iuf/plugins/webrtc"
	s "src.solsynth.dev/islandui/iuf/style"
	"src.solsynth.dev/islandui/iuf/ui"
)

// chatCallsStub implements ChatCallSource, ChatCallMembersSource and
// ChatCallRoomSource so the call page can be exercised without a network.
type chatCallsStub struct {
	*fakeSource

	mu sync.Mutex

	room         network.ChatRoom
	call         network.ChatCall
	callErr      error
	participants []network.ChatCallParticipant
	partsErr     error
	active       map[string]network.ChatCallSummary
	activeErr    error
	members      []network.ChatMember
	membersErr   error
	joinRes      network.ChatCallJoin
	joinErr      error
	startErr     error
	leaveErr     error
	inviteErr    error
	kickErr      error
	muteErr      error
	unmuteErr    error

	getCalls     int
	partsCalls   int
	activeCalls  int
	startCalls   int
	joinCalls    int
	leaveCalls   int
	membersCalls int
	inviteCalls  []string
	kickCalls    []string
	muteCalls    []string
	unmuteCalls  []string
}

func newChatCallsStub() *chatCallsStub {
	return &chatCallsStub{
		fakeSource: &fakeSource{},
		room: network.ChatRoom{
			ID: "r-dev", Name: "Launch Room", Type: network.ChatRoomTypeGroup,
		},
		call: network.ChatCall{
			ID: "c1", RoomID: "r-dev", SenderID: "mem-alice",
		},
		joinRes: network.ChatCallJoin{
			Provider: "LiveKit", CallID: "c1", IsAdmin: true,
			Endpoint: "wss://livekit.test", Token: "test-token",
		},
	}
}

func (s *chatCallsStub) GetChatCall(ctx context.Context, roomID string) (network.ChatCall, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.getCalls++
	if s.callErr != nil {
		return network.ChatCall{}, s.callErr
	}
	call := s.call
	call.RoomID = roomID
	return call, nil
}

func (s *chatCallsStub) StartChatCall(ctx context.Context, roomID string) (network.ChatCall, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.startCalls++
	if s.startErr != nil {
		return network.ChatCall{}, s.startErr
	}
	call := s.call
	call.RoomID = roomID
	return call, nil
}

func (s *chatCallsStub) JoinChatCall(ctx context.Context, roomID string) (network.ChatCallJoin, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.joinCalls++
	if s.joinErr != nil {
		return network.ChatCallJoin{}, s.joinErr
	}
	join := s.joinRes
	if join.CallID == "" {
		join.CallID = s.call.ID
	}
	if len(join.Participants) == 0 {
		join.Participants = append([]network.ChatCallParticipant(nil), s.participants...)
	}
	return join, nil
}

func (s *chatCallsStub) LeaveChatCall(ctx context.Context, roomID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.leaveCalls++
	return s.leaveErr
}

func (s *chatCallsStub) ListChatCallParticipants(ctx context.Context, roomID string) ([]network.ChatCallParticipant, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.partsCalls++
	if s.partsErr != nil {
		return nil, s.partsErr
	}
	return append([]network.ChatCallParticipant(nil), s.participants...), nil
}

func (s *chatCallsStub) ListActiveChatCalls(ctx context.Context) (map[string]network.ChatCallSummary, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.activeCalls++
	if s.activeErr != nil {
		return nil, s.activeErr
	}
	out := make(map[string]network.ChatCallSummary, len(s.active))
	for k, v := range s.active {
		out[k] = v
	}
	return out, nil
}

func (s *chatCallsStub) InviteToChatCall(ctx context.Context, roomID, accountID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.inviteCalls = append(s.inviteCalls, accountID)
	return s.inviteErr
}

func (s *chatCallsStub) KickFromChatCall(ctx context.Context, roomID, accountID string, req *network.ChatCallKickRequest) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.kickCalls = append(s.kickCalls, accountID)
	if s.kickErr != nil {
		return s.kickErr
	}
	kept := make([]network.ChatCallParticipant, 0, len(s.participants))
	for _, p := range s.participants {
		if chatCallParticipantAccountID(p) == accountID {
			continue
		}
		kept = append(kept, p)
	}
	s.participants = kept
	return nil
}

func (s *chatCallsStub) MuteChatCallParticipant(ctx context.Context, roomID, accountID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.muteCalls = append(s.muteCalls, accountID)
	return s.muteErr
}

func (s *chatCallsStub) UnmuteChatCallParticipant(ctx context.Context, roomID, accountID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.unmuteCalls = append(s.unmuteCalls, accountID)
	return s.unmuteErr
}

func (s *chatCallsStub) ListChatRoomMembers(ctx context.Context, id string, offset, take int) ([]network.ChatMember, int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.membersCalls++
	if s.membersErr != nil {
		return nil, 0, s.membersErr
	}
	out := append([]network.ChatMember(nil), s.members...)
	return out, len(out), nil
}

func (s *chatCallsStub) GetChatRoom(ctx context.Context, id string) (network.ChatRoom, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	room := s.room
	room.ID = id
	return room, nil
}

func (s *chatCallsStub) set(fn func(*chatCallsStub)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	fn(s)
}

func (s *chatCallsStub) snapshot() chatCallsStub {
	s.mu.Lock()
	defer s.mu.Unlock()
	return chatCallsStub{
		getCalls:     s.getCalls,
		partsCalls:   s.partsCalls,
		activeCalls:  s.activeCalls,
		startCalls:   s.startCalls,
		joinCalls:    s.joinCalls,
		leaveCalls:   s.leaveCalls,
		membersCalls: s.membersCalls,
		inviteCalls:  append([]string(nil), s.inviteCalls...),
		kickCalls:    append([]string(nil), s.kickCalls...),
		muteCalls:    append([]string(nil), s.muteCalls...),
		unmuteCalls:  append([]string(nil), s.unmuteCalls...),
	}
}

var chatCallTestJoinedAt = time.Date(2027, 1, 1, 9, 0, 0, 0, time.UTC)

func chatCallTestMember(id, accountID, name string) network.ChatMember {
	joined := chatCallTestJoinedAt
	return network.ChatMember{
		ID: id, AccountID: accountID,
		Account:  &network.Account{ID: accountID, Name: name, Nick: name},
		JoinedAt: &joined,
	}
}

func chatCallTestParticipant(m network.ChatMember) network.ChatCallParticipant {
	acct := m.AccountID
	profile := m
	identity := m.AccountID
	if m.Account != nil {
		identity = m.Account.Name
	}
	return network.ChatCallParticipant{
		Identity: identity, Name: m.DisplayName(), AccountID: &acct, Profile: &profile,
	}
}

func newChatCallsTester(t *testing.T, src *chatCallsStub, width, height float32, view func(*App)) (*App, *ui.Tester) {
	t.Helper()
	app := NewApp(src, network.DefaultServer)
	app.session.token = "tok"
	app.session.me.Set(&network.CurrentAccount{ID: "u-me", Name: "me", Nick: "Sheep"})
	app.calls.backend = livekit.NewFakeBackend()
	app.calls.reconnectBase = 5 * time.Millisecond
	tt := ui.NewTesterWith(func() { view(app) }, width, height, ui.TesterOptions{
		Now:  time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC),
		Dark: true,
	})
	t.Cleanup(func() { app.calls.Leave(false) })
	return app, tt
}

// chatCallFakeRoom waits for the call's LiveKit room to connect and returns
// the fake handle the tests drive events through.
func chatCallFakeRoom(t *testing.T, app *App, tt *ui.Tester, idx int) *livekit.FakeRoom {
	t.Helper()
	var room *livekit.FakeRoom
	pumpUntil(t, tt, "fake livekit room", func() bool {
		fb, ok := app.calls.backend.(*livekit.FakeBackend)
		if !ok {
			return false
		}
		rooms := fb.Rooms()
		if len(rooms) <= idx {
			return false
		}
		room = rooms[idx]
		return true
	})
	return room
}

func chatCallEmitParticipant(room *livekit.FakeRoom, identity, name string) {
	room.Emit(livekit.Event{
		Kind:        livekit.EventParticipantConnected,
		Participant: &livekit.Participant{SID: "PA_" + identity, Identity: identity, Name: name},
	})
}

func chatCallEmitAudio(room *livekit.FakeRoom, identity, sid string, muted bool) {
	room.Emit(livekit.Event{
		Kind: livekit.EventTrackSubscribed,
		Track: &livekit.TrackPublication{
			SID:                 sid,
			Name:                "microphone",
			ParticipantIdentity: identity,
			Kind:                webrtc.TrackKindAudio,
			Source:              webrtc.TrackSourceMicrophone,
			Subscribed:          true,
			Muted:               muted,
		},
	})
}

func chatCallEmitVideo(room *livekit.FakeRoom, identity, sid string, source webrtc.TrackSource, muted bool) {
	room.Emit(livekit.Event{
		Kind: livekit.EventTrackSubscribed,
		Track: &livekit.TrackPublication{
			SID:                 sid,
			Name:                "video",
			ParticipantIdentity: identity,
			Kind:                webrtc.TrackKindVideo,
			Source:              source,
			Subscribed:          true,
			Muted:               muted,
		},
	})
}

func TestChatCallsOpenRoutes(t *testing.T) {
	app := NewApp(newChatCallsStub(), network.DefaultServer)
	if got := chatCallPath(" r-dev "); got != "/spaces/rooms/r-dev/call" {
		t.Fatalf("chatCallPath = %q", got)
	}
	// Without an active call the entry opens the Join Call sheet over the
	// current page instead of navigating to the dedicated call page.
	app.openChatCall("r-dev")
	if got := app.nav.router.Path(); got == "/spaces/rooms/r-dev/call" {
		t.Fatalf("join navigated to the call page: %q", got)
	}
	if !app.callJoin.open.Peek() || app.callJoin.roomID.Peek() != "r-dev" {
		t.Fatalf("join sheet = open %v room %q", app.callJoin.open.Peek(), app.callJoin.roomID.Peek())
	}
	app.openChatCallInvite("r-dev")
	if got := app.nav.router.Path(); got != "/spaces/rooms/r-dev/call" {
		t.Fatalf("call invite route = %q", got)
	}
	if got := app.nav.router.Query(chatCallInviteQueryKey); got != "1" {
		t.Fatalf("call invite query = %q, want 1", got)
	}
}

func TestChatCallJoinSheetStartWithToggles(t *testing.T) {
	src := newChatCallsStub()
	src.set(func(s *chatCallsStub) {
		s.call.Sender = nil
		s.participants = nil
	})
	app := NewApp(src, network.DefaultServer)
	app.session.token = "tok"
	app.session.me.Set(&network.CurrentAccount{ID: "u-me", Name: "me", Nick: "Sheep"})
	app.calls.backend = livekit.NewFakeBackend()
	app.calls.reconnectBase = 5 * time.Millisecond
	app.openChatCall("r-dev")
	tt := ui.NewTesterWith(app.View, 1200, 820, ui.TesterOptions{
		Now:  time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC),
		Dark: true,
	})
	defer tt.Close()
	t.Cleanup(func() { app.calls.Leave(false) })

	pumpUntil(t, tt, "join sheet", func() bool {
		return tt.HasText(locales.ChatCallTitle()) &&
			tt.HasText("Launch Room") &&
			tt.HasText(locales.ChatCallStart()) &&
			tt.HasText(locales.KindVideo()) &&
			tt.HasText(locales.KindAudio()) &&
			tt.HasText(locales.ChatCallMediaNotice())
	})
	if got := app.nav.router.Path(); got == chatCallPath("r-dev") {
		t.Fatalf("join opened the call page before joining: %q", got)
	}

	// Escape dismisses the sheet without leaving the current page.
	tt.Key(0, ui.KeyEscape)
	pumpUntil(t, tt, "join sheet dismissed", func() bool {
		return !tt.HasText(locales.ChatCallStart()) && !app.callJoin.open.Peek()
	})
	if got := app.nav.router.Path(); got == chatCallPath("r-dev") {
		t.Fatalf("dismissing the join sheet navigated: %q", got)
	}

	// Reopen and start with camera only: the toggles pass into the call.
	app.openChatCall("r-dev")
	pumpUntil(t, tt, "join sheet reopened", func() bool { return tt.HasText(locales.ChatCallStart()) })
	if err := tt.Click(locales.KindVideo()); err != nil {
		t.Fatalf("camera toggle: %v", err)
	}
	if err := tt.Click(locales.KindAudio()); err != nil {
		t.Fatalf("microphone toggle: %v", err)
	}
	if err := tt.Click(locales.ChatCallStart()); err != nil {
		t.Fatalf("start call from sheet: %v", err)
	}
	pumpUntil(t, tt, "started call stage", func() bool {
		return app.nav.router.Path() == chatCallPath("r-dev") &&
			tt.HasText(locales.ChatCallLeave()) &&
			tt.HasText(locales.ChatCallCameraOn()) &&
			tt.HasText(locales.ChatCallMicrophoneOff())
	})
	pumpUntil(t, tt, "join sheet closed", func() bool {
		return !tt.HasText(locales.ChatCallStart()) && !tt.HasText(locales.ChatCallMediaNotice())
	})
	room := chatCallFakeRoom(t, app, tt, 0)
	pumpUntil(t, tt, "camera only joined", func() bool {
		snap := callSnapshotAt(app)
		return snap != nil && snap.Phase == callConnected && snap.CameraOn && !snap.MicOn &&
			room.CamEnabled() && !room.MicEnabled()
	})
}

func TestChatCallJoinSheetLoadErrorRetry(t *testing.T) {
	src := newChatCallsStub()
	alice := chatCallTestMember("mem-alice", "u-alice", "Alice")
	src.set(func(s *chatCallsStub) {
		s.callErr = &network.APIError{
			Status: 400, Code: "CHAT_CALL_SESSION_NOT_CONFIGURED",
			Message: "Call session is not properly configured.",
		}
		s.call.Sender = &alice
		s.participants = []network.ChatCallParticipant{chatCallTestParticipant(alice)}
	})
	app := NewApp(src, network.DefaultServer)
	app.session.token = "tok"
	app.session.me.Set(&network.CurrentAccount{ID: "u-me", Name: "me", Nick: "Sheep"})
	app.openChatCallJoin("r-dev")
	tt := ui.NewTesterWith(func() {
		app.chatCallJoinSheet()
	}, 1000, 900, ui.TesterOptions{Dark: true})
	defer tt.Close()

	pumpUntil(t, tt, "join sheet load error", func() bool {
		return tt.HasText(locales.FailedLoad()) &&
			tt.HasText("Call session is not properly configured.") &&
			tt.HasText(locales.Retry())
	})
	if tt.HasText(locales.ChatCallJoin()) || tt.HasText(locales.ChatCallStart()) {
		t.Fatalf("join action offered on load error: %q", tt.Texts())
	}
	src.set(func(s *chatCallsStub) { s.callErr = nil })
	if err := tt.Click(locales.Retry()); err != nil {
		t.Fatalf("retry join sheet load: %v", err)
	}
	pumpUntil(t, tt, "join sheet loaded after retry", func() bool {
		return tt.HasText("Alice") &&
			tt.HasText(locales.ChatCallOngoingCount(1)) &&
			tt.HasText(locales.ChatCallJoin())
	})
}

func TestChatCallPageOngoingJoinMediaControlsModerateLeave(t *testing.T) {
	src := newChatCallsStub()
	alice := chatCallTestMember("mem-alice", "u-alice", "Alice")
	bob := chatCallTestMember("mem-bob", "u-bob", "Bob")
	src.set(func(s *chatCallsStub) {
		s.call.Sender = &alice
		s.participants = []network.ChatCallParticipant{
			chatCallTestParticipant(alice),
			chatCallTestParticipant(bob),
		}
	})
	app, tt := newChatCallsTester(t, src, 1000, 1000, func(app *App) {
		app.snackbar()
		app.chatCallPage("r-dev", func() bool { return false })
	})

	pumpUntil(t, tt, "ongoing call loaded", func() bool {
		return tt.HasText(locales.ChatCallTitle()) &&
			tt.HasText("Launch Room") &&
			tt.HasText(locales.ChatCallOngoingCount(2)) &&
			tt.HasText(locales.ChatCallParticipants()) &&
			tt.HasText(locales.ChatCallMediaNotice()) &&
			tt.HasText("Alice") && tt.HasText("Bob") &&
			tt.HasText(locales.ChatCallJoin()) && tt.HasText(locales.ChatCallInvite())
	})
	if tt.HasText(locales.ChatCallLeave()) || tt.HasText(locales.ChatCallMicrophoneOn()) {
		t.Fatalf("joined-call controls appeared before joining: %q", tt.Texts())
	}
	snap := src.snapshot()
	if snap.getCalls != 1 || snap.partsCalls != 1 {
		t.Fatalf("initial load calls = get %d parts %d, want 1 each", snap.getCalls, snap.partsCalls)
	}

	// Join the ongoing call: the manager connects LiveKit and publishes state.
	if err := tt.Click(locales.ChatCallJoin()); err != nil {
		t.Fatalf("click join: %v", err)
	}
	pumpUntil(t, tt, "joined call", func() bool {
		snap := src.snapshot()
		return snap.joinCalls == 1 && snap.startCalls == 0 &&
			tt.HasText(locales.ChatCallLeave()) &&
			tt.HasText(locales.ChatCallMicrophoneOn()) &&
			tt.HasText(locales.ChatCallCameraOff()) &&
			tt.HasText("Sheep")
	})
	room := chatCallFakeRoom(t, app, tt, 0)
	pumpUntil(t, tt, "initial mic published", func() bool { return room.MicEnabled() })

	// LiveKit participant and track events drive the call stage.
	chatCallEmitParticipant(room, "Alice", "Alice")
	chatCallEmitParticipant(room, "Bob", "Bob")
	chatCallEmitAudio(room, "Alice", "TR_mic_alice", false)
	chatCallEmitAudio(room, "Bob", "TR_mic_bob", true)
	pumpUntil(t, tt, "remote participants shown", func() bool {
		return tt.HasText("Alice") && tt.HasText("Bob")
	})

	// Local microphone/camera/screen-share controls publish to LiveKit.
	if err := tt.Click(locales.ChatCallMicrophoneOn()); err != nil {
		t.Fatalf("click mic on: %v", err)
	}
	pumpUntil(t, tt, "mic muted", func() bool {
		return tt.HasText(locales.ChatCallMicrophoneOff()) && !tt.HasText(locales.ChatCallMicrophoneOn()) && !room.MicEnabled()
	})
	if err := tt.Click(locales.ChatCallMicrophoneOff()); err != nil {
		t.Fatalf("click mic off: %v", err)
	}
	pumpUntil(t, tt, "mic unmuted", func() bool {
		return tt.HasText(locales.ChatCallMicrophoneOn()) && room.MicEnabled()
	})
	if err := tt.Click(locales.ChatCallCameraOff()); err != nil {
		t.Fatalf("click camera off: %v", err)
	}
	pumpUntil(t, tt, "camera on", func() bool {
		return tt.HasText(locales.ChatCallCameraOn()) && room.CamEnabled()
	})
	if err := tt.Click(locales.ChatCallScreenShareOff()); err != nil {
		t.Fatalf("click screen share: %v", err)
	}
	pumpUntil(t, tt, "screen sharing", func() bool {
		return tt.HasText(locales.ChatCallScreenShareOn()) && room.ScreenEnabled()
	})
	if err := tt.Click(locales.ChatCallScreenShareOn()); err != nil {
		t.Fatalf("stop screen share: %v", err)
	}
	pumpUntil(t, tt, "screen share stopped", func() bool {
		return tt.HasText(locales.ChatCallScreenShareOff()) && !room.ScreenEnabled()
	})

	// Participant moderation lives in the participants dialog.
	if err := tt.Click(locales.ChatCallParticipants()); err != nil {
		t.Fatalf("open participants: %v", err)
	}
	pumpUntil(t, tt, "moderation controls", func() bool {
		return tt.HasText(locales.ChatCallMuteMember("Alice")) &&
			tt.HasText(locales.ChatCallKickMember("Bob"))
	})
	if tt.HasText(locales.ChatCallMuteMember("Sheep")) || tt.HasText(locales.ChatCallKickMember("Sheep")) {
		t.Fatalf("self row should not be moderatable: %q", tt.Texts())
	}

	if err := tt.Click(locales.ChatCallMuteMember("Alice")); err != nil {
		t.Fatalf("mute Alice: %v", err)
	}
	pumpUntil(t, tt, "Alice muted", func() bool {
		snap := src.snapshot()
		return len(snap.muteCalls) == 1 && snap.muteCalls[0] == "u-alice" &&
			tt.HasText(locales.ChatCallMutedBadge()) &&
			tt.HasText(locales.ChatCallUnmuteMember("Alice"))
	})
	if err := tt.Click(locales.ChatCallUnmuteMember("Alice")); err != nil {
		t.Fatalf("unmute Alice: %v", err)
	}
	pumpUntil(t, tt, "Alice unmuted", func() bool {
		snap := src.snapshot()
		return len(snap.unmuteCalls) == 1 && snap.unmuteCalls[0] == "u-alice" &&
			tt.HasText(locales.ChatCallMuteMember("Alice"))
	})
	if err := tt.Click(locales.ChatCallKickMember("Bob")); err != nil {
		t.Fatalf("kick Bob: %v", err)
	}
	pumpUntil(t, tt, "Bob kicked", func() bool {
		snap := src.snapshot()
		return len(snap.kickCalls) == 1 && snap.kickCalls[0] == "u-bob" &&
			!tt.HasText("Bob") && !tt.HasText(locales.ChatCallKickMember("Bob"))
	})
	if err := tt.Click(locales.Close()); err != nil {
		t.Fatalf("close participants: %v", err)
	}
	tt.Frame()

	if err := tt.Click(locales.ChatCallLeave()); err != nil {
		t.Fatalf("leave call: %v", err)
	}
	pumpUntil(t, tt, "left call", func() bool {
		snap := src.snapshot()
		return snap.leaveCalls == 1 &&
			tt.HasText(locales.ChatCallJoin()) &&
			!tt.HasText(locales.ChatCallLeave()) &&
			!tt.HasText("Sheep") &&
			!tt.HasText(locales.ChatCallMicrophoneOff())
	})
}

func TestChatCallPageStartEmptyThenLeave(t *testing.T) {
	src := newChatCallsStub()
	_, tt := newChatCallsTester(t, src, 1000, 900, func(app *App) {
		app.snackbar()
		app.chatCallPage("r-dev", func() bool { return false })
	})
	defer tt.Close()

	pumpUntil(t, tt, "empty call state", func() bool {
		return tt.HasText(locales.ChatCallTitle()) &&
			tt.HasText("Launch Room") &&
			tt.HasText(locales.ChatCallEmptyTitle()) &&
			tt.HasText(locales.ChatCallEmptyBody()) &&
			tt.HasText(locales.ChatCallStart()) &&
			tt.HasText(locales.ChatCallMediaNotice())
	})
	if tt.HasText(locales.ChatCallJoin()) || tt.HasText(locales.ChatCallLeave()) {
		t.Fatalf("empty call showed join/leave: %q", tt.Texts())
	}

	// Starting an empty call starts the session and joins it.
	if err := tt.Click(locales.ChatCallStart()); err != nil {
		t.Fatalf("start call: %v", err)
	}
	pumpUntil(t, tt, "started and joined call", func() bool {
		snap := src.snapshot()
		return snap.startCalls == 1 && snap.joinCalls == 1 &&
			tt.HasText(locales.ChatCallLeave()) &&
			tt.HasText(locales.ChatCallOngoingCount(1)) &&
			tt.HasText("Sheep") &&
			tt.HasText(locales.You()) &&
			tt.HasText(locales.ChatCallMicrophoneOn()) &&
			tt.HasText(locales.ChatCallCameraOff()) &&
			!tt.HasText(locales.ChatCallStart())
	})

	// Leaving returns to the empty state.
	if err := tt.Click(locales.ChatCallLeave()); err != nil {
		t.Fatalf("leave empty call: %v", err)
	}
	pumpUntil(t, tt, "left back to empty", func() bool {
		snap := src.snapshot()
		return snap.leaveCalls == 1 &&
			tt.HasText(locales.ChatCallStart()) &&
			tt.HasText(locales.ChatCallEmptyTitle()) &&
			!tt.HasText(locales.ChatCallLeave())
	})
}

func TestChatCallPageInvitePickerSearchAndInvite(t *testing.T) {
	src := newChatCallsStub()
	me := chatCallTestMember("mem-me", "u-me", "Sheep")
	alice := chatCallTestMember("mem-alice", "u-alice", "Alice")
	bob := chatCallTestMember("mem-bob", "u-bob", "Bob")
	carol := chatCallTestMember("mem-carol", "u-carol", "Carol")
	dave := chatCallTestMember("mem-dave", "u-dave", "Dave")
	dave.JoinedAt = nil
	erin := chatCallTestMember("mem-erin", "u-erin", "Erin")
	left := time.Date(2027, 1, 1, 10, 0, 0, 0, time.UTC)
	erin.LeaveAt = &left
	src.set(func(s *chatCallsStub) {
		s.call.Sender = &alice
		s.participants = []network.ChatCallParticipant{chatCallTestParticipant(alice)}
		s.members = []network.ChatMember{me, alice, bob, carol, dave, erin}
		s.inviteErr = errors.New("Target user is not a member of this room.")
	})

	// Open through the route helper so the invite picker starts open.
	app := NewApp(src, network.DefaultServer)
	app.session.token = "tok"
	app.session.me.Set(&network.CurrentAccount{ID: "u-me", Name: "me", Nick: "Sheep"})
	app.openChatCallInvite("r-dev")
	tt := ui.NewTesterWith(func() {
		app.snackbar()
		app.chatCallPage("r-dev", func() bool { return false })
	}, 1000, 1000, ui.TesterOptions{Now: time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC), Dark: true})
	defer tt.Close()

	pumpUntil(t, tt, "invite picker open with candidates", func() bool {
		snap := src.snapshot()
		return snap.membersCalls == 1 &&
			tt.HasText(locales.ChatInviteMemberPlaceholder()) &&
			tt.HasText(locales.ChatCallInviteMember("Bob")) &&
			tt.HasText(locales.ChatCallInviteMember("Carol"))
	})
	// In-call, self, left and unjoined members are not candidates.
	if tt.HasText(locales.ChatCallInviteMember("Dave")) || tt.HasText("Dave") ||
		tt.HasText(locales.ChatCallInviteMember("Erin")) || tt.HasText("Erin") ||
		tt.HasText(locales.ChatCallInviteMember("Sheep")) ||
		tt.HasText(locales.ChatCallInviteMember("Alice")) {
		t.Fatalf("unexpected invite candidates: %q", tt.Texts())
	}

	// A failed invite shows the server error inside the dialog.
	if err := tt.Click(locales.ChatCallInviteMember("Bob")); err != nil {
		t.Fatalf("invite Bob failing: %v", err)
	}
	pumpUntil(t, tt, "invite error shown", func() bool {
		snap := src.snapshot()
		return len(snap.inviteCalls) == 1 && snap.inviteCalls[0] == "u-bob" &&
			tt.HasText("Target user is not a member of this room.")
	})

	// Retrying succeeds: the row shows the invited badge.
	src.set(func(s *chatCallsStub) { s.inviteErr = nil })
	if err := tt.Click(locales.ChatCallInviteMember("Bob")); err != nil {
		t.Fatalf("invite Bob retry: %v", err)
	}
	pumpUntil(t, tt, "Bob invited", func() bool {
		snap := src.snapshot()
		return len(snap.inviteCalls) == 2 && snap.inviteCalls[1] == "u-bob" &&
			tt.HasText(locales.ChatCallInvited()) &&
			!tt.HasText("Target user is not a member of this room.")
	})

	// Searching filters the candidates reactively.
	if err := tt.Focus(locales.ChatInviteMemberPlaceholder()); err != nil {
		t.Fatalf("focus invite search: %v", err)
	}
	tt.Type("car")
	pumpUntil(t, tt, "invite search filters to Carol", func() bool {
		return tt.HasText(locales.ChatCallInviteMember("Carol")) &&
			!tt.HasText(locales.ChatCallInviteMember("Bob"))
	})
	if err := tt.Click(locales.ChatCallInviteMember("Carol")); err != nil {
		t.Fatalf("invite Carol: %v", err)
	}
	pumpUntil(t, tt, "Carol invited", func() bool {
		snap := src.snapshot()
		return len(snap.inviteCalls) == 3 && snap.inviteCalls[2] == "u-carol"
	})
}

func TestChatCallPageInviteMembersError(t *testing.T) {
	src := newChatCallsStub()
	alice := chatCallTestMember("mem-alice", "u-alice", "Alice")
	src.set(func(s *chatCallsStub) {
		s.call.Sender = &alice
		s.participants = []network.ChatCallParticipant{chatCallTestParticipant(alice)}
		s.members = []network.ChatMember{alice}
		s.membersErr = errors.New("members offline")
	})
	app := NewApp(src, network.DefaultServer)
	app.session.token = "tok"
	app.session.me.Set(&network.CurrentAccount{ID: "u-me", Name: "me", Nick: "Sheep"})
	app.openChatCallInvite("r-dev")
	tt := ui.NewTesterWith(func() {
		app.snackbar()
		app.chatCallPage("r-dev", func() bool { return false })
	}, 1000, 900, ui.TesterOptions{Now: time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC), Dark: true})
	defer tt.Close()

	pumpUntil(t, tt, "member list error", func() bool {
		return tt.HasText(locales.ChatInviteMemberPlaceholder()) && tt.HasText("members offline")
	})
}

func TestChatCallPageInviteNoCandidates(t *testing.T) {
	src := newChatCallsStub()
	alice := chatCallTestMember("mem-alice", "u-alice", "Alice")
	other := chatCallTestMember("mem-other", "u-other", "Other")
	src.set(func(s *chatCallsStub) {
		s.call.Sender = &alice
		otherPart := chatCallTestParticipant(other)
		s.participants = []network.ChatCallParticipant{chatCallTestParticipant(alice), otherPart}
		s.members = []network.ChatMember{alice, other}
	})
	app := NewApp(src, network.DefaultServer)
	app.session.token = "tok"
	app.session.me.Set(&network.CurrentAccount{ID: "u-me", Name: "me", Nick: "Sheep"})
	app.openChatCallInvite("r-dev")
	tt := ui.NewTesterWith(func() {
		app.snackbar()
		app.chatCallPage("r-dev", func() bool { return false })
	}, 1000, 900, ui.TesterOptions{Now: time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC), Dark: true})
	defer tt.Close()

	pumpUntil(t, tt, "no invite candidates", func() bool {
		snap := src.snapshot()
		return snap.membersCalls == 1 &&
			tt.HasText(locales.ChatInviteMemberPlaceholder()) &&
			tt.HasText(locales.ChatCallNoInviteCandidates()) &&
			!tt.HasText(locales.ChatCallInviteMember("Other")) &&
			!tt.HasText(locales.ChatCallInviteMember("Alice"))
	})
}

func TestChatCallPagePermissionErrorsToasted(t *testing.T) {
	src := newChatCallsStub()
	alice := chatCallTestMember("mem-alice", "u-alice", "Alice")
	src.set(func(s *chatCallsStub) {
		s.call.Sender = &alice
		s.participants = []network.ChatCallParticipant{chatCallTestParticipant(alice)}
		s.muteErr = &network.APIError{Status: 403, Message: "Only room admin can mute participants."}
		s.kickErr = &network.APIError{Status: 403, Message: "Only room admin can kick participants."}
	})
	app, tt := newChatCallsTester(t, src, 1000, 1000, func(app *App) {
		app.snackbar()
		app.chatCallPage("r-dev", func() bool { return false })
	})
	defer tt.Close()

	pumpUntil(t, tt, "call loaded", func() bool {
		return tt.HasText(locales.ChatCallJoin()) && tt.HasText("Alice")
	})
	if err := tt.Click(locales.ChatCallJoin()); err != nil {
		t.Fatalf("join call: %v", err)
	}
	pumpUntil(t, tt, "joined call", func() bool {
		return tt.HasText(locales.ChatCallLeave()) && tt.HasText("Sheep")
	})
	room := chatCallFakeRoom(t, app, tt, 0)
	chatCallEmitParticipant(room, "Alice", "Alice")
	chatCallEmitAudio(room, "Alice", "TR_mic_alice", false)
	pumpUntil(t, tt, "remote participant shown", func() bool { return tt.HasText("Alice") })
	if err := tt.Click(locales.ChatCallParticipants()); err != nil {
		t.Fatalf("open participants: %v", err)
	}
	pumpUntil(t, tt, "moderation controls", func() bool {
		return tt.HasText(locales.ChatCallMuteMember("Alice")) &&
			tt.HasText(locales.ChatCallKickMember("Alice"))
	})

	// Mute is forbidden: the server message is toasted and the row stays unmuted.
	if err := tt.Click(locales.ChatCallMuteMember("Alice")); err != nil {
		t.Fatalf("mute Alice: %v", err)
	}
	pumpUntil(t, tt, "mute permission toast", func() bool {
		return tt.HasText("Only room admin can mute participants.") &&
			!tt.HasText(locales.ChatCallMutedBadge()) &&
			tt.HasText(locales.ChatCallMuteMember("Alice"))
	})

	// Kick is forbidden: its server message is toasted and Alice stays listed.
	if err := tt.Click(locales.ChatCallKickMember("Alice")); err != nil {
		t.Fatalf("kick Alice: %v", err)
	}
	pumpUntil(t, tt, "kick permission toast", func() bool {
		snap := src.snapshot()
		return snap.kickCalls != nil && len(snap.kickCalls) == 1 &&
			tt.HasText("Only room admin can kick participants.") &&
			tt.HasText("Alice")
	})
}

func TestChatCallPageLoadErrorRetryAndSignIn(t *testing.T) {
	src := newChatCallsStub()
	alice := chatCallTestMember("mem-alice", "u-alice", "Alice")
	src.set(func(s *chatCallsStub) {
		s.callErr = &network.APIError{
			Status: 400, Code: "CHAT_CALL_SESSION_NOT_CONFIGURED",
			Message: "Call session is not properly configured.",
		}
	})
	_, tt := newChatCallsTester(t, src, 1000, 900, func(app *App) {
		app.chatCallPage("r-dev", func() bool { return false })
	})
	defer tt.Close()

	pumpUntil(t, tt, "call load error", func() bool {
		return tt.HasText(locales.FailedLoad()) &&
			tt.HasText("Call session is not properly configured.") &&
			tt.HasText(locales.Retry())
	})

	src.set(func(s *chatCallsStub) {
		s.callErr = nil
		s.call.Sender = &alice
		s.participants = []network.ChatCallParticipant{chatCallTestParticipant(alice)}
	})
	if err := tt.Click(locales.Retry()); err != nil {
		t.Fatalf("retry call load: %v", err)
	}
	pumpUntil(t, tt, "call loaded after retry", func() bool {
		return tt.HasText("Alice") && tt.HasText(locales.ChatCallOngoingCount(1)) &&
			!tt.HasText(locales.FailedLoad())
	})

	// A real client without a token shows the sign-in state instead of fetching.
	realClient := network.NewClient(network.DefaultServer)
	app := NewApp(realClient, network.DefaultServer)
	tt2 := ui.NewTesterWith(func() {
		app.chatCallPage("r-dev", func() bool { return false })
	}, 1000, 900, ui.TesterOptions{Dark: true})
	defer tt2.Close()
	pumpUntil(t, tt2, "call page sign-in state", func() bool {
		return tt2.HasText(locales.ChatSignInTitle()) && tt2.HasText(locales.ChatSignInBody())
	})
}

func TestChatCallPageStubSourceSignedInWithoutToken(t *testing.T) {
	// A stub source counts as signed in so pages are testable without a token.
	src := newChatCallsStub()
	app := NewApp(src, network.DefaultServer)
	tt := ui.NewTesterWith(func() {
		app.chatCallPage("r-dev", func() bool { return false })
	}, 1000, 900, ui.TesterOptions{Dark: true})
	defer tt.Close()
	pumpUntil(t, tt, "stub source call page loads", func() bool {
		return tt.HasText(locales.ChatCallTitle()) && tt.HasText("Launch Room")
	})
}

func TestChatCallRoomBanner(t *testing.T) {
	src := newChatCallsStub()
	src.set(func(s *chatCallsStub) {
		s.active = map[string]network.ChatCallSummary{
			"r-dev": {
				RoomID: "r-dev", CallID: "c1", ParticipantCount: 2,
				Participants: []network.ChatCallActiveParticipant{
					{Identity: "alice", Name: "Alice"},
					{Identity: "bob", Name: "Bob"},
				},
			},
		}
	})
	app, tt := newChatCallsTester(t, src, 1000, 700, func(app *App) {
		ui.Box().Style(s.Of(s.Width(s.Fill), s.Height(s.Fill))).Children(func() {
			app.chatCallRoomBanner("r-dev")
		})
		app.chatCallJoinSheet()
	})
	defer tt.Close()

	pumpUntil(t, tt, "active call banner", func() bool {
		snap := src.snapshot()
		return snap.activeCalls >= 1 &&
			tt.HasText(locales.ChatCallOngoingCount(2)) &&
			tt.HasText(locales.ChatCallJoin())
	})
	if err := tt.Click(locales.ChatCallJoin()); err != nil {
		t.Fatalf("click banner join: %v", err)
	}
	pumpUntil(t, tt, "join sheet from banner", func() bool {
		return app.callJoin.open.Peek() &&
			tt.HasText("Launch Room") &&
			tt.HasText(locales.ChatCallJoin())
	})
	if got := app.nav.router.Path(); got == "/spaces/rooms/r-dev/call" {
		t.Fatalf("banner join navigated to the call page: %q", got)
	}

	// No active call in the room: the banner stays hidden.
	src.set(func(s *chatCallsStub) { s.active = map[string]network.ChatCallSummary{} })
	_, tt2 := newChatCallsTester(t, src, 1000, 700, func(app *App) {
		ui.Box().Style(s.Of(s.Width(s.Fill), s.Height(s.Fill))).Children(func() {
			app.chatCallRoomBanner("r-dev")
		})
	})
	defer tt2.Close()
	pumpUntil(t, tt2, "banner polled inactive call", func() bool {
		return src.snapshot().activeCalls >= 2
	})
	tt2.Frame()
	if tt2.HasText(locales.ChatCallJoin()) || tt2.HasText(locales.ChatCallOngoingCount(2)) {
		t.Fatalf("banner shown without an active call: %q", tt2.Texts())
	}
}

func TestChatCallHelpers(t *testing.T) {
	alice := chatCallTestMember("mem-alice", "u-alice", "Alice")
	bob := chatCallTestMember("mem-bob", "u-bob", "Bob")
	participants := []network.ChatCallParticipant{chatCallTestParticipant(alice)}

	if rows := chatCallRows(participants, true, "u-me", "Sheep"); len(rows) != 2 ||
		chatCallParticipantAccountID(rows[1]) != "u-me" {
		t.Fatalf("joined rows = %+v", rows)
	}
	if rows := chatCallRows(participants, false, "u-me", "Sheep"); len(rows) != 1 {
		t.Fatalf("unjoined rows = %+v", rows)
	}
	if rows := chatCallRows(participants, true, "u-alice", "Alice"); len(rows) != 1 {
		t.Fatalf("self already listed rows = %+v", rows)
	}

	candidates := chatCallInviteCandidates([]network.ChatMember{alice, bob}, participants, "u-me")
	if len(candidates) != 1 || candidates[0].AccountID != "u-bob" {
		t.Fatalf("invite candidates = %+v", candidates)
	}
	filtered := filterChatCallMembers(candidates, "BOB")
	if len(filtered) != 1 || filtered[0].AccountID != "u-bob" {
		t.Fatalf("filtered candidates = %+v", filtered)
	}
	if filterChatCallMembers(candidates, "zzz") != nil && len(filterChatCallMembers(candidates, "zzz")) != 0 {
		t.Fatalf("filtered miss should be empty")
	}

	room := network.ChatRoom{ID: "r-dev", AccountID: new("u-alice")}
	call := network.ChatCall{Sender: &bob}
	if !chatCallParticipantIsHost(chatCallTestParticipant(alice), &call, &room) {
		t.Fatalf("room owner should be host")
	}
	if !chatCallParticipantIsHost(chatCallTestParticipant(bob), &call, &room) {
		t.Fatalf("call sender should be host")
	}
	if chatCallParticipantIsHost(chatCallTestParticipant(bob), nil, &room) {
		t.Fatalf("non-owner without call sender should not be host")
	}

	// Compile-time proof the stub satisfies every call source.
	var _ ChatCallSource = (*chatCallsStub)(nil)
	var _ ChatCallMembersSource = (*chatCallsStub)(nil)
	var _ ChatCallRoomSource = (*chatCallsStub)(nil)
}
