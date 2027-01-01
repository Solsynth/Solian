package app

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"solian/internal/network"
	"solian/locales"

	"src.solsynth.dev/islandui/iuf/blueprints/iui"
	"src.solsynth.dev/islandui/iuf/icons"
	s "src.solsynth.dev/islandui/iuf/style"
	"src.solsynth.dev/islandui/iuf/ui"
)

// appTaskStatus is Solian's AppTaskStatus: where a background task is in its
// life. pending → inProgress → completed | failed | cancelled | expired.
type appTaskStatus uint8

const (
	taskPending appTaskStatus = iota
	taskInProgress
	taskPaused
	taskCompleted
	taskFailed
	taskCancelled
	taskExpired
)

func (st appTaskStatus) isActive() bool {
	return st == taskPending || st == taskInProgress || st == taskPaused
}

func (st appTaskStatus) isFinished() bool {
	return !st.isActive()
}

func (st appTaskStatus) label() string {
	switch st {
	case taskPending:
		return locales.TaskStatusPending()
	case taskInProgress:
		return locales.TaskStatusInProgress()
	case taskPaused:
		return locales.TaskStatusPaused()
	case taskCompleted:
		return locales.TaskStatusCompleted()
	case taskFailed:
		return locales.TaskStatusFailed()
	case taskCancelled:
		return locales.TaskStatusCancelled()
	case taskExpired:
		return locales.TaskStatusExpired()
	}
	return ""
}

// Task types, matching Solian's AppTaskType wire strings.
const (
	taskTypeDriveUpload    = "drive.upload"
	taskTypeDriveDownload  = "drive.download"
	taskTypePostPublish    = "post.publish"
	taskTypeAccountCheckIn = "account.check-in"
)

func taskTypeLabel(typ string) string {
	switch typ {
	case taskTypeDriveUpload:
		return locales.TaskTypeDriveUpload()
	case taskTypeDriveDownload:
		return locales.TaskTypeDriveDownload()
	case taskTypePostPublish:
		return locales.TaskTypePostPublish()
	case taskTypeAccountCheckIn:
		return locales.TaskTypeAccountCheckIn()
	}
	return typ
}

// uploadStageLabel localizes a drive upload stage, mirroring Solian's
// DriveUploadStage.label.
func uploadStageLabel(stage network.UploadStage) string {
	switch stage {
	case network.StageHashing:
		return locales.TaskStageHashing()
	case network.StagePreparingMedia:
		return locales.TaskStagePreparingMedia()
	case network.StageCreatingUpload:
		return locales.TaskStageCreatingUpload()
	case network.StageUploadingSource:
		return locales.TaskStageUploadingSource()
	case network.StageUploadingThumbnail:
		return locales.TaskStageUploadingThumbnail()
	case network.StageUploadingCompression:
		return locales.TaskStageUploadingCompression()
	case network.StageFinalizing:
		return locales.TaskStageFinalizing()
	case network.StageFallingBack:
		return locales.TaskStageFallingBack()
	case network.StageCompleted:
		return locales.TaskStageCompleted()
	}
	return locales.TaskStagePreparing()
}

// uploadIndeterminateStage reports whether a stage's duration cannot be
// estimated, so the pill and details show a spinner instead of a figure.
func uploadIndeterminateStage(stage string) bool {
	switch network.UploadStage(stage) {
	case network.StagePreparing, network.StageHashing, network.StagePreparingMedia, network.StageCreatingUpload:
		return true
	}
	return false
}

// applyUploadStatus folds a network upload status into a task's progress and
// stage metadata for the task details card.
func applyUploadStatus(task *appTask, st network.UploadStatus) {
	task.Status = taskInProgress
	task.Progress = st.Progress
	task.StatusMessage = uploadStageLabel(st.Stage)
	meta := make(map[string]any, len(task.Metadata)+10)
	for k, v := range task.Metadata {
		meta[k] = v
	}
	meta["stage"] = string(st.Stage)
	meta["stageProgress"] = st.StageProgress
	meta["fileSize"] = st.FileSize
	meta["sourceProgress"] = st.Source
	meta["transmissionProgress"] = st.Transmission
	meta["thumbnailProgress"] = st.Thumbnail
	meta["compressionProgress"] = st.Compression
	meta["uploadedChunks"] = st.UploadedChunks
	meta["totalChunks"] = st.TotalChunks
	task.Metadata = meta
}

