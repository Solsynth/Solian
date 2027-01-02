package ui

import (
	"solian/locales"

	"src.solsynth.dev/islandui/iuf/blueprints/iui"
	"src.solsynth.dev/islandui/iuf/icons"
	s "src.solsynth.dev/islandui/iuf/style"
	"src.solsynth.dev/islandui/iuf/ui"
	"src.solsynth.dev/islandui/iuf/ui/netimage"
)

const appVersion = "0.1.0"

// settingsPage renders the Settings screen: appearance (theme mode, accent
// seed, window opacity, reduced motion), background image, quick links,
// interface language, server and connection controls, the default screen,
// and cache storage.
func (a *App) settingsPage(wide func() bool) {
	c := ui.Current()
	serverDraft := ui.NewSignal(a.session.Server)
	clearOpen := ui.NewSignal(false)

	page := ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Height(s.Fill),
	))
	page.Children(func() {
		a.subPageHeader(locales.SettingsTitle(), iui.GlyphIcon(icons.MaterialTune), nil)

		host := ui.Box().Style(s.Of(s.Grow(1), s.Width(s.Fill), s.MinHeight(0), s.Align(s.Center)))
		host.Children(func() {
			col := ui.Column().Style(s.Of(
				s.Width(s.Fill), s.MaxWidth(640), s.Height(s.Fill), s.MinHeight(0),
				s.PaddingX(12),
			))
			col.Children(func() {
				sv := iui.ScrollView(iui.ScrollOptions{Extent: 24, Color: iui.Base100}, func() {
					ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(16), s.Padding(8, 0, 32+a.bottomNavClearance(c), 0))).Children(func() {
						a.appearanceSettingsSection()
						a.backgroundSettingsSection()

						// Quick links.
						settingsSection(locales.NavTools(), func() {
							settingsLinkRow(locales.CommunityRealms(), iui.GlyphIcon(icons.MaterialGroup), a.openRealms)
							settingsLinkRow(locales.NotificationsTitle(), iui.GlyphIcon(icons.MaterialCelebration), a.openNotifications)
							settingsLinkRow(locales.CategoriesAndTags(), iui.GlyphIcon(icons.MaterialCategory), a.openCategories)
							settingsLinkRow(locales.AboutTitle(), iui.GlyphIcon(icons.MaterialOpenInNew), a.openAbout)
							if a.checkForUpdates != nil {
								label := ""
								if a.updateLabel != nil {
									label = a.updateLabel()
								}
								if label != "" {
									settingsLinkRow(label, iui.GlyphIcon(icons.MaterialSystemUpdate), a.checkForUpdates)
								}
							}
						})

						a.languageSettingsSection()
						a.connectionSettingsSection(c, serverDraft)
						a.generalSettingsSection()
						a.chatSettingsSection()
						a.notificationsSettingsSection()
						a.storageSettingsSection(clearOpen)

						ui.Text(locales.AboutVersion(appVersion)).Style(s.Of(
							s.Width(s.Fill), s.Font(iui.FontSans), s.FontSize(12),
							s.TextColor(iui.Faint), s.TextAlign(s.Center), s.Padding(0, 8),
						))
					})
				})
				sv.Style(s.Of(s.Grow(1), s.MinHeight(0)))
			})
		})
	})

	iui.ConfirmAction(clearOpen, iui.ConfirmOptions{
		Title:       locales.SettingsClearCache(),
		Body:        locales.SettingsClearCacheConfirm(),
		Action:      locales.SettingsClearCache(),
		Tone:        iui.ToneDanger,
		CancelLabel: locales.Cancel(),
		OnConfirm: func() {
			clearOpen.Set(false)
			netimage.Clear()
			a.clearQueries()
			a.resetChatStore(true)
			showSnackbar(c, locales.SettingsCacheCleared())
		},
	})
}

