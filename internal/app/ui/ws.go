package ui

import (
	"context"
	"encoding/json"
	"errors"
	"sync/atomic"
	"time"

	"solian/internal/network"
	"solian/locales"

	"src.solsynth.dev/islandui/iuf/blueprints/iui"
	"src.solsynth.dev/islandui/iuf/icons"
	s "src.solsynth.dev/islandui/iuf/style"
	"src.solsynth.dev/islandui/iuf/ui"
)

// realtimeStore owns the app-wide WebSocket connection, its listeners, the
// unread badges and the seen-ID sets that dedupe at-least-once delivery.
type realtimeStore struct {
	app *App

	ws        *network.WSClient
	enabled   *ui.Signal[bool]
	state     *ui.Signal[network.WSState]
	ctx       *ui.Context
	gen       uint64
	nextID    uint64
	listeners map[uint64]func(network.WSPacket)
	stateSubs map[uint64]func(network.WSState, bool)

	notifSeen   *boundedIDSet
	chatSeen    *boundedIDSet
	notifUnread *ui.Signal[int]
	chatUnread  *ui.Signal[int]
}

func newRealtimeStore(app *App) *realtimeStore {
	return &realtimeStore{
		app:         app,
		enabled:     ui.NewSignal(false),
		state:       ui.NewSignal(network.WSStateDisconnected),
		listeners:   map[uint64]func(network.WSPacket){},
		stateSubs:   map[uint64]func(network.WSState, bool){},
		notifSeen:   newBoundedIDSet(512),
		chatSeen:    newBoundedIDSet(512),
		notifUnread: ui.NewSignal(0),
		chatUnread:  ui.NewSignal(0),
	}
}

// resetSeen drops the at-least-once dedupe sets, as on sign-out.
func (r *realtimeStore) resetSeen() {
	r.notifSeen = newBoundedIDSet(512)
	r.chatSeen = newBoundedIDSet(512)
}

func (r *realtimeStore) start(c *ui.Context) {
	sess := r.app.session
	if c == nil || isStubSource(sess.Source) || sess.CurrentToken() == "" {
		return
	}
	if r.ws != nil {
		return
	}
	r.ctx = c
	r.gen++
	gen := r.gen
	// Posted: the app view starts the socket while it is made, where
	// signals may only be read.
	c.Post(func() {
		if r.gen == gen {
			r.enabled.Set(true)
			if r.ws != nil {
				r.state.Set(r.ws.State())
			}
		}
	})
	var sawConnected atomic.Bool

	r.ws = network.NewWSClient(network.WSOptions{
		Server: sess.Server,
		Token:  sess.CurrentToken(),
		TokenProvider: func() string {
			return sess.CurrentToken()
		},
		RefreshToken: func(ctx context.Context, failedToken string) (string, error) {
			if cl, ok := sess.QuerySource().(*network.Client); ok {
				return cl.RefreshTokenIfNeeded(ctx, failedToken)
			}
			return "", errors.New("network: refresh unavailable")
		},
		OnState: func(state network.WSState) {
			isReconnect := state == network.WSStateConnected && sawConnected.Swap(true)
			c.Post(func() {
				if r.gen != gen {
					return
				}
				r.state.Set(state)
				if state == network.WSStateConnected && isReconnect {
					r.refreshUnreadCounts(c)
				}
				for _, fn := range r.stateSubs {
					if fn != nil {
						fn(state, isReconnect)
					}
				}
			})
		},
		OnPacket: func(pkt network.WSPacket) {
			c.Post(func() {
				if r.gen != gen {
					return
				}
				r.handlePacket(c, pkt)
			})
		},
	})
	r.ws.Start()
}

func (r *realtimeStore) stop() {
	r.gen++
	if r.ws != nil {
		r.ws.Close()
		r.ws = nil
	}
	r.state.Set(network.WSStateDisconnected)
	if r.app.session.CurrentToken() == "" {
		r.enabled.Set(false)
	}
}

// statusPill renders the app-wide floating WebSocket connection status
// indicator (matching Solian's AppScaffold pill) above Explore and all subpages.
func (r *realtimeStore) statusPill(c *ui.Context) {
	visible := func() bool {
		if !r.enabled.Get() {
			return false
		}
		return r.state.Get() != network.WSStateConnected
	}
	ui.Show(visible, func() {
		host := ui.Box().Style(s.Of(
			s.Position(s.Absolute), s.Top(8), s.Left(0), s.Right(0), s.ZIndex(65),
			s.Align(s.Center),
			floatMotion,
			s.Enter(s.Opacity(0), s.Y(-20), s.Scale(0.75)),
			s.Exit(s.Opacity(0), s.Y(-20), s.Scale(0.75)),
		)).PassThrough(true)
		host.Children(func() {
			ui.Dynamic(func() {
				wsSt := r.state.Get()
				var (
					bg    s.Color
					fg    s.Color
					label string
					icon  iui.Icon
				)
				switch wsSt {
				case network.WSStateConnecting:
					bg = s.Hex("#009688")
					fg = s.Hex("#ffffff")
					label = locales.ChatCallConnecting()
					icon = iui.GlyphIcon(icons.MaterialRefresh)
				case network.WSStateReconnecting:
					bg = s.Hex("#009688")
					fg = s.Hex("#ffffff")
					label = locales.WsReconnecting()
					icon = iui.GlyphIcon(icons.MaterialRefresh)
				case network.WSStateUnauthorized:
					bg = iui.Error
					fg = iui.ErrorContent
					label = locales.WsUnauthorized()
					icon = iui.GlyphIcon(icons.MaterialWarning)
				default:
					bg = iui.Error
					fg = iui.ErrorContent
					label = locales.WsDisconnected()
					icon = iui.GlyphIcon(icons.MaterialWarning)
				}

				pill := ui.ButtonBase().Label(label).Style(s.Of(
					s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.Center),
					s.Padding(7, 16), s.Gap(8), s.Radius(iui.RadiusCapsule),
					s.Background(bg), s.TextColor(fg),
					s.Font(iui.FontSans), s.FontSize(13), s.FontWeight(s.Semibold),
					s.Shadow(s.BoxShadow{Y: 6, Blur: 18, Spread: -4, Color: s.RGBA(0, 0, 0, 0.45)}),
				))
				pill.OnClick(func() {
					r.restart(c)
				})
				pill.Children(func() {
					icon.Element(16).Style(s.Of(s.Width(16), s.Height(16), s.TextColor(fg)))
					ui.Text(label)
				})
			})
		})
	})
}

