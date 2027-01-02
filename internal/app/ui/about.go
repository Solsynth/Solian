package ui

import (
	"fmt"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"

	"solian/locales"

	"src.solsynth.dev/islandui/iuf/blueprints/iui"
	"src.solsynth.dev/islandui/iuf/icons"
	"src.solsynth.dev/islandui/iuf/licenses"
	s "src.solsynth.dev/islandui/iuf/style"
	"src.solsynth.dev/islandui/iuf/ui"
)

const (
	appBundleID            = "dev.solsynth.solian.next"
	solianWebsiteURL       = "https://solian.app"
	solianPrivacyURL       = "https://solsynth.dev/terms/privacy-policy"
	solianUserAgreementURL = "https://solsynth.dev/terms/user-agreement"
	solianLicenseURL       = "https://github.com/Solsynth/Solian/blob/v3/LICENSE.txt"
	solianContactMail      = "lily@solsynth.dev"
	solianDonateURL        = "https://afdian.com/@littlesheep"
)

// aboutPage renders the remastered About screen, matching the original
// Solian v3 layout: left-aligned hero, tonal facts cards without row
// dividers, external vs in-app link glyphs, and a quiet copyright footer.
func (a *App) aboutPage(wide func() bool) {
	c := ui.Current()
	licenseCount := len(licenses.All())

	page := ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Height(s.Fill),
	))
	page.Children(func() {
		a.subPageHeader(locales.AboutTitle(), iui.Icon{}, nil)

		host := ui.Box().Style(s.Of(s.Grow(1), s.Width(s.Fill), s.MinHeight(0), s.Align(s.Center)))
		host.Children(func() {
			col := ui.Column().Style(s.Of(
				s.Width(s.Fill), s.MaxWidth(640), s.Height(s.Fill), s.MinHeight(0),
				s.PaddingX(16),
			))
			col.Children(func() {
				sv := iui.ScrollView(iui.ScrollOptions{Extent: 24, Color: iui.Base100}, func() {
					ui.Column().Style(s.Of(
						s.Width(s.Fill), s.Padding(8, 0, 36+a.bottomNavClearance(c), 0),
					)).Children(func() {
						aboutHero()

						aboutSectionLabel(locales.AboutAppInfo())
						aboutCard(func() {
							aboutInfoRow(icons.MaterialTag, locales.AboutVersionLabel(), appVersion, false, nil)
							if strings.TrimSpace(a.session.Server) != "" {
								aboutInfoRow(icons.MaterialDns, locales.AboutServer(), a.session.Server, true, c)
							}
							aboutInfoRow(icons.MaterialInventory2, locales.AboutPackageName(), appBundleID, true, c)
							aboutInfoRow(
								icons.MaterialInfo,
								locales.AboutRuntime(),
								fmt.Sprintf("%s (%s/%s)", runtime.Version(), runtime.GOOS, runtime.GOARCH),
								false,
								nil,
							)
						})

						aboutSectionLabel(locales.AboutLinks())
						aboutCard(func() {
							aboutLinkRow(icons.MaterialPublic, locales.AboutWebsite(), "", true, func() {
								c.OpenURL(solianWebsiteURL)
							})
							aboutLinkRow(icons.MaterialPrivacyTip, locales.AboutPrivacyPolicy(), "", true, func() {
								c.OpenURL(solianPrivacyURL)
							})
							aboutLinkRow(icons.MaterialDescription, locales.TermsLink(), "", true, func() {
								c.OpenURL(solianUserAgreementURL)
							})
							aboutLinkRow(
								icons.MaterialCode,
								locales.AboutOpenSourceLicenses(),
								locales.AboutLicensesSummary(licenseCount),
								false,
								a.openAboutLicenses,
							)
						})

						aboutSectionLabel(locales.AboutDeveloper())
						aboutCard(func() {
							aboutLinkRow(icons.MaterialMail, locales.AboutContactUs(), solianContactMail, true, func() {
								c.OpenURL("mailto:" + solianContactMail)
							})
							aboutLinkRow(icons.MaterialCopyright, locales.AboutLicense(), locales.AboutLicenseContent(), true, func() {
								c.OpenURL(solianLicenseURL)
							})
							if runtime.GOOS != "darwin" && runtime.GOOS != "ios" {
								aboutLinkRow(icons.MaterialFavorite, locales.AboutDonate(), locales.AboutDonateDescription(), true, func() {
									c.OpenURL(solianDonateURL)
								})
							}
						})

						ui.Column().Style(s.Of(
							s.Width(s.Fill), s.Padding(28, 12, 8, 12), s.Gap(4), s.Align(s.Center),
						)).Children(func() {
							year := strconv.Itoa(time.Now().Year())
							ui.Text(locales.AboutCopyright(year)).Style(s.Of(
								s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Faint), s.TextAlign(s.Center),
							))
							ui.Text(locales.AboutMadeWith()).Style(s.Of(
								s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Faint), s.TextAlign(s.Center),
							))
						})
					})
				})
				sv.Style(s.Of(s.Grow(1), s.MinHeight(0)))
			})
		})
	})
}

