package app

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"solian/internal/network"
	"solian/locales"

	"src.solsynth.dev/islandui/iuf/plugins/livekit"
	"src.solsynth.dev/islandui/iuf/plugins/webrtc"
	"src.solsynth.dev/islandui/iuf/ui"
)

type failOpHandle struct {
	livekit.RoomHandle
	camErr error
}

func (h *failOpHandle) SetCameraEnabled(ctx context.Context, enabled bool, cfg webrtc.VideoConfig) error {
	if h.camErr != nil {
		return h.camErr
	}
	return h.RoomHandle.SetCameraEnabled(ctx, enabled, cfg)
}

type failOpBackend struct {
	inner  *livekit.FakeBackend
	camErr error
}

func (b failOpBackend) Connect(ctx context.Context, url, token string, opts livekit.RoomOptions, onEvent func(livekit.Event)) (livekit.RoomHandle, error) {
	h, err := b.inner.Connect(ctx, url, token, opts, onEvent)
	if err != nil {
		return nil, err
	}
	return &failOpHandle{RoomHandle: h, camErr: b.camErr}, nil
}

func callSnapshotAt(app *App) *callSnapshot {
	return app.calls.state.Peek()
}

func TestChatCallLiveEventsTracksAndVideoSink(t *testing.T) {
	src := newChatCallsStub()
	alice := chatCallTestMember("mem-alice", "u-alice", "Alice")
	src.set(func(s *chatCallsStub) {
		s.call.Sender = &alice
		s.participants = []network.ChatCallParticipant{chatCallTestParticipant(alice)}
	})
	app, tt := newChatCallsTester(t, src, 1100, 900, func(app *App) {
		app.snackbar()
		app.chatCallPage("r-dev", func() bool { return false })
	})
	defer tt.Close()

	pumpUntil(t, tt, "landing loaded", func() bool { return tt.HasText(locales.ChatCallJoin()) })
	if err := tt.Click(locales.ChatCallJoin()); err != nil {
		t.Fatalf("join: %v", err)
	}
	pumpUntil(t, tt, "joined stage", func() bool {
		return tt.HasText(locales.ChatCallLeave()) && tt.HasText("Sheep")
	})
	room := chatCallFakeRoom(t, app, tt, 0)
	pumpUntil(t, tt, "mic applied", func() bool { return room.MicEnabled() })

	chatCallEmitParticipant(room, "Alice", "Alice")
	chatCallEmitAudio(room, "Alice", "TR_mic_alice", false)
	chatCallEmitVideo(room, "Alice", "TR_cam_alice", webrtc.TrackSourceCamera, false)
	pumpUntil(t, tt, "Alice with camera track", func() bool {
		snap := callSnapshotAt(app)
		if snap == nil {
			return false
		}
		p := callParticipantByAccountIDValue(snap, "u-alice")
		if p == nil {
			return false
		}
		track, ok := snap.Tracks["TR_cam_alice"]
		return ok && track.Sink != nil && p.VideoTrackSID == "TR_cam_alice" &&
			!p.Muted && p.CameraOn && !p.ScreenSharing && tt.HasText("Alice")
	})

	// Video frames pushed by LiveKit land in the sink's bitmap via the UI thread.
	snap := callSnapshotAt(app)
	sink := snap.Tracks["TR_cam_alice"].Sink
	raw := make([]byte, 16*12+2*(8*6))
	frame, err := webrtc.NewI420Frame(16, 12, raw, 16*time.Millisecond)
	if err != nil {
		t.Fatal(err)
	}
	room.EmitVideoFrame("TR_cam_alice", frame)
	pumpUntil(t, tt, "video frame rendered", func() bool {
		w, h := sink.Size()
		return w == 16 && h == 12
	})

	// Active speaker event marks the speaker.
	room.Emit(livekit.Event{Kind: livekit.EventActiveSpeakersChanged, ActiveSpeakers: []string{"Alice"}})
	pumpUntil(t, tt, "Alice speaking", func() bool {
		snap := callSnapshotAt(app)
		p := callParticipantByAccountIDValue(snap, "u-alice")
		return p != nil && p.Speaking
	})

	// Screen share track takes priority as the participant's active video.
	chatCallEmitVideo(room, "Alice", "TR_screen_alice", webrtc.TrackSourceScreenShare, false)
	pumpUntil(t, tt, "screen share active", func() bool {
		snap := callSnapshotAt(app)
		p := callParticipantByAccountIDValue(snap, "u-alice")
		track, ok := snap.Tracks["TR_screen_alice"]
		return ok && track.Sink != nil && p != nil &&
			p.ScreenSharing && p.VideoTrackSID == "TR_screen_alice" &&
			p.ScreenTrackSID == "TR_screen_alice"
	})

	// Muting the screen share falls back to the camera track.
	room.Emit(livekit.Event{Kind: livekit.EventTrackMuted, Track: &livekit.TrackPublication{SID: "TR_screen_alice"}})
	pumpUntil(t, tt, "screen share muted", func() bool {
		snap := callSnapshotAt(app)
		p := callParticipantByAccountIDValue(snap, "u-alice")
		return p != nil && !p.ScreenSharing && p.VideoTrackSID == "TR_cam_alice"
	})
	room.Emit(livekit.Event{Kind: livekit.EventTrackUnmuted, Track: &livekit.TrackPublication{SID: "TR_screen_alice"}})
	pumpUntil(t, tt, "screen share unmuted", func() bool {
		snap := callSnapshotAt(app)
		p := callParticipantByAccountIDValue(snap, "u-alice")
		return p != nil && p.ScreenSharing && p.VideoTrackSID == "TR_screen_alice"
	})

	// View mode toggles through the header action.
	if err := tt.Click(locales.ChatCallStage()); err != nil {
		t.Fatalf("stage view: %v", err)
	}
	pumpUntil(t, tt, "stage mode", func() bool {
		snap := callSnapshotAt(app)
		return snap != nil && snap.ViewMode == callViewStage && tt.HasText(locales.ChatCallGrid())
	})
	if err := tt.Click(locales.ChatCallGrid()); err != nil {
		t.Fatalf("grid view: %v", err)
	}
	pumpUntil(t, tt, "grid mode", func() bool {
		snap := callSnapshotAt(app)
		return snap != nil && snap.ViewMode == callViewGrid
	})

	// Track unsubscribe detaches and closes the video sink.
	screenSink := callSnapshotAt(app).Tracks["TR_screen_alice"].Sink
	room.Emit(livekit.Event{Kind: livekit.EventTrackUnsubscribed, Track: &livekit.TrackPublication{SID: "TR_screen_alice"}})
	pumpUntil(t, tt, "screen track removed", func() bool {
		snap := callSnapshotAt(app)
		_, ok := snap.Tracks["TR_screen_alice"]
		return !ok && screenSink.Push(frame) != nil
	})

	// Participant disconnect removes them and closes their remaining sink.
	camSink := callSnapshotAt(app).Tracks["TR_cam_alice"].Sink
	room.Emit(livekit.Event{
		Kind:        livekit.EventParticipantDisconnected,
		Participant: &livekit.Participant{SID: "PA_Alice", Identity: "Alice"},
	})
	pumpUntil(t, tt, "Alice removed", func() bool {
		snap := callSnapshotAt(app)
		_, stillThere := snap.Tracks["TR_cam_alice"]
		return callParticipantByAccountIDValue(snap, "u-alice") == nil &&
			!stillThere && !tt.HasText("Alice") &&
			errors.Is(camSink.Push(frame), webrtc.ErrClosed)
	})

	if err := tt.Click(locales.ChatCallLeave()); err != nil {
		t.Fatalf("leave: %v", err)
	}
	pumpUntil(t, tt, "left call", func() bool {
		return callSnapshotAt(app) == nil
	})
}

