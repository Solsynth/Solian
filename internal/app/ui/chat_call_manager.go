package ui

import (
	"context"
	"errors"
	"strings"
	"sync"
	"time"

	"solian/internal/network"
	"solian/locales"

	"src.solsynth.dev/islandui/iuf/plugins/livekit"
	"src.solsynth.dev/islandui/iuf/plugins/webrtc"
	"src.solsynth.dev/islandui/iuf/plugins/webrtc/callkit"
	"src.solsynth.dev/islandui/iuf/ui"
)

// callManager owns the app's single active voice/video call and its LiveKit
// room. It survives page navigation so the call keeps running while the user
// browses (the call dock shows it) and enforces one call at a time.
type callManager struct {
	app     *App
	state   *ui.Signal[*callSnapshot]
	backend livekit.Backend

	// Desktop call overlay window and incoming invite ringing state.
	overlayWin    *overlayWindow
	overlayOpen   *ui.Signal[bool]
	inviteOpen    *ui.Signal[bool]
	invite        *ui.Signal[*incomingCallInvite]
	inviteActive  string
	inviteHandled map[string]time.Time

	mu           sync.Mutex
	uiCtx        *ui.Context
	uiPost       func(func())
	sinkDispatch func(func())
	nowFn        func() time.Time

	gen    uint64
	ctx    context.Context
	cancel context.CancelFunc
	manual bool

	phase     callPhase
	errorMsg  string
	roomID    string
	roomTitle string
	room      *network.ChatRoom
	call      *network.ChatCall
	isAdmin   bool
	opts      callJoinOptions

	micOn     bool
	cameraOn  bool
	screenOn  bool
	joinedAt  time.Time
	hasJoined bool
	viewMode  int
	volumes   map[string]float64

	endpoint string
	token    string
	roomConn *livekit.Room
	eventOff func()

	participants map[string]*livekit.Participant
	order        []string
	infos        map[string]*network.ChatCallParticipant
	tracks       map[string]*callTrackEntry
	speakers     map[string]bool
	mutedMod     map[string]bool

	reconnecting     bool
	reconnectAttempt int
	reconnectMax     int
	reconnectBase    time.Duration
	reconnectTimer   *time.Timer

	callKitUUID     string
	callKitOutgoing bool
}

var errCallStale = errors.New("call: stale session")

func newCallManager(app *App) *callManager {
	return &callManager{
		app:           app,
		state:         ui.NewSignalFunc[*callSnapshot](nil, nil),
		overlayOpen:   ui.NewSignal(false),
		inviteOpen:    ui.NewSignal(false),
		invite:        ui.NewSignalFunc[*incomingCallInvite](nil, nil),
		inviteHandled: map[string]time.Time{},
		participants:  map[string]*livekit.Participant{},
		infos:         map[string]*network.ChatCallParticipant{},
		tracks:        map[string]*callTrackEntry{},
		speakers:      map[string]bool{},
		mutedMod:      map[string]bool{},
		reconnectMax:  10,
		reconnectBase: time.Second,
	}
}

// attach supplies the window context (for posting signal writes and routing
// video sink frame uploads onto the UI thread) and the wall clock.
func (m *callManager) attach(c *ui.Context) {
	if c == nil {
		return
	}
	m.mu.Lock()
	m.uiCtx = c
	m.uiPost = c.Post
	m.sinkDispatch = c.Post
	m.nowFn = func() time.Time { return c.Now() }
	m.mu.Unlock()
}

func (m *callManager) nowLocked() time.Time {
	if m.nowFn != nil {
		return m.nowFn()
	}
	return time.Now()
}

func (m *callManager) publish() {
	m.mu.Lock()
	snap := m.snapshotLocked()
	post := m.uiPost
	m.mu.Unlock()
	if post == nil {
		m.state.Set(snap)
		return
	}
	post(func() { m.state.Set(snap) })
}

func (m *callManager) snackbar(msg string) {
	msg = strings.TrimSpace(msg)
	if msg == "" {
		return
	}
	m.mu.Lock()
	post := m.uiPost
	c := m.uiCtx
	m.mu.Unlock()
	if post == nil || c == nil {
		return
	}
	post(func() { showSnackbar(c, msg) })
}

// snapshotLocked builds the immutable UI snapshot from the manager state.
func (m *callManager) snapshotLocked() *callSnapshot {
	if m.roomID == "" && m.errorMsg == "" {
		return nil
	}
	snap := &callSnapshot{
		RoomID:       m.roomID,
		RoomTitle:    m.roomTitle,
		Room:         m.room,
		Call:         m.call,
		Phase:        m.phase,
		Error:        m.errorMsg,
		Reconnect:    m.reconnectAttempt,
		ReconnectMax: m.reconnectMax,
		MicOn:        m.micOn,
		CameraOn:     m.cameraOn,
		ScreenOn:     m.screenOn,
		JoinedAt:     m.joinedAt,
		HasJoined:    m.hasJoined,
		ViewMode:     m.viewMode,
		IsAdmin:      m.isAdmin,
		Tracks:       map[string]callTrackSnapshot{},
	}
	if strings.TrimSpace(snap.RoomTitle) == "" {
		snap.RoomTitle = locales.ChatCallTitle()
	}
	for sid, entry := range m.tracks {
		if entry == nil {
			continue
		}
		snap.Tracks[sid] = callTrackSnapshot{
			SID:      sid,
			Identity: entry.pub.ParticipantIdentity,
			Kind:     entry.pub.Kind,
			Source:   entry.pub.Source,
			Muted:    entry.pub.Muted,
			Sink:     entry.sink,
		}
	}
	// Local participant first, then others in connection order.
	order := m.orderLocked()
	snap.Participants = make([]callParticipantSnapshot, 0, len(order))
	for _, identity := range order {
		p := m.participants[identity]
		if p == nil {
			continue
		}
		ps := m.participantSnapshotLocked(p)
		if ps.Identity == "" && ps.Name == "" {
			continue
		}
		snap.Participants = append(snap.Participants, ps)
	}
	return snap
}

func (m *callManager) orderLocked() []string {
	out := make([]string, 0, len(m.order))
	local := ""
	for _, id := range m.order {
		p := m.participants[id]
		if p == nil {
			continue
		}
		if p.IsLocal {
			local = id
			continue
		}
		out = append(out, id)
	}
	if local != "" {
		out = append([]string{local}, out...)
	}
	return out
}