func aboutHero() {
	ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Padding(12, 8, 8, 8), s.Gap(12), s.Align(s.Start),
	)).Children(func() {
		ui.Box().Style(s.Of(
			s.Width(84), s.Height(84), s.Radius(22),
			s.Background(iui.Primary), s.Align(s.Center), s.Justify(s.Center),
		)).Children(func() {
			iui.SVGIcon(solianMark).Element(52).Style(s.Of(
				s.Width(52), s.Height(52), s.TextColor(iui.PrimaryContent),
			))
		})
		ui.Column().Style(s.Of(s.Gap(3))).Children(func() {
			ui.Text("Solian").Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(26), s.FontWeight(s.Bold),
				s.TextColor(iui.BaseContent), s.LetterSpacing(-0.4),
			))
			ui.Text(locales.AboutVersion(appVersion)).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(13.5), s.TextColor(iui.Dim),
			))
		})
		ui.Text(locales.AboutDescription()).Style(s.Of(
			s.Font(iui.FontSans), s.FontSize(14), s.LineHeight(1.5),
			s.TextColor(iui.Dim),
		))
	})
}

func aboutSectionLabel(text string) {
	ui.Text(strings.ToUpper(text)).Style(s.Of(
		s.Font(iui.FontSans), s.FontSize(11.5), s.FontWeight(s.Bold),
		s.LetterSpacing(1.0), s.TextColor(iui.Dim),
		s.Padding(20, 12, 8, 12),
	))
}

func aboutCard(body func()) {
	ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Radius(iui.RadiusCard), s.Background(iui.CardBg),
		s.Padding(6, 0), s.Overflow(s.Clip),
	)).Children(body)
}

func aboutInfoRow(glyph rune, label, value string, copyable bool, c *ui.Context) {
	ui.Row().Style(s.Of(
		s.Direction(s.Horizontal), s.Width(s.Fill), s.Padding(11, 16), s.Gap(12),
		s.Align(s.Start),
	)).Children(func() {
		iui.GlyphIcon(glyph).Element(20).Style(s.Of(
			s.Width(20), s.Height(20), s.TextColor(iui.Dim), s.MarginTop(2), s.NoShrink(true),
		))
		ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(2))).Children(func() {
			ui.Text(label).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(12.5), s.TextColor(iui.Dim),
			))
			ui.Text(value).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(14), s.LineHeight(1.4),
				s.TextColor(iui.BaseContent),
			))
		})
		if copyable && c != nil {
			btn := ui.ButtonBase().Label(locales.CopyToClipboardTooltip()).Tooltip(locales.CopyToClipboardTooltip()).Style(s.Of(
				s.Width(30), s.Height(30), s.Radius(iui.RadiusCapsule),
				s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true),
				s.Background(s.Transparent), s.TextColor(iui.Dim),
				s.Hover(s.Background(iui.PillBg), s.TextColor(iui.BaseContent)),
				s.Pressed(s.Scale(0.94)),
				iui.ButtonMotion,
			))
			btn.OnClick(func() {
				c.WriteClipboard(value)
				showSnackbar(c, locales.CopiedToClipboard())
			})
			btn.Children(func() {
				iui.GlyphIcon(icons.MaterialContentCopy).Element(16).Style(s.Of(s.Width(16), s.Height(16)))
			})
		}
	})
}

