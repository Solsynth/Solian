package app

import (
	"strconv"
	"strings"
	"time"

	"solian/internal/network"
	"solian/locales"

	"src.solsynth.dev/islandui/iuf/blueprints/iui"
	"src.solsynth.dev/islandui/iuf/icons"
	s "src.solsynth.dev/islandui/iuf/style"
	"src.solsynth.dev/islandui/iuf/ui"
	"src.solsynth.dev/islandui/iuf/ui/netimage"
)

// timelineEventCard is the shared card surface for non-post timeline events.
func timelineEventCard() ui.Element {
	return ui.Column().BaseStyle(s.Of(
		s.Width(s.Fill), s.Padding(14, 16, 12, 16), s.Gap(8),
		s.Radius(iui.RadiusCard), s.Background(iui.CardBg),
		s.Font(iui.FontSans), s.TextColor(iui.BaseContent),
		cardMotion,
	))
}

func timelineAccountName(a *network.Account) string {
	if a == nil {
		return ""
	}
	if nick := strings.TrimSpace(a.Nick); nick != "" {
		return nick
	}
	return strings.TrimSpace(a.Name)
}

// resolveAccount finds the best known snapshot for an account id: the event's
// embedded snapshot, the signed-in account, or a friend in the presence strip.
func (t *timeline) resolveAccount(id string, embedded *network.Account) *network.Account {
	if embedded != nil && (embedded.Name != "" || embedded.Nick != "" || embedded.ID != "") {
		return embedded
	}
	id = strings.TrimSpace(id)
	if id == "" {
		return embedded
	}
	if me := t.owner.session.me.Peek(); me != nil && me.ID == id {
		acct := &network.Account{
			ID:               me.ID,
			Name:             me.Name,
			Nick:             me.Nick,
			AutomatedID:      me.AutomatedID,
			PerkSubscription: me.PerkSubscription,
		}
		if me.Profile != nil {
			acct.Profile = &network.AccountProfile{
				Picture:       me.Profile.Picture,
				Background:    me.Profile.Background,
				UsernameColor: me.Profile.UsernameColor,
				Verification:  me.Profile.Verification,
				ActiveBadge:   me.Profile.ActiveBadge,
			}
		}
		return acct
	}
	for _, friend := range t.friends.Peek() {
		if friend.Publisher != nil && friend.Publisher.Account != nil && friend.Publisher.Account.ID == id {
			return friend.Publisher.Account
		}
	}
	return embedded
}

func avatarOptionsFor(size float32) iui.AvatarOptions {
	switch {
	case size >= 48:
		return iui.AvatarOptions{Size: iui.AvatarLg}
	case size >= 36:
		return iui.AvatarOptions{Size: iui.AvatarMd}
	default:
		return iui.AvatarOptions{Size: iui.AvatarSm}
	}
}

func (t *timeline) accountAvatarEl(a *network.Account, size float32) ui.Element {
	box := ui.Box().Style(s.Of(s.Width(size), s.Height(size), s.NoShrink(true)))
	name := timelineAccountName(a)
	if name == "" {
		name = "User"
	}
	url := network.AccountPictureURL(t.owner.session.server, a)
	box.Children(func() { remoteAvatar(name, url, avatarOptionsFor(size)) })
	return box
}

func (t *timeline) accountNameEl(a *network.Account) ui.Element {
	name := timelineAccountName(a)
	if name == "" {
		name = "…"
	}
	btn := ui.ButtonBase().Label(name).Style(s.Of(
		s.Background(s.Transparent), s.Padding(0), s.MinWidth(0),
	))
	if a != nil && strings.TrimSpace(a.Name) != "" {
		account := a
		btn.OnClick(func() { t.owner.openAccount(account.Name) })
	}
	btn.Children(func() {
		accountNameForAccount(a, name, s.Of(
			s.Font(iui.FontSans), s.FontSize(14), s.FontWeight(s.Semibold),
			s.TextColor(iui.BaseContent), s.SingleLine(true),
		))
	})
	return btn
}

func timelineTimeEl(now, at time.Time) ui.Element {
	if at.IsZero() {
		at = now
	}
	c := ui.Current()
	locale := c.Locale()
	return ui.Text(relativeTime(locale, now, at)).Style(s.Of(
		s.Font(iui.FontSans), s.FontSize(11.5), s.TextColor(iui.Faint),
	)).Tooltip(absoluteTime(locale, at))
}