func (m *callManager) upsertParticipantLocked(p livekit.Participant) {
	identity := strings.TrimSpace(p.Identity)
	if identity == "" {
		identity = strings.TrimSpace(p.SID)
	}
	if identity == "" {
		return
	}
	p.Identity = identity
	if _, exists := m.participants[identity]; !exists {
		m.order = append(m.order, identity)
	}
	cp := p
	m.participants[identity] = &cp
	if p.Speaking {
		if m.speakers == nil {
			m.speakers = map[string]bool{}
		}
		m.speakers[identity] = true
	}
}

func (m *callManager) removeParticipantLocked(identity, sid string) []*callTrackEntry {
	key := strings.TrimSpace(identity)
	if key == "" {
		for k, p := range m.participants {
			if p != nil && sid != "" && p.SID == sid {
				key = k
				break
			}
		}
	}
	var closed []*callTrackEntry
	if key != "" {
		delete(m.participants, key)
		delete(m.speakers, key)
		for i, id := range m.order {
			if id == key {
				m.order = append(m.order[:i], m.order[i+1:]...)
				break
			}
		}
		for tSid, entry := range m.tracks {
			if entry == nil {
				continue
			}
			if entry.pub.ParticipantIdentity == key || (key != "" && chatCallNormalizeIdentity(entry.pub.ParticipantIdentity) == chatCallNormalizeIdentity(key)) {
				delete(m.tracks, tSid)
				closed = append(closed, entry)
			}
		}
	} else if sid != "" {
		for tSid, entry := range m.tracks {
			if entry != nil && entry.pub.ParticipantIdentity == "" && tSid == sid {
				delete(m.tracks, tSid)
				closed = append(closed, entry)
			}
		}
	}
	return closed
}

func (m *callManager) upsertTrackLocked(tp livekit.TrackPublication) *callTrackEntry {
	sid := strings.TrimSpace(tp.SID)
	if sid == "" {
		return nil
	}
	if m.tracks == nil {
		m.tracks = map[string]*callTrackEntry{}
	}
	entry := m.tracks[sid]
	if entry == nil {
		entry = &callTrackEntry{}
		m.tracks[sid] = entry
	}
	entry.pub = tp
	return entry
}

func (m *callManager) missingVideoSinksLocked() []string {
	var sids []string
	for sid, entry := range m.tracks {
		if entry == nil || entry.sink != nil {
			continue
		}
		if entry.pub.Kind == webrtc.TrackKindVideo {
			sids = append(sids, sid)
		}
	}
	return sids
}

func (m *callManager) participantSnapshotLocked(p *livekit.Participant) callParticipantSnapshot {
	identity := p.Identity
	info := m.resolveInfoLocked(identity, p.Name)
	out := callParticipantSnapshot{
		SID:      p.SID,
		Identity: identity,
		IsLocal:  p.IsLocal,
		Speaking: m.speakers[identity],
	}
	if p.IsLocal && m.speakers[identity] {
		out.Speaking = true
	}
	if username, slug, ok := parseToolCallParticipant(identity); ok {
		out.IsTool = true
		out.ToolSlug = slug
		_ = username
	}
	if p.IsLocal {
		if me := m.app.session.Me.Peek(); me != nil {
			out.AccountID = strings.TrimSpace(me.ID)
			out.Name = me.DisplayName()
			out.Handle = "@" + strings.TrimSpace(me.Name)
			out.PictureURL = network.CurrentAccountPictureURL(m.app.session.Server, me)
		}
		if out.Name == "" && info != nil {
			out.Name = chatCallParticipantName(*info)
		}
		if out.Name == "" {
			out.Name = strings.TrimSpace(p.Name)
		}
		if out.Name == "" {
			out.Name = strings.TrimSpace(meName(m.app))
		}
		if out.Name == "" {
			out.Name = locales.You()
		}
		out.Muted = !m.micOn
		out.CameraOn = m.cameraOn
		out.ScreenSharing = m.screenOn
		return out
	}
	if info != nil {
		out.Name = chatCallParticipantName(*info)
		out.Handle = chatCallParticipantHandle(*info)
		out.AccountID = chatCallParticipantAccountID(*info)
		out.PictureURL = chatCallParticipantPictureURL(m.app.session.Server, *info)
	}
	if out.Name == "" {
		out.Name = strings.TrimSpace(p.Name)
	}
	if out.Name == "" {
		out.Name = identity
	}
	// Host: room owner or call sender, matching the server's isRoomAdmin.
	if out.AccountID != "" {
		if m.room != nil && m.room.AccountID != nil && strings.TrimSpace(*m.room.AccountID) == out.AccountID {
			out.IsHost = true
		}
		if m.call != nil && m.call.Sender != nil && strings.TrimSpace(m.call.Sender.AccountID) == out.AccountID {
			out.IsHost = true
		}
	}
	// Muted/camera/screen state from the participant's tracks.
	hasAudio := false
	audioMuted := true
	cameraOn := false
	screenOn := false
	preferScreen := ""
	preferCamera := ""
	for sid, entry := range m.tracks {
		if entry == nil {
			continue
		}
		if chatCallNormalizeIdentity(entry.pub.ParticipantIdentity) != chatCallNormalizeIdentity(identity) {
			continue
		}
		switch entry.pub.Kind {
		case webrtc.TrackKindAudio:
			if entry.pub.Source == webrtc.TrackSourceScreenShareAudio {
				continue
			}
			hasAudio = true
			if !entry.pub.Muted {
				audioMuted = false
			}
		case webrtc.TrackKindVideo:
			if entry.pub.Source == webrtc.TrackSourceScreenShare {
				if !entry.pub.Muted {
					screenOn = true
					if preferScreen == "" {
						preferScreen = sid
					}
				}
			} else {
				if !entry.pub.Muted {
					cameraOn = true
					if preferCamera == "" {
						preferCamera = sid
					}
				}
			}
		}
	}
	out.Muted = !hasAudio || audioMuted
	if out.AccountID != "" {
		if v, ok := m.mutedMod[out.AccountID]; ok {
			out.Muted = v
		}
	}
	out.CameraOn = cameraOn
	out.ScreenSharing = screenOn
	out.ScreenTrackSID = preferScreen
	if preferScreen != "" {
		out.VideoTrackSID = preferScreen
	} else {
		out.VideoTrackSID = preferCamera
	}
	return out
}

func meName(a *App) string {
	if a == nil {
		return ""
	}
	if me := a.session.Me.Peek(); me != nil {
		return me.DisplayName()
	}
	return ""
}