func callParticipantByAccountIDValue(snap *callSnapshot, accountID string) *callParticipantSnapshot {
	if snap == nil {
		return nil
	}
	for i := range snap.Participants {
		if snap.Participants[i].AccountID == accountID {
			return &snap.Participants[i]
		}
	}
	return nil
}

func TestChatCallPreJoinTogglesPassJoinOptions(t *testing.T) {
	src := newChatCallsStub()
	app, tt := newChatCallsTester(t, src, 1000, 900, func(app *App) {
		app.snackbar()
		app.chatCallPage("r-dev", func() bool { return false })
	})
	defer tt.Close()

	pumpUntil(t, tt, "landing", func() bool { return tt.HasText(locales.ChatCallStart()) })
	if err := tt.Click(locales.KindVideo()); err != nil {
		t.Fatalf("camera toggle: %v", err)
	}
	if err := tt.Click(locales.KindAudio()); err != nil {
		t.Fatalf("microphone toggle: %v", err)
	}
	if err := tt.Click(locales.ChatCallStart()); err != nil {
		t.Fatalf("start call: %v", err)
	}
	pumpUntil(t, tt, "joined stage", func() bool {
		return tt.HasText(locales.ChatCallLeave()) && tt.HasText(locales.ChatCallCameraOn())
	})
	room := chatCallFakeRoom(t, app, tt, 0)
	pumpUntil(t, tt, "camera only joined", func() bool {
		snap := callSnapshotAt(app)
		return snap != nil && snap.Phase == callConnected && snap.CameraOn && !snap.MicOn &&
			room.CamEnabled() && !room.MicEnabled() &&
			tt.HasText(locales.ChatCallMicrophoneOff())
	})
}

