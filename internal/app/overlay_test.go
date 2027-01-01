package app

import (
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"solian/internal/network"
	"solian/locales"

	"src.solsynth.dev/islandui/iuf/ui"
)

// TestTaskOverlayStacksOnCanvasAndYieldsToOverlayWindow: the pill lives on
// the app's canvas through OverlayTop, and hides there while a system overlay
// window shows it instead — the handoff desktop uses, and the canvas-only
// path phones and browsers always take.
func TestTaskOverlayStacksOnCanvasAndYieldsToOverlayWindow(t *testing.T) {
	src := &uploadStub{extendedSource: &extendedSource{fakeSource: &fakeSource{}}}
	app, tt := newTestApp(src, 1280, 820)
	defer tt.Close()
	tt.Frame()

	id := app.tasks.addTask("Uploading a.png", taskTypeDriveUpload, taskInProgress, nil)
	app.tasks.setProgress(id, 0.42, locales.TaskStageUploadingSource())
	pumpUntil(t, tt, "canvas pill", func() bool {
		return tt.HasText("Uploading a.png") && tt.HasText("42%")
	})

	// While the system overlay window shows the pill, the canvas keeps none.
	app.tasks.winShown.Set(true)
	tt.Advance(400 * time.Millisecond)
	tt.Frame()
	if tt.HasText("Uploading a.png") {
		t.Errorf("canvas pill still shows while the overlay window is up; texts = %q", tt.Texts())
	}
	// When the window leaves, the pill is back on the canvas.
	app.tasks.winShown.Set(false)
	pumpUntil(t, tt, "canvas pill returns", func() bool { return tt.HasText("Uploading a.png") })
}

// TestTaskPillSubtitles: the pill's sentence follows Solian's _buildSubtitle:
// single completion, a batch of completions, the stage with a "+N more" tail,
// and the task count when there is no primary task.
func TestTaskPillSubtitles(t *testing.T) {
	now := time.Date(2026, 12, 31, 12, 0, 0, 0, time.UTC)

	one := newTaskStore()
	one.nowFn = func() time.Time { return now }
	a := one.addTask("Uploading a.png", taskTypeDriveUpload, taskInProgress, nil)
	one.setProgress(a, 0.42, "uploading source")
	one.finishTask(a, taskCompleted, "", "", nil)
	snap := buildTaskOverlaySnapshot(one.list(), now)
	if got, want := taskPillSubtitle(snap), locales.TaskCompletedJustNow(); got != want {
		t.Errorf("single completion subtitle = %q, want %q", got, want)
	}
	if label := taskPillLabel(snap); label != "Uploading a.png, "+locales.TaskCompletedJustNow()+", 100% "+locales.TaskProgress() {
		t.Errorf("label = %q", label)
	}

	two := newTaskStore()
	two.nowFn = func() time.Time { return now }
	for _, title := range []string{"a.png", "b.png"} {
		id := two.addTask(title, taskTypeDriveUpload, taskInProgress, nil)
		two.finishTask(id, taskCompleted, "", "", nil)
	}
	snap = buildTaskOverlaySnapshot(two.list(), now)
	if got, want := taskPillSubtitle(snap), locales.TaskFinishedJustNow("2"); got != want {
		t.Errorf("batch completion subtitle = %q, want %q", got, want)
	}

	busy := newTaskStore()
	busy.nowFn = func() time.Time { return now }
	running := busy.addTask("Uploading a.png", taskTypeDriveUpload, taskInProgress, nil)
	busy.setProgress(running, 0.3, locales.TaskStageUploadingSource())
	busy.addTask("Publishing", taskTypePostPublish, taskInProgress, nil)
	snap = buildTaskOverlaySnapshot(busy.list(), now)
	want := locales.TaskStageUploadingSource() + " · " + locales.TaskMoreCount("1")
	if got := taskPillSubtitle(snap); got != want {
		t.Errorf("busy subtitle = %q, want %q", got, want)
	}
	if label := taskPillLabel(snap); label == "" || label[len(label)-len("% "+locales.TaskProgress()):] != "% "+locales.TaskProgress() {
		t.Errorf("busy label = %q", label)
	}

	if got, want := taskPillSubtitle(taskOverlaySnapshot{}), locales.TasksCount("0"); got != want {
		t.Errorf("empty subtitle = %q, want %q", got, want)
	}
}

