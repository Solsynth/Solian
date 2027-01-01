package app

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"solian/locales"

	"src.solsynth.dev/islandui/iuf/blueprints/iui"
	s "src.solsynth.dev/islandui/iuf/style"
	"src.solsynth.dev/islandui/iuf/ui"
)

// Floating task overlay: a 1:1 port of Solian's TaskOverlay,
// _TaskOverlayHost and _TaskOverlayPill
// (lib/shared/widgets/task_overlay.dart).
//
// Shaped like a Live Activity: one centered capsule that slides up into its
// lane, shows the state as a progress ring with the status glyph in its hole,
// and unfolds the sentence beside that ring once it has landed. When nothing
// is left to report it withdraws into the ring while the lane closes, so the
// settled pill never resizes anything above it.
//
// On desktop the pill floats in a system-wide overlay window above other
// apps (task_overlay_window.dart); on phones and browsers, which open no
// windows, the same pill stacks onto the app's own canvas through
// ui.OverlayTop.

const (
	// taskPillHeight is the capsule's own height: the 36 DIP status ring plus
	// the 6 DIP padding that wraps it (_TaskOverlayPill._ringSize).
	taskPillHeight float32 = 36 + 6*2
	// taskOverlayBottomMargin is the clear space the capsule keeps from the
	// lane's lower edge (_taskOverlayBottomMargin).
	taskOverlayBottomMargin float32 = 16
	// taskOverlayHeight is the height of the lane the pill floats in: the
	// pill plus its margin above and below (taskOverlayHeight).
	taskOverlayHeight float32 = taskPillHeight + taskOverlayBottomMargin*2

	taskRingSize  float32 = 36
	taskPillInset float32 = 10 // UnfoldReveal(inset: 10)
	taskPillTrail float32 = 10 // Padding(right: 10)

	// taskOverlayWindowWidth and taskOverlayWindowHeight mirror Solian's
	// _kTaskOverlayWindowSize; the extra height over the lane leaves room
	// for the pill's shadow.
	taskOverlayWindowWidth  = 440
	taskOverlayWindowHeight = 88

	// taskOverlayExitCloseDelay mirrors _kTaskOverlayExitCloseDelay: how long
	// the pill may be closing before the overlay window hides.
	taskOverlayExitCloseDelay = 320 * time.Millisecond
)

// The pill's curves are Flutter's easeOutCubic and easeInCubic, which
// Solian's TaskOverlay moves on.
var (
	taskEaseOutCubic = ui.CubicBezier(0.215, 0.61, 0.355, 1)
	taskEaseInCubic  = ui.CubicBezier(0.55, 0.055, 0.675, 0.19)

	// taskLaneIn and taskLaneOut open and close the lane: 320 ms easeOutCubic
	// in, 260 ms easeInCubic out (_TaskOverlayHostState._lane).
	taskLaneIn  = ui.Animation{Duration: 320 * time.Millisecond, Ease: taskEaseOutCubic}
	taskLaneOut = ui.Animation{Duration: 260 * time.Millisecond, Ease: taskEaseInCubic}

	// taskUnfoldMotion unfolds the sentence beside the ring 200 ms after the
	// pill lands, over 300 ms easeOutCubic, and retracts it over 160 ms
	// easeInCubic without waiting, so the pill is a bare ring again before
	// the lane closes (TaskOverlay._unfoldDelay, _unfoldDuration,
	// _retractDuration).
	taskUnfoldMotion = ui.Animate(&ui.Transition{
		Animation:    ui.Animation{Duration: 300 * time.Millisecond, Ease: taskEaseOutCubic, Delay: 200 * time.Millisecond},
		Opacity:      true,
		ExitDuration: 160 * time.Millisecond,
		ExitEase:     taskEaseInCubic,
		ExitDelay:    -1,
	})

	// taskProgressMotion tweens the ring to each new progress over 260 ms
	// easeOutCubic, as _TaskRing's TweenAnimationBuilder does.
	taskProgressMotion = ui.Animation{Duration: 260 * time.Millisecond, Ease: taskEaseOutCubic}
)