// appTask is one background task shown in the task overlay and sheet, as
// Solian's AppTask.
type appTask struct {
	ID            string
	Title         string
	Type          string
	Status        appTaskStatus
	Progress      float64
	StatusMessage string
	ErrorMessage  string
	Metadata      map[string]any
	Result        map[string]any
	CreatedAt     time.Time
	UpdatedAt     time.Time

	// Cancel aborts the work behind an active task; nil when it cannot be
	// cancelled (a local only stage). Not serialized into snapshots.
	Cancel func()
}

func (t appTask) metaFloat(key string) (float64, bool) {
	if t.Metadata == nil {
		return 0, false
	}
	switch v := t.Metadata[key].(type) {
	case float64:
		return v, true
	case float32:
		return float64(v), true
	case int:
		return float64(v), true
	case int64:
		return float64(v), true
	}
	return 0, false
}

func (t appTask) metaInt(key string) (int, bool) {
	if v, ok := t.metaFloat(key); ok {
		return int(v), true
	}
	return 0, false
}

func (t appTask) metaString(key string) string {
	if t.Metadata == nil {
		return ""
	}
	if v, ok := t.Metadata[key].(string); ok {
		return v
	}
	return ""
}

// taskCompletedRetention is how long a finished task stays in the overlay
// before it clears itself, matching Solian's kTaskOverlayCompletedRetention.
const taskCompletedRetention = 3 * time.Second

var taskSeq atomic.Uint64

// appTaskEvent is what task subscribers hear, mirroring Solian's
// AppTaskEvent stream (created / progress / completed / failed).
type appTaskEvent struct {
	TaskID        string
	Kind          appTaskEventKind
	Progress      float64
	StatusMessage string
	ErrorMessage  string
	Result        map[string]any
}

type appTaskEventKind uint8

const (
	taskEventCreated appTaskEventKind = iota
	taskEventProgress
	taskEventCompleted
	taskEventFailed
)

// taskStore is the app's task list: a signal of tasks plus the add/update/
// remove API Solian's Tasks notifier exposes. All writes happen on the UI
// thread (handlers or c.Post callbacks).
type taskStore struct {
	tasks       *ui.Signal[[]appTask]
	c           *ui.Context
	nowFn       func() time.Time
	clearTimers map[string]func()
	listeners   map[uint64]func(appTaskEvent)
	nextSub     uint64

	// The sheet's expanded rows and the desktop task overlay window.
	sheet         *ui.Signal[bool]
	expanded      *ui.Signal[map[string]bool]
	win           *overlayWindow
	winShown      *ui.Signal[bool]
	winWant       bool
	winSyncPosted bool
}

func newTaskStore() *taskStore {
	return &taskStore{
		tasks:       ui.NewSignalFunc[[]appTask](nil, nil),
		nowFn:       time.Now,
		clearTimers: map[string]func(){},
		listeners:   map[uint64]func(appTaskEvent){},
		sheet:       ui.NewSignal(false),
		expanded:    ui.NewSignalFunc(map[string]bool{}, nil),
		winShown:    ui.NewSignal(false),
	}
}

// attach gives the store the window context whose clock timestamps tasks and
// schedules finished-task auto-clear. Called once when the view mounts.
func (s *taskStore) attach(c *ui.Context) {
	s.c = c
	if c != nil {
		s.nowFn = func() time.Time { return c.Now() }
	}
}

func (s *taskStore) now() time.Time {
	if s.nowFn != nil {
		return s.nowFn()
	}
	return time.Now()
}

// subscribe registers a listener for task lifecycle events. It returns an
// unsubscribe function. Events are delivered on the UI thread.
func (s *taskStore) subscribe(fn func(appTaskEvent)) func() {
	if fn == nil {
		return func() {}
	}
	s.nextSub++
	id := s.nextSub
	s.listeners[id] = fn
	return func() { delete(s.listeners, id) }
}

