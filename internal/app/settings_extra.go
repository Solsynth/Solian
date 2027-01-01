package app

import (
	"fmt"
	"math"
	"strings"

	"solian/internal/network"
	"solian/locales"

	"src.solsynth.dev/islandui/iuf/blueprints/iui"
	"src.solsynth.dev/islandui/iuf/icons"
	s "src.solsynth.dev/islandui/iuf/style"
	"src.solsynth.dev/islandui/iuf/ui"
)

// settingsPoseMotion animates settings controls that change color, opacity or
// scale, matching the console's 180 ms ease-out.
var settingsPoseMotion = ui.Animate(&ui.Transition{
	Animation: ui.Animation{Duration: iui.DurationBase, Ease: iui.EaseOut},
	Colors:    true,
	Opacity:   true,
	Pose:      true,
})

// applyTheme applies the theme mode and accent seed from preferences to the
// window: light/dark override the appearance, system follows it through IUI's
// light and dark themes.
func (a *App) applyTheme(c *ui.Context, p Preferences) {
	light, dark := iui.LightTheme(), iui.DarkTheme()
	if seed, ok := parseAccentSeed(p.Accent); ok {
		light = light.WithAccent(seed)
		dark = dark.WithAccent(seed)
	}
	switch p.ThemeMode {
	case ThemeModeLight:
		c.SetTheme(light)
	case ThemeModeDark:
		c.SetTheme(dark)
	default:
		c.SetThemes(light, dark)
	}
}

func motionSetting(disable bool) ui.MotionSetting {
	if disable {
		return ui.MotionReduced
	}
	return ui.MotionSystem
}

// settingsChoiceSignal links a segmented choice to a preference: clicks set
// the preference and changes from elsewhere move the selection.
func (a *App) settingsChoiceSignal(get func(Preferences) string, set func(*Preferences, string)) *ui.Signal[string] {
	sel := ui.NewSignal(get(a.prefs.Peek()))
	ui.Watch(sel.Get, func(v, _ string) {
		if get(a.prefs.Peek()) != v {
			a.updatePrefs(func(p *Preferences) { set(p, v) })
		}
	})
	ui.Watch(func() string { return get(a.prefs.Get()) }, func(v, _ string) {
		if sel.Peek() != v {
			sel.Set(v)
		}
	})
	return sel
}

func settingsChoiceCard(icon iui.Icon, title, subtitle string, sel *ui.Signal[string], tabs []iui.Tab) {
	col := ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(12, 16), s.Gap(10)))
	col.Children(func() {
		if title != "" {
			ui.Row().Style(s.Of(
				s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(12),
			)).Children(func() {
				if icon != (iui.Icon{}) {
					icon.Element(20).Style(s.Of(s.Width(20), s.Height(20), s.TextColor(iui.Primary), s.NoShrink(true)))
				}
				ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(2))).Children(func() {
					ui.Text(title).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(14), s.FontWeight(s.Semibold),
						s.TextColor(iui.BaseContent),
					))
					if subtitle != "" {
						ui.Text(subtitle).Style(settingsHintStyle)
					}
				})
			})
		}
		iui.SegmentedTabs(sel, tabs, iui.TabBoxOptions{Label: title})
	})
}

var (
	settingsRowTitleStyle = s.Of(
		s.Font(iui.FontSans), s.FontSize(14), s.FontWeight(s.Semibold),
		s.TextColor(iui.BaseContent),
	)
	settingsHintStyle = s.Of(
		s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Dim), s.LineHeight(1.35),
	)
	settingsValueStyle = s.Of(
		s.Font(iui.FontSans), s.FontSize(13), s.FontWeight(s.Semibold),
		s.TextColor(iui.Dim),
	)
)

