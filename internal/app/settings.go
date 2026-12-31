package app

import (
	"strings"

	"solian/internal/network"
	"solian/locales"

	"src.solsynth.dev/islandui/iuf/blueprints/iui"
	s "src.solsynth.dev/islandui/iuf/style"
	"src.solsynth.dev/islandui/iuf/ui"
)

const appVersion = "0.1.0"

// settingsPage renders the Settings screen: appearance (light/dark), server
// URL configuration, and quick navigation to other ported pages.
func (a *App) settingsPage(wide func() bool) {
	c := ui.Current()
	serverDraft := ui.NewSignal(a.server)

	page := ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Height(s.Fill), s.Background(iui.Base100),
	))
	page.Children(func() {
		a.subPageHeader(locales.SettingsTitle(), iui.SlidersIcon, nil)

		host := ui.Box().Style(s.Of(s.Grow(1), s.Width(s.Fill), s.MinHeight(0), s.Align(s.Center)))
		host.Children(func() {
			col := ui.Column().Style(s.Of(
				s.Width(s.Fill), s.MaxWidth(640), s.Height(s.Fill), s.MinHeight(0),
				s.PaddingX(12),
			))
			col.Children(func() {
				sv := iui.ScrollView(iui.ScrollOptions{Extent: 24, Color: iui.Base100}, func() {
					ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(16), s.Padding(4, 0, 32, 0))).Children(func() {
						// Appearance section.
						settingsSection(locales.SettingsAppearance(), func() {
							ui.Row().Style(s.Of(
								s.Direction(s.Horizontal), s.Width(s.Fill), s.Padding(14, 16),
								s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(12),
							)).Children(func() {
								ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(3))).Children(func() {
									ui.Text(locales.SettingsDarkMode()).Style(s.Of(
										s.Font(iui.FontSans), s.FontSize(14.5), s.FontWeight(s.Semibold), s.TextColor(iui.BaseContent),
									))
									ui.Text(locales.SettingsThemeHint()).Style(s.Of(
										s.Font(iui.FontSans), s.FontSize(12.5), s.TextColor(iui.Dim),
									))
								})
								ui.Dynamic(func() {
									if a.dark.Get() {
										iui.PillButton(locales.SettingsLightMode(), iui.SunIcon, iui.ButtonOptions{
											Size:    iui.SizeSmall,
											OnClick: func() { a.dark.Set(false) },
										})
									} else {
										iui.PillButton(locales.SettingsDarkMode(), iui.MoonIcon, iui.ButtonOptions{
											Size:    iui.SizeSmall,
											OnClick: func() { a.dark.Set(true) },
										})
									}
								})
							})
						})

						// Connection section.
						settingsSection(locales.SettingsConnection(), func() {
							ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(14, 16), s.Gap(10))).Children(func() {
								iui.TextField(serverDraft, iui.FieldOptions{
									Label:       locales.SettingsServer(),
									Placeholder: network.DefaultServer,
								})
								ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8))).Children(func() {
									iui.ButtonPrimary(locales.SettingsApply(), iui.ButtonOptions{
										Size: iui.SizeSmall,
										OnClick: func() {
											next := strings.TrimRight(strings.TrimSpace(serverDraft.Peek()), "/")
											if next == "" {
												next = network.DefaultServer
												serverDraft.Set(next)
											}
											a.setServer(next)
											showSnackbar(c, locales.SettingsServerApplied(next))
										},
									})
									iui.Button(locales.SettingsReset(), iui.ButtonOptions{
										Size: iui.SizeSmall,
										OnClick: func() {
											serverDraft.Set(network.DefaultServer)
											a.setServer(network.DefaultServer)
											showSnackbar(c, locales.SettingsServerApplied(network.DefaultServer))
										},
									})
								})
							})
						})

						// Quick links.
						settingsSection(locales.NavTools(), func() {
							settingsLinkRow(locales.CommunityRealms(), iui.UsersIcon, a.openRealms)
							settingsLinkRow(locales.NotificationsTitle(), iui.PartyIcon, a.openNotifications)
							settingsLinkRow(locales.CategoriesAndTags(), iui.CategoryIcon, a.openCategories)
							settingsLinkRow(locales.AboutTitle(), iui.ExternalIcon, a.openAbout)
						})
					})
				})
				sv.Style(s.Of(s.Grow(1), s.MinHeight(0)))
			})
		})
	})
}

// aboutPage renders app information and active server details.
func (a *App) aboutPage(wide func() bool) {
	c := ui.Current()
	page := ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Height(s.Fill), s.Background(iui.Base100),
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
					infoRow(locales.AboutServer(), a.server)
					settingsLinkRow(locales.AboutWebsite(), iui.ExternalIcon, func() {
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
			s.Font(iui.FontSans), s.FontSize(12.5), s.FontWeight(s.Semibold),
			s.TextColor(iui.Dim), s.Padding(0, 8),
		))
		ui.Column().Style(s.Of(
			s.Width(s.Fill), s.Radius(iui.RadiusCard), s.Background(iui.CardBg), s.Overflow(s.Clip),
		)).Children(body)
	})
}

func settingsLinkRow(label string, icon iui.Icon, onClick func()) {
	btn := ui.ButtonBase().Label(label).Style(s.Of(
		s.Direction(s.Horizontal), s.Width(s.Fill), s.Height(48), s.Padding(0, 16), s.Gap(12),
		s.Align(s.Center), s.Background(s.Transparent),
		s.Hover(s.Background(iui.CardBgHover)),
		s.Pressed(s.Background(iui.PillBg)),
		cardMotion,
	))
	btn.OnClick(onClick)
	btn.Children(func() {
		icon.Element(18).Style(s.Of(s.Width(18), s.Height(18), s.TextColor(iui.Primary), s.NoShrink(true)))
		ui.Text(label).Style(s.Of(
			s.Font(iui.FontSans), s.FontSize(14), s.TextColor(iui.BaseContent), s.Grow(1),
		))
		iui.ChevronRightIcon.Element(18).Style(s.Of(s.Width(18), s.Height(18), s.TextColor(iui.Faint), s.NoShrink(true)))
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