func (s *taskStore) emit(ev appTaskEvent) {
	ids := make([]uint64, 0, len(s.listeners))
	for id := range s.listeners {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	for _, id := range ids {
		if fn := s.listeners[id]; fn != nil {
			fn(ev)
		}
	}
}

func (s *taskStore) list() []appTask {
	return append([]appTask(nil), s.tasks.Peek()...)
}

func (s *taskStore) get(id string) (appTask, bool) {
	for _, t := range s.tasks.Peek() {
		if t.ID == id {
			return t, true
		}
	}
	return appTask{}, false
}

func (s *taskStore) active() []appTask {
	var out []appTask
	for _, t := range s.tasks.Peek() {
		if t.Status.isActive() {
			out = append(out, t)
		}
	}
	return out
}

func (s *taskStore) byType(typ string) []appTask {
	var out []appTask
	for _, t := range s.tasks.Peek() {
		if t.Type == typ {
			out = append(out, t)
		}
	}
	return out
}

// addTask appends a task and returns its id.
func (s *taskStore) addTask(title, typ string, status appTaskStatus, metadata map[string]any) string {
	now := s.now()
	id := fmt.Sprintf("task-%d-%d", now.UnixMilli(), taskSeq.Add(1))
	next := append(s.list(), appTask{
		ID:        id,
		Title:     title,
		Type:      typ,
		Status:    status,
		Metadata:  metadata,
		CreatedAt: now,
		UpdatedAt: now,
	})
	s.tasks.Set(next)
	s.emit(appTaskEvent{TaskID: id, Kind: taskEventCreated})
	return id
}

// setCancel attaches the function that aborts a task's work, so the task
// sheet can cancel it.
func (s *taskStore) setCancel(id string, cancel func()) {
	s.updateTask(id, func(t *appTask) {
		t.Cancel = cancel
	})
}

// updateTask applies fn to the task with id and refreshes its UpdatedAt.
func (s *taskStore) updateTask(id string, fn func(*appTask)) {
	if fn == nil {
		return
	}
	current := s.list()
	found := false
	var before appTask
	for i := range current {
		if current[i].ID != id {
			continue
		}
		before = current[i]
		fn(&current[i])
		// Every update refreshes UpdatedAt, which is how Solian's notifier
		// timestamps tasks and how the retention timer finds finished ones.
		current[i].UpdatedAt = s.now()
		found = true
		if current[i].Status.isFinished() {
			s.scheduleClear(current[i].ID, current[i].UpdatedAt)
		} else if cancel := s.clearTimers[id]; cancel != nil {
			cancel()
			delete(s.clearTimers, id)
		}
		break
	}
	if !found {
		return
	}
	s.tasks.Set(current)
	after := current[0]
	for _, t := range current {
		if t.ID == id {
			after = t
			break
		}
	}
	switch {
	case after.Status == taskCompleted && before.Status != taskCompleted:
		s.emit(appTaskEvent{TaskID: id, Kind: taskEventCompleted, Progress: after.Progress, StatusMessage: after.StatusMessage, Result: after.Result})
	case after.Status == taskFailed && before.Status != taskFailed:
		s.emit(appTaskEvent{TaskID: id, Kind: taskEventFailed, Progress: after.Progress, ErrorMessage: after.ErrorMessage})
	default:
		if after.Progress != before.Progress || after.StatusMessage != before.StatusMessage {
			s.emit(appTaskEvent{TaskID: id, Kind: taskEventProgress, Progress: after.Progress, StatusMessage: after.StatusMessage})
		}
	}
}

func (s *taskStore) setProgress(id string, progress float64, statusMessage string) {
	if progress < 0 {
		progress = 0
	}
	if progress > 1 {
		progress = 1
	}
	s.updateTask(id, func(t *appTask) {
		if progress > t.Progress {
			t.Progress = progress
		}
		if statusMessage != "" {
			t.StatusMessage = statusMessage
		}
		if t.Status == taskPending {
			t.Status = taskInProgress
		}
	})
}

func (s *taskStore) finishTask(id string, status appTaskStatus, statusMessage, errMessage string, result map[string]any) {
	s.updateTask(id, func(t *appTask) {
		t.Status = status
		if statusMessage != "" {
			t.StatusMessage = statusMessage
		}
		if status == taskCompleted {
			t.Progress = 1
		}
		if errMessage != "" {
			t.ErrorMessage = errMessage
		}
		if result != nil {
			t.Result = result
		}
	})
}

func (s *taskStore) removeTask(id string) {
	if cancel := s.clearTimers[id]; cancel != nil {
		cancel()
		delete(s.clearTimers, id)
	}
	current := s.list()
	next := make([]appTask, 0, len(current))
	for _, t := range current {
		if t.ID != id {
			next = append(next, t)
		}
	}
	if len(next) != len(current) {
		s.tasks.Set(next)
	}
}

// clearFinished removes every finished task (Solian's clearCompleted).
func (s *taskStore) clearFinished() {
	current := s.list()
	next := make([]appTask, 0, len(current))
	for _, t := range current {
		if !t.Status.isFinished() {
			next = append(next, t)
			continue
		}
		if cancel := s.clearTimers[t.ID]; cancel != nil {
			cancel()
			delete(s.clearTimers, t.ID)
		}
	}
	if len(next) != len(current) {
		s.tasks.Set(next)
	}
}

// clearCompletedOlderThan drops finished tasks updated before cutoff, leaving
// active ones (Solian's clearCompletedOlderThan).
func (s *taskStore) clearCompletedOlderThan(cutoff time.Time) {
	current := s.list()
	next := make([]appTask, 0, len(current))
	for _, t := range current {
		if t.Status.isFinished() && t.UpdatedAt.Before(cutoff) {
			if cancel := s.clearTimers[t.ID]; cancel != nil {
				cancel()
				delete(s.clearTimers, t.ID)
			}
			continue
		}
		next = append(next, t)
	}
	if len(next) != len(current) {
		s.tasks.Set(next)
	}
}

// clearAll removes every task, active ones included (Solian's clearAll).
func (s *taskStore) clearAll() {
	for id, cancel := range s.clearTimers {
		cancel()
		delete(s.clearTimers, id)
	}
	s.tasks.Set(nil)
}

// scheduleClear removes a finished task after taskCompletedRetention, as
// Solian's TaskOverlayHost auto-clear does.
func (s *taskStore) scheduleClear(id string, updatedAt time.Time) {
	if s.c == nil {
		return
	}
	if cancel := s.clearTimers[id]; cancel != nil {
		cancel()
	}
	s.clearTimers[id] = s.c.After(taskCompletedRetention, func() {
		delete(s.clearTimers, id)
		if t, ok := s.get(id); ok && t.Status.isFinished() && !t.UpdatedAt.After(updatedAt) {
			s.removeTask(id)
		}
	})
}

// taskOverlaySnapshot is what the floating pill shows: active tasks plus
// just-finished ones, the primary task and its progress.
type taskOverlaySnapshot struct {
	visible   []appTask
	primary   *appTask
	progress  float64
	hasActive bool
	completed int
}

func buildTaskOverlaySnapshot(tasks []appTask, now time.Time) taskOverlaySnapshot {
	visible := make([]appTask, 0, len(tasks))
	for _, t := range tasks {
		if t.Status.isActive() || (t.Status.isFinished() && now.Sub(t.UpdatedAt) < taskCompletedRetention) {
			visible = append(visible, t)
		}
	}
	sort.SliceStable(visible, func(i, j int) bool {
		return visible[i].UpdatedAt.After(visible[j].UpdatedAt)
	})
	var snap taskOverlaySnapshot
	snap.visible = visible
	for _, t := range visible {
		if t.Status.isActive() {
			snap.hasActive = true
		}
		if t.Status == taskCompleted {
			snap.completed++
		}
	}
	if len(visible) == 0 {
		return snap
	}
	primary := pickPrimaryTask(visible)
	snap.primary = &primary
	snap.progress = averageTaskProgress(visible)
	return snap
}

func pickPrimaryTask(tasks []appTask) appTask {
	priority := func(st appTaskStatus) int {
		switch st {
		case taskInProgress:
			return 0
		case taskPending:
			return 1
		case taskPaused:
			return 2
		}
		return 3
	}
	var active []appTask
	for _, t := range tasks {
		if t.Status.isActive() {
			active = append(active, t)
		}
	}
	if len(active) > 0 {
		sort.SliceStable(active, func(i, j int) bool {
			pi, pj := priority(active[i].Status), priority(active[j].Status)
			if pi != pj {
				return pi < pj
			}
			return active[i].UpdatedAt.After(active[j].UpdatedAt)
		})
		return active[0]
	}
	for _, t := range tasks {
		if t.Status.isFinished() {
			return t
		}
	}
	return tasks[0]
}

func taskProgressValue(t appTask) float64 {
	if t.Status == taskCompleted || t.Progress >= 1 {
		return 1
	}
	if t.Status == taskPending {
		return 0
	}
	if t.Progress < 0 {
		return 0
	}
	if t.Progress > 1 {
		return 1
	}
	return t.Progress
}

// taskIndeterminate reports whether the task's progress cannot be estimated
// yet (an upload still preparing, hashing or analyzing media).
func taskIndeterminate(t *appTask) bool {
	if t == nil || !t.Status.isActive() || t.Type != taskTypeDriveUpload {
		return false
	}
	stage := t.metaString("stage")
	return stage != "" && uploadIndeterminateStage(stage)
}

func averageTaskProgress(tasks []appTask) float64 {
	if len(tasks) == 0 {
		return 0
	}
	var source []appTask
	for _, t := range tasks {
		if t.Status.isActive() {
			source = append(source, t)
		}
	}
	if len(source) == 0 {
		source = tasks
	}
	total := 0.0
	for _, t := range source {
		total += taskProgressValue(t)
	}
	return total / float64(len(source))
}

func taskStatusIcon(t *appTask) iui.Icon {
	if t == nil {
		return iui.GlyphIcon(icons.MaterialRefresh)
	}
	switch t.Status {
	case taskPending:
		return iui.GlyphIcon(icons.MaterialSchedule)
	case taskInProgress:
		switch t.Type {
		case taskTypeDriveDownload:
			return iui.GlyphIcon(icons.MaterialDownload)
		case taskTypeAccountCheckIn:
			return iui.GlyphIcon(icons.MaterialLocalFireDepartment)
		default:
			return iui.GlyphIcon(icons.MaterialUpload)
		}
	case taskPaused:
		return iui.GlyphIcon(icons.MaterialPause)
	case taskCompleted:
		return iui.GlyphIcon(icons.MaterialCheck)
	case taskFailed:
		return iui.GlyphIcon(icons.MaterialError)
	case taskCancelled:
		return iui.GlyphIcon(icons.MaterialCancel)
	case taskExpired:
		return iui.GlyphIcon(icons.MaterialTimerOff)
	}
	return iui.GlyphIcon(icons.MaterialRefresh)
}

func taskStatusColor(t *appTask) s.Color {
	if t == nil {
		return iui.Primary
	}
	switch t.Status {
	case taskCompleted:
		return s.Hex("#4caf50") // Colors.green
	case taskFailed, taskCancelled, taskExpired:
		return iui.Error
	case taskPaused:
		return iui.Accent // colorScheme.tertiary
	case taskPending:
		return iui.Secondary // colorScheme.secondary
	}
	return iui.Primary
}

// taskSheetView is the background tasks sheet: a count and clear actions over
// expandable task tiles with per-type details.
func (a *App) taskSheetView() {
	if a.tasks.sheet == nil || a.tasks == nil {
		return
	}
	if a.tasks.expanded == nil {
		a.tasks.expanded = ui.NewSignalFunc(map[string]bool{}, nil)
	}
	iui.Dialog(a.tasks.sheet, iui.DialogOptions{
		Title:      locales.TasksTitle(),
		CloseLabel: locales.Close(),
		MaxWidth:   460,
		Height:     520,
	}, func() {
		ui.Dynamic(func() {
			tasks := a.tasks.tasks.Get()
			sorted := append([]appTask(nil), tasks...)
			sort.SliceStable(sorted, func(i, j int) bool {
				return sorted[i].UpdatedAt.After(sorted[j].UpdatedAt)
			})
			hasFinished := false
			for _, t := range sorted {
				if t.Status.isFinished() {
					hasFinished = true
					break
				}
			}

			// Header: total count + clear finished + clear all.
			ui.Row().Style(s.Of(
				s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center),
				s.Padding(8, 16, 4, 16), s.Gap(2),
			)).Children(func() {
				ui.Text(locales.TasksTotalCount(strconv.Itoa(len(sorted)))).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Dim), s.Grow(1),
				))
				clearDone := ui.ButtonBase().Label(locales.TasksClearFinished()).Tooltip(locales.TasksClearFinished()).Style(s.Of(
					s.Width(32), s.Height(32), s.Radius(16), s.Align(s.Center), s.Justify(s.Center),
					s.Background(s.Transparent), s.TextColor(iui.Dim),
					s.Hover(s.Background(iui.PillBg), s.TextColor(iui.BaseContent)),
					s.Disabled(s.Opacity(0.4)),
					iui.ButtonMotion,
				))
				clearDone.Disabled(!hasFinished)
				clearDone.OnClick(a.tasks.clearFinished)
				clearDone.Children(func() {
					iui.GlyphIcon(icons.MaterialDoneAll).Element(18).Style(s.Of(s.Width(18), s.Height(18)))
				})
				clearAll := ui.ButtonBase().Label(locales.TasksClearAll()).Tooltip(locales.TasksClearAll()).Style(s.Of(
					s.Width(32), s.Height(32), s.Radius(16), s.Align(s.Center), s.Justify(s.Center),
					s.Background(s.Transparent), s.TextColor(iui.Dim),
					s.Hover(s.Background(iui.PillBg), s.TextColor(iui.BaseContent)),
					s.Disabled(s.Opacity(0.4)),
					iui.ButtonMotion,
				))
				clearAll.Disabled(len(sorted) == 0)
				clearAll.OnClick(func() {
					// Cancelling active tasks first lets their signalled
					// uploads/requests stop instead of orphaning them.
					for _, t := range a.tasks.list() {
						if t.Status.isActive() && t.Cancel != nil {
							t.Cancel()
						}
					}
					a.tasks.clearAll()
				})
				clearAll.Children(func() {
					iui.GlyphIcon(icons.MaterialDeleteSweep).Element(18).Style(s.Of(s.Width(18), s.Height(18)))
				})
			})

			ui.Box().Style(s.Of(s.Width(s.Fill), s.Grow(1), s.MinHeight(0))).Children(func() {
				if len(sorted) == 0 {
					ui.Box().Style(s.Of(
						s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center),
					)).Children(func() {
						iui.EmptyState(iui.EmptyStateOptions{
							Icon:  iui.GlyphIcon(icons.MaterialInbox),
							Title: locales.TasksEmpty(),
						})
					})
					return
				}
				iui.ScrollView(iui.ScrollOptions{Extent: 24, Color: iui.Base100}, func() {
					ui.Column().Style(s.Of(
						s.Width(s.Fill), s.Padding(4, 16, 20, 16), s.Gap(8),
					)).Children(func() {
						for _, task := range sorted {
							a.taskTile(task)
						}
					})
				})
			})
		})
	})
}