func timelineDot() ui.Element {
	return ui.Text("·").Style(s.Of(
		s.Font(iui.FontSans), s.FontSize(11.5), s.TextColor(iui.Faint),
	))
}

// avatarWithOverlay draws an account avatar (or a tinted glyph tile when the
// account is unknown) with a small semantic badge on its lower right.
func (t *timeline) avatarWithOverlay(a *network.Account, size float32, fallback iui.Icon, color s.Color, badge iui.Icon) ui.Element {
	wrap := ui.Box().Style(s.Of(s.Width(size+4), s.Height(size+4), s.NoShrink(true)))
	wrap.Children(func() {
		avatar := ui.Box().Style(s.Of(
			s.Position(s.Absolute), s.Left(0), s.Top(0),
			s.Width(size), s.Height(size), s.Radius(size/2), s.Overflow(s.Clip),
		))
		if a != nil && (a.Name != "" || a.Nick != "" || a.Profile != nil) {
			avatar.Children(func() { t.accountAvatarEl(a, size) })
		} else {
			if fallback == (iui.Icon{}) {
				fallback = iui.GlyphIcon(icons.MaterialPerson)
			}
			avatar.Style(s.Background(color.Alpha(0.15)), s.Align(s.Center), s.Justify(s.Center))
			avatar.Children(func() {
				fallback.Element(size * 0.5).Style(s.Of(s.Width(size*0.5), s.Height(size*0.5), s.TextColor(color)))
			})
		}
		if badge != (iui.Icon{}) {
			dot := ui.Box().Style(s.Of(
				s.Position(s.Absolute), s.Right(0), s.Bottom(0),
				s.Width(18), s.Height(18), s.Radius(9),
				s.Background(color), s.BorderWidth(2), s.BorderColor(iui.CardBg),
				s.Align(s.Center), s.Justify(s.Center),
			))
			dot.Children(func() {
				badge.Element(10).Style(s.Of(s.Width(10), s.Height(10), s.TextColor(s.Hex("#ffffff"))))
			})
		} else if color.IsSet() {
			ui.Box().Style(s.Of(
				s.Position(s.Absolute), s.Right(0), s.Bottom(0),
				s.Width(14), s.Height(14), s.Radius(7),
				s.Background(color), s.BorderWidth(2), s.BorderColor(iui.CardBg),
			))
		}
	})
	return wrap
}

func presenceActivityColor(kind string) s.Color {
	switch kind {
	case "gaming":
		return iui.Primary
	case "music":
		return iui.Success
	case "workout", "fitness":
		return iui.Warning
	default:
		return iui.Info
	}
}

func presenceActivityIcon(kind string) iui.Icon {
	switch kind {
	case "gaming":
		return iui.GlyphIcon(icons.MaterialSportsEsports)
	case "music":
		return iui.GlyphIcon(icons.MaterialMusicNote)
	case "workout", "fitness":
		return iui.GlyphIcon(icons.MaterialFitnessCenter)
	case "coding":
		return iui.GlyphIcon(icons.MaterialCode)
	case "code_reviewing":
		return iui.GlyphIcon(icons.MaterialRateReview)
	case "debugging":
		return iui.GlyphIcon(icons.MaterialBugReport)
	case "designing":
		return iui.GlyphIcon(icons.MaterialBrush)
	case "planning":
		return iui.GlyphIcon(icons.MaterialChecklist)
	case "writing_docs":
		return iui.GlyphIcon(icons.MaterialEdit)
	case "meeting", "social", "communicating":
		return iui.GlyphIcon(icons.MaterialGroup)
	case "building":
		return iui.GlyphIcon(icons.MaterialRocketLaunch)
	case "reading":
		return iui.GlyphIcon(icons.MaterialMenuBook)
	case "productivity":
		return iui.FilledGlyphIcon(icons.MaterialTaskAlt)
	case "entertainment":
		return iui.GlyphIcon(icons.MaterialMovie)
	case "browsing":
		return iui.GlyphIcon(icons.MaterialTravelExplore)
	default:
		return iui.GlyphIcon(icons.MaterialCategory)
	}
}