// mergeInfosLocked indexes server participant metadata by every identifier a
// LiveKit participant might carry (identity, name, username, account ID).
func (m *callManager) mergeInfosLocked(parts []network.ChatCallParticipant) {
	if m.infos == nil {
		m.infos = map[string]*network.ChatCallParticipant{}
	}
	for i := range parts {
		p := parts[i]
		cp := p
		if m.infos == nil {
			m.infos = map[string]*network.ChatCallParticipant{}
		}
		keys := []string{p.Identity, p.Name, chatCallParticipantAccountID(p)}
		if p.Profile != nil {
			keys = append(keys, p.Profile.Username, p.Profile.Nick)
			if p.Profile.Account != nil {
				keys = append(keys, p.Profile.Account.ID, p.Profile.Account.Name, p.Profile.Account.Nick)
			}
		}
		for _, key := range keys {
			n := chatCallNormalizeIdentity(key)
			if n == "" {
				continue
			}
			m.infos[n] = &cp
		}
	}
}

func (m *callManager) hasInfoLocked(identity, name string) bool {
	if m.infos == nil {
		return false
	}
	if _, ok := m.infos[chatCallNormalizeIdentity(identity)]; ok {
		return true
	}
	if name != "" {
		_, ok := m.infos[chatCallNormalizeIdentity(name)]
		return ok
	}
	return false
}

func (m *callManager) resolveInfoLocked(identity, name string) *network.ChatCallParticipant {
	if m.infos == nil {
		return nil
	}
	if info, ok := m.infos[chatCallNormalizeIdentity(identity)]; ok {
		return info
	}
	if info, ok := m.infos[chatCallNormalizeIdentity(name)]; ok {
		return info
	}
	return nil
}

// starting reports whether roomID's call is being joined or is active for
// this session, so call entries open the call surface rather than the join
// sheet.
func (m *callManager) starting(roomID string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.roomID != roomID {
		return false
	}
	return m.hasJoined || m.phase == callConnecting || m.phase == callConnected || m.phase == callReconnecting
}

// Join starts or joins roomID's call. It returns an error only for immediate
// conditions (no source, already in another call); network and connection
// failures land in the published snapshot's Error for the page to show.
func (m *callManager) Join(roomID string, opts callJoinOptions) error {
	roomID = strings.TrimSpace(roomID)
	if roomID == "" {
		return errors.New(locales.ChatCallUnavailable())
	}
	src, ok := m.app.session.Source.(ChatCallSource)
	if !ok {
		return errors.New(locales.ChatCallUnavailable())
	}
	m.mu.Lock()
	if m.roomID == roomID && m.errorMsg == "" &&
		(m.phase == callConnected || m.phase == callConnecting || m.phase == callReconnecting) {
		m.mu.Unlock()
		return nil
	}
	if m.hasJoined && m.errorMsg == "" && m.roomID != "" && m.roomID != roomID {
		m.mu.Unlock()
		return errors.New(locales.ChatCallAlreadyActive())
	}
	m.gen++
	gen := m.gen
	oldCancel := m.cancel
	oldCtx := m.ctx
	oldOff := m.eventOff
	oldConn := m.roomConn
	oldTimer := m.reconnectTimer
	oldTracks := m.tracks
	m.cancel = nil
	m.ctx = nil
	m.eventOff = nil
	m.roomConn = nil
	m.reconnectTimer = nil
	m.manual = false
	m.reconnecting = false
	m.reconnectAttempt = 0
	m.phase = callConnecting
	m.errorMsg = ""
	m.roomID = roomID
	m.roomTitle = ""
	m.room = nil
	m.call = nil
	m.isAdmin = false
	m.opts = callJoinOptions{start: opts.start, mic: opts.mic, camera: opts.camera}
	m.micOn = opts.mic
	m.cameraOn = opts.camera
	m.screenOn = false
	m.hasJoined = false
	m.joinedAt = time.Time{}
	m.endpoint = ""
	m.token = ""
	m.participants = map[string]*livekit.Participant{}
	m.order = nil
	m.infos = map[string]*network.ChatCallParticipant{}
	m.tracks = map[string]*callTrackEntry{}
	m.speakers = map[string]bool{}
	m.mutedMod = map[string]bool{}
	m.mu.Unlock()

	if oldTimer != nil {
		oldTimer.Stop()
	}
	if oldOff != nil {
		oldOff()
	}
	if oldCancel != nil {
		oldCancel()
	}
	if oldConn != nil {
		go func(c *livekit.Room) { _ = c.Close() }(oldConn)
	}
	closeCallTracks(oldTracks)
	_ = oldCtx
	m.publish()
	go m.runJoin(gen, src, roomID, opts)
	return nil
}

// runJoin fetches the call's LiveKit credentials, then opens the room.
func (m *callManager) runJoin(gen uint64, src ChatCallSource, roomID string, opts callJoinOptions) {
	ctx, cancel := context.WithCancel(context.Background())
	m.mu.Lock()
	if gen != m.gen {
		m.mu.Unlock()
		cancel()
		return
	}
	m.ctx = ctx
	m.cancel = cancel
	m.mu.Unlock()
	go m.clockLoop(gen, ctx)

	if opts.start {
		if _, err := src.StartChatCall(ctx, roomID); err != nil {
			m.failJoin(gen, err)
			return
		}
	}
	join, err := src.JoinChatCall(ctx, roomID)
	if err != nil {
		m.failJoin(gen, err)
		return
	}
	if err := ctx.Err(); err != nil {
		return
	}
	parts := append([]network.ChatCallParticipant(nil), join.Participants...)
	if len(parts) == 0 {
		if list, lerr := src.ListChatCallParticipants(ctx, roomID); lerr == nil && len(list) > 0 {
			parts = mergeChatCallParticipants(parts, list)
		}
	}
	var room *network.ChatRoom
	if rs, ok := m.app.session.Source.(ChatCallRoomSource); ok {
		if rm, rerr := rs.GetChatRoom(ctx, roomID); rerr == nil {
			room = &rm
		}
	}
	if err := ctx.Err(); err != nil {
		return
	}

	m.mu.Lock()
	if gen != m.gen || m.manual {
		m.mu.Unlock()
		return
	}
	m.isAdmin = join.IsAdmin
	m.endpoint = strings.TrimSpace(join.Endpoint)
	m.token = strings.TrimSpace(join.Token)
	cpCall := network.ChatCall{ID: join.CallID, RoomID: roomID}
	cpCall.ProviderName = nil
	if join.Provider != "" {
		provider := join.Provider
		cpCall.ProviderName = &provider
	}
	m.call = &cpCall
	if join.RoomTitle != nil && strings.TrimSpace(*join.RoomTitle) != "" {
		m.roomTitle = strings.TrimSpace(*join.RoomTitle)
	}
	if strings.TrimSpace(join.RoomName) != "" {
		m.roomTitle = strings.TrimSpace(join.RoomName)
	}
	if room != nil {
		m.room = room
		if t := strings.TrimSpace(room.TitleFor(m.myAccountIDLocked())); t != "" {
			m.roomTitle = t
		}
		if room.TitleFor(m.myAccountIDLocked()) != "" {
			roomCopy := *room
			m.call.Room = &roomCopy
		}
	}
	if m.roomTitle == "" {
		m.roomTitle = roomID
	}
	m.mergeInfosLocked(parts)
	endpoint, token := m.endpoint, m.token
	roomTitle := m.roomTitle
	roomCopy := m.room
	ckUUID := m.callKitUUID
	m.mu.Unlock()
	m.publish()

	if opts.start && ckUUID == "" && callkit.Supported() {
		go m.startOutgoingCallKit(gen, roomID, roomTitle, roomCopy, opts.camera)
	}
	if endpoint == "" || token == "" {
		m.failJoin(gen, errors.New(locales.ChatCallCredentialsMissing()))
		return
	}
	if err := m.openRoom(gen, endpoint, token, false); err != nil {
		if errors.Is(err, errCallStale) {
			return
		}
		m.failJoin(gen, err)
	}
}