// taskTile draws one task row with its status icon, progress ring and
// expandable details card.
func (a *App) taskTile(t appTask) {
	task := t
	iconColor := taskStatusColor(&task)
	expandedMap := a.tasks.expanded.Get()
	expanded := expandedMap[task.ID]

	tile := ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Radius(16), s.Background(iui.CardBg),
		s.BorderWidth(1), s.BorderColor(iui.LineSoft.Alpha(0.45)),
		s.Overflow(s.Clip),
	)).Children(func() {
		head := ui.ButtonBase().Label(task.Title).Style(s.Of(
			s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center),
			s.Gap(10), s.Padding(10, 14), s.Background(s.Transparent),
			s.Hover(s.Background(iui.CardBgHover)),
			iui.CardMotion,
		))
		head.OnClick(func() {
			next := map[string]bool{}
			for k, v := range a.tasks.expanded.Peek() {
				next[k] = v
			}
			next[task.ID] = !next[task.ID]
			a.tasks.expanded.Set(next)
		})
		head.Children(func() {
			// _StatusIcon at 38: the glyph alone, no background well.
			ui.Box().Style(s.Of(
				s.Width(38), s.Height(38), s.NoShrink(true),
				s.Align(s.Center), s.Justify(s.Center),
			)).Children(func() {
				taskStatusIcon(&task).Element(26).Style(s.Of(
					s.Width(26), s.Height(26), s.TextColor(iconColor),
				))
			})
			ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(2))).Children(func() {
				title := strings.TrimSpace(task.Title)
				if title == "" {
					title = locales.Untitled()
				}
				ui.Text(title).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(14), s.FontWeight(s.Bold),
					s.TextColor(iui.BaseContent), s.MaxLines(1),
				))
				subtitle := strings.TrimSpace(task.StatusMessage)
				if subtitle == "" {
					subtitle = taskTypeLabel(task.Type)
				}
				ui.Text(subtitle).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Dim), s.MaxLines(1),
				))
			})
			// _TaskProgressIndicator at 42: the ring with the percent
			// inside, or a bare spinner while the stage's extent is unknown.
			ring := ui.Box().Style(s.Of(
				s.Width(42), s.Height(42), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center),
			))
			ring.Children(func() {
				indeterminate := taskIndeterminate(&task)
				value := func() float32 {
					cur, ok := a.tasks.get(task.ID)
					if !ok {
						if indeterminate {
							return -1
						}
						return float32(taskProgressValue(task))
					}
					if taskIndeterminate(&cur) {
						return -1
					}
					return float32(taskProgressValue(cur))
				}
				iui.ProgressRing(iui.ProgressRingOptions{
					Size:   40,
					Stroke: 3,
					Color:  iconColor,
					Track:  iui.Base300,
					Value:  value,
					Label:  task.Title,
				})
				if !indeterminate {
					ui.Text(fmt.Sprintf("%d", int(taskProgressValue(task)*100+0.5))).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(10), s.FontWeight(s.Bold),
						s.TextColor(iui.BaseContent),
					))
				}
			})
			if expanded {
				iui.GlyphIcon(icons.MaterialExpandLess).Element(20).Style(s.Of(s.Width(20), s.Height(20), s.TextColor(iui.Dim)))
			} else {
				iui.GlyphIcon(icons.MaterialExpandMore).Element(20).Style(s.Of(s.Width(20), s.Height(20), s.TextColor(iui.Dim)))
			}
		})

		if expanded {
			ui.Dynamic(func() {
				cur, ok := a.tasks.get(task.ID)
				if !ok {
					cur = task
				}
				a.taskDetails(cur)
			})
		}
	})
	tile.Label(task.Title)
}

