package app

import (
	"context"
	"strings"

	"solian/internal/network"
	"solian/locales"

	"src.solsynth.dev/islandui/iuf/blueprints/iui"
	"src.solsynth.dev/islandui/iuf/icons"
	s "src.solsynth.dev/islandui/iuf/style"
	"src.solsynth.dev/islandui/iuf/ui"
)

func (a *App) chatCreateMenuDialog(st *chatStore, c *ui.Context) {
	iui.Dialog(st.createMenuOpen, iui.DialogOptions{
		Title:      locales.CreateChatRoom(),
		CloseLabel: locales.Close(),
		MaxWidth:   420,
	}, func() {
		ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(8, 8, 12, 12), s.Gap(4))).Children(func() {
			a.chatCreateMenuItem(iui.GlyphIcon(icons.MaterialAdd), locales.CreateChatRoom(), "", func() {
				st.createMenuOpen.Set(false)
				a.openChatRoomForm("")
			})
			a.chatCreateMenuItem(iui.GlyphIcon(icons.MaterialAccountCircle), locales.CreateDirectMessage(), "", func() {
				st.createMenuOpen.Set(false)
				st.directQuery.Set("")
				st.directResults.Set(nil)
				st.directErr.Set("")
				st.directOpen.Set(true)
			})
			a.chatCreateMenuItem(iui.GlyphIcon(icons.MaterialMail), locales.Invites(), "", func() {
				st.createMenuOpen.Set(false)
				a.openChatInvites()
			})
			a.chatCreateMenuItem(iui.GlyphIcon(icons.MaterialFolder), locales.ChatGroups(), "", func() {
				st.createMenuOpen.Set(false)
				a.openChatGroups()
			})
		})
	})

	iui.Dialog(st.directOpen, iui.DialogOptions{
		Title:      locales.CreateDirectMessage(),
		CloseLabel: locales.Close(),
		MaxWidth:   440,
		Height:     460,
	}, func() {
		ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(12, 14, 16, 16), s.Gap(10))).Children(func() {
			se := iui.SearchField(st.directQuery, iui.SearchOptions{
				Placeholder: locales.ChatInviteMemberPlaceholder(),
				Label:       locales.SearchAccounts(),
				ClearLabel:  locales.ClearSearch(),
			})
			se.Style(s.Of(s.Width(s.Fill)))
			if msg := st.directErr.Get(); msg != "" {
				ui.Text(msg).Style(s.Of(s.Font(iui.FontSans), s.FontSize(12.5), s.TextColor(iui.Error)))
			}
			ui.Dynamic(func() {
				if st.directBusy.Get() {
					ui.Text(locales.Processing()).Style(s.Of(s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Dim)))
				}
				for i := range st.directResults.Get() {
					acc := st.directResults.Get()[i]
					btn := ui.ButtonBase().Label(acc.DisplayName()).Style(s.Of(
						s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(10),
						s.Padding(8, 10), s.Radius(iui.RadiusControl), s.Background(s.Transparent),
						s.Hover(s.Background(iui.CardBgHover)), cardMotion,
					))
					btn.OnClick(func() { a.startDirectChat(st, c, acc) })
					btn.Children(func() {
						av := ui.Box().Style(s.Of(s.Width(32), s.Height(32), s.NoShrink(true)))
						av.Children(func() {
							remoteAvatar(acc.Name, network.AccountPictureURL(a.session.server, &acc), iui.AvatarOptions{Size: iui.AvatarXs})
						})
						ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(1))).Children(func() {
							ui.Text(acc.DisplayName()).Style(s.Of(
								s.Font(iui.FontSans), s.FontSize(13), s.FontWeight(s.Semibold),
								s.TextColor(iui.BaseContent), s.SingleLine(true),
							))
							ui.Text("@" + acc.Name).Style(s.Of(
								s.Font(iui.FontSans), s.FontSize(11.5), s.TextColor(iui.Dim), s.SingleLine(true),
							))
						})
					})
				}
			})
		})
	})

	var seq int
	ui.Watch(st.directQuery.Get, func(q, _ string) {
		q = strings.TrimSpace(q)
		if q == "" {
			st.directResults.Set(nil)
			return
		}
		search, ok := a.session.source.(storeAccountSearchSource)
		if !ok {
			return
		}
		seq++
		cur := seq
		st.directBusy.Set(true)
		go func() {
			res, err := search.SearchAccounts(context.Background(), q, 0, 12)
			c.Post(func() {
				if cur != seq {
					return
				}
				st.directBusy.Set(false)
				if err != nil {
					st.directErr.Set(err.Error())
					return
				}
				st.directResults.Set(res.Accounts)
			})
		}()
	})
}

func (a *App) chatCreateMenuItem(icon iui.Icon, title, subtitle string, onClick func()) {
	btn := ui.ButtonBase().Label(title).Style(s.Of(
		s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(12),
		s.Padding(10, 12), s.Radius(iui.RadiusControl), s.Background(s.Transparent),
		s.Hover(s.Background(iui.CardBgHover)), cardMotion,
	))
	btn.OnClick(onClick)
	btn.Children(func() {
		box := ui.Box().Style(s.Of(
			s.Width(36), s.Height(36), s.NoShrink(true), s.Radius(18), s.Background(iui.Primary.Alpha(0.14)),
			s.Align(s.Center), s.Justify(s.Center),
		))
		box.Children(func() {
			icon.Element(18).Style(s.Of(s.Width(18), s.Height(18), s.TextColor(iui.Primary)))
		})
		ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(2))).Children(func() {
			ui.Text(title).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(14), s.FontWeight(s.Semibold), s.TextColor(iui.BaseContent),
			))
			if subtitle != "" {
				ui.Text(subtitle).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(11.5), s.TextColor(iui.Dim),
				))
			}
		})
		iui.GlyphIcon(icons.MaterialChevronRight).Element(18).Style(s.Of(s.Width(18), s.Height(18), s.TextColor(iui.Faint)))
	})
}

func (a *App) startDirectChat(st *chatStore, c *ui.Context, acc network.Account) {
	src, ok := a.session.source.(interface {
		CreateDirectChat(ctx context.Context, accountID string) (network.ChatRoom, error)
	})
	if !ok {
		st.directErr.Set(locales.ChatSignInBody())
		return
	}
	st.directBusy.Set(true)
	st.directErr.Set("")
	go func() {
		room, err := src.CreateDirectChat(context.Background(), acc.ID)
		c.Post(func() {
			st.directBusy.Set(false)
			if err != nil {
				st.directErr.Set(err.Error())
				return
			}
			st.directOpen.Set(false)
			// Add the room to the sidebar if it was not known yet and open it.
			rooms := append([]network.ChatRoom(nil), st.rooms.Peek()...)
			found := false
			for i := range rooms {
				if rooms[i].ID == room.ID {
					rooms[i] = room
					found = true
				}
			}
			if !found {
				rooms = append([]network.ChatRoom{room}, rooms...)
			}
			st.rooms.Set(rooms)
			st.selectRoom(room.ID)
		})
	}()
}