// TestNotificationOverlayCapsulesAndDismiss: pushed notices float in the top
// lane as capsules and leave when closed or when their countdown runs out.
func TestNotificationOverlayCapsulesAndDismiss(t *testing.T) {
	src := &uploadStub{extendedSource: &extendedSource{fakeSource: &fakeSource{}}}
	app, tt := newTestApp(src, 1280, 820)
	defer tt.Close()
	tt.Frame()
	c := app.realtime.ctx
	if c == nil {
		t.Fatal("app has no window context")
	}

	app.pushNotice(c, overlayNotice{
		ID: "n1", Topic: "post.replies", Title: "New reply",
		Body: "Alice replied to your post", Duration: notificationBaseDuration,
	})
	pumpUntil(t, tt, "notice capsule", func() bool {
		return tt.HasText("New reply") && tt.HasText("Alice replied to your post")
	})
	// Let the drop and the unfold finish before aiming at the close button.
	tt.Advance(700 * time.Millisecond)
	tt.Frame()
	if err := tt.Click(locales.Close()); err != nil {
		t.Fatalf("close capsule: %v", err)
	}
	// Move the pointer off the lane so nothing holds the next countdown.
	tt.MoveTo(ui.Point{X: 20, Y: 760})
	tt.Advance(notificationExitDuration + 100*time.Millisecond)
	pumpUntil(t, tt, "notice removed after close", func() bool {
		return len(app.notices.items.Peek()) == 0 && !tt.HasText("New reply")
	})

	// A notice dismisses itself when its countdown runs out.
	app.pushNotice(c, overlayNotice{
		ID: "n2", Topic: "wallet.transactions", Title: "Payment received",
		Body: "+10.00", Duration: 400 * time.Millisecond,
	})
	pumpUntil(t, tt, "counting notice", func() bool { return tt.HasText("Payment received") })
	tt.Advance(420 * time.Millisecond)
	pumpUntil(t, tt, "countdown dismissed", func() bool {
		return len(app.notices.items.Peek()) == 1 && app.notices.items.Peek()[0].dismissed.Peek()
	})
	tt.Advance(notificationExitDuration + 100*time.Millisecond)
	pumpUntil(t, tt, "countdown notice removed", func() bool {
		return len(app.notices.items.Peek()) == 0 && !tt.HasText("Payment received")
	})
}

// TestNotificationOverlayPauseHoldsCountdown: resting the pointer on a
// capsule holds its countdown, and leaving lets it run out.
func TestNotificationOverlayPauseHoldsCountdown(t *testing.T) {
	src := &uploadStub{extendedSource: &extendedSource{fakeSource: &fakeSource{}}}
	app, tt := newTestApp(src, 1280, 820)
	defer tt.Close()
	tt.Frame()
	c := app.realtime.ctx

	app.pushNotice(c, overlayNotice{
		ID: "n3", Topic: "auth.login", Title: "New sign-in",
		Duration: 400 * time.Millisecond,
	})
	pumpUntil(t, tt, "pausable notice", func() bool { return tt.HasText("New sign-in") })
	app.pauseNotices(c, true)
	tt.Advance(time.Second)
	tt.Frame()
	if len(app.notices.items.Peek()) != 1 {
		t.Fatalf("notice dismissed while paused")
	}
	app.pauseNotices(c, false)
	tt.Advance(450 * time.Millisecond)
	pumpUntil(t, tt, "resumed countdown dismissed", func() bool {
		return len(app.notices.items.Peek()) == 1 && app.notices.items.Peek()[0].dismissed.Peek()
	})
}

// TestNotificationOverlayNarrowFoldsTheRest: a narrow canvas lane holds five
// capsules and folds the rest into a "+N" badge, as Solian's overlay does.
func TestNotificationOverlayNarrowFoldsTheRest(t *testing.T) {
	src := &uploadStub{extendedSource: &extendedSource{fakeSource: &fakeSource{}}}
	app, tt := newTestApp(src, 480, 800)
	defer tt.Close()
	tt.Frame()
	c := app.realtime.ctx

	for i := 1; i <= 7; i++ {
		app.pushNotice(c, overlayNotice{
			ID: fmt.Sprintf("n%d", i), Topic: "posts.new",
			Title: fmt.Sprintf("Notice %d", i), Duration: notificationBaseDuration,
		})
	}
	pumpUntil(t, tt, "narrow lane with held badge", func() bool {
		return tt.HasText("Notice 1") && tt.HasText("Notice 5") && tt.HasText("+2")
	})
	if tt.HasText("Notice 6") || tt.HasText("Notice 7") {
		t.Errorf("narrow lane shows folded notices; texts = %q", tt.Texts())
	}
}

