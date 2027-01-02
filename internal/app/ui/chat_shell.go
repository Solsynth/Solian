package ui

import (
	"net/url"
	"strings"

	"solian/locales"

	"src.solsynth.dev/islandui/iuf/blueprints/iui"
	"src.solsynth.dev/islandui/iuf/icons"
	s "src.solsynth.dev/islandui/iuf/style"
	"src.solsynth.dev/islandui/iuf/ui"
)

// chatRouteRoomID extracts the active room ID from a /spaces/... or legacy
// /chat/... location: /spaces/rooms/{id} (and nested /pins, /search, /threads,
// /call) or /spaces?room={id}. Returns "" for non-room pages like /spaces,
// /spaces/discover and /spaces/realms/{slug}.
func chatRouteRoomID(loc string) string {
	path, rawQuery, _ := strings.Cut(loc, "?")
	for _, prefix := range []string{pathSpaces + "/rooms/", "/chat/rooms/"} {
		if rest, ok := strings.CutPrefix(path, prefix); ok {
			seg, _, _ := strings.Cut(rest, "/")
			if seg != "" && seg != "new" {
				if unescaped, err := url.PathUnescape(seg); err == nil {
					return strings.TrimSpace(unescaped)
				}
				return strings.TrimSpace(seg)
			}
			return ""
		}
	}
	if (path == pathSpaces || path == "/chat") && rawQuery != "" {
		if vals, err := url.ParseQuery(rawQuery); err == nil {
			return strings.TrimSpace(vals.Get("room"))
		}
	}
	return ""
}

// chatRouteRealmSlug extracts the realm slug from /spaces/realms/{slug} (or
// /spaces/realms/{slug}/manage). Returns "" for other routes.
func chatRouteRealmSlug(loc string) string {
	path, _, _ := strings.Cut(loc, "?")
	for _, prefix := range []string{pathSpaces + "/realms/", "/realms/"} {
		if rest, ok := strings.CutPrefix(path, prefix); ok {
			seg, _, _ := strings.Cut(rest, "/")
			if seg != "" {
				if unescaped, err := url.PathUnescape(seg); err == nil {
					return strings.TrimSpace(unescaped)
				}
				return strings.TrimSpace(seg)
			}
		}
	}
	return ""
}