func (m *callManager) failJoin(gen uint64, err error) {
	m.mu.Lock()
	if gen != m.gen {
		m.mu.Unlock()
		return
	}
	ckUUID := m.callKitUUID
	m.callKitUUID = ""
	m.callKitOutgoing = false
	m.phase = callIdle
	m.hasJoined = false
	m.reconnecting = false
	m.reconnectAttempt = 0
	if err != nil {
		m.errorMsg = err.Error()
	} else {
		m.errorMsg = locales.ChatCallConnectionLost()
	}
	cancel := m.cancel
	m.cancel = nil
	m.ctx = nil
	m.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	if ckUUID != "" {
		go func(id string) {
			ctx, c := context.WithTimeout(context.Background(), 5*time.Second)
			defer c()
			_ = callkit.End(ctx, id)
		}(ckUUID)
	}
	m.publish()
}

// openRoom connects to the LiveKit endpoint with the given credentials and
// seeds participants/tracks from the connected room.
func (m *callManager) openRoom(gen uint64, endpoint, token string, reconnect bool) error {
	m.mu.Lock()
	if gen != m.gen || m.manual {
		m.mu.Unlock()
		return errCallStale
	}
	ctx := m.ctx
	if ctx == nil {
		ctx = context.Background()
	}
	backend := m.backend
	m.mu.Unlock()

	conn, err := livekit.Connect(ctx, endpoint, token, livekit.RoomOptions{
		AdaptiveStream: true,
		Dynacast:       true,
		Backend:        backend,
	})
	if err != nil {
		return err
	}
	m.mu.Lock()
	if gen != m.gen || m.manual || ctx.Err() != nil {
		m.mu.Unlock()
		go func(c *livekit.Room) { _ = c.Close() }(conn)
		return errCallStale
	}
	m.endpoint = endpoint
	m.token = token
	m.roomConn = conn
	m.eventOff = conn.OnEvent(m.eventHandler(gen))
	m.phase = callConnected
	m.errorMsg = ""
	m.reconnecting = false
	m.reconnectAttempt = 0
	m.reconnectTimer = nil
	if m.joinedAt.IsZero() {
		m.joinedAt = m.nowLocked()
	}
	m.hasJoined = true
	if reconnect {
		m.screenOn = false
		m.participants = map[string]*livekit.Participant{}
		m.order = nil
		m.speakers = map[string]bool{}
	}
	local := conn.LocalParticipant()
	m.upsertParticipantLocked(local)
	for _, p := range conn.RemoteParticipants() {
		pt := p
		m.upsertParticipantLocked(pt)
	}
	for _, t := range conn.Tracks() {
		tp := t
		m.upsertTrackLocked(tp)
	}
	attachSIDs := m.missingVideoSinksLocked()
	mic, cam, screen := m.micOn, m.cameraOn, m.screenOn
	ckUUID, ckOut := m.callKitUUID, m.callKitOutgoing
	m.mu.Unlock()

	if ckUUID != "" && ckOut && !reconnect {
		go func(id string) {
			ctx, c := context.WithTimeout(context.Background(), 5*time.Second)
			defer c()
			_ = callkit.ReportOutgoingConnected(ctx, id)
		}(ckUUID)
	}
	m.publish()
	go m.applyLocalTracks(gen, conn, mic, cam, screen && !reconnect)
	if len(attachSIDs) > 0 {
		go m.attachVideoTracks(gen, conn, attachSIDs)
	}
	return nil
}

// applyLocalTracks enables the local microphone/camera/screen share after
// connecting; a failed capture device never aborts the call, it only reverts
// that control and reports the error.
func (m *callManager) applyLocalTracks(gen uint64, conn *livekit.Room, mic, camera, screen bool) {
	m.mu.Lock()
	baseCtx := m.ctx
	m.mu.Unlock()
	if baseCtx == nil {
		baseCtx = context.Background()
	}
	ctx, cancel := context.WithTimeout(baseCtx, 20*time.Second)
	defer cancel()

	if mic {
		if err := conn.SetMicrophoneEnabled(ctx, true); err != nil {
			m.mu.Lock()
			if gen == m.gen && m.roomConn == conn {
				m.micOn = false
			}
			m.mu.Unlock()
			m.publish()
			m.snackbar(err.Error())
		}
	}
	if camera {
		if err := conn.SetCameraEnabled(ctx, true); err != nil {
			m.mu.Lock()
			if gen == m.gen && m.roomConn == conn {
				m.cameraOn = false
			}
			m.mu.Unlock()
			m.publish()
			m.snackbar(err.Error())
		}
	}
	if screen {
		if err := conn.SetScreenShareEnabled(ctx, true); err != nil {
			m.mu.Lock()
			if gen == m.gen && m.roomConn == conn {
				m.screenOn = false
			}
			m.mu.Unlock()
			m.publish()
			m.snackbar(err.Error())
		}
	}
}

func (m *callManager) newVideoSink() *webrtc.VideoSink {
	m.mu.Lock()
	dispatch := m.sinkDispatch
	m.mu.Unlock()
	if dispatch != nil {
		return webrtc.NewVideoSinkWithDispatch(dispatch)
	}
	return webrtc.NewVideoSink(nil)
}