// aboutPage renders app information and active server details.
func (a *App) aboutPage(wide func() bool) {
	c := ui.Current()
	page := ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Height(s.Fill),
	))
	page.Children(func() {
		a.subPageHeader(locales.AboutTitle(), iui.Icon{}, nil)

		host := ui.Box().Style(s.Of(s.Grow(1), s.Width(s.Fill), s.MinHeight(0), s.Align(s.Center)))
		host.Children(func() {
			col := ui.Column().Style(s.Of(
				s.Width(s.Fill), s.MaxWidth(640), s.Padding(12, 12, 32, 12), s.Gap(16),
			))
			col.Children(func() {
				ui.Column().Style(s.Of(
					s.Width(s.Fill), s.Radius(iui.RadiusCard), s.Background(iui.CardBg),

					s.Padding(24), s.Gap(12), s.Align(s.Center),
				)).Children(func() {
					iui.BrandLockup(iui.BrandLockupOptions{Name: "Solian", Tagline: "Solar Network", Icon: iui.SVGIcon(solianMark)})
					ui.Text(locales.AboutVersion(appVersion)).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(12.5), s.TextColor(iui.Faint),
					))
					ui.Text(locales.AboutDescription()).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(14), s.LineHeight(1.45),
						s.TextColor(iui.Dim), s.TextAlign(s.Center),
					))
				})

				settingsSection(locales.AboutTitle(), func() {
					infoRow(locales.AboutServer(), a.session.Server)
					settingsLinkRow(locales.AboutWebsite(), iui.GlyphIcon(icons.MaterialOpenInNew), func() {
						c.OpenURL("https://solian.app")
					})
				})
			})
		})
	})
}

func settingsSection(title string, body func()) {
	ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(6))).Children(func() {
		ui.Text(title).Style(s.Of(
			s.Font(iui.FontSans), s.FontSize(12), s.FontWeight(s.Semibold),
			s.LetterSpacing(0.2), s.TextColor(iui.Dim), s.Padding(0, 10),
		))
		ui.Column().Style(s.Of(
			s.Width(s.Fill), s.Radius(iui.RadiusCard), s.Background(iui.CardBg),
			s.Overflow(s.Clip),
		)).Children(body)
	})
}

func settingsLinkRow(label string, icon iui.Icon, onClick func()) {
	settingsLinkRowSub(label, "", icon, onClick)
}

// settingsLinkRowSub is a settingsLinkRow with an optional second line.
func settingsLinkRowSub(label, subtitle string, icon iui.Icon, onClick func()) {
	height := float32(48)
	if subtitle != "" {
		height = 60
	}
	btn := ui.ButtonBase().Label(label).Style(s.Of(
		s.Direction(s.Horizontal), s.Width(s.Fill), s.Height(height), s.Padding(0, 16), s.Gap(12),
		s.Align(s.Center), s.Background(s.Transparent),
		s.Hover(s.Background(iui.CardBgHover)),
		s.Pressed(s.Background(iui.PillBg)),
		cardMotion,
	))
	btn.OnClick(onClick)
	btn.Children(func() {
		icon.Element(18).Style(s.Of(s.Width(18), s.Height(18), s.TextColor(iui.Primary), s.NoShrink(true)))
		ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(2))).Children(func() {
			ui.Text(label).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(14), s.TextColor(iui.BaseContent),
			))
			if subtitle != "" {
				ui.Text(subtitle).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Dim), s.SingleLine(true),
				))
			}
		})
		iui.GlyphIcon(icons.MaterialChevronRight).Element(18).Style(s.Of(s.Width(18), s.Height(18), s.TextColor(iui.Faint), s.NoShrink(true)))
	})
}

func infoRow(label, value string) {
	ui.Row().Style(s.Of(
		s.Direction(s.Horizontal), s.Width(s.Fill), s.Height(48), s.Padding(0, 16), s.Gap(12),
		s.Align(s.Center), s.Justify(s.SpaceBetween),
	)).Children(func() {
		ui.Text(label).Style(s.Of(s.Font(iui.FontSans), s.FontSize(14), s.TextColor(iui.BaseContent)))
		ui.Text(value).Style(s.Of(s.Font(iui.FontSans), s.FontSize(13), s.TextColor(iui.Dim)))
	})
}