func (r *realtimeStore) restart(c *ui.Context) {
	r.stop()
	if c != nil {
		r.start(c)
	}
}

func (r *realtimeStore) addListener(fn func(network.WSPacket)) func() {
	if fn == nil {
		return func() {}
	}
	r.nextID++
	id := r.nextID
	r.listeners[id] = fn
	return func() {
		delete(r.listeners, id)
	}
}

func (r *realtimeStore) addStateListener(fn func(state network.WSState, isReconnect bool)) func() {
	if fn == nil {
		return func() {}
	}
	r.nextID++
	id := r.nextID
	r.stateSubs[id] = fn
	return func() {
		delete(r.stateSubs, id)
	}
}

func (r *realtimeStore) refreshUnreadCounts(c *ui.Context) {
	sess := r.app.session
	if c == nil || sess.Source == nil || sess.CurrentToken() == "" {
		return
	}
	if ns, ok := sess.Source.(NotificationUnreadCountSource); ok {
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			defer cancel()
			n, err := ns.GetNotificationUnreadCount(ctx)
			if err != nil {
				return
			}
			if n < 0 {
				n = 0
			}
			c.Post(func() {
				if r.app.session.CurrentToken() != "" {
					r.notifUnread.Set(n)
				}
			})
		}()
	}
	r.refreshChatUnread(c)
}

func (r *realtimeStore) refreshChatUnread(c *ui.Context) {
	sess := r.app.session
	if c == nil || sess.Source == nil || sess.CurrentToken() == "" {
		return
	}
	if cs, ok := sess.Source.(ChatUnreadCountSource); ok {
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			defer cancel()
			n, err := cs.GetChatUnreadCount(ctx)
			if err != nil {
				return
			}
			if n < 0 {
				n = 0
			}
			c.Post(func() {
				if r.app.session.CurrentToken() != "" {
					r.chatUnread.Set(n)
				}
			})
		}()
	} else if css, ok := sess.Source.(ChatSummarySource); ok {
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			defer cancel()
			sums, err := css.GetChatSummary(ctx)
			if err != nil {
				return
			}
			total := 0
			for _, sm := range sums {
				total += sm.UnreadCount
			}
			if total < 0 {
				total = 0
			}
			c.Post(func() {
				if r.app.session.CurrentToken() != "" {
					r.chatUnread.Set(total)
				}
			})
		}()
	}
}

func (r *realtimeStore) handlePacket(c *ui.Context, pkt network.WSPacket) {
	// Dispatch to active page listeners (e.g. chatStore when Chat is open).
	for _, fn := range r.listeners {
		if fn != nil {
			fn(pkt)
		}
	}

	switch pkt.Type {
	case "call.invited":
		if invite, ok := parseIncomingCallInvite(pkt.Data); ok {
			r.app.presentIncomingCallInvite(c, invite)
		}

	case "notifications.new":
		var payload struct {
			ID    string `json:"id"`
			Topic string `json:"topic"`
		}
		if err := json.Unmarshal(pkt.Data, &payload); err != nil {
			return
		}
		// Match Solian's NotificationUnreadCountNotifier: dedupe and skip chat message notifications.
		if payload.ID != "" && !r.notifSeen.add(payload.ID) {
			return
		}
		if payload.Topic == "messages.new" {
			return
		}
		r.notifUnread.Set(r.notifUnread.Peek() + 1)
		// Float the notice in the top lane, as Solian's NotificationState
		// shows pushed notifications in-app or in the system overlay window.
		if c != nil {
			if notice, ok := parsePushedNotification(pkt.Data, c.Now()); ok {
				r.app.pushNotice(c, notice)
			}
		}

	case "messages.new", "messages.update":
		// When Chat is open, chatStore handles room/notify-aware unread updates.
		if len(r.listeners) > 0 {
			return
		}
		var msg network.ChatMessage
		if err := json.Unmarshal(pkt.Data, &msg); err != nil {
			return
		}
		if !chatAffectsUnreadState(msg) {
			return
		}
		if !r.chatSeen.add(chatArrivalMessageID(msg)) {
			return
		}
		if me := r.app.session.Me.Peek(); me != nil && me.ID != "" && msg.SenderAccountID() == me.ID {
			return
		}
		r.chatUnread.Set(r.chatUnread.Peek() + 1)

	case "messages.read":
		if len(r.listeners) > 0 {
			return
		}
		var payload struct {
			AccountID string `json:"account_id"`
		}
		if err := json.Unmarshal(pkt.Data, &payload); err != nil {
			return
		}
		if me := r.app.session.Me.Peek(); me != nil && me.ID != "" && payload.AccountID == me.ID {
			r.refreshChatUnread(c)
		}
	}
}