func (m *callManager) attachVideoTracks(gen uint64, conn *livekit.Room, sids []string) {
	for _, sid := range sids {
		m.mu.Lock()
		if gen != m.gen || m.roomConn != conn || m.manual {
			m.mu.Unlock()
			return
		}
		entry := m.tracks[sid]
		if entry == nil || entry.sink != nil || entry.pub.Kind != webrtc.TrackKindVideo {
			m.mu.Unlock()
			continue
		}
		ctx := m.ctx
		m.mu.Unlock()
		if ctx == nil {
			ctx = context.Background()
		}
		sink := m.newVideoSink()
		closer, err := conn.AttachVideo(ctx, sid, sink)
		if err != nil {
			_ = sink.Close()
			continue
		}
		m.mu.Lock()
		if gen != m.gen || m.manual {
			m.mu.Unlock()
			_ = closer.Close()
			_ = sink.Close()
			return
		}
		entry = m.tracks[sid]
		if entry == nil || entry.sink != nil {
			m.mu.Unlock()
			_ = closer.Close()
			_ = sink.Close()
			continue
		}
		entry.sink = sink
		entry.closer = closer
		m.mu.Unlock()
		m.publish()
	}
}

func (m *callManager) refreshCallParticipants(gen uint64) {
	src, ok := m.app.session.Source.(ChatCallSource)
	if !ok {
		return
	}
	m.mu.Lock()
	if gen != m.gen || m.roomID == "" {
		m.mu.Unlock()
		return
	}
	roomID := m.roomID
	baseCtx := m.ctx
	m.mu.Unlock()
	if baseCtx == nil {
		baseCtx = context.Background()
	}
	ctx, cancel := context.WithTimeout(baseCtx, 15*time.Second)
	defer cancel()
	list, err := src.ListChatCallParticipants(ctx, roomID)
	if err != nil || len(list) == 0 {
		return
	}
	m.mu.Lock()
	if gen != m.gen || m.roomID != roomID {
		m.mu.Unlock()
		return
	}
	m.mergeInfosLocked(list)
	m.mu.Unlock()
	m.publish()
}

// Retry re-runs the last join with the same options, after a failed join or
// terminal disconnect.
func (m *callManager) Retry() error {
	m.mu.Lock()
	roomID := m.roomID
	opts := m.opts
	m.mu.Unlock()
	if roomID == "" {
		return errors.New(locales.ChatCallUnavailable())
	}
	return m.Join(roomID, opts)
}

// Leave ends the current session: tears down the room and media immediately,
// notifies the server when asked, and returns the manager to idle.
func (m *callManager) Leave(notify bool) {
	m.mu.Lock()
	roomID := m.roomID
	m.gen++
	m.manual = true
	m.reconnecting = false
	m.reconnectAttempt = 0
	timer := m.reconnectTimer
	m.reconnectTimer = nil
	cancel := m.cancel
	m.cancel = nil
	m.ctx = nil
	off := m.eventOff
	m.eventOff = nil
	conn := m.roomConn
	m.roomConn = nil
	tracks := m.tracks
	m.phase = callIdle
	m.errorMsg = ""
	m.hasJoined = false
	m.joinedAt = time.Time{}
	m.roomID = ""
	m.roomTitle = ""
	m.room = nil
	m.call = nil
	m.isAdmin = false
	m.micOn = false
	m.cameraOn = false
	m.screenOn = false
	m.endpoint = ""
	m.token = ""
	m.participants = map[string]*livekit.Participant{}
	m.order = nil
	m.infos = map[string]*network.ChatCallParticipant{}
	m.tracks = map[string]*callTrackEntry{}
	m.speakers = map[string]bool{}
	m.mutedMod = map[string]bool{}
	m.opts = callJoinOptions{}
	ckUUID := m.callKitUUID
	m.callKitUUID = ""
	m.callKitOutgoing = false
	m.mu.Unlock()

	if timer != nil {
		timer.Stop()
	}
	if off != nil {
		off()
	}
	if cancel != nil {
		cancel()
	}
	if conn != nil {
		go func(c *livekit.Room) { _ = c.Close() }(conn)
	}
	if ckUUID != "" {
		go func(id string) {
			ctx, c := context.WithTimeout(context.Background(), 5*time.Second)
			defer c()
			_ = callkit.End(ctx, id)
		}(ckUUID)
	}
	closeCallTracks(tracks)
	m.publish()
	if notify && roomID != "" {
		if src, ok := m.app.session.Source.(ChatCallSource); ok {
			go func(room string) {
				ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
				defer cancel()
				_ = src.LeaveChatCall(ctx, room)
			}(roomID)
		}
	}
}

// callCleanup holds resources detached under the lock, to be released after
// it is dropped. Closing a LiveKit room waits for its event goroutine, so it
// is never done while holding the call lock or from the event callback.
type callCleanup struct {
	off         func()
	cancel      context.CancelFunc
	conn        *livekit.Room
	timer       *time.Timer
	tracks      []*callTrackEntry
	callKitUUID string
}

func (c callCleanup) run() {
	if c.timer != nil {
		c.timer.Stop()
	}
	if c.off != nil {
		c.off()
	}
	if c.cancel != nil {
		c.cancel()
	}
	if c.conn != nil {
		conn := c.conn
		go func() { _ = conn.Close() }()
	}
	if c.callKitUUID != "" {
		id := c.callKitUUID
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			_ = callkit.End(ctx, id)
		}()
	}
	for _, entry := range c.tracks {
		entry.close()
	}
}

func (m *callManager) drainTrackEntriesLocked() []*callTrackEntry {
	out := make([]*callTrackEntry, 0, len(m.tracks))
	for _, entry := range m.tracks {
		out = append(out, entry)
	}
	m.tracks = map[string]*callTrackEntry{}
	return out
}

// terminateLocked moves the session into its error state while keeping the
// room metadata so the page stays on the call with the error and Retry.
func (m *callManager) terminateLocked(msg string) callCleanup {
	cleanup := callCleanup{
		off:         m.eventOff,
		cancel:      m.cancel,
		conn:        m.roomConn,
		timer:       m.reconnectTimer,
		tracks:      m.drainTrackEntriesLocked(),
		callKitUUID: m.callKitUUID,
	}
	m.callKitUUID = ""
	m.callKitOutgoing = false
	m.eventOff = nil
	m.cancel = nil
	m.ctx = nil
	m.roomConn = nil
	m.reconnectTimer = nil
	m.phase = callIdle
	m.errorMsg = msg
	m.hasJoined = false
	m.reconnecting = false
	m.reconnectAttempt = 0
	m.screenOn = false
	m.participants = map[string]*livekit.Participant{}
	m.order = nil
	m.speakers = map[string]bool{}
	return cleanup
}