// taskOverlay mounts the floating pill. It is called once from the app
// view: the lane stays mounted and reacts to the task store, the way
// Solian's TaskOverlayHost stays in the scaffold.
func (a *App) taskOverlay(c *ui.Context) {
	if a.tasks == nil {
		return
	}
	// The snapshot the pill draws, kept while the lane closes so the exit
	// carries the last pill down instead of clipping a blank lane (Solian's
	// `retained` snapshot).
	snap := ui.NewSignal[*taskOverlaySnapshot](nil)
	active := ui.NewSignal(false)
	ui.WatchFunc(func() []appTask { return a.tasks.tasks.Get() }, func(tasks, _ []appTask) {
		cur := buildTaskOverlaySnapshot(tasks, c.Now())
		if cur.primary != nil {
			snap.Set(&cur)
		}
		active.Set(cur.primary != nil)
		a.postTaskOverlaySync(c, cur.primary != nil)
	}, nil)
	shown := func() taskOverlaySnapshot {
		if cur := snap.Get(); cur != nil {
			return *cur
		}
		return taskOverlaySnapshot{}
	}

	// The in-window pill. Phones and browsers open no windows, so the pill
	// stacks on the app's canvas here; on desktop it stands in whenever the
	// system overlay window does not show.
	visible := func() bool {
		return !a.taskWinShown.Get() && active.Get()
	}
	ui.OverlayTop(func() {
		a.taskPillLane(c, visible, shown)
	})
}

// taskPillLane is Solian's lane: a full-width band pinned to the window's
// bottom edge, clipped so the pill rises out of that edge as the lane opens.
// Its height never moves anything above it.
func (a *App) taskPillLane(c *ui.Context, visible func() bool, snap func() taskOverlaySnapshot) {
	lane := ui.NewAnimated(0, taskLaneIn)
	ui.Watch(visible, func(on, _ bool) {
		if on {
			lane.Animate(1, taskLaneIn)
		} else {
			lane.Animate(0, taskLaneOut)
		}
	})
	safeBottom := func() float32 { return c.SafeArea().Get().Bottom }
	laneHeight := func() float32 { return taskOverlayHeight + safeBottom() }
	ui.Box().Style(s.Of(
		s.Position(s.Absolute), s.Left(0), s.Right(0),
		s.Bottom(func() float32 { return a.taskOverlayClearance(c) }),
		s.Height(func() float32 { return laneHeight() * lane.Get() }),
		s.Opacity(func() float32 { return lane.Get() }),
		s.Overflow(s.Clip),
		s.Justify(s.End),
	)).Hidden(func() bool { return a.taskSheet.Get() || lane.Get() <= 0.0001 }).PassThrough(true).Children(func() {
		// The lane's own height, pinned to its lower edge: as the lane opens
		// the pill rises out from behind the bottom edge, as Solian's
		// OverflowBox keeps it while the clipped room above it grows.
		ui.Box().Style(s.Of(
			s.Width(s.Fill), s.Height(laneHeight), s.NoShrink(true),
			s.Align(s.Center), s.Justify(s.End),
			s.PaddingBottom(func() float32 { return taskOverlayBottomMargin + safeBottom() }),
		)).PassThrough(true).Children(func() {
			a.taskPill(c, snap, visible, a.openTaskOverlaySheet)
		})
	})
}

// taskOverlayClearance keeps the lane clear of the bottom navigation and the
// chat composer so the pill never covers them on the canvas.
func (a *App) taskOverlayClearance(c *ui.Context) float32 {
	clear := a.bottomNavClearance(c)
	if a.router.Path() == pathChat && a.chatRoomOpen != nil && a.chatRoomOpen.Get() {
		clear += 96
		if a.chatActive != nil && a.chatActive.attachments != nil && len(a.chatActive.attachments.Get()) > 0 {
			clear += 128
		}
	}
	return clear
}