// settingsToggleRow is a labelled switch row: the whole text and the switch
// both toggle the preference, and the switch carries the title as its
// accessible name. A change from anywhere else moves the switch.
func (a *App) settingsToggleRow(icon iui.Icon, title, subtitle string, get func(Preferences) bool, set func(*Preferences, bool)) {
	row := ui.Row().Style(s.Of(
		s.Direction(s.Horizontal), s.Width(s.Fill), s.MinHeight(54),
		s.Padding(10, 16), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(12),
	))
	row.Children(func() {
		if icon != (iui.Icon{}) {
			icon.Element(20).Style(s.Of(s.Width(20), s.Height(20), s.TextColor(iui.Primary), s.NoShrink(true)))
		}
		sig := ui.NewSignal(get(a.prefs.Peek()))
		ui.Watch(sig.Get, func(v, _ bool) {
			if get(a.prefs.Peek()) != v {
				a.updatePrefs(func(p *Preferences) { set(p, v) })
			}
		})
		ui.Watch(func() bool { return get(a.prefs.Get()) }, func(v, _ bool) {
			if sig.Peek() != v {
				sig.Set(v)
			}
		})
		toggle := func() { sig.Set(!sig.Peek()) }
		col := ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(2)))
		col.Children(func() {
			label := ui.Text(title).Style(settingsRowTitleStyle)
			label.OnClick(toggle)
			if subtitle != "" {
				ui.Text(subtitle).Style(settingsHintStyle)
			}
		})
		sw := ui.Switch(sig, "")
		sw.Label(title)
	})
}

// appearanceSettingsSection is Solian's Appearance section: theme mode,
// accent seed, window opacity and reduced motion.
func (a *App) appearanceSettingsSection() {
	settingsSection(locales.SettingsAppearance(), func() {
		themeSel := a.settingsChoiceSignal(
			func(p Preferences) string { return p.ThemeMode },
			func(p *Preferences, v string) { p.ThemeMode = v },
		)
		settingsChoiceCard(iui.GlyphIcon(icons.MaterialDarkMode), locales.SettingsThemeMode(), locales.SettingsThemeHint(), themeSel, []iui.Tab{
			{Key: ThemeModeSystem, Label: locales.SettingsThemeModeSystem()},
			{Key: ThemeModeLight, Label: locales.SettingsThemeModeLight()},
			{Key: ThemeModeDark, Label: locales.SettingsThemeModeDark()},
		})
		a.settingsSeedRow()
		a.settingsOpacityRow()
		a.settingsToggleRow(
			iui.GlyphIcon(icons.MaterialConstruction), locales.SettingsDisableAnimation(), "",
			func(p Preferences) bool { return p.DisableAnimation },
			func(p *Preferences, v bool) { p.DisableAnimation = v },
		)
		a.settingsToggleRow(
			iui.GlyphIcon(icons.MaterialSwapHoriz), locales.SettingsBottomNavHideOnScroll(), locales.SettingsBottomNavHideOnScrollHelper(),
			func(p Preferences) bool { return p.BottomNavHideOnScroll },
			func(p *Preferences, v bool) { p.BottomNavHideOnScroll = v },
		)
	})
}

// chatSettingsSection holds the chat composer behavior settings.
func (a *App) chatSettingsSection() {
	settingsSection(locales.SettingsCategoryChat(), func() {
		a.settingsToggleRow(
			iui.GlyphIcon(icons.MaterialSend), locales.SettingsEnterToSend(), locales.SettingsEnterToSendDesktopHint(),
			func(p Preferences) bool { return p.EnterToSend },
			func(p *Preferences, v bool) { p.EnterToSend = v },
		)
	})
}

// accentSeed is one preset accent seed: the color the theme's accent roles
// derive from and the ink drawn over it.
type accentSeed struct {
	Color s.Color
	Ink   s.Color
}

func accentSeedOf(r, g, b uint8) accentSeed {
	ink := s.RGB(255, 255, 255)
	if (299*int(r)+587*int(g)+114*int(b))/1000 > 165 {
		ink = s.RGB(24, 24, 27)
	}
	return accentSeed{Color: s.RGB(r, g, b), Ink: ink}
}

func (s accentSeed) hex() string {
	return fmt.Sprintf("#%02X%02X%02X", s.Color.R, s.Color.G, s.Color.B)
}

// accentSeeds are Solian's seed choices: muted enough to keep the IslandUI
// paper and dark surfaces readable while tinting the accent roles.
var accentSeeds = []accentSeed{
	accentSeedOf(92, 107, 192),
	accentSeedOf(0, 137, 123),
	accentSeedOf(194, 24, 91),
	accentSeedOf(178, 106, 0),
	accentSeedOf(126, 87, 194),
	accentSeedOf(46, 125, 50),
	accentSeedOf(2, 119, 189),
}