func TestChatCallToggleErrorRevertsAndToasts(t *testing.T) {
	src := newChatCallsStub()
	src.set(func(s *chatCallsStub) {
		s.call.Sender = nil
		s.participants = nil
	})
	app := NewApp(src, network.DefaultServer)
	app.session.token = "tok"
	app.session.me.Set(&network.CurrentAccount{ID: "u-me", Name: "me", Nick: "Sheep"})
	inner := livekit.NewFakeBackend()
	app.calls.backend = failOpBackend{inner: inner, camErr: errors.New("camera busy")}
	app.calls.reconnectBase = 5 * time.Millisecond
	tt := ui.NewTesterWith(func() {
		app.snackbar()
		app.chatCallPage("r-dev", func() bool { return false })
	}, 1100, 900, ui.TesterOptions{Now: time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC), Dark: true})
	t.Cleanup(func() {
		app.calls.Leave(false)
		tt.Close()
	})

	pumpUntil(t, tt, "landing", func() bool { return tt.HasText(locales.ChatCallStart()) })
	if err := tt.Click(locales.ChatCallStart()); err != nil {
		t.Fatalf("start call: %v", err)
	}
	pumpUntil(t, tt, "joined", func() bool { return tt.HasText(locales.ChatCallCameraOff()) })
	if err := tt.Click(locales.ChatCallCameraOff()); err != nil {
		t.Fatalf("camera on: %v", err)
	}
	pumpUntil(t, tt, "camera failure reverts", func() bool {
		return tt.HasText("camera busy") && tt.HasText(locales.ChatCallCameraOff()) &&
			!tt.HasText(locales.ChatCallCameraOn())
	})
}

func TestChatCallReconnectAndTerminalErrorRetry(t *testing.T) {
	src := newChatCallsStub()
	alice := chatCallTestMember("mem-alice", "u-alice", "Alice")
	src.set(func(s *chatCallsStub) {
		s.call.Sender = &alice
		s.participants = []network.ChatCallParticipant{chatCallTestParticipant(alice)}
	})
	app, tt := newChatCallsTester(t, src, 1000, 900, func(app *App) {
		app.snackbar()
		app.chatCallPage("r-dev", func() bool { return false })
	})
	defer tt.Close()

	pumpUntil(t, tt, "landing", func() bool { return tt.HasText(locales.ChatCallJoin()) })
	if err := tt.Click(locales.ChatCallJoin()); err != nil {
		t.Fatal(err)
	}
	pumpUntil(t, tt, "joined", func() bool { return tt.HasText(locales.ChatCallLeave()) })
	room := chatCallFakeRoom(t, app, tt, 0)
	pumpUntil(t, tt, "mic applied", func() bool { return room.MicEnabled() })

	// SDK reconnect state surfaces in the stage.
	room.Emit(livekit.Event{Kind: livekit.EventReconnecting})
	pumpUntil(t, tt, "reconnecting", func() bool {
		snap := callSnapshotAt(app)
		return snap != nil && snap.Phase == callReconnecting &&
			tt.HasText(locales.ChatCallReconnecting())
	})
	room.Emit(livekit.Event{Kind: livekit.EventReconnected})
	pumpUntil(t, tt, "reconnected", func() bool {
		snap := callSnapshotAt(app)
		return snap != nil && snap.Phase == callConnected
	})

	// A non-terminal disconnect schedules a reconnect using cached creds.
	room.Emit(livekit.Event{Kind: livekit.EventDisconnected, Reason: "client_initiated"})
	pumpUntil(t, tt, "reconnected room", func() bool {
		snap := callSnapshotAt(app)
		fb := app.calls.backend.(*livekit.FakeBackend)
		return snap != nil && snap.Phase == callConnected && len(fb.Rooms()) == 2
	})
	if snap := src.snapshot(); snap.joinCalls != 1 {
		t.Fatalf("reconnect fetched fresh credentials: joinCalls = %d, want 1", snap.joinCalls)
	}
	room2 := chatCallFakeRoom(t, app, tt, 1)
	pumpUntil(t, tt, "mic re-applied after reconnect", func() bool { return room2.MicEnabled() })

	// A terminal disconnect shows the error and stays on the stage for retry.
	room2.Emit(livekit.Event{Kind: livekit.EventDisconnected, Reason: "participant_removed"})
	pumpUntil(t, tt, "removed error", func() bool {
		snap := callSnapshotAt(app)
		return snap != nil && snap.Error == locales.ChatCallRemoved() &&
			!snap.HasJoined && tt.HasText(locales.ChatCallRemoved()) &&
			tt.HasText(locales.Retry())
	})
	tt.Advance(20 * time.Millisecond)
	tt.Frame()
	if fb := app.calls.backend.(*livekit.FakeBackend); len(fb.Rooms()) != 2 {
		t.Fatalf("terminal disconnect reconnected: rooms = %d, want 2", len(fb.Rooms()))
	}

	// Retry joins again with stored options.
	if err := tt.Click(locales.Retry()); err != nil {
		t.Fatalf("retry: %v", err)
	}
	pumpUntil(t, tt, "retried call", func() bool {
		snap := callSnapshotAt(app)
		fb := app.calls.backend.(*livekit.FakeBackend)
		return snap != nil && snap.Phase == callConnected && len(fb.Rooms()) == 3 &&
			tt.HasText(locales.ChatCallLeave()) && tt.HasText("Sheep")
	})
	if snap := src.snapshot(); snap.joinCalls != 2 {
		t.Fatalf("retry joinCalls = %d, want 2", snap.joinCalls)
	}
}