// taskDetails is the expanded card: per-type progress details, the error box
// and a cancel action for active tasks, in childrenPadding LTRB(14, 0, 14, 14).
func (a *App) taskDetails(task appTask) {
	ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Padding(0, 14, 14, 14), s.Gap(8),
		iui.CollapseMotion,
		s.Enter(s.Collapse(true), s.Opacity(0)),
		s.Exit(s.Collapse(true), s.Opacity(0)),
	)).Children(func() {
		card := ui.Column().Style(s.Of(
			s.Width(s.Fill), s.Padding(14), s.Gap(8),
			s.Radius(12), s.Background(iui.Base300),
			s.BorderWidth(1), s.BorderColor(iui.LineSoft.Alpha(0.35)),
		))
		card.Children(func() {
			switch task.Type {
			case taskTypeDriveUpload:
				a.taskUploadDetails(task)
			case taskTypeDriveDownload:
				a.taskDownloadDetails(task)
			case taskTypePostPublish:
				a.taskProgressDetails(task, locales.TaskPostPublishPublishing())
			default:
				a.taskProgressDetails(task, locales.TaskProcessing())
			}
			if strings.TrimSpace(task.ErrorMessage) != "" {
				ui.Row().Style(s.Of(
					s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Start), s.Gap(8),
					s.Padding(8, 10), s.Radius(9),
					s.Background(iui.Error.Alpha(0.16)),
				)).Children(func() {
					iui.GlyphIcon(icons.MaterialError).Element(15).Style(s.Of(s.Width(15), s.Height(15), s.TextColor(iui.Error), s.NoShrink(true)))
					ui.Text(strings.TrimSpace(task.ErrorMessage)).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(11.5), s.TextColor(iui.Error), s.Grow(1),
					))
				})
			}
		})
		if task.Status.isActive() && (task.Cancel != nil || task.Type == taskTypeDriveUpload) {
			ui.Row().Style(s.Of(
				s.Direction(s.Horizontal), s.Width(s.Fill), s.Justify(s.End),
			)).Children(func() {
				btn := ui.ButtonBase().Label(locales.TasksCancel()).Style(s.Of(
					s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.Center), s.Gap(6),
					s.Height(30), s.Padding(0, 12), s.Radius(iui.RadiusCapsule),
					s.Background(iui.Error.Alpha(0.14)), s.TextColor(iui.Error),
				))
				btn.OnClick(func() {
					if task.Cancel != nil {
						task.Cancel()
					}
					if a.uploads != nil {
						a.uploads.cancelTask(task.ID)
					}
					if cur, ok := a.tasks.get(task.ID); ok && cur.Status.isActive() {
						a.tasks.finishTask(task.ID, taskCancelled, "", "", nil)
					}
				})
				btn.Children(func() {
					iui.GlyphIcon(icons.MaterialClose).Element(15).Style(s.Of(s.Width(15), s.Height(15)))
					ui.Text(locales.TasksCancel()).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(12), s.FontWeight(s.Semibold),
					))
				})
			})
		}
	})
}

