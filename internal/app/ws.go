package app

import (
	"context"
	"encoding/json"
	"strings"
	"sync/atomic"
	"time"

	"solian/internal/network"
	"solian/locales"

	"src.solsynth.dev/islandui/iuf/blueprints/iui"
	s "src.solsynth.dev/islandui/iuf/style"
	"src.solsynth.dev/islandui/iuf/ui"
)

func (a *App) startWebSocket(c *ui.Context) {
	if c == nil || isStubSource(a.source) || strings.TrimSpace(a.token) == "" {
		return
	}
	if a.ws != nil {
		return
	}
	a.wsCtx = c
	a.wsGen++
	gen := a.wsGen
	if enabled := a.wsEnabled; enabled != nil {
		// Posted: the app view starts the socket while it is made, where
		// signals may only be read.
		c.Post(func() {
			if a.wsGen == gen {
				enabled.Set(true)
			}
		})
	}
	var sawConnected atomic.Bool

	a.ws = network.NewWSClient(network.WSOptions{
		Server: a.server,
		Token:  a.token,
		OnState: func(state network.WSState) {
			isReconnect := state == network.WSStateConnected && sawConnected.Swap(true)
			c.Post(func() {
				if a.wsGen != gen {
					return
				}
				a.wsState.Set(state)
				if state == network.WSStateConnected && isReconnect {
					a.refreshUnreadCounts(c)
				}
				for _, fn := range a.wsStateSubs {
					if fn != nil {
						fn(state, isReconnect)
					}
				}
			})
		},
		OnPacket: func(pkt network.WSPacket) {
			c.Post(func() {
				if a.wsGen != gen {
					return
				}
				a.handleAppWSPacket(c, pkt)
			})
		},
	})
	a.ws.Start()
}

func (a *App) stopWebSocket() {
	a.wsGen++
	if a.ws != nil {
		a.ws.Close()
		a.ws = nil
	}
	if a.wsState != nil {
		a.wsState.Set(network.WSStateDisconnected)
	}
	if a.wsEnabled != nil && strings.TrimSpace(a.token) == "" {
		a.wsEnabled.Set(false)
	}
}

// wsStatusPill renders the app-wide floating WebSocket connection status
// indicator (matching Solian's AppScaffold pill) above Explore and all subpages.
func (a *App) wsStatusPill(c *ui.Context) {
	visible := func() bool {
		if a.wsEnabled == nil || !a.wsEnabled.Get() {
			return false
		}
		return a.wsState.Get() != network.WSStateConnected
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
				wsSt := a.wsState.Get()
				var (
					bg          s.Color
					fg          s.Color
					label       string
					icon        iui.Icon
					interactive bool
				)
				switch wsSt {
				case network.WSStateConnecting, network.WSStateReconnecting:
					bg = s.Hex("#009688")
					fg = s.Hex("#ffffff")
					label = locales.WsReconnecting()
					icon = iui.RefreshIcon
				case network.WSStateUnauthorized:
					bg = iui.Error
					fg = iui.ErrorContent
					label = locales.WsUnauthorized()
					icon = iui.WarningIcon
					interactive = true
				default:
					bg = iui.Error
					fg = iui.ErrorContent
					label = locales.WsDisconnected()
					icon = iui.WarningIcon
					interactive = true
				}

				pill := ui.ButtonBase().Label(label).Style(s.Of(
					s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.Center),
					s.Padding(7, 16), s.Gap(8), s.Radius(iui.RadiusCapsule),
					s.Background(bg), s.TextColor(fg),
					s.Font(iui.FontSans), s.FontSize(13), s.FontWeight(s.Semibold),
					s.Shadow(s.BoxShadow{Y: 6, Blur: 18, Spread: -4, Color: s.RGBA(0, 0, 0, 0.45)}),
				))
				if interactive {
					pill.OnClick(func() {
						a.restartWebSocket(c)
					})
				}
				pill.Children(func() {
					icon.Element(16).Style(s.Of(s.Width(16), s.Height(16), s.TextColor(fg)))
					ui.Text(label)
				})
			})
		})
	})
}