// taskPill is Solian's _TaskOverlayPill: a progress ring that always shows,
// and the sentence that unfolds beside it. The ring carries the status glyph
// in its hole and the task's progress on its stroke, so the collapsed pill
// still says what is happening; the sentence only adds the name and the
// detail.
func (a *App) taskPill(c *ui.Context, snap func() taskOverlaySnapshot, unfolded func() bool, onTap func()) ui.Element {
	pill := ui.ButtonBase().
		Label(func() string { return taskPillLabel(snap()) }).
		Tooltip(locales.Tasks()).
		Style(s.Of(
			s.Direction(s.Horizontal), s.Align(s.Center), s.NoShrink(true),
			s.Padding(6), s.Radius(iui.RadiusCapsule), s.Overflow(s.Clip),
			// elevation 4 with shadowColor shadow @ 0.22.
			s.Shadow(s.BoxShadow{Y: 2, Blur: 6, Spread: 0, Color: s.RGBA(0, 0, 0, 0.22)}),
			s.Dynamic(func() s.Attr {
				// The fill tints the surface with the status color, lighter
				// in light mode (0.12) and deeper in dark (0.20), as Solian's
				// Color.alphaBlend does.
				alpha := float32(0.12)
				if a.dark.Get() {
					alpha = 0.20
				}
				return s.Background(taskStatusColor(snap().primary).Alpha(alpha).Over(iui.CardBg))
			}),
		)).
		OnClick(func() { onTap() })

	pill.Children(func() {
		// The ring: the pill's anchor, the state as a progress stroke with
		// the status glyph in its hole (_TaskRing).
		ui.ZStack().Style(s.Of(
			s.Width(taskRingSize), s.Height(taskRingSize), s.NoShrink(true),
			s.Align(s.Center), s.Justify(s.Center),
		)).Children(func() {
			ring := ui.AnimateTo(func() float32 {
				cur := snap()
				if cur.primary == nil || taskIndeterminate(cur.primary) {
					return 0
				}
				return float32(taskProgressFraction(cur.progress))
			}, taskProgressMotion)
			ui.Dynamic(func() {
				cur := snap()
				primary := cur.primary
				indeterminate := taskIndeterminate(primary)
				iui.ProgressRing(iui.ProgressRingOptions{
					Size:   taskRingSize,
					Stroke: 3,
					Color:  taskStatusColor(primary),
					Track:  s.Transparent,
					Value: func() float32 {
						if indeterminate {
							return -1
						}
						return ring.Get()
					},
					Label: taskPillTitle(primary),
				})
			})
			ui.Dynamic(func() {
				primary := snap().primary
				taskStatusIcon(primary).Element(18).Style(s.Of(
					s.Width(18), s.Height(18), s.TextColor(taskStatusColor(primary)),
				))
			})
		})

		// The sentence beside the ring, unfolding after the pill lands and
		// retracting as the lane closes (UnfoldReveal + _TaskOverlayPill).
		ui.Show(unfolded, func() {
			ui.Box().Style(s.Of(
				s.Direction(s.Horizontal), s.Align(s.Center), s.NoShrink(true),
				s.Padding(0, taskPillTrail, 0, taskPillInset),
				taskUnfoldMotion,
				s.Enter(s.Collapse(true), s.Opacity(0)),
				s.Exit(s.Collapse(true), s.Opacity(0)),
			)).Children(func() {
				ui.Column().Style(s.Of(
					s.MinWidth(0), s.Gap(1),
					s.MaxWidth(func() float32 {
						if c.Size().Get().Width >= wideBreakpoint {
							return 240
						}
						return 190
					}),
				)).Children(func() {
					ui.Text(func() string { return taskPillTitle(snap().primary) }).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(14), s.FontWeight(s.Bold),
						s.TextColor(iui.BaseContent), s.MaxLines(1),
					))
					ui.Text(func() string { return taskPillSubtitle(snap()) }).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(11), s.TextColor(iui.Dim), s.MaxLines(1),
					))
				})
				// Only a determinable progress shows a percentage.
				ui.Show(func() bool {
					cur := snap()
					return cur.primary != nil && !taskIndeterminate(cur.primary)
				}, func() {
					ui.Box().Style(s.Of(s.Width(10), s.NoShrink(true)))
					ui.Text(func() string {
						return fmt.Sprintf("%d%%", int(snap().progress*100+0.5))
					}).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(14), s.FontWeight(s.Bold),
						s.TextColor(func() s.Color { return taskStatusColor(snap().primary) }),
						s.NoShrink(true), s.FontFeatures("tnum"),
					))
				})
				ui.Box().Style(s.Of(s.Width(2), s.NoShrink(true)))
				iui.ExpandLessIcon.Element(18).Style(s.Of(
					s.Width(18), s.Height(18), s.TextColor(iui.Dim), s.NoShrink(true),
				))
			})
		})
	})
	return pill
}

// taskPillTitle is the pill's first line (_buildTitle): the task's own
// title, the completion sentence when it finished untitled, or Tasks.
func taskPillTitle(task *appTask) string {
	if task == nil {
		return locales.Tasks()
	}
	if strings.TrimSpace(task.Title) != "" {
		return task.Title
	}
	if task.Status == taskCompleted {
		return locales.TaskStatusCompleted()
	}
	return locales.TaskWorking()
}

// taskPillSubtitle is the pill's second line (_buildSubtitle): the
// completion sentence when every visible task finished, otherwise the
// primary task's stage or status and how many others are visible.
func taskPillSubtitle(snap taskOverlaySnapshot) string {
	task := snap.primary
	if task == nil {
		return locales.TasksCount(strconv.Itoa(len(snap.visible)))
	}
	otherCount := len(snap.visible) - 1
	if task.Status == taskCompleted && snap.completed == len(snap.visible) && len(snap.visible) > 0 {
		if snap.completed == 1 {
			return locales.TaskCompletedJustNow()
		}
		return locales.TaskFinishedJustNow(strconv.Itoa(snap.completed))
	}
	detail := strings.TrimSpace(task.StatusMessage)
	if detail == "" {
		if task.Status == taskFailed && strings.TrimSpace(task.ErrorMessage) != "" {
			detail = strings.TrimSpace(task.ErrorMessage)
		} else {
			detail = task.Status.label()
		}
	}
	if otherCount > 0 {
		return detail + " · " + locales.TaskMoreCount(strconv.Itoa(otherCount))
	}
	return detail
}