func taskDetailHeader(label string, color s.Color) {
	ui.Text(label).Style(s.Of(
		s.Font(iui.FontSans), s.FontSize(11.5), s.FontWeight(s.Bold),
		s.TextColor(color), s.SingleLine(true),
	))
}

func taskProgressRow(left, right string) {
	ui.Row().Style(s.Of(
		s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(8),
	)).Children(func() {
		ui.Text(left).Style(s.Of(
			s.Font(iui.FontSans), s.FontSize(11.5), s.FontWeight(s.Semibold),
			s.TextColor(iui.BaseContent), s.Grow(1), s.SingleLine(true),
		))
		if right != "" {
			ui.Text(right).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(11), s.TextColor(iui.Dim), s.SingleLine(true),
			))
		}
	})
}

// taskUploadDetails mirrors Solian's _DriveUploadDetails: overall stage
// progress, file transmission with bytes and speed, and per-derivative bars.
func (a *App) taskUploadDetails(task appTask) {
	stage := task.metaString("stage")
	stageProgress, ok := task.metaFloat("stageProgress")
	if !ok {
		stageProgress = task.Progress
	}
	fileSize, _ := task.metaFloat("fileSize")
	if fileSize == 0 {
		fileSize = float64(task.metaIntOr("fileSize", 0))
	}
	transmission, _ := task.metaFloat("transmissionProgress")
	source, _ := task.metaFloat("sourceProgress")
	thumbnail, hasThumb := task.metaFloat("thumbnailProgress")
	compression, hasComp := task.metaFloat("compressionProgress")
	uploadedChunks, _ := task.metaInt("uploadedChunks")
	totalChunks, _ := task.metaInt("totalChunks")
	if totalChunks < 1 {
		totalChunks = 1
	}

	header := strings.TrimSpace(task.StatusMessage)
	if header == "" {
		header = uploadStageLabel(network.UploadStage(stage))
	}
	taskDetailHeader(header, iui.Primary)
	taskProgressRow(
		fmt.Sprintf("%.1f%%", stageProgress*100),
		func() string {
			if stage == "" {
				return ""
			}
			return uploadStageLabel(network.UploadStage(stage))
		}(),
	)
	ui.ProgressBar(func() float64 {
		if cur, ok := a.tasks.get(task.ID); ok {
			if v, ok := cur.metaFloat("stageProgress"); ok {
				return v
			}
			return taskProgressValue(cur)
		}
		return stageProgress
	}).Style(s.Of(s.Width(s.Fill), s.Height(6), s.TextColor(iui.Primary)))

	ui.Box().Style(s.Of(s.Width(s.Fill), s.Height(1), s.Background(iui.LineSoft)))
	taskDetailHeader(locales.TaskFileTransmission(), iui.Secondary)
	sent := int64(transmission * fileSize)
	taskProgressRow(
		fmt.Sprintf("%.1f%%", transmission*100),
		formatFileSize(sent)+" / "+formatFileSize(int64(fileSize)),
	)
	ui.ProgressBar(func() float64 {
		if cur, ok := a.tasks.get(task.ID); ok {
			if v, ok := cur.metaFloat("transmissionProgress"); ok {
				return v
			}
		}
		return transmission
	}).Style(s.Of(s.Width(s.Fill), s.Height(6), s.TextColor(iui.Secondary)))
	ui.Text(taskUploadRateAndChunks(task, sent, uploadedChunks, totalChunks)).Style(s.Of(
		s.Font(iui.FontSans), s.FontSize(11), s.TextColor(iui.Dim),
	))

	a.taskStageBar(task, locales.TaskStageUploadingSource(), source, "sourceProgress")
	if hasThumb {
		a.taskStageBar(task, locales.TaskStageUploadingThumbnail(), thumbnail, "thumbnailProgress")
	}
	if hasComp {
		a.taskStageBar(task, locales.TaskStageUploadingCompression(), compression, "compressionProgress")
	}
}