func (m *callManager) eventHandler(gen uint64) func(livekit.Event) {
	return func(ev livekit.Event) {
		m.handleEvent(gen, ev)
	}
}

func (m *callManager) handleEvent(gen uint64, ev livekit.Event) {
	var (
		publish    = true
		needInfo   bool
		attachSIDs []string
		timer      *time.Timer
		cleanup    *callCleanup
	)
	m.mu.Lock()
	if gen != m.gen || m.manual {
		m.mu.Unlock()
		return
	}
	switch ev.Kind {
	case livekit.EventConnected, livekit.EventReconnected:
		m.phase = callConnected
		m.reconnecting = false
		m.reconnectAttempt = 0
		m.errorMsg = ""
		if m.reconnectTimer != nil {
			timer = m.reconnectTimer
			m.reconnectTimer = nil
		}
	case livekit.EventReconnecting:
		if m.phase == callConnected || m.phase == callConnecting {
			m.phase = callReconnecting
			m.reconnecting = true
		}
	case livekit.EventDisconnected:
		if isTerminalCallReason(ev.Reason) {
			msg := locales.ChatCallEnded()
			if isKickedCallReason(ev.Reason) {
				msg = locales.ChatCallRemoved()
			}
			c := m.terminateLocked(msg)
			cleanup = &c
		} else if m.roomConn != nil && (!m.reconnecting || m.reconnectTimer == nil) {
			if m.reconnectAttempt >= m.reconnectMax {
				c := m.terminateLocked(locales.ChatCallConnectionLost())
				cleanup = &c
			} else {
				m.phase = callReconnecting
				m.reconnecting = true
				m.errorMsg = ""
				m.armReconnectLocked(gen)
			}
		}
	case livekit.EventParticipantConnected:
		if ev.Participant != nil {
			p := *ev.Participant
			m.upsertParticipantLocked(p)
			needInfo = !m.hasInfoLocked(p.Identity, p.Name)
		}
	case livekit.EventParticipantDisconnected:
		if ev.Participant != nil {
			removed := m.removeParticipantLocked(ev.Participant.Identity, ev.Participant.SID)
			if len(removed) > 0 {
				// Keep track entries closable after unlock.
				c := callCleanup{tracks: removed}
				cleanup = &c
			}
		}
	case livekit.EventTrackSubscribed:
		if ev.Track != nil {
			tp := *ev.Track
			m.upsertTrackLocked(tp)
			if tp.Kind == webrtc.TrackKindVideo {
				attachSIDs = append(attachSIDs, tp.SID)
			}
		}
	case livekit.EventTrackUnsubscribed:
		if ev.Track != nil {
			if entry, ok := m.tracks[ev.Track.SID]; ok {
				delete(m.tracks, ev.Track.SID)
				c := callCleanup{tracks: []*callTrackEntry{entry}}
				cleanup = &c
			}
		}
	case livekit.EventTrackMuted:
		if ev.Track != nil {
			m.setTrackMutedLocked(ev.Track.SID, true)
		}
	case livekit.EventTrackUnmuted:
		if ev.Track != nil {
			m.setTrackMutedLocked(ev.Track.SID, false)
		}
	case livekit.EventActiveSpeakersChanged:
		m.speakers = map[string]bool{}
		for _, id := range ev.ActiveSpeakers {
			if n := strings.TrimSpace(id); n != "" {
				m.speakers[n] = true
			}
		}
	default:
		publish = false
	}
	conn := m.roomConn
	m.mu.Unlock()

	if timer != nil {
		timer.Stop()
	}
	if cleanup != nil {
		cleanup.run()
	}
	if len(attachSIDs) > 0 && conn != nil {
		go m.attachVideoTracks(gen, conn, attachSIDs)
	}
	if needInfo {
		go m.refreshCallParticipants(gen)
	}
	if publish {
		m.publish()
	}
}

func (m *callManager) setTrackMutedLocked(sid string, muted bool) {
	if entry := m.tracks[sid]; entry != nil {
		entry.pub.Muted = muted
	}
}

func (m *callManager) armReconnectLocked(gen uint64) {
	attempt := m.reconnectAttempt + 1
	m.reconnectAttempt = attempt
	delay := m.reconnectDelayLocked(attempt)
	timer := time.AfterFunc(delay, func() {
		m.reconnectAttemptNow(gen, attempt)
	})
	m.reconnectTimer = timer
}

func (m *callManager) reconnectDelayLocked(attempt int) time.Duration {
	base := m.reconnectBase
	if base <= 0 {
		return 0
	}
	if attempt < 1 {
		attempt = 1
	}
	shift := attempt - 1
	if shift > 10 {
		shift = 10
	}
	d := base << shift
	if maxDelay := 30 * time.Second; d > maxDelay {
		d = maxDelay
	}
	return d
}

func (m *callManager) reconnectAttemptNow(gen uint64, attempt int) {
	m.mu.Lock()
	if gen != m.gen || m.manual || !m.reconnecting || attempt != m.reconnectAttempt {
		m.mu.Unlock()
		return
	}
	m.reconnectTimer = nil
	oldOff := m.eventOff
	m.eventOff = nil
	oldConn := m.roomConn
	m.roomConn = nil
	oldTracks := m.drainTrackEntriesLocked()
	endpoint, token := m.endpoint, m.token
	roomID := m.roomID
	baseCtx := m.ctx
	m.mu.Unlock()

	if oldOff != nil {
		oldOff()
	}
	for _, entry := range oldTracks {
		entry.close()
	}
	if oldConn != nil {
		_ = oldConn.Close()
	}
	if baseCtx == nil {
		baseCtx = context.Background()
	}
	m.publish()

	if endpoint == "" || token == "" {
		src, ok := m.app.session.Source.(ChatCallSource)
		if !ok || roomID == "" {
			m.reconnectFailed(gen)
			return
		}
		ctx, cancel := context.WithTimeout(baseCtx, 20*time.Second)
		join, err := src.JoinChatCall(ctx, roomID)
		cancel()
		if err != nil {
			m.reconnectFailed(gen)
			return
		}
		endpoint = strings.TrimSpace(join.Endpoint)
		token = strings.TrimSpace(join.Token)
		m.mu.Lock()
		if gen == m.gen {
			m.endpoint, m.token = endpoint, token
			if join.IsAdmin {
				m.isAdmin = true
			}
			m.mergeInfosLocked(join.Participants)
		}
		m.mu.Unlock()
		if endpoint == "" || token == "" {
			m.reconnectFailed(gen)
			return
		}
	}
	if err := m.openRoom(gen, endpoint, token, true); err != nil {
		if errors.Is(err, errCallStale) {
			return
		}
		m.reconnectFailed(gen)
	}
}