// TestPushedNotificationPacket: notifications.new parses like Solian's
// parsePushedNotification (content → body, meta pfp/action_uri, optional
// text) and floats in the overlay lane.
func TestPushedNotificationPacket(t *testing.T) {
	raw := json.RawMessage(`{
		"id":"n42","topic":"wallet.transactions","title":"Paid","subtitle":"Wallet",
		"content":"-5.00","created_at":"2026-12-31T12:00:00Z",
		"meta":{"pfp":"file-1","action_uri":"solian://wallet"}
	}`)
	now := time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)
	n, ok := parsePushedNotification(raw, now)
	if !ok {
		t.Fatal("packet rejected")
	}
	if n.ID != "n42" || n.Topic != "wallet.transactions" || n.Title != "Paid" || n.Subtitle != "Wallet" ||
		n.Body != "-5.00" || n.Pfp != "file-1" || n.ActionURI != "solian://wallet" ||
		!n.CreatedAt.Equal(time.Date(2026, 12, 31, 12, 0, 0, 0, time.UTC)) || n.Duration != notificationBaseDuration {
		t.Errorf("parsed = %+v", n)
	}
	if _, ok := parsePushedNotification(json.RawMessage(`{"id":"","topic":"x"}`), now); ok {
		t.Error("packet without id accepted")
	}
	if _, ok := parsePushedNotification(json.RawMessage(`{"id":"n1"}`), now); ok {
		t.Error("packet without topic accepted")
	}
	if _, ok := parsePushedNotification(json.RawMessage(`not json`), now); ok {
		t.Error("broken packet accepted")
	}

	// A notifications.new packet both counts and floats in the lane.
	src := &uploadStub{extendedSource: &extendedSource{fakeSource: &fakeSource{}}}
	app, tt := newTestApp(src, 1280, 820)
	defer tt.Close()
	tt.Frame()
	app.realtime.notifUnread.Set(0)
	pkt, _ := json.Marshal(map[string]any{
		"id": "n43", "topic": "post.replies", "title": "Reply arrived", "content": "Bob answered",
	})
	app.realtime.handlePacket(app.realtime.ctx, network.WSPacket{Type: "notifications.new", Data: pkt})
	pumpUntil(t, tt, "packet notice", func() bool {
		return tt.HasText("Reply arrived") && tt.HasText("Bob answered")
	})
	if app.realtime.notifUnread.Peek() != 1 {
		t.Errorf("unread = %d, want 1", app.realtime.notifUnread.Peek())
	}
}

// TestNotificationOverlayHoverPause: resting the pointer on a capsule holds
// its countdown, and moving off lets it run out.
func TestNotificationOverlayHoverPause(t *testing.T) {
	src := &uploadStub{extendedSource: &extendedSource{fakeSource: &fakeSource{}}}
	app, tt := newTestApp(src, 1280, 820)
	defer tt.Close()
	tt.Frame()
	c := app.realtime.ctx

	app.pushNotice(c, overlayNotice{
		ID: "n3", Topic: "auth.login", Title: "New sign-in",
		Duration: 2 * time.Second,
	})
	pumpUntil(t, tt, "hoverable notice", func() bool { return tt.HasText("New sign-in") })
	tt.Advance(700 * time.Millisecond) // drop and unfold done, ~1.3 s left
	tt.Frame()
	if err := tt.Hover("New sign-in"); err != nil {
		t.Fatalf("hover capsule: %v", err)
	}
	tt.Advance(3 * time.Second)
	tt.Frame()
	if len(app.notices.items.Peek()) != 1 {
		t.Fatalf("notice dismissed while the pointer rested on it")
	}
	tt.MoveTo(ui.Point{X: 20, Y: 760})
	tt.Advance(2 * time.Second)
	pumpUntil(t, tt, "countdown dismissed after leaving", func() bool {
		return len(app.notices.items.Peek()) == 0 && !tt.HasText("New sign-in")
	})
}