func presenceActivityLabel(kind string, active bool) string {
	if !active {
		switch kind {
		case "gaming":
			return locales.PresenceTypePlayed()
		case "music":
			return locales.PresenceTypeListened()
		}
	}
	switch kind {
	case "gaming":
		return locales.PresenceTypeGaming()
	case "music":
		return locales.PresenceTypeMusic()
	case "workout":
		return locales.PresenceTypeWorkout()
	case "fitness":
		return locales.PresenceTypeFitness()
	case "coding":
		return locales.PresenceTypeCoding()
	case "browsing":
		return locales.PresenceTypeBrowsing()
	case "designing":
		return locales.PresenceTypeDesigning()
	case "communicating":
		return locales.PresenceTypeCommunicating()
	case "planning":
		return locales.PresenceTypePlanning()
	case "writing_docs":
		return locales.PresenceTypeWritingDocs()
	case "code_reviewing":
		return locales.PresenceTypeCodeReviewing()
	case "debugging":
		return locales.PresenceTypeDebugging()
	case "meeting":
		return locales.PresenceTypeMeeting()
	case "building":
		return locales.PresenceTypeBuilding()
	case "reading":
		return locales.PresenceTypeReading()
	case "productivity":
		return locales.PresenceTypeProductivity()
	case "entertainment":
		return locales.PresenceTypeEntertainment()
	case "social":
		return locales.PresenceTypeSocial()
	default:
		return locales.PresenceTypeOther()
	}
}

func (t *timeline) presenceCard(p *timelinePresence) {
	c := ui.Current()
	now := c.Now()
	act := p.activity
	account := t.resolveAccount(act.AccountID, p.account)
	kind := act.kind()
	color := presenceActivityColor(kind)
	active := p.active(now)
	statusLabel := presenceActivityLabel(kind, active)
	title := strings.TrimSpace(act.Title)
	hasTitle := title != ""
	if !hasTitle {
		title = statusLabel
	}
	card := timelineEventCard()
	card.Role(ui.RoleArticle).Label(title)
	card.Children(func() {
		ui.Row().Style(s.Of(
			s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(10),
		)).Children(func() {
			cardChildren := func() {}
			_ = cardChildren
			t.avatarWithOverlay(account, 36, presenceActivityIcon(kind), color, presenceActivityIcon(kind))
			ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(2))).Children(func() {
				ui.Row().Style(s.Of(
					s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(4), s.MinWidth(0),
				)).Children(func() {
					if account != nil {
						t.accountNameEl(account)
						timelineDot()
					}
					if hasTitle && active {
						ui.Box().Style(s.Of(s.Width(6), s.Height(6), s.Radius(3), s.NoShrink(true), s.Background(color)))
						ui.Text(statusLabel).Style(s.Of(
							s.Font(iui.FontSans), s.FontSize(11), s.FontWeight(s.Semibold), s.TextColor(color),
						))
						timelineDot()
					}
					timelineTimeEl(now, p.event.CreatedAt)
				})
				t.presenceTitleLine(title, act.TitleURL, false)
				if subtitle := strings.TrimSpace(act.Subtitle); subtitle != "" {
					t.presenceTitleLine(subtitle, act.SubtitleURL, true)
				}
				if caption := strings.TrimSpace(act.Caption); caption != "" && caption != strings.TrimSpace(act.Subtitle) {
					ui.Text(caption).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(11), s.TextColor(iui.Faint),
						s.SingleLine(true),
					))
				}
			})
			if imgURL := t.presenceArtworkURL(act); imgURL != "" {
				thumb := ui.Box().Style(s.Of(
					s.Width(48), s.Height(48), s.NoShrink(true),
					s.Radius(iui.RadiusInput), s.Overflow(s.Clip), s.Background(iui.Base300),
				))
				thumb.Children(func() {
					img := netimage.Image(imgURL, netimage.Options{
						Placeholder: iui.Base300, Fit: ui.Cover, MaxSide: 160,
					})
					img.Style(s.Of(s.Width(s.Fill), s.Height(s.Fill)))
				})
			}
		})
	})
}