func aboutLinkRow(glyph rune, title, subtitle string, external bool, onClick func()) {
	minH := float32(48)
	if subtitle != "" {
		minH = 60
	}
	btn := ui.ButtonBase().Label(title).Style(s.Of(
		s.Direction(s.Horizontal), s.Width(s.Fill), s.MinHeight(minH),
		s.Padding(10, 16), s.Gap(14), s.Align(s.Center),
		s.Background(s.Transparent),
		s.Hover(s.Background(iui.CardBgHover)),
		s.Pressed(s.Background(iui.PillBg)),
		iui.CardMotion,
	))
	if onClick != nil {
		btn.OnClick(onClick)
	}
	btn.Children(func() {
		iui.GlyphIcon(glyph).Element(20).Style(s.Of(
			s.Width(20), s.Height(20), s.TextColor(iui.Primary), s.NoShrink(true),
		))
		ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(2))).Children(func() {
			ui.Text(title).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(14), s.FontWeight(s.Medium),
				s.TextColor(iui.BaseContent),
			))
			if subtitle != "" {
				ui.Text(subtitle).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(12.5), s.LineHeight(1.35),
					s.TextColor(iui.Dim),
				))
			}
		})
		trail := icons.MaterialChevronRight
		if external {
			trail = icons.MaterialOpenInNew
		}
		iui.GlyphIcon(trail).Element(18).Style(s.Of(
			s.Width(18), s.Height(18), s.TextColor(iui.Faint), s.NoShrink(true),
		))
	})
}

// licensesPage renders the searchable list of open-source dependencies and
// bundled assets returned by iuf/licenses. Selecting a row expands its full
// license text with copy and source-link actions.
func (a *App) licensesPage(wide func() bool) {
	c := ui.Current()
	all := licenses.All()
	query := ui.NewSignal("")
	expanded := ui.NewSignal("")
	filtered := ui.NewSignalFunc(all, slices.Equal)
	ui.Watch(query.Get, func(q, _ string) {
		filtered.Set(licenses.Search(all, q))
	})

	page := ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Height(s.Fill),
	))
	page.Children(func() {
		a.subPageHeader(locales.AboutOpenSourceLicenses(), iui.GlyphIcon(icons.MaterialCode), nil)

		host := ui.Box().Style(s.Of(s.Grow(1), s.Width(s.Fill), s.MinHeight(0), s.Align(s.Center)))
		host.Children(func() {
			col := ui.Column().Style(s.Of(
				s.Width(s.Fill), s.MaxWidth(720), s.Height(s.Fill), s.MinHeight(0),
				s.PaddingX(16),
			))
			col.Children(func() {
				sv := iui.ScrollView(iui.ScrollOptions{Extent: 24, Color: iui.Base100}, func() {
					ui.Column().Style(s.Of(
						s.Width(s.Fill), s.Gap(12), s.Padding(8, 0, 36+a.bottomNavClearance(c), 0),
					)).Children(func() {
						// Header summary + search input.
						ui.Column().Style(s.Of(
							s.Width(s.Fill), s.Gap(10), s.Padding(4, 4, 4, 4),
						)).Children(func() {
							ui.Row().Style(s.Of(
								s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8),
							)).Children(func() {
								ui.Text("Solian · " + locales.AboutVersion(appVersion)).Style(s.Of(
									s.Font(iui.FontSans), s.FontSize(13), s.FontWeight(s.Semibold),
									s.TextColor(iui.BaseContent),
								))
								ui.Text(locales.AboutLicensesSummary(len(all))).Style(s.Of(
									s.Font(iui.FontSans), s.FontSize(12.5), s.TextColor(iui.Dim),
								))
							})
							iui.TextField(query, iui.FieldOptions{
								Placeholder: locales.AboutLicensesSearchPlaceholder(),
								Size:        iui.FieldMedium,
							})
						})

						ui.Show(func() bool { return len(filtered.Get()) == 0 }, func() {
							ui.Box().Style(s.Of(s.Width(s.Fill), s.Padding(24, 0), iui.ContentMotion, s.Enter(s.Opacity(0)))).Children(func() {
								iui.EmptyState(iui.EmptyStateOptions{
									Icon:  iui.GlyphIcon(icons.MaterialSearch),
									Title: locales.SearchNoResults(),
								})
							})
						})
						ui.Show(func() bool { return len(filtered.Get()) > 0 }, func() {
							ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(6))).Children(func() {
								ui.For(filtered, func(e licenses.Entry) string {
									return e.Name
								}, func(e licenses.Entry) {
									licenseRowCard(c, e, expanded)
								})
							})
						})
					})
				})
				sv.Style(s.Of(s.Grow(1), s.MinHeight(0)))
			})
		})
	})
}