// chatShell renders the nested-route shell for /chat and all /chat/... pages.
// On wide windows the Discord-inspired Realm Rail + Room List sidebar stays
// mounted on the left while nested rooms and chat tools animate inside the
// recessed right canvas. On narrow windows the nested route fills the pane
// (showing the sidebar at /chat and pushing rooms/subpages full-screen).
func (a *App) chatShell(r *ui.Route, wide func() bool, section func(*ui.Route, *chatStore, func() bool)) {
	c := ui.Current()
	cs, hasSource := a.session.Source.(ChatSource)
	authed := strings.TrimSpace(a.session.Token) != "" || (hasSource && a.session.Source != nil && isStubSource(a.session.Source))

	if !authed || !hasSource {
		loc := r.Location()
		path, _, _ := strings.Cut(loc, "?")
		if path == pathSpaces || path == pathSpaces+"/" || path == "/chat" || path == "/chat/" {
			a.chatSignInEmpty()
			return
		}
		// Allow subpages that use their own source interfaces (realms, discover,
		// pins, search, invites, groups, threads, calls) to render even when
		// unauthenticated or when a test stub does not implement ChatSource.
		r.View(func(in *ui.Route) {
			a.pageBackdrop(nil, func() { section(in, nil, wide) })
		})
		return
	}

	st := a.ensureChatStore(c, cs)
	gen := st.attach(c)
	a.shell.activeChat = st
	ui.OnCleanup(func() {
		if a.shell.activeChat == st {
			a.shell.activeChat = nil
		}
		st.detach(gen)
	})
	if !st.started {
		st.start()
	} else {
		routeRoomID := chatRouteRoomID(r.Location())
		c.Post(func() {
			if st.ctx.Err() != nil || !st.isAttached(gen) {
				return
			}
			st.resume(routeRoomID)
		})
	}
	a.observeBottomNavScroll(st.listScroll)

	// Keep st.activeRoomID (and realm rail scope) in sync whenever the /spaces/... route changes.
	ui.Effect(func() {
		loc := r.Location()
		roomID := chatRouteRoomID(loc)
		realmSlug := chatRouteRealmSlug(loc)
		if roomID != st.activeRoomID.Peek() {
			c.Post(func() {
				if st.ctx.Err() != nil {
					return
				}
				if chatRouteRoomID(r.Location()) == roomID && st.activeRoomID.Peek() != roomID {
					st.selectRoom(roomID)
				}
			})
		}
		if realmSlug != "" {
			rooms := st.rooms.Get()
			for _, rm := range rooms {
				if rm.Realm != nil && rm.Realm.Slug == realmSlug && rm.RealmID != nil && *rm.RealmID != "" {
					wantScope := "realm:" + *rm.RealmID
					if st.activeScope.Peek() != wantScope {
						c.Post(func() {
							if st.ctx.Err() == nil && chatRouteRealmSlug(r.Location()) == realmSlug {
								st.activeScope.Set(wantScope)
							}
						})
					}
					break
				}
			}
		}
	})

	ui.Watch(func() bool {
		path, _, _ := strings.Cut(r.Location(), "?")
		isRoot := path == pathSpaces || path == pathSpaces+"/" || path == "/chat" || path == "/chat/"
		return st.activeRoomID.Get() != "" || !isRoot
	}, func(open, _ bool) {
		if a.shell.chatRoomOpen != nil {
			a.shell.chatRoomOpen.Set(open)
		}
		if a.shell.bottomNavHidden != nil {
			a.shell.bottomNavHidden.Set(false)
		}
	})

	page := ui.Box().Style(s.Of(
		s.Width(s.Fill), s.Height(s.Fill),
	))
	page.Children(func() {
		ui.Dynamic(func() {
			if wide() {
				ui.Row().Style(s.Of(
					s.Direction(s.Horizontal), s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0),
				)).Children(func() {
					// Left two-column sidebar: Realm/Group Rail + Room List card.
					ui.Box().Style(s.Of(
						s.Width(chatSidebarWidth), s.NoShrink(true),
						s.Height(s.Fill), s.MinHeight(0),
					)).Children(func() {
						a.chatSidebar(st)
					})
					// Right pane area: room routes draw their own top-rounded floating
					// card(s) over the shared shell backdrop so the docked room info
					// sidebar floats beside the timeline like the left room-list column.
					ui.Box().Style(s.Of(
						s.Grow(1), s.MinWidth(0), s.Height(s.Fill), s.MinHeight(0),
						s.Padding(12, 8, 0, 8),
					)).Children(func() {
						r.View(func(in *ui.Route) {
							section(in, st, wide)
						})
					})
				})
				return
			}

			// Narrow layout: nested route fills the pane.
			ui.Box().Style(s.Of(
				s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0),
			)).Children(func() {
				r.View(func(in *ui.Route) {
					a.pageBackdrop(nil, func() { section(in, st, wide) })
				})
			})
		})
	})

	a.chatReactionSheet(st)
	a.chatDirectDialog(st, c)
	a.chatRoomOverlays(st)
}

func (a *App) chatSignInEmpty() {
	page := ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Height(s.Fill),
	))
	page.Children(func() {
		a.subPageHeader(locales.NavMessages(), iui.GlyphIcon(icons.MaterialChat), nil)
		ui.Box().Style(s.Of(s.Grow(1), s.Width(s.Fill), s.Align(s.Center), s.Justify(s.Center))).Children(func() {
			iui.EmptyState(iui.EmptyStateOptions{
				Icon:  iui.GlyphIcon(icons.MaterialChat),
				Title: locales.ChatSignInTitle(),
				Body:  locales.ChatSignInBody(),
				Action: func() {
					iui.ButtonPrimary(locales.SettingsTitle(), iui.ButtonOptions{
						Size:    iui.SizeSmall,
						OnClick: a.openSettings,
					})
				},
			})
		})
	})
}

