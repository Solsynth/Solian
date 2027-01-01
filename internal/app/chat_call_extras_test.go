package app

import (
	"context"
	"testing"

	"solian/internal/network"
	"solian/locales"

	"src.solsynth.dev/islandui/iuf"
	"src.solsynth.dev/islandui/iuf/plugins/screencapture"
	"src.solsynth.dev/islandui/iuf/plugins/webrtc"
	"src.solsynth.dev/islandui/iuf/screen"
)

func TestChatCallScreenSharePickerOverlayAndTools(t *testing.T) {
	src := newChatCallsStub()
	alice := chatCallTestMember("mem-alice", "u-alice", "Alice")
	src.set(func(s *chatCallsStub) {
		s.call.Sender = &alice
		s.participants = []network.ChatCallParticipant{chatCallTestParticipant(alice)}
	})

	app, tt := newChatCallsTester(t, src, 1100, 900, func(app *App) {
		app.snackbar()
		app.chatCallPage("r-dev", func() bool { return true })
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

	// Tool participant appears in header Tools button and opens the tools dialog.
	chatCallEmitParticipant(room, "alice_tool_recorder", "Recorder")
	pumpUntil(t, tt, "tools button shown", func() bool {
		return tt.HasText("Tools in call")
	})
	if err := tt.Click("Tools in call"); err != nil {
		t.Fatalf("open tools dialog: %v", err)
	}
	pumpUntil(t, tt, "tools dialog lists tool participant", func() bool {
		return tt.HasText("recorder · alice_tool_recorder")
	})
	if err := tt.Click(locales.Close()); err != nil {
		t.Fatalf("close tools dialog: %v", err)
	}

	// Video rotation + local volume controls on remote participant.
	chatCallEmitParticipant(room, "Alice", "Alice")
	chatCallEmitVideo(room, "Alice", "TR_cam_alice", webrtc.TrackSourceCamera, false)
	pumpUntil(t, tt, "Alice video tile with rotate button", func() bool {
		return tt.HasText("Rotate video")
	})
	if err := tt.Click("Rotate video"); err != nil {
		t.Fatalf("rotate video: %v", err)
	}
	if err := tt.Click(locales.ChatCallParticipants()); err != nil {
		t.Fatalf("open participants dialog: %v", err)
	}
	pumpUntil(t, tt, "rotated state and volume shown", func() bool {
		return tt.HasText("Rotate (90°)") && tt.HasText("100%")
	})
	app.calls.SetParticipantVolume("Alice", 1.5)
	if got := app.calls.ParticipantVolume("Alice"); got != 1.5 {
		t.Fatalf("ParticipantVolume = %v, want 1.5", got)
	}
	app.calls.SetParticipantVolume("Alice", 5.0)
	if got := app.calls.ParticipantVolume("Alice"); got != 2.0 {
		t.Fatalf("ParticipantVolume clamped = %v, want 2.0", got)
	}
	if err := tt.Click("Reset"); err != nil {
		t.Fatalf("reset rotation: %v", err)
	}
	pumpUntil(t, tt, "rotation reset", func() bool {
		return tt.HasText("Rotate 90°")
	})
	if err := tt.Click(locales.Close()); err != nil {
		t.Fatalf("close participants dialog: %v", err)
	}

	// Desktop call overlay toggle updates callOverlayOpen signal and closes cleanly.
	if app.calls.overlayOpen.Peek() {
		t.Fatal("overlay should start closed")
	}
	app.toggleCallOverlay()
	if !app.calls.overlayOpen.Peek() {
		t.Fatal("toggleCallOverlay should open overlay while call is active")
	}
	app.closeCallOverlay()
	if app.calls.overlayOpen.Peek() {
		t.Fatal("closeCallOverlay should close overlay")
	}

	// StartScreenShare with explicit display/window config enables screen share.
	app.calls.StartScreenShare(webrtc.ScreenShareConfig{
		DisplayID:    1,
		FrameRate:    60,
		HideCursor:   true,
		IncludeAudio: true,
	})
	pumpUntil(t, tt, "screen share active", func() bool {
		return room.ScreenEnabled() && tt.HasText(locales.ChatCallScreenShareOn())
	})
	app.calls.StopScreenShare()
	pumpUntil(t, tt, "screen share stopped", func() bool {
		return !room.ScreenEnabled() && tt.HasText(locales.ChatCallScreenShareOff())
	})

	// Screen share hooks helper sanity check.
	hooks := screenShareHooks{
		displays: func() []screen.Display {
			return []screen.Display{{ID: 1, Label: "Built-in Retina", Primary: true, Bounds: iuf.Rectangle{Width: 2560, Height: 1600}}}
		},
		windows: func(context.Context) ([]screencapture.Window, error) {
			return []screencapture.Window{{ID: 42, Title: "Solian", App: "SolianNext"}}, nil
		},
		access:  func() bool { return true },
		request: func() bool { return true },
	}
	if len(hooks.displays()) != 1 {
		t.Fatal("expected 1 stub display")
	}
}