func (m *callManager) reconnectFailed(gen uint64) {
	m.mu.Lock()
	if gen != m.gen || m.manual || !m.reconnecting {
		m.mu.Unlock()
		return
	}
	if m.reconnectAttempt >= m.reconnectMax {
		c := m.terminateLocked(locales.ChatCallConnectionLost())
		m.mu.Unlock()
		c.run()
		m.publish()
		return
	}
	m.armReconnectLocked(gen)
	m.mu.Unlock()
	m.publish()
}

func isTerminalCallReason(reason string) bool {
	normalized := strings.ToLower(strings.TrimSpace(reason))
	for _, marker := range []string{
		"kick", "kicked", "removed", "participantremoved", "roomdeleted",
		"room_deleted", "duplicate", "statemismatch", "state_mismatch",
	} {
		if strings.Contains(normalized, marker) {
			return true
		}
	}
	return false
}

func isKickedCallReason(reason string) bool {
	normalized := strings.ToLower(strings.TrimSpace(reason))
	return strings.Contains(normalized, "kick") || strings.Contains(normalized, "removed")
}

func (m *callManager) clockLoop(gen uint64, ctx context.Context) {
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			m.mu.Lock()
			if gen != m.gen {
				m.mu.Unlock()
				return
			}
			active := m.hasJoined && m.phase == callConnected
			m.mu.Unlock()
			if active {
				m.publish()
			}
		}
	}
}

func callOpContext(base context.Context) (context.Context, context.CancelFunc) {
	if base == nil {
		base = context.Background()
	}
	return context.WithTimeout(base, 20*time.Second)
}

func (m *callManager) ToggleMicrophone() {
	m.mu.Lock()
	if m.phase != callConnected || m.roomConn == nil {
		m.mu.Unlock()
		return
	}
	target := !m.micOn
	m.mu.Unlock()
	m.setMicrophone(target, true)
}

func (m *callManager) bindCallKit(uuid string, outgoing bool) {
	uuid = callkit.NormalizeUUID(uuid)
	if uuid == "" {
		return
	}
	m.mu.Lock()
	m.callKitUUID = uuid
	m.callKitOutgoing = outgoing
	m.mu.Unlock()
}

func (m *callManager) startOutgoingCallKit(gen uint64, roomID, roomTitle string, room *network.ChatRoom, hasVideo bool) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	handle := roomID
	if room != nil {
		if slug := strings.TrimSpace(room.Slug); slug != "" && !room.IsDirect() {
			handle = slug
			if room.Realm != nil {
				if scope := strings.TrimSpace(room.Realm.Slug); scope != "" {
					handle = scope + "/" + slug
				}
			}
		}
	}
	call, err := callkit.StartOutgoing(ctx, callkit.Call{
		RoomID:     roomID,
		CallerName: roomTitle,
		Handle:     handle,
		HasVideo:   hasVideo,
	})
	if err != nil || call.UUID == "" {
		return
	}
	m.mu.Lock()
	if gen != m.gen || m.manual || m.phase == callIdle {
		m.mu.Unlock()
		endCtx, endCancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer endCancel()
		_ = callkit.End(endCtx, call.UUID)
		return
	}
	m.callKitUUID = call.UUID
	m.callKitOutgoing = true
	connected := m.phase == callConnected
	m.mu.Unlock()
	if connected {
		connCtx, connCancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer connCancel()
		_ = callkit.ReportOutgoingConnected(connCtx, call.UUID)
	}
}

func (m *callManager) endFromCallKit(callUUID, roomID string) {
	callUUID = callkit.NormalizeUUID(callUUID)
	roomID = strings.TrimSpace(roomID)
	m.mu.Lock()
	match := (callUUID != "" && m.callKitUUID == callUUID) ||
		(callUUID == "" && roomID != "" && m.roomID == roomID) ||
		(roomID != "" && m.roomID == roomID && m.callKitUUID == "")
	if !match {
		m.mu.Unlock()
		return
	}
	// Clear the CallKit UUID before Leave so we don't call callkit.End back.
	m.callKitUUID = ""
	m.callKitOutgoing = false
	m.mu.Unlock()
	m.Leave(false)
}

func (m *callManager) setMicrophoneFromCallKit(callUUID string, enabled bool) {
	callUUID = callkit.NormalizeUUID(callUUID)
	m.mu.Lock()
	if m.phase != callConnected || m.roomConn == nil {
		m.mu.Unlock()
		return
	}
	if callUUID != "" && m.callKitUUID != "" && m.callKitUUID != callUUID {
		m.mu.Unlock()
		return
	}
	if m.micOn == enabled {
		m.mu.Unlock()
		return
	}
	m.mu.Unlock()
	m.setMicrophone(enabled, false)
}

func (m *callManager) setMicrophone(target, notifyCallKit bool) {
	m.mu.Lock()
	if m.phase != callConnected || m.roomConn == nil {
		m.mu.Unlock()
		return
	}
	m.micOn = target
	gen := m.gen
	conn := m.roomConn
	base := m.ctx
	ckUUID := m.callKitUUID
	m.mu.Unlock()
	m.publish()
	if notifyCallKit && ckUUID != "" {
		go func(id string, muted bool) {
			ctx, c := context.WithTimeout(context.Background(), 5*time.Second)
			defer c()
			_ = callkit.SetMuted(ctx, id, muted)
		}(ckUUID, !target)
	}
	go func() {
		ctx, cancel := callOpContext(base)
		defer cancel()
		if err := conn.SetMicrophoneEnabled(ctx, target); err != nil {
			m.mu.Lock()
			if m.gen == gen && m.roomConn == conn {
				m.micOn = !target
			}
			m.mu.Unlock()
			m.publish()
			m.snackbar(err.Error())
		}
	}()
}

func (m *callManager) ToggleCamera() {
	m.mu.Lock()
	if m.phase != callConnected || m.roomConn == nil {
		m.mu.Unlock()
		return
	}
	target := !m.cameraOn
	m.cameraOn = target
	gen := m.gen
	conn := m.roomConn
	base := m.ctx
	m.mu.Unlock()
	m.publish()
	go func() {
		ctx, cancel := callOpContext(base)
		defer cancel()
		if err := conn.SetCameraEnabled(ctx, target); err != nil {
			m.mu.Lock()
			if m.gen == gen && m.roomConn == conn {
				m.cameraOn = !target
			}
			m.mu.Unlock()
			m.publish()
			m.snackbar(err.Error())
		}
	}()
}