func (a *App) chatCanvasCard(st *chatStore, wide func() bool, content func()) {
	if st == nil || !wide() {
		content()
		return
	}
	ui.Box().Style(s.Of(
		s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0),
		s.Radius(iui.RadiusCard, iui.RadiusCard, 0, 0),
		s.Background(a.glassCanvas()),
		s.Overflow(s.Clip),
	)).Children(func() {
		a.pageBackdrop(a.glassCanvas(), content)
	})
}

// chatSectionPage renders the nested route inside chatShell.
func (a *App) chatSectionPage(in *ui.Route, st *chatStore, wide func() bool) {
	in.KeepAlive(false)
	card := func(fn func()) { a.chatCanvasCard(st, wide, fn) }
	switch {
	case in.Path() == "/":
		in.Title(locales.NavMessages())
		if st == nil {
			a.chatSignInEmpty()
			return
		}
		hasLegacyQuery := strings.TrimSpace(in.Query("room")) != ""
		ui.Dynamic(func() {
			if wide() {
				if hasLegacyQuery {
					a.chatRoomPane(st, false)
					return
				}
				card(func() { splitPaneEmptyMedallion(iui.GlyphIcon(icons.MaterialChat), locales.ChatSelectRoom()) })
				return
			}
			if hasLegacyQuery && st.activeRoomID.Get() != "" {
				ui.Box().Style(s.Of(
					s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0),
					s.Background(a.glassCanvas()),
				)).Children(func() {
					a.chatRoomPane(st, true)
				})
				return
			}
			a.chatSidebar(st)
		})
	case in.Match("/discover"):
		in.Title(locales.TabRealms())
		card(func() { a.realmsPage(wide) })
	case in.Match("/realms/{slug}/manage"):
		in.Title(locales.RealmManage())
		card(func() { a.realmManagePage(in.Param("slug"), wide) })
	case in.Match("/realms/{slug}"):
		realm := routeRealm(in)
		in.Title(realm.DisplayName())
		card(func() { a.realmDetailPage(realm, wide) })
	case in.Match("/rooms/{id}/search"):
		in.Title(locales.ChatSearchTitle())
		card(func() { a.chatSearchPage(in.Param("id"), wide) })
	case in.Match("/search"):
		in.Title(locales.ChatSearchTitle())
		card(func() { a.chatSearchPage("", wide) })
	case in.Match("/rooms/{id}/call"):
		in.Title(locales.ChatCallTitle())
		card(func() { a.chatCallPage(in.Param("id"), wide) })
	case in.Match("/rooms/{id}/pins"):
		in.Title(locales.ChatPinnedMessages())
		card(func() { a.chatPinsPage(in.Param("id"), wide) })
	case in.Match("/pins"):
		in.Title(locales.ChatPinnedMessages())
		card(func() { a.chatPinsPage("", wide) })
	case in.Match("/rooms/{id}/threads/{message}"):
		in.Title(locales.ChatThread())
		card(func() { a.chatThreadPage(in.Param("id"), in.Param("message"), wide) })
	case in.Match("/threads/{message}"):
		in.Title(locales.ChatThread())
		card(func() { a.chatThreadPage("", in.Param("message"), wide) })
	case in.Match("/rooms/{id}"):
		in.Title(locales.NavMessages())
		if st == nil {
			card(a.chatSignInEmpty)
			return
		}
		ui.Box().Style(s.Of(
			s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0),
			s.Background(func() s.Color {
				if wide() {
					return s.Transparent
				}
				return a.glassColor(iui.ChatCanvasBg, glassCanvasAlpha)
			}),
		)).Children(func() {
			a.chatRoomPane(st, !wide())
		})
	case in.Match("/invites"):
		in.Title(locales.Invites())
		card(func() { a.chatInvitesPage(wide) })
	case in.Match("/groups"):
		in.Title(locales.ChatGroups())
		card(func() { a.chatGroupsPage(wide) })
	default:
		in.Title(locales.PageNotFound())
		card(func() { a.notFoundPage(wide) })
	}
}