// taskPillLabel names the pill for assistive technology, as Solian's
// Semantics label does: title, subtitle and the progress percent when it
// can be estimated.
func taskPillLabel(snap taskOverlaySnapshot) string {
	primary := snap.primary
	label := taskPillTitle(primary) + ", " + taskPillSubtitle(snap)
	if primary != nil && !taskIndeterminate(primary) {
		label += ", " + strconv.Itoa(int(snap.progress*100+0.5)) + "% " + locales.TaskProgress()
	}
	return label
}

func taskProgressFraction(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

// openTaskOverlaySheet brings the main window forward and opens the tasks
// sheet there: tapping the pill in the system overlay window does this, as
// Solian's TaskOverlayWindowApp does.
func (a *App) openTaskOverlaySheet() {
	if a.win != nil {
		a.win.Show()
		a.win.Focus()
	}
	if a.taskSheet != nil {
		a.taskSheet.Set(true)
	}
}

// postTaskOverlaySync keeps the system overlay window in step with the task
// list, off the view's own build: overlaid windows are created from event
// handlers, not mid-frame.
func (a *App) postTaskOverlaySync(c *ui.Context, want bool) {
	a.taskWinWant = want
	if a.taskWinSyncPosted {
		return
	}
	a.taskWinSyncPosted = true
	c.Post(func() {
		a.taskWinSyncPosted = false
		a.syncTaskOverlayWindow(a.taskWinWant)
	})
}

// syncTaskOverlayWindow shows or hides the system overlay window with the
// task list, as TaskOverlayWindowController.sync does: it appears on the
// first task and leaves after the pill has finished closing. Desktop only;
// phones and browsers keep the pill on the app's canvas.
func (a *App) syncTaskOverlayWindow(want bool) {
	if !overlayWindowsSupported {
		return
	}
	if !want {
		if a.taskWin != nil && a.taskWin.showing.Peek() {
			a.taskWin.hideAfter(taskOverlayExitCloseDelay)
		}
		return
	}
	if a.taskWin == nil {
		a.taskWin = a.newOverlayWindow(overlayWindowOptions{
			Title:   locales.TaskOverlay(),
			Width:   taskOverlayWindowWidth,
			Height:  taskOverlayWindowHeight,
			Anchor:  overlayAnchorBottom,
			Margin:  int(taskOverlayBottomMargin),
			Showing: a.taskWinShown,
			Content: a.taskOverlayWindowView,
		})
		if a.taskWin == nil {
			return
		}
	}
	a.taskWin.show()
}

// taskOverlayWindowView is the overlay window's view: the pill alone on a
// transparent root, pinned to the bottom center with its margin, as Solian's
// TaskOverlayWindowApp renders TaskOverlay.
func (a *App) taskOverlayWindowView(ow *overlayWindow) {
	c := ui.Current()
	c.Root().Style(s.Background(s.Transparent))
	ui.Effect(func() {
		if a.dark.Get() {
			c.SetTheme(iui.DarkTheme())
		} else {
			c.SetTheme(iui.LightTheme())
		}
	})
	if a.tasks == nil {
		return
	}
	snap := ui.NewSignal[*taskOverlaySnapshot](nil)
	active := ui.NewSignal(false)
	ui.WatchFunc(func() []appTask { return a.tasks.tasks.Get() }, func(tasks, _ []appTask) {
		cur := buildTaskOverlaySnapshot(tasks, c.Now())
		if cur.primary != nil {
			snap.Set(&cur)
		}
		active.Set(cur.primary != nil)
	}, nil)
	visible := func() bool { return active.Get() }
	shown := func() taskOverlaySnapshot {
		if cur := snap.Get(); cur != nil {
			return *cur
		}
		return taskOverlaySnapshot{}
	}
	var pillEl ui.Element
	ui.Box().Style(s.Of(
		s.Width(s.Fill), s.Height(s.Fill),
		s.Align(s.Center), s.Justify(s.End),
		s.Padding(0, 0, taskOverlayBottomMargin, 0),
	)).PassThrough(true).Children(func() {
		pill := a.taskPill(c, shown, visible, a.openTaskOverlaySheet)
		// Hidden until a task snapshot lands, so the window never flashes
		// the empty placeholder while it shows.
		pill.Hidden(func() bool { return snap.Get() == nil })
		pill.Ref(&pillEl)
	})
	// Only the pill takes the pointer; clicks in the rest of the window go
	// through to whatever is behind it.
	area := &overlayHitArea{ow: ow}
	ui.AfterFrame(func() { area.update(pillEl.Bounds()) })
}