func licenseRowCard(c *ui.Context, entry licenses.Entry, expanded *ui.Signal[string]) {
	isOpen := func() bool { return expanded.Get() == entry.Name }

	ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Radius(iui.RadiusCard), s.Background(iui.CardBg),
		s.Overflow(s.Clip),
	)).Children(func() {
		head := ui.ButtonBase().Label(entry.Name).Style(s.Of(
			s.Direction(s.Horizontal), s.Width(s.Fill), s.Padding(12, 16), s.Gap(12),
			s.Align(s.Center), s.Background(s.Transparent),
			s.Hover(s.Background(iui.CardBgHover)),
			s.Pressed(s.Background(iui.PillBg)),
			iui.CardMotion,
		))
		head.OnClick(func() {
			if expanded.Peek() == entry.Name {
				expanded.Set("")
			} else {
				expanded.Set(entry.Name)
			}
		})
		head.Children(func() {
			ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(2))).Children(func() {
				ui.Text(entry.Name).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(14), s.FontWeight(s.Semibold),
					s.TextColor(iui.BaseContent), s.SingleLine(true),
				))
				if entry.Version != "" {
					ui.Text(entry.Version).Style(s.Of(
						s.Font(iui.FontMono), s.FontSize(11.5),
						s.TextColor(iui.Faint), s.SingleLine(true),
					))
				}
			})
			if entry.License != "" {
				ui.Box().Style(s.Of(
					s.Radius(iui.RadiusCapsule), s.Background(iui.PillBg),
					s.Padding(3, 10), s.NoShrink(true),
				)).Children(func() {
					ui.Text(entry.License).Style(s.Of(
						s.Font(iui.FontMono), s.FontSize(11), s.FontWeight(s.Medium),
						s.TextColor(iui.Dim), s.NoWrap(true),
					))
				})
			}
			iui.GlyphIcon(icons.MaterialChevronRight).Element(18).Style(s.Of(
				s.Width(18), s.Height(18), s.TextColor(iui.Faint), s.NoShrink(true),
				s.When(isOpen, s.Rotate(90)),
				iui.ButtonMotion,
			))
		})

		ui.Show(isOpen, func() {
			ui.Column().Style(s.Of(
				s.Width(s.Fill), s.Padding(0, 16, 14, 16), s.Gap(10),
				iui.ContentMotion,
				s.Enter(s.Opacity(0), s.Y(-4)),
				s.Exit(s.Opacity(0), s.Y(-4)),
			)).Children(func() {
				if entry.URL != "" || entry.Text != "" {
					ui.Row().Style(s.Of(
						s.Direction(s.Horizontal), s.Gap(8), s.Align(s.Center), s.Wrap(true),
					)).Children(func() {
						if entry.URL != "" {
							licenseActionPill(icons.MaterialOpenInNew, locales.AboutLicensesOpenSource(), func() {
								c.OpenURL(entry.URL)
							})
						}
						if entry.Text != "" {
							licenseActionPill(icons.MaterialContentCopy, locales.AboutLicensesCopy(), func() {
								c.WriteClipboard(entry.Text)
								showSnackbar(c, locales.CopiedToClipboard())
							})
						}
					})
				}
				bodyText := entry.Text
				bodyColor := iui.Dim
				bodyFont := iui.FontMono
				if bodyText == "" {
					bodyText = locales.AboutLicensesNoText()
					bodyColor = iui.Faint
					bodyFont = iui.FontSans
				}
				ui.Box().Style(s.Of(
					s.Width(s.Fill), s.Radius(12), s.Background(iui.Base100),
					s.Padding(12),
				)).Children(func() {
					ui.Text(bodyText).Style(s.Of(
						s.Font(bodyFont), s.FontSize(11.5), s.LineHeight(1.5),
						s.TextColor(bodyColor), s.Width(s.Fill),
					))
				})
			})
		})
	})
}

func licenseActionPill(glyph rune, label string, onClick func()) {
	btn := ui.ButtonBase().Label(label).Style(s.Of(
		s.Direction(s.Horizontal), s.Height(30), s.Padding(0, 12), s.Gap(6),
		s.Radius(iui.RadiusCapsule), s.Align(s.Center),
		s.Background(iui.PillBg), s.TextColor(iui.BaseContent),
		s.Hover(s.Background(iui.Base300)),
		s.Pressed(s.Scale(0.96)),
		iui.ButtonMotion,
	))
	btn.OnClick(onClick)
	btn.Children(func() {
		iui.GlyphIcon(glyph).Element(14).Style(s.Of(s.Width(14), s.Height(14)))
		ui.Text(label).Style(s.Of(
			s.Font(iui.FontSans), s.FontSize(12), s.FontWeight(s.Medium), s.NoWrap(true),
		))
	})
}