func (t *timeline) presenceTitleLine(text, url string, secondary bool) {
	if strings.TrimSpace(text) == "" {
		return
	}
	style := s.Of(
		s.Font(iui.FontSans), s.FontSize(14), s.FontWeight(s.Semibold),
		s.TextColor(iui.BaseContent), s.SingleLine(true),
	)
	if secondary {
		style = s.Of(
			s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Dim), s.SingleLine(true),
		)
	}
	row := ui.Row().Style(s.Of(
		s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(4), s.MinWidth(0),
	))
	row.Children(func() {
		ui.Text(text).Style(style)
		if strings.TrimSpace(url) != "" {
			link := ui.ButtonBase().Label(locales.OpenInBrowser()).Tooltip(locales.OpenInBrowser()).Style(s.Of(
				s.Width(20), s.Height(20), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center),
				s.Radius(10), s.Background(s.Transparent), s.Hover(s.Background(iui.PillBg)),
				iui.ButtonMotion,
			))
			link.OnClick(func() { ui.Current().OpenURL(url) })
			link.Children(func() {
				iui.GlyphIcon(icons.MaterialOpenInNew).Element(14).Style(s.Of(s.Width(14), s.Height(14), s.TextColor(iui.Faint)))
			})
		}
	})
}

func (t *timeline) presenceArtworkURL(act timelinePresenceActivity) string {
	provider, _ := act.Meta["provider"].(string)
	gameID, _ := act.Meta["game_id"].(string)
	if gameID == "" {
		gameID, _ = act.Meta["app_id"].(string)
	}
	if act.ManualID == "steam" || strings.EqualFold(provider, "steam") {
		if id := strings.TrimSpace(gameID); id != "" {
			if _, err := strconv.Atoi(id); err == nil {
				return "https://cdn.cloudflare.steamstatic.com/steam/apps/" + id + "/library_600x900.jpg"
			}
		}
	}
	for _, raw := range []string{act.LargeImage, act.SmallImage} {
		if url := resolvePresenceImage(t.owner.session.server, raw); url != "" {
			return url
		}
	}
	return ""
}

func resolvePresenceImage(server, raw string) string {
	value := strings.TrimSpace(raw)
	if value == "" || strings.HasPrefix(value, "discord:") {
		return ""
	}
	if strings.HasPrefix(value, "sha256:") {
		if root := strings.TrimRight(strings.TrimSpace(server), "/"); root != "" {
			return root + "/stargate/presence/artworks/" + value
		}
		return ""
	}
	if strings.HasPrefix(value, "//") {
		return "https:" + value
	}
	if strings.HasPrefix(value, "http://") || strings.HasPrefix(value, "https://") {
		return value
	}
	return ""
}

func statusIndicatorColor(status network.AccountStatus) s.Color {
	if status.IsOnline && status.IsIdle {
		return iui.Warning
	}
	switch status.Type {
	case 1:
		return iui.Warning
	case 2:
		return iui.Error
	case 3:
		return iui.Line
	default:
		if status.IsOnline {
			return iui.Online
		}
		return iui.Line
	}
}

func statusDisplayLabel(status network.AccountStatus) string {
	if label := strings.TrimSpace(status.Label); label != "" {
		return label
	}
	switch status.Type {
	case 1:
		return locales.StatusBusy()
	case 2:
		return locales.StatusNotDisturb()
	case 3:
		return locales.StatusInvisible()
	default:
		if status.IsOnline {
			return locales.StatusOnline()
		}
		return locales.StatusOffline()
	}
}

func (t *timeline) statusCard(st *timelineStatus) {
	now := ui.Current().Now()
	account := t.resolveAccount(st.status.AccountID, st.account)
	color := statusIndicatorColor(st.status)
	label := statusDisplayLabel(st.status)
	symbol := strings.TrimSpace(st.status.Symbol)
	card := timelineEventCard()
	card.Role(ui.RoleArticle).Label(label)
	card.Children(func() {
		ui.Row().Style(s.Of(
			s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Start), s.Gap(10),
		)).Children(func() {
			t.avatarWithOverlay(account, 36, iui.GlyphIcon(icons.MaterialPerson), color, iui.Icon{})
			ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(2))).Children(func() {
				ui.Row().Style(s.Of(
					s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(4), s.MinWidth(0),
				)).Children(func() {
					if account != nil {
						t.accountNameEl(account)
						timelineDot()
					}
					timelineTimeEl(now, st.event.CreatedAt)
				})
				ui.Row().Style(s.Of(
					s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(6), s.MinWidth(0),
				)).Children(func() {
					if symbol != "" {
						ui.Text(symbol).Style(s.Of(s.FontSize(15), s.LineHeight(1.1)))
					}
					ui.Text(label).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(14), s.FontWeight(s.Medium),
						s.TextColor(iui.BaseContent), s.MaxLines(2),
					))
				})
			})
		})
	})
}