func (a *App) settingsSeedRow() {
	col := ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(12, 16), s.Gap(10)))
	col.Children(func() {
		ui.Row().Style(s.Of(
			s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center),
			s.Justify(s.SpaceBetween), s.Gap(12),
		)).Children(func() {
			ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(12))).Children(func() {
				iui.GlyphIcon(icons.MaterialPalette).Element(20).Style(s.Of(s.Width(20), s.Height(20), s.TextColor(iui.Primary), s.NoShrink(true)))
				ui.Text(locales.SeedColor()).Style(settingsRowTitleStyle)
			})
			ui.Show(func() bool { return a.prefs.Get().Accent != "" }, func() {
				iui.PillButton(locales.SettingsReset(), iui.GlyphIcon(icons.MaterialRestartAlt), iui.ButtonOptions{
					Size:    iui.SizeXSmall,
					OnClick: func() { a.setAccent("") },
				})
			})
		})
		ui.Dynamic(func() {
			current := a.prefs.Get().Accent
			ui.Row().Style(s.Of(
				s.Direction(s.Horizontal), s.Width(s.Fill), s.Wrap(true),
				s.Align(s.Center), s.GapX(10), s.GapY(8),
			)).Children(func() {
				for _, seed := range accentSeeds {
					choice := seed
					selected := strings.EqualFold(current, choice.hex())
					btn := ui.ButtonBase().Label(choice.hex()).Tooltip(choice.hex()).Style(s.Of(
						s.Width(30), s.Height(30), s.Radius(iui.RadiusCapsule),
						s.Background(choice.Color), s.Align(s.Center), s.Justify(s.Center),
						s.BorderWidth(2), s.BorderColor(s.Transparent),
						s.When(selected, s.BorderColor(iui.BaseContent)),
						s.Hover(s.Scale(1.08)),
						settingsPoseMotion,
					))
					btn.OnClick(func() { a.setAccent(choice.hex()) })
					if selected {
						btn.Children(func() {
							iui.GlyphIcon(icons.MaterialCheck).Element(15).Style(s.Of(
								s.Width(15), s.Height(15), s.TextColor(choice.Ink),
							))
						})
					}
				}
			})
		})
	})
}

// settingsOpacityRow is the window opacity slider. IUF windows carry opacity
// everywhere (mobile hosts ignore it), so the slider applies live too.
func (a *App) settingsOpacityRow() {
	sig := ui.NewSignal(clampWindowOpacity(a.prefs.Peek().WindowOpacity))
	ui.Watch(sig.Get, func(v, _ float64) {
		if clampWindowOpacity(a.prefs.Peek().WindowOpacity) != v {
			a.setWindowOpacity(v)
		}
	})
	ui.Watch(func() float64 { return clampWindowOpacity(a.prefs.Get().WindowOpacity) }, func(v, _ float64) {
		if sig.Peek() != v {
			sig.Set(v)
		}
	})
	col := ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(12, 16), s.Gap(8)))
	col.Children(func() {
		ui.Row().Style(s.Of(
			s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center),
			s.Justify(s.SpaceBetween), s.Gap(12),
		)).Children(func() {
			ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(12))).Children(func() {
				iui.GlyphIcon(icons.MaterialTune).Element(20).Style(s.Of(s.Width(20), s.Height(20), s.TextColor(iui.Primary), s.NoShrink(true)))
				ui.Text(locales.SettingsWindowOpacity()).Style(settingsRowTitleStyle)
			})
			ui.Text(func() string {
				return fmt.Sprintf("%d%%", int(math.Round(clampWindowOpacity(a.prefs.Get().WindowOpacity)*100)))
			}).Style(settingsValueStyle)
		})
		sl := ui.Slider(sig, 0.1, 1)
		sl.Label(locales.SettingsWindowOpacity())
		sl.Style(s.Of(s.Width(s.Fill)))
	})
}

func settingsLanguageKey(tag string) string {
	if tag == "" {
		return "system"
	}
	return normalizeLanguageTag(tag)
}

// languageSettingsSection switches the interface language at runtime through
// IUF's App.SetLocale, persisted in preferences.
func (a *App) languageSettingsSection() {
	settingsSection(locales.Language(), func() {
		langSel := ui.NewSignal(settingsLanguageKey(a.prefs.Peek().Language))
		ui.Watch(langSel.Get, func(v, _ string) {
			tag := v
			if tag == "system" {
				tag = ""
			}
			if normalizeLanguageTag(a.prefs.Peek().Language) != tag {
				a.setLanguage(tag)
			}
		})
		ui.Watch(func() string { return settingsLanguageKey(a.prefs.Get().Language) }, func(v, _ string) {
			if langSel.Peek() != v {
				langSel.Set(v)
			}
		})
		settingsChoiceCard(iui.Icon{}, "", "", langSel, []iui.Tab{
			{Key: "zh-Hans", Label: "简体中文"},
			{Key: "en", Label: "English"},
			{Key: "system", Label: locales.LanguageFollowSystem()},
		})
	})
}

