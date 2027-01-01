package app

import (
	"io"
	"regexp"
	"strings"
	"sync"
	"time"

	"solian/internal/network"
	"solian/locales"

	"src.solsynth.dev/islandui/iuf/plugins/livekit"
	"src.solsynth.dev/islandui/iuf/plugins/webrtc"
)

// callPhase is the lifecycle of the active call session.
type callPhase uint8

const (
	callIdle callPhase = iota
	callConnecting
	callConnected
	callReconnecting
)

const (
	callViewGrid = iota
	callViewStage
)

// callJoinOptions are the choices made when joining a call.
type callJoinOptions struct {
	start  bool
	mic    bool
	camera bool
}

// callJoinDefaults is the default join: microphone on, camera off, joining an
// existing session.
var callJoinDefaults = callJoinOptions{mic: true}

// callParticipantSnapshot is one participant as the call UI draws them.
type callParticipantSnapshot struct {
	SID            string
	Identity       string
	Name           string
	Handle         string
	AccountID      string
	PictureURL     string
	IsLocal        bool
	IsHost         bool
	Speaking       bool
	Muted          bool
	CameraOn       bool
	ScreenSharing  bool
	VideoTrackSID  string
	ScreenTrackSID string
	IsTool         bool
	ToolSlug       string
}

// callTrackSnapshot is one published remote track; video tracks carry the
// VideoSink that renders their frames.
type callTrackSnapshot struct {
	SID      string
	Identity string
	Kind     webrtc.TrackKind
	Source   webrtc.TrackSource
	Muted    bool
	Sink     *webrtc.VideoSink
}

// callSnapshot is the whole call state the UI draws: immutable once
// published, rebuilt on the UI thread after every change.
type callSnapshot struct {
	RoomID       string
	RoomTitle    string
	Room         *network.ChatRoom
	Call         *network.ChatCall
	Phase        callPhase
	Error        string
	Reconnect    int
	ReconnectMax int
	MicOn        bool
	CameraOn     bool
	ScreenOn     bool
	JoinedAt     time.Time
	HasJoined    bool
	ViewMode     int
	IsAdmin      bool
	Participants []callParticipantSnapshot
	Tracks       map[string]callTrackSnapshot
}

// Active reports whether this snapshot belongs to a live call that should
// stay visible (and minimized into the call dock) on other pages.
func (s *callSnapshot) Active() bool {
	return s != nil && s.RoomID != "" && s.HasJoined && s.Phase != callIdle && s.Error == ""
}

// Starting reports whether the call page should show the call surface while
// connecting or recovering.
func (s *callSnapshot) Starting() bool {
	return s != nil && s.RoomID != "" && (s.HasJoined || s.Phase != callIdle || s.Error != "")
}

// callTrackEntry owns one remote video track's sink and subscription.
type callTrackEntry struct {
	pub       livekit.TrackPublication
	sink      *webrtc.VideoSink
	closer    io.Closer
	closeOnce sync.Once
}

func (e *callTrackEntry) close() {
	if e == nil {
		return
	}
	e.closeOnce.Do(func() {
		if e.closer != nil {
			_ = e.closer.Close()
		}
		if e.sink != nil {
			_ = e.sink.Close()
		}
	})
}

func closeCallTracks(entries map[string]*callTrackEntry) {
	for _, e := range entries {
		e.close()
	}
}

var toolCallParticipantPattern = regexp.MustCompile(`^(.+)_tool_([A-Za-z0-9_-]+)$`)

// parseToolCallParticipant mirrors Solian's parseToolCallParticipant: a tool
// participant shows as "username_tool_<slug>" in its LiveKit identity.
func parseToolCallParticipant(identity string) (username, slug string, ok bool) {
	m := toolCallParticipantPattern.FindStringSubmatch(strings.TrimSpace(identity))
	if m == nil {
		return "", "", false
	}
	return m[1], m[2], true
}

func chatCallNormalizeIdentity(value string) string {
	return strings.ToLower(strings.TrimSpace(value))
}

// mergeChatCallParticipants joins two participant snapshots, preferring the
// later one's non-empty fields while keeping the stable order of first.
func mergeChatCallParticipants(a, b []network.ChatCallParticipant) []network.ChatCallParticipant {
	out := make([]network.ChatCallParticipant, 0, len(a)+len(b))
	out = append(out, a...)
	for i := range b {
		next := b[i]
		key := chatCallParticipantKey(next)
		found := false
		for j := range out {
			if chatCallParticipantKey(out[j]) != key || key == "" {
				continue
			}
			if next.Profile != nil {
				out[j].Profile = next.Profile
			}
			if (out[j].AccountID == nil || *out[j].AccountID == "") && next.AccountID != nil {
				out[j].AccountID = next.AccountID
			}
			if strings.TrimSpace(next.Name) != "" {
				out[j].Name = next.Name
			}
			if strings.TrimSpace(next.Identity) != "" {
				out[j].Identity = next.Identity
			}
			found = true
			break
		}
		if !found {
			out = append(out, next)
		}
	}
	return out
}

// formatCallDuration renders elapsed call time as HH:MM:SS, as Solian's
// formatDuration does.
func formatCallDuration(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	total := int64(d / time.Second)
	h := total / 3600
	m := (total / 60) % 60
	s := total % 60
	pad := func(v int64) string {
		if v < 10 {
			return "0" + string(rune('0'+v))
		}
		return string(rune('0'+v/10)) + string(rune('0'+v%10))
	}
	return pad(h) + ":" + pad(m) + ":" + pad(s)
}

// callSnapshotParticipants converts a call snapshot's participants into the
// server participant shape the invite helpers consume.
func callSnapshotParticipants(snap *callSnapshot) []network.ChatCallParticipant {
	if snap == nil {
		return nil
	}
	out := make([]network.ChatCallParticipant, 0, len(snap.Participants))
	for _, p := range snap.Participants {
		cp := network.ChatCallParticipant{Identity: p.Identity, Name: p.Name}
		if p.AccountID != "" {
			acct := p.AccountID
			cp.AccountID = &acct
		}
		out = append(out, cp)
	}
	return out
}

func callParticipantStatusLabel(snap *callSnapshot) string {
	if snap == nil {
		return ""
	}
	switch snap.Phase {
	case callConnecting:
		return locales.ChatCallConnecting()
	case callReconnecting:
		if snap.Reconnect > 0 {
			return locales.ChatCallReconnectingAttempt(snap.Reconnect, snap.ReconnectMax)
		}
		return locales.ChatCallReconnecting()
	case callConnected:
		return locales.ChatCallConnected()
	default:
		return locales.ChatCallDisconnected()
	}
}