// taskUploadRateAndChunks renders "1.2 MB/s · 2/3 chunks", as Solian's upload
// details line does.
func taskUploadRateAndChunks(task appTask, sent int64, uploadedChunks, totalChunks int) string {
	rate := formatFileSize(0) + "/s"
	if sent > 0 {
		elapsed := task.UpdatedAt.Sub(task.CreatedAt).Seconds()
		if elapsed > 0 {
			rate = formatFileSize(int64(float64(sent)/elapsed)) + "/s"
		}
	}
	return rate + " · " + locales.TaskChunksCount(strconv.Itoa(uploadedChunks), strconv.Itoa(totalChunks))
}

func (a *App) taskStageBar(task appTask, label string, progress float64, metaKey string) {
	taskProgressRow(label, fmt.Sprintf("%.1f%%", progress*100))
	ui.ProgressBar(func() float64 {
		if cur, ok := a.tasks.get(task.ID); ok {
			if v, ok := cur.metaFloat(metaKey); ok {
				return v
			}
		}
		return progress
	}).Style(s.Of(s.Width(s.Fill), s.Height(4), s.TextColor(iui.Primary)))
}

func (a *App) taskDownloadDetails(task appTask) {
	total := float64(task.metaIntOr("totalBytes", 0))
	done := float64(task.metaIntOr("downloadedBytes", 0))
	label := strings.TrimSpace(task.StatusMessage)
	if label == "" {
		label = locales.TaskDownloading()
	}
	a.taskProgressDetails(task, label, formatFileSize(int64(done))+" / "+formatFileSize(int64(total)))
}

// taskProgressDetails is the generic two-column progress card used by post
// publishing, downloads and other task types.
func (a *App) taskProgressDetails(task appTask, label string, rightOverride ...string) {
	taskDetailHeader(label, iui.Primary)
	right := task.Status.label()
	if len(rightOverride) > 0 && rightOverride[0] != "" {
		right = rightOverride[0]
	}
	taskProgressRow(fmt.Sprintf("%.1f%%", task.Progress*100), right)
	ui.ProgressBar(func() float64 {
		if cur, ok := a.tasks.get(task.ID); ok {
			return taskProgressValue(cur)
		}
		return taskProgressValue(task)
	}).Style(s.Of(s.Width(s.Fill), s.Height(6), s.TextColor(iui.Primary)))
}

// metaIntOr reads an int metadata field stored as either int or float64.
func (t appTask) metaIntOr(key string, fallback int) int {
	if v, ok := t.metaInt(key); ok {
		return v
	}
	return fallback
}