// connectionSettingsSection keeps the server URL controls, adds the
// connectivity self-check link, and leaves the IP override preference hook
// for connectivity.go.
func (a *App) connectionSettingsSection(c *ui.Context, serverDraft *ui.Signal[string]) {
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
						a.updatePrefs(func(p *Preferences) { p.Server = next })
						// The session outlives the server switch, as it does at
						// runtime; keep its recorded server in step so the token
						// still loads on the next launch.
						a.session.persist()
						showSnackbar(c, locales.SettingsServerApplied(next))
					},
				})
				iui.Button(locales.SettingsReset(), iui.ButtonOptions{
					Size: iui.SizeSmall,
					OnClick: func() {
						serverDraft.Set(network.DefaultServer)
						a.setServer(network.DefaultServer)
						a.updatePrefs(func(p *Preferences) { p.Server = network.DefaultServer })
						a.session.persist()
						showSnackbar(c, locales.SettingsServerApplied(network.DefaultServer))
					},
				})
			})
		})
		settingsLinkRow(locales.ConnectivitySelfCheck(), iui.GlyphIcon(icons.MaterialDns), a.openConnectivity)
	})
}

// generalSettingsSection holds the behavior preferences wired today: the tab
// the app opens on.
func (a *App) generalSettingsSection() {
	settingsSection(locales.SettingsCategoryGeneral(), func() {
		screenSel := a.settingsChoiceSignal(
			func(p Preferences) string { return p.DefaultScreen },
			func(p *Preferences, v string) { p.DefaultScreen = v },
		)
		settingsChoiceCard(iui.GlyphIcon(icons.MaterialSchedule), locales.SettingsDefaultScreen(), "", screenSel, []iui.Tab{
			{Key: DefaultScreenExplore, Label: locales.NavExplore()},
			{Key: DefaultScreenDashboard, Label: locales.NavDashboard()},
			{Key: DefaultScreenChat, Label: locales.NavMessages()},
			{Key: DefaultScreenAccount, Label: locales.NavAccount()},
		})
		exploreSel := a.settingsChoiceSignal(
			func(p Preferences) string { return p.ExploreMode },
			func(p *Preferences, v string) { p.ExploreMode = v },
		)
		settingsChoiceCard(iui.GlyphIcon(icons.MaterialExplore), locales.ExplorePreferred(), "", exploreSel, []iui.Tab{
			{Key: string(network.TimelinePersonalized), Label: locales.ExploreModePersonalized()},
			{Key: string(network.TimelineTop), Label: locales.ExploreModeTop()},
			{Key: string(network.TimelineLatest), Label: locales.ExploreModeLatest()},
		})
		linkSel := a.settingsChoiceSignal(
			func(p Preferences) string { return p.LinkCollapseMode },
			func(p *Preferences, v string) { p.LinkCollapseMode = v },
		)
		settingsChoiceCard(iui.GlyphIcon(icons.MaterialLink), locales.SettingsLinkCollapseMode(), "", linkSel, []iui.Tab{
			{Key: "expand", Label: locales.SettingsLinkCollapseModeExpand()},
			{Key: "collapse", Label: locales.SettingsLinkCollapseModeCollapse()},
		})
	})
}

// notificationsSettingsSection links to the notification preferences that
// live with the signed-in account.
func (a *App) notificationsSettingsSection() {
	settingsSection(locales.NotificationsTitle(), func() {
		settingsLinkRow(locales.NotificationPreferences(), iui.GlyphIcon(icons.MaterialNotifications), a.openAccountSettings)
	})
}

// storageSettingsSection holds the cache clear action. Clearing drops the
// app's query and sticker caches and the image cache.
func (a *App) storageSettingsSection(clearOpen *ui.Signal[bool]) {
	settingsSection(locales.SettingsStorage(), func() {
		settingsLinkRowSub(locales.SettingsClearCache(), locales.SettingsStorageDescription(), iui.GlyphIcon(icons.MaterialDeleteSweep), func() {
			clearOpen.Set(true)
		})
	})
}