func (a *App) restartWebSocket(c *ui.Context) {
	a.stopWebSocket()
	if c != nil {
		a.startWebSocket(c)
	}
}

func (a *App) addWSListener(fn func(network.WSPacket)) func() {
	if fn == nil {
		return func() {}
	}
	a.wsNextID++
	id := a.wsNextID
	if a.wsListeners == nil {
		a.wsListeners = map[uint64]func(network.WSPacket){}
	}
	a.wsListeners[id] = fn
	return func() {
		delete(a.wsListeners, id)
	}
}

func (a *App) addWSStateListener(fn func(state network.WSState, isReconnect bool)) func() {
	if fn == nil {
		return func() {}
	}
	a.wsNextID++
	id := a.wsNextID
	if a.wsStateSubs == nil {
		a.wsStateSubs = map[uint64]func(network.WSState, bool){}
	}
	a.wsStateSubs[id] = fn
	return func() {
		delete(a.wsStateSubs, id)
	}
}

func (a *App) refreshChatUnreadCount(c *ui.Context) {
	if c == nil || a.source == nil || strings.TrimSpace(a.token) == "" {
		return
	}
	if cs, ok := a.source.(ChatUnreadCountSource); ok {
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
				if strings.TrimSpace(a.token) != "" {
					a.chatUnread.Set(n)
				}
			})
		}()
	} else if css, ok := a.source.(ChatSummarySource); ok {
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
				if strings.TrimSpace(a.token) != "" {
					a.chatUnread.Set(total)
				}
			})
		}()
	}
}

func (a *App) handleAppWSPacket(c *ui.Context, pkt network.WSPacket) {
	// Dispatch to active page listeners (e.g. chatStore when Chat is open).
	for _, fn := range a.wsListeners {
		if fn != nil {
			fn(pkt)
		}
	}

	switch pkt.Type {
	case "notifications.new":
		var payload struct {
			ID    string `json:"id"`
			Topic string `json:"topic"`
		}
		if err := json.Unmarshal(pkt.Data, &payload); err != nil {
			return
		}
		// Match Solian's NotificationUnreadCountNotifier: dedupe and skip chat message notifications.
		if payload.ID != "" && !a.notifSeenIDs.add(payload.ID) {
			return
		}
		if payload.Topic == "messages.new" {
			return
		}
		if a.notifUnread != nil {
			a.notifUnread.Set(a.notifUnread.Peek() + 1)
		}
		// Float the notice in the top lane, as Solian's NotificationState
		// shows pushed notifications in-app or in the system overlay window.
		if c != nil {
			if notice, ok := parsePushedNotification(pkt.Data, c.Now()); ok {
				a.pushNotice(c, notice)
			}
		}

	case "messages.new", "messages.update":
		// When Chat is open, chatStore handles room/notify-aware unread updates.
		if len(a.wsListeners) > 0 {
			return
		}
		var msg network.ChatMessage
		if err := json.Unmarshal(pkt.Data, &msg); err != nil {
			return
		}
		if !chatAffectsUnreadState(msg) {
			return
		}
		if !a.chatSeenIDs.add(chatArrivalMessageID(msg)) {
			return
		}
		if me := a.me.Peek(); me != nil && me.ID != "" && msg.SenderAccountID() == me.ID {
			return
		}
		if a.chatUnread != nil {
			a.chatUnread.Set(a.chatUnread.Peek() + 1)
		}

	case "messages.read":
		if len(a.wsListeners) > 0 {
			return
		}
		var payload struct {
			AccountID string `json:"account_id"`
		}
		if err := json.Unmarshal(pkt.Data, &payload); err != nil {
			return
		}
		if me := a.me.Peek(); me != nil && me.ID != "" && payload.AccountID == me.ID {
			a.refreshChatUnreadCount(c)
		}
	}
}