func TestChatCallJoinFailureRetry(t *testing.T) {
	src := newChatCallsStub()
	src.set(func(s *chatCallsStub) {
		s.joinErr = errors.New("call session is not configured")
	})
	_, tt := newChatCallsTester(t, src, 1000, 900, func(app *App) {
		app.snackbar()
		app.chatCallPage("r-dev", func() bool { return false })
	})
	defer tt.Close()

	pumpUntil(t, tt, "landing", func() bool { return tt.HasText(locales.ChatCallStart()) })
	if err := tt.Click(locales.ChatCallStart()); err != nil {
		t.Fatal(err)
	}
	pumpUntil(t, tt, "join failure shown", func() bool {
		return tt.HasText("call session is not configured") && tt.HasText(locales.Retry())
	})
	src.set(func(s *chatCallsStub) { s.joinErr = nil })
	if err := tt.Click(locales.Retry()); err != nil {
		t.Fatalf("retry: %v", err)
	}
	pumpUntil(t, tt, "recovered join", func() bool {
		return tt.HasText(locales.ChatCallLeave()) && tt.HasText("Sheep")
	})
}

func TestChatCallDockMinimizedAndReturn(t *testing.T) {
	src := newChatCallsStub()
	alice := chatCallTestMember("mem-alice", "u-alice", "Alice")
	src.set(func(s *chatCallsStub) {
		s.call.Sender = &alice
		s.participants = []network.ChatCallParticipant{chatCallTestParticipant(alice)}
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

	pumpUntil(t, tt, "call page landing", func() bool { return tt.HasText(locales.ChatCallJoin()) })
	if err := tt.Click(locales.ChatCallJoin()); err != nil {
		t.Fatal(err)
	}
	pumpUntil(t, tt, "call stage", func() bool {
		return tt.HasText(locales.ChatCallLeave()) && tt.HasText("Sheep")
	})
	room := chatCallFakeRoom(t, app, tt, 0)
	pumpUntil(t, tt, "mic applied", func() bool { return room.MicEnabled() })

	// Back to the shell: the call docks bottom-center.
	app.popRoute()
	pumpUntil(t, tt, "call dock", func() bool {
		return tt.HasText(locales.ChatCallReturn()) && tt.HasText("Launch Room") &&
			tt.HasText(locales.ChatCallMicrophoneOn()) && tt.HasText(locales.ChatCallLeave())
	})
	if err := tt.Click(locales.ChatCallMicrophoneOn()); err != nil {
		t.Fatalf("dock mic: %v", err)
	}
	pumpUntil(t, tt, "dock mic muted", func() bool {
		return tt.HasText(locales.ChatCallMicrophoneOff()) && !room.MicEnabled()
	})

	// Returning to the call pops back to the stage; the dock yields.
	if err := tt.Click(locales.ChatCallReturn()); err != nil {
		t.Fatalf("return to call: %v", err)
	}
	pumpUntil(t, tt, "call page restored", func() bool {
		return app.nav.router.Path() == chatCallPath("r-dev") &&
			tt.HasText(locales.ChatCallCameraOff()) &&
			!tt.HasText(locales.ChatCallReturn())
	})

	// Minimize again and leave from the dock.
	app.popRoute()
	pumpUntil(t, tt, "dock again", func() bool { return tt.HasText(locales.ChatCallReturn()) })
	if err := tt.Click(locales.ChatCallLeave()); err != nil {
		t.Fatalf("dock leave: %v", err)
	}
	pumpUntil(t, tt, "dock gone after leave", func() bool {
		return callSnapshotAt(app) == nil && !tt.HasText(locales.ChatCallReturn()) &&
			src.snapshot().leaveCalls == 1
	})
}

func TestIncomingCallInviteDialogDedupeAndJoin(t *testing.T) {
	src := newChatCallsStub()
	app := NewApp(src, network.DefaultServer)
	app.session.token = "tok"
	app.session.me.Set(&network.CurrentAccount{ID: "u-me", Name: "me", Nick: "Sheep"})
	app.calls.backend = livekit.NewFakeBackend()
	app.calls.reconnectBase = 5 * time.Millisecond
	tt := ui.NewTesterWith(app.View, 1200, 820, ui.TesterOptions{
		Now:  time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC),
		Dark: true,
	})
	defer tt.Close()
	t.Cleanup(func() { app.calls.Leave(false) })
	tt.Frame()
	c := app.realtime.ctx
	if c == nil {
		t.Fatal("app has no window context")
	}

	if _, ok := parseIncomingCallInvite(json.RawMessage(`{"room_id":""}`)); ok {
		t.Fatal("invalid invite parsed")
	}
	raw := json.RawMessage(`{
		"room_id":"r-dev","call_id":"c1","session_id":"s1",
		"caller_id":"u-alice","caller_name":"Alice","room_name":"Launch Room"
	}`)
	app.realtime.handlePacket(c, network.WSPacket{Type: "call.invited", Data: raw})
	pumpUntil(t, tt, "incoming call dialog", func() bool {
		return tt.HasText(locales.ChatCallIncomingTitle()) &&
			tt.HasText(locales.ChatCallIncomingBody("Alice", "Launch Room")) &&
			tt.HasText(locales.ChatCallDismiss()) &&
			tt.HasText(locales.ChatCallJoin())
	})
	// A duplicate invite while the dialog is up changes nothing.
	app.realtime.handlePacket(c, network.WSPacket{Type: "call.invited", Data: raw})
	tt.Frame()

	// Dismiss marks the invite handled for 30 seconds.
	if err := tt.Click(locales.ChatCallDismiss()); err != nil {
		t.Fatalf("dismiss invite: %v", err)
	}
	pumpUntil(t, tt, "invite dismissed", func() bool {
		return !tt.HasText(locales.ChatCallIncomingTitle())
	})
	app.realtime.handlePacket(c, network.WSPacket{Type: "call.invited", Data: raw})
	tt.Frame()
	if tt.HasText(locales.ChatCallIncomingTitle()) {
		t.Fatal("duplicate invite redisplayed within the dedupe window")
	}
	tt.Advance(31 * time.Second)
	app.realtime.handlePacket(c, network.WSPacket{Type: "call.invited", Data: raw})
	pumpUntil(t, tt, "invite after dedupe expires", func() bool {
		return tt.HasText(locales.ChatCallIncomingTitle())
	})

	// Join accepts the invite: connects LiveKit and opens the call page.
	if err := tt.Click(locales.ChatCallJoin()); err != nil {
		t.Fatalf("join incoming call: %v", err)
	}
	pumpUntil(t, tt, "joined from invite", func() bool {
		snap := callSnapshotAt(app)
		return app.nav.router.Path() == chatCallPath("r-dev") &&
			src.snapshot().joinCalls == 1 &&
			snap != nil && snap.Phase == callConnected &&
			tt.HasText(locales.ChatCallLeave())
	})

	// Another invite for the room we're already in is suppressed.
	other := json.RawMessage(`{
		"room_id":"r-dev","call_id":"c2","session_id":"s2",
		"caller_id":"u-bob","caller_name":"Bob","room_name":"Launch Room"
	}`)
	app.realtime.handlePacket(c, network.WSPacket{Type: "call.invited", Data: other})
	tt.Frame()
	if tt.HasText(locales.ChatCallIncomingTitle()) {
		t.Fatal("invite shown while already in that room's call")
	}
}