func (m *callManager) ToggleScreenShare() {
	m.mu.Lock()
	if m.phase != callConnected || m.roomConn == nil {
		m.mu.Unlock()
		return
	}
	target := !m.screenOn
	m.mu.Unlock()
	if target {
		m.StartScreenShare(webrtc.ScreenShareConfig{})
		return
	}
	m.StopScreenShare()
}

// StartScreenShare publishes a screen capture stream configured by cfg.
func (m *callManager) StartScreenShare(cfg webrtc.ScreenShareConfig) {
	m.mu.Lock()
	if m.phase != callConnected || m.roomConn == nil {
		m.mu.Unlock()
		return
	}
	m.screenOn = true
	gen := m.gen
	conn := m.roomConn
	base := m.ctx
	m.mu.Unlock()
	m.publish()
	go func() {
		ctx, cancel := callOpContext(base)
		defer cancel()
		if err := conn.SetScreenShareEnabled(ctx, true, cfg); err != nil {
			m.mu.Lock()
			if m.gen == gen && m.roomConn == conn {
				m.screenOn = false
			}
			m.mu.Unlock()
			m.publish()
			m.snackbar(err.Error())
		}
	}()
}

// StopScreenShare stops the active screen share publication.
func (m *callManager) StopScreenShare() {
	m.mu.Lock()
	if m.phase != callConnected || m.roomConn == nil {
		m.mu.Unlock()
		return
	}
	m.screenOn = false
	gen := m.gen
	conn := m.roomConn
	base := m.ctx
	m.mu.Unlock()
	m.publish()
	go func() {
		ctx, cancel := callOpContext(base)
		defer cancel()
		if err := conn.SetScreenShareEnabled(ctx, false); err != nil {
			m.mu.Lock()
			if m.gen == gen && m.roomConn == conn {
				m.screenOn = true
			}
			m.mu.Unlock()
			m.publish()
			m.snackbar(err.Error())
		}
	}()
}

// ParticipantVolume returns the local playback volume multiplier (0..2,
// default 1.0) for a remote participant identity.
func (m *callManager) ParticipantVolume(identity string) float64 {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.volumes == nil {
		return 1.0
	}
	if v, ok := m.volumes[identity]; ok {
		return v
	}
	return 1.0
}

// SetParticipantVolume updates the local playback volume multiplier (0..2) for
// a remote participant identity.
func (m *callManager) SetParticipantVolume(identity string, vol float64) {
	if vol < 0 {
		vol = 0
	}
	if vol > 2 {
		vol = 2
	}
	m.mu.Lock()
	if m.volumes == nil {
		m.volumes = map[string]float64{}
	}
	m.volumes[identity] = vol
	m.mu.Unlock()
	m.publish()
}

func (m *callManager) ToggleViewMode() {
	m.mu.Lock()
	if m.viewMode == callViewGrid {
		m.viewMode = callViewStage
	} else {
		m.viewMode = callViewGrid
	}
	m.mu.Unlock()
	m.publish()
}

// SetParticipantMuted mutes or unmutes another participant through the room
// call API, updating the participant's badge on success.
func (m *callManager) SetParticipantMuted(accountID string, muted bool, name string) {
	accountID = strings.TrimSpace(accountID)
	if accountID == "" {
		return
	}
	src, ok := m.app.session.Source.(ChatCallSource)
	if !ok {
		m.snackbar(locales.ChatCallUnavailable())
		return
	}
	m.mu.Lock()
	roomID := m.roomID
	gen := m.gen
	active := m.hasJoined
	m.mu.Unlock()
	if roomID == "" || !active {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		var err error
		if muted {
			err = src.MuteChatCallParticipant(ctx, roomID, accountID)
		} else {
			err = src.UnmuteChatCallParticipant(ctx, roomID, accountID)
		}
		if err != nil {
			m.snackbar(err.Error())
			return
		}
		m.mu.Lock()
		if gen == m.gen && m.roomID == roomID {
			if m.mutedMod == nil {
				m.mutedMod = map[string]bool{}
			}
			m.mutedMod[accountID] = muted
		}
		m.mu.Unlock()
		m.publish()
		if muted {
			m.snackbar(locales.ChatCallMutedToast(name))
		} else {
			m.snackbar(locales.ChatCallUnmutedToast(name))
		}
	}()
}

// KickParticipant removes another participant from the room call.
func (m *callManager) KickParticipant(accountID, name string) {
	accountID = strings.TrimSpace(accountID)
	if accountID == "" {
		return
	}
	src, ok := m.app.session.Source.(ChatCallSource)
	if !ok {
		m.snackbar(locales.ChatCallUnavailable())
		return
	}
	m.mu.Lock()
	roomID := m.roomID
	gen := m.gen
	active := m.hasJoined
	m.mu.Unlock()
	if roomID == "" || !active {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		if err := src.KickFromChatCall(ctx, roomID, accountID, nil); err != nil {
			m.snackbar(err.Error())
			return
		}
		var closed []*callTrackEntry
		m.mu.Lock()
		if gen == m.gen && m.roomID == roomID {
			for _, identity := range append([]string(nil), m.order...) {
				p := m.participants[identity]
				if p == nil {
					continue
				}
				ps := m.participantSnapshotLocked(p)
				if ps.AccountID == accountID ||
					chatCallNormalizeIdentity(p.Identity) == chatCallNormalizeIdentity(accountID) {
					closed = append(closed, m.removeParticipantLocked(identity, p.SID)...)
				}
			}
			delete(m.mutedMod, accountID)
		}
		m.mu.Unlock()
		for _, entry := range closed {
			entry.close()
		}
		m.publish()
		m.snackbar(locales.ChatCallKickedToast(name))
	}()
}

// activeForRoom reports whether roomID currently has a live (connecting,
// connected or reconnecting) session in this app.
func (m *callManager) activeForRoom(roomID string) bool {
	roomID = strings.TrimSpace(roomID)
	m.mu.Lock()
	defer m.mu.Unlock()
	return roomID != "" && m.roomID == roomID && m.hasJoined &&
		m.phase != callIdle && m.errorMsg == ""
}

func (m *callManager) myAccountIDLocked() string {
	if m.app != nil && m.app.session.Me != nil {
		if me := m.app.session.Me.Peek(); me != nil {
			return strings.TrimSpace(me.ID)
		}
	}
	return ""
}
