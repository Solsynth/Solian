package app

import (
	"context"
	"fmt"
	"strings"

	"solian/assets"
	"solian/internal/network"
	"solian/locales"

	"src.solsynth.dev/islandui/iuf/blueprints/iui"
	"src.solsynth.dev/islandui/iuf/icons"
	s "src.solsynth.dev/islandui/iuf/style"
	"src.solsynth.dev/islandui/iuf/ui"
)

// Paths for the account check-in and social credits pages. They live under
// the nested account section, as Solian's other account/me pages do.
const (
	pathCheckIn = "/account/me/check-in"
	pathCredits = "/account/me/credits"
)

// CheckInSource optionally supplies the signed-in account's daily check-in
// status and draw, including the versioned report, captcha token and
// backdated draw parameters the server accepts.
type CheckInSource interface {
	GetCheckInStatus(ctx context.Context, version int) (*network.CheckInResult, error)
	PerformCheckIn(ctx context.Context, req network.CheckInRequest) (*network.CheckInResult, error)
}

// CreditsSource optionally supplies the signed-in account's social-credit
// score and paged history.
type CreditsSource interface {
	GetSocialCredits(ctx context.Context) (float64, error)
	ListCreditHistory(ctx context.Context, offset, take int) ([]network.SocialCreditRecord, int, error)
}

// Compile-time proof that the real client backs the account-events pages.
var (
	_ CheckInSource = (*network.Client)(nil)
	_ CreditsSource = (*network.Client)(nil)
)

const creditsHistoryPageSize = 20

// openCheckIn pushes the Fortune Shrine check-in page.
func (a *App) openCheckIn() { a.pushRoute(pathCheckIn) }

// openCredits pushes the social-credit score and history page.
func (a *App) openCredits() { a.pushRoute(pathCredits) }

func checkInLevelColor(level int) s.Color {
	switch level {
	case 0:
		return iui.Faint
	case 1:
		return iui.Secondary
	case 2:
		return iui.Info
	case 3:
		return iui.Warning
	case 4:
		return iui.Success
	default:
		return iui.Primary
	}
}

// checkInPage renders Solian's CheckInScreen: today's draw, its fortune report
// and tips, with a draw action that refreshes the status from the server.
func (a *App) checkInPage(wide func() bool) {
	c := ui.Current()
	src, hasSource := a.session.source.(CheckInSource)
	authed := strings.TrimSpace(a.session.token) != "" || (hasSource && a.session.source != nil && isStubSource(a.session.source))
	canFetch := hasSource && authed

	result := ui.NewSignalFunc[*network.CheckInResult](nil, nil)
	loading := ui.NewSignal(canFetch)
	loaded := ui.NewSignal(false)
	errMsg := ui.NewSignal("")
	checkingIn := ui.NewSignal(false)
	reload := ui.NewSignal(0)

	ctx, cancel := context.WithCancel(context.Background())
	ui.OnCleanup(cancel)

	statusGen := 0
	loadStatus := func() {
		if !canFetch {
			return
		}
		statusGen++
		gen := statusGen
		if !loaded.Peek() {
			loading.Set(true)
		}
		errMsg.Set("")
		go func() {
			res, err := src.GetCheckInStatus(ctx, network.CheckInVersionAI)
			c.Post(func() {
				if gen != statusGen {
					return
				}
				loading.Set(false)
				if err != nil {
					if result.Peek() == nil {
						errMsg.Set(err.Error())
					} else {
						showSnackbar(c, err.Error())
					}
					return
				}
				loaded.Set(true)
				if res == nil {
					result.Set(nil)
					return
				}
				cp := *res
				result.Set(&cp)
			})
		}()
	}

	perform := func() {
		if !canFetch || checkingIn.Peek() {
			return
		}
		checkingIn.Set(true)
		go func() {
			res, err := src.PerformCheckIn(ctx, network.CheckInRequest{Version: network.CheckInVersionAI})
			c.Post(func() {
				checkingIn.Set(false)
				if err != nil {
					showSnackbar(c, err.Error())
					return
				}
				if res != nil {
					cp := *res
					result.Set(&cp)
					loaded.Set(true)
					errMsg.Set("")
				}
				// Re-read today's status so the page reflects the server state.
				reload.Set(reload.Peek() + 1)
			})
		}()
	}

	ui.Effect(func() {
		_ = reload.Get()
		loadStatus()
	})

	page := ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Height(s.Fill), s.Background(iui.Base100),
	))
	page.Children(func() {
		a.subPageHeader(locales.CheckIn(), iui.GlyphIcon(icons.MaterialTempleBuddhist), func() {
			if canFetch {
				headerIcon(locales.Refresh(), iui.GlyphIcon(icons.MaterialRefresh), func() {
					reload.Set(reload.Peek() + 1)
				})
			}
		})

		host := ui.Box().Style(s.Of(s.Grow(1), s.Width(s.Fill), s.MinHeight(0), s.Align(s.Center)))
		host.Children(func() {
			feedColumn(func() {
				if !canFetch {
					title := locales.SignIn()
					if authed {
						title = locales.CheckIn()
					}
					iui.EmptyState(iui.EmptyStateOptions{
						Icon:  iui.GlyphIcon(icons.MaterialTempleBuddhist),
						Title: title,
						Body:  locales.CheckInNoneHint(),
						Action: func() {
							if authed {
								return
							}
							iui.ButtonPrimary(locales.SignIn(), iui.ButtonOptions{
								Size:    iui.SizeSmall,
								OnClick: a.openLogin,
							})
						},
					})
					return
				}

				sv := iui.ScrollView(iui.ScrollOptions{Extent: 28, Color: iui.Base100}, func() {
					ui.Column().Style(s.Of(
						s.Width(s.Fill), s.Padding(4, 0, 32, 0), s.Gap(14),
					)).Children(func() {
						ui.Dynamic(func() {
							switch {
							case loading.Get() && result.Get() == nil:
								iui.LoadingSkeleton(iui.SkeletonOptions{Variant: iui.SkeletonFeed, Rows: 3})
							case errMsg.Get() != "" && result.Get() == nil:
								iui.EmptyState(iui.EmptyStateOptions{
									Icon:  iui.GlyphIcon(icons.MaterialWarning),
									Title: locales.FailedLoad(),
									Body:  errMsg.Get(),
									Action: func() {
										iui.ButtonPrimary(locales.Retry(), iui.ButtonOptions{
											Size:    iui.SizeSmall,
											OnClick: loadStatus,
										})
									},
								})
							default:
								res := result.Get()
								if res == nil {
									iui.EmptyState(iui.EmptyStateOptions{
										Icon:  iui.GlyphIcon(icons.MaterialLocalFireDepartment),
										Title: locales.CheckInNone(),
										Body:  locales.CheckInNoneHint(),
										Action: func() {
											iui.ButtonPrimary(locales.CheckIn(), iui.ButtonOptions{
												Size:     iui.SizeSmall,
												Disabled: checkingIn.Get(),
												OnClick:  perform,
											})
										},
									})
									return
								}
								a.checkInResultCard(c, *res)
							}
						})
					})
				})
				sv.Style(s.Of(s.Grow(1), s.MinHeight(0)))
			})
		})
	})
}

// checkInResultCard renders one check-in draw: tier stamp, report verse and
// guidance, lucky attributes, and the positive/negative tips.
func (a *App) checkInResultCard(c *ui.Context, res network.CheckInResult) {
	ink := checkInLevelColor(res.Level)
	ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Padding(20), s.Gap(14),
		s.Radius(iui.RadiusCard), s.Background(iui.CardBg),
		s.BorderWidth(1), s.BorderColor(ink.Alpha(0.26)),
	)).Children(func() {
		ui.Column().Style(s.Of(s.Width(s.Fill), s.Align(s.Center), s.Gap(8))).Children(func() {
			if bm := assets.CheckInStamp(res.Level); bm != nil {
				ui.Box().Style(s.Of(
					s.Width(88), s.Height(88), s.Radius(44), s.NoShrink(true),
					s.Background(ink.Alpha(0.12)), s.Align(s.Center), s.Justify(s.Center),
				)).Children(func() {
					ui.Image(bm).Fit(ui.Contain).Style(s.Of(s.Width(72), s.Height(72)))
				})
			}
			ui.Text(checkInLevelTitle(res.Level)).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(22), s.FontWeight(s.Bold),
				s.TextColor(ink), s.TextAlign(s.Center),
			))
			if !res.CreatedAt.IsZero() {
				ui.Text(absoluteTime(c.Locale(), res.CreatedAt)).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Dim),
					s.TextAlign(s.Center),
				))
			}
		})

		report := res.FortuneReport
		if report != nil {
			ui.Text(locales.CheckInTodayOracle()).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(13), s.FontWeight(s.Bold),
				s.TextColor(iui.Primary), s.TextAlign(s.Center), s.Width(s.Fill),
			))
			if poem := strings.TrimSpace(report.Poem); poem != "" {
				ui.Text(poem).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(18), s.FontWeight(s.Semibold),
					s.LineHeight(1.7), s.TextColor(iui.BaseContent), s.TextAlign(s.Center),
					s.Width(s.Fill),
				))
			}
			if summary := strings.TrimSpace(report.Summary); summary != "" {
				ui.Text(summary).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(14), s.LineHeight(1.6),
					s.TextColor(iui.BaseContent), s.TextAlign(s.Center), s.Width(s.Fill),
				))
			}
			if detail := strings.TrimSpace(report.SummaryDetail); detail != "" {
				ui.Text(detail).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(13), s.LineHeight(1.55),
					s.TextColor(iui.Dim), s.TextAlign(s.Center), s.Width(s.Fill),
				))
			}

			ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(8))).Children(func() {
				checkInReportLine(iui.GlyphIcon(icons.MaterialPalette), strings.TrimSpace(report.LuckyColor))
				checkInReportLine(iui.GlyphIcon(icons.MaterialLocationOn), strings.TrimSpace(report.LuckyDirection))
				checkInReportLine(iui.GlyphIcon(icons.MaterialSchedule), strings.TrimSpace(report.LuckyTime))
				checkInReportLine(iui.GlyphIcon(icons.MaterialKey), strings.TrimSpace(report.LuckyItem))
				checkInReportLine(iui.GlyphIcon(icons.MaterialAutoFixHigh), strings.TrimSpace(report.LuckyAction))
				checkInReportLine(iui.GlyphIcon(icons.MaterialBlock), strings.TrimSpace(report.AvoidAction))
			})
			if ritual := strings.TrimSpace(report.Ritual); ritual != "" {
				ui.Column().Style(s.Of(
					s.Width(s.Fill), s.Padding(14), s.Gap(6), s.Radius(12),
					s.Background(iui.PrimarySoft),
				)).Children(func() {
					ui.Text(locales.CheckInTodayOracle()).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(12), s.FontWeight(s.Bold),
						s.TextColor(iui.Primary),
					))
					ui.Text(ritual).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(13.5), s.LineHeight(1.6),
						s.TextColor(iui.BaseContent),
					))
				})
			}
		} else {
			ui.Text(locales.CheckInReportPending()).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(13), s.LineHeight(1.5),
				s.TextColor(iui.Dim), s.TextAlign(s.Center), s.Width(s.Fill),
			))
		}

		if len(res.Tips) > 0 {
			ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(8))).Children(func() {
				for _, tip := range res.Tips {
					title := strings.TrimSpace(tip.Title)
					content := strings.TrimSpace(tip.Content)
					if title == "" && content == "" {
						continue
					}
					icon := iui.GlyphIcon(icons.MaterialThumbDown)
					ink := iui.Error
					if tip.IsPositive {
						icon = iui.GlyphIcon(icons.MaterialThumbUp)
						ink = iui.Success
					}
					ui.Row().Style(s.Of(
						s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Start), s.Gap(10),
						s.Padding(10, 12), s.Radius(12), s.Background(iui.Base200),
					)).Children(func() {
						icon.Element(18).Style(s.Of(
							s.Width(18), s.Height(18), s.TextColor(ink), s.NoShrink(true),
						))
						ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(2))).Children(func() {
							if title != "" {
								ui.Text(title).Style(s.Of(
									s.Font(iui.FontSans), s.FontSize(13), s.FontWeight(s.Semibold),
									s.TextColor(iui.BaseContent),
								))
							}
							if content != "" {
								ui.Text(content).Style(s.Of(
									s.Font(iui.FontSans), s.FontSize(12), s.LineHeight(1.4),
									s.TextColor(iui.Dim),
								))
							}
						})
					})
				}
			})
		}
	})
}

func checkInReportLine(icon iui.Icon, value string) {
	if value == "" {
		return
	}
	ui.Row().Style(s.Of(
		s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(10),
	)).Children(func() {
		ui.Box().Style(s.Of(
			s.Width(28), s.Height(28), s.Radius(8), s.NoShrink(true),
			s.Background(iui.PrimarySoft), s.Align(s.Center), s.Justify(s.Center),
		)).Children(func() {
			icon.Element(16).Style(s.Of(s.Width(16), s.Height(16), s.TextColor(iui.Primary)))
		})
		ui.Text(value).Style(s.Of(
			s.Font(iui.FontSans), s.FontSize(13.5), s.TextColor(iui.BaseContent),
			s.Grow(1), s.MinWidth(0),
		))
	})
}

func socialCreditsTier(score float64) (string, s.Color) {
	switch {
	case score < 100:
		return locales.SocialCreditsPoor(), iui.Error
	case score < 150:
		return locales.SocialCreditsNormal(), iui.Dim
	case score < 200:
		return locales.SocialCreditsGood(), iui.Primary
	default:
		return locales.SocialCreditsExcellent(), iui.Primary
	}
}

func formatCreditDelta(v float64) string {
	if v > 0 {
		return fmt.Sprintf("+%g", v)
	}
	return fmt.Sprintf("%g", v)
}

// creditsPage renders Solian's social credits view: the 0–200 score with its
// tier scale and the paged social-credit history.
func (a *App) creditsPage(wide func() bool) {
	c := ui.Current()
	src, hasSource := a.session.source.(CreditsSource)
	authed := strings.TrimSpace(a.session.token) != "" || (hasSource && a.session.source != nil && isStubSource(a.session.source))
	canFetch := hasSource && authed

	score := ui.NewSignalFunc[*float64](nil, nil)
	summaryLoading := ui.NewSignal(canFetch)
	summaryErr := ui.NewSignal("")

	records := ui.NewSignalFunc[[]network.SocialCreditRecord](nil, nil)
	historyLoading := ui.NewSignal(canFetch)
	historyErr := ui.NewSignal("")
	loadingMore := ui.NewSignal(false)
	hasMore := ui.NewSignal(false)
	offset := ui.NewSignal(0)

	infoOpen := ui.NewSignal(false)
	reload := ui.NewSignal(0)

	ctx, cancel := context.WithCancel(context.Background())
	ui.OnCleanup(cancel)

	summaryGen := 0
	loadSummary := func() {
		if !canFetch {
			return
		}
		summaryGen++
		gen := summaryGen
		summaryLoading.Set(true)
		summaryErr.Set("")
		go func() {
			value, err := src.GetSocialCredits(ctx)
			c.Post(func() {
				if gen != summaryGen {
					return
				}
				summaryLoading.Set(false)
				if err != nil {
					if score.Peek() == nil {
						summaryErr.Set(err.Error())
					} else {
						showSnackbar(c, err.Error())
					}
					return
				}
				cp := value
				score.Set(&cp)
			})
		}()
	}

	historyGen := 0
	loadHistory := func(off int, appendMode bool) {
		if !canFetch {
			return
		}
		if appendMode {
			if loadingMore.Peek() || !hasMore.Peek() {
				return
			}
			loadingMore.Set(true)
		} else {
			historyLoading.Set(true)
			historyErr.Set("")
			loadingMore.Set(false)
		}
		historyGen++
		gen := historyGen
		go func() {
			list, total, err := src.ListCreditHistory(ctx, off, creditsHistoryPageSize)
			c.Post(func() {
				if gen != historyGen {
					return
				}
				historyLoading.Set(false)
				loadingMore.Set(false)
				if err != nil {
					if appendMode {
						showSnackbar(c, err.Error())
						return
					}
					historyErr.Set(err.Error())
					return
				}
				if appendMode {
					next := append(append([]network.SocialCreditRecord(nil), records.Peek()...), list...)
					records.Set(next)
				} else {
					records.Set(list)
				}
				offset.Set(off + len(list))
				if total > 0 {
					hasMore.Set(off+len(list) < total)
				} else {
					hasMore.Set(len(list) == creditsHistoryPageSize)
				}
			})
		}()
	}

	ui.Effect(func() {
		_ = reload.Get()
		loadSummary()
		loadHistory(0, false)
	})

	page := ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Height(s.Fill), s.Background(iui.Base100),
	))
	page.Children(func() {
		a.subPageHeader(locales.SocialCreditsTitle(), iui.FilledGlyphIcon(icons.MaterialStar), func() {
			if canFetch {
				headerIcon(locales.Refresh(), iui.GlyphIcon(icons.MaterialRefresh), func() {
					reload.Set(reload.Peek() + 1)
				})
			}
		})

		host := ui.Box().Style(s.Of(s.Grow(1), s.Width(s.Fill), s.MinHeight(0), s.Align(s.Center)))
		host.Children(func() {
			feedColumn(func() {
				if !canFetch {
					title := locales.SignIn()
					if authed {
						title = locales.SocialCreditsTitle()
					}
					iui.EmptyState(iui.EmptyStateOptions{
						Icon:  iui.FilledGlyphIcon(icons.MaterialStar),
						Title: title,
						Body:  locales.SocialCreditsDescription(),
						Action: func() {
							if authed {
								return
							}
							iui.ButtonPrimary(locales.SignIn(), iui.ButtonOptions{
								Size:    iui.SizeSmall,
								OnClick: a.openLogin,
							})
						},
					})
					return
				}

				sv := iui.ScrollView(iui.ScrollOptions{Extent: 28, Color: iui.Base100}, func() {
					ui.Column().Style(s.Of(
						s.Width(s.Fill), s.Padding(4, 0, 32, 0), s.Gap(14),
					)).Children(func() {
						ui.Dynamic(func() {
							creditsSummaryCard(score, summaryLoading, summaryErr, func() {
								reload.Set(reload.Peek() + 1)
							}, func() { infoOpen.Set(true) })
						})
						ui.Dynamic(func() {
							creditsHistoryList(c, records, historyLoading, historyErr, hasMore, loadingMore, offset,
								func(off int) { loadHistory(off, true) },
								func() { reload.Set(reload.Peek() + 1) })
						})
					})
				})
				sv.Style(s.Of(s.Grow(1), s.MinHeight(0)))
			})
		})
	})

	iui.Dialog(infoOpen, iui.DialogOptions{
		Title:      locales.SocialCreditsTitle(),
		CloseLabel: locales.Close(),
		MaxWidth:   460,
	}, func() {
		ui.Text(locales.SocialCreditsDescription()).Style(s.Of(
			s.Font(iui.FontSans), s.FontSize(14), s.LineHeight(1.5),
			s.TextColor(iui.BaseContent), s.Padding(16, 20, 20, 20),
		))
	})
}

func creditsSummaryCard(
	score *ui.Signal[*float64],
	loading *ui.Signal[bool],
	errMsg *ui.Signal[string],
	onRetry func(),
	onInfo func(),
) {
	if loading.Get() && score.Get() == nil {
		iui.LoadingSkeleton(iui.SkeletonOptions{Variant: iui.SkeletonFeed, Rows: 2})
		return
	}
	if msg := errMsg.Get(); msg != "" && score.Get() == nil {
		iui.EmptyState(iui.EmptyStateOptions{
			Icon:  iui.GlyphIcon(icons.MaterialWarning),
			Title: locales.FailedLoad(),
			Body:  msg,
			Action: func() {
				iui.ButtonPrimary(locales.Retry(), iui.ButtonOptions{
					Size:    iui.SizeSmall,
					OnClick: onRetry,
				})
			},
		})
		return
	}
	v := score.Get()
	if v == nil {
		return
	}
	value := *v
	tier, ink := socialCreditsTier(value)

	ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Padding(20), s.Gap(12),
		s.Radius(iui.RadiusCard), s.Background(iui.CardBg),
	)).Children(func() {
		ui.Row().Style(s.Of(
			s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center),
			s.Justify(s.SpaceBetween),
		)).Children(func() {
			ui.Text(tier).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(12.5), s.FontWeight(s.Semibold),
				s.TextColor(ink), s.LetterSpacing(0.8),
			))
			btn := ui.ButtonBase().Label(locales.SocialCreditsInfo()).Tooltip(locales.SocialCreditsInfo()).Style(s.Of(
				s.Width(32), s.Height(32), s.Radius(16), s.NoShrink(true),
				s.Align(s.Center), s.Justify(s.Center),
				s.Background(s.Transparent), s.Hover(s.Background(iui.PillBg)),
				cardMotion,
			))
			btn.OnClick(onInfo)
			btn.Children(func() {
				iui.GlyphIcon(icons.MaterialInfo).Element(18).Style(s.Of(s.Width(18), s.Height(18), s.TextColor(iui.Dim)))
			})
		})
		ui.Row().Style(s.Of(
			s.Direction(s.Horizontal), s.Align(s.Baseline), s.Gap(8),
		)).Children(func() {
			ui.Text(fmt.Sprintf("%.1f", value)).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(38), s.FontWeight(s.Bold),
				s.TextColor(iui.BaseContent), s.LineHeight(1.1),
			))
			ui.Text("/ 200").Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(15), s.FontWeight(s.Medium),
				s.TextColor(iui.Dim), s.PaddingBottom(4),
			))
		})

		frac := value / 200
		if frac < 0 {
			frac = 0
		}
		if frac > 1 {
			frac = 1
		}
		ui.Box().Style(s.Of(s.Width(s.Fill), s.Height(10))).Children(func() {
			ui.Box().Style(s.Of(
				s.Position(s.Absolute), s.Left(0), s.Right(0), s.Top(3), s.Height(4),
				s.Radius(2), s.Background(iui.Base300),
			))
			ui.Box().Style(s.Of(
				s.Position(s.Absolute), s.Left(0), s.Top(3), s.Height(4), s.Radius(2),
				s.Background(ink), s.Width(s.Percent(float32(frac*100))),
				authProgressMotion,
			))
			ui.Box().Style(s.Of(
				s.Position(s.Absolute), s.Left(0), s.Right(0), s.Top(5), s.Height(8),
				s.Align(s.Center),
			)).Children(func() {
				ui.Box().Style(s.Of(s.Width(2), s.Height(8), s.Background(iui.Line)))
			})
		})
		ui.Row().Style(s.Of(
			s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center),
			s.Justify(s.SpaceBetween),
		)).Children(func() {
			ui.Text(fmt.Sprintf("%.2f pts", value)).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Dim),
			))
			ui.Text(fmt.Sprintf("%.0f%%", frac*100)).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Dim),
			))
		})
	})
}

func creditsHistoryList(
	c *ui.Context,
	records *ui.Signal[[]network.SocialCreditRecord],
	loading *ui.Signal[bool],
	errMsg *ui.Signal[string],
	hasMore *ui.Signal[bool],
	loadingMore *ui.Signal[bool],
	offset *ui.Signal[int],
	onMore func(int),
	onRetry func(),
) {
	list := records.Get()
	switch {
	case loading.Get() && len(list) == 0:
		iui.LoadingSkeleton(iui.SkeletonOptions{Variant: iui.SkeletonFeed, Rows: 4})
		return
	case errMsg.Get() != "" && len(list) == 0:
		iui.EmptyState(iui.EmptyStateOptions{
			Icon:  iui.GlyphIcon(icons.MaterialWarning),
			Title: locales.FailedLoad(),
			Body:  errMsg.Get(),
			Action: func() {
				iui.ButtonPrimary(locales.Retry(), iui.ButtonOptions{
					Size:    iui.SizeSmall,
					OnClick: onRetry,
				})
			},
		})
		return
	case len(list) == 0:
		iui.EmptyState(iui.EmptyStateOptions{
			Icon:  iui.GlyphIcon(icons.MaterialHistory),
			Title: locales.NoHistoryYet(),
		})
		return
	}

	now := c.Now()
	ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(8))).Children(func() {
		for _, rec := range list {
			expired := rec.ExpiredAt != nil && rec.ExpiredAt.Before(now)
			name := strings.TrimSpace(rec.Reason)
			if name == "" {
				name = rec.ReasonType
			}
			if name == "" {
				name = rec.ID
			}
			when := absoluteTime(c.Locale(), rec.CreatedAt)
			if rec.ExpiredAt != nil {
				when += " → " + absoluteTime(c.Locale(), *rec.ExpiredAt)
			}
			deltaInk := iui.Error
			if rec.Delta > 0 {
				deltaInk = iui.Success
			}
			ink := iui.BaseContent
			if expired {
				ink = iui.Faint
			}
			ui.Column().Style(s.Of(
				s.Width(s.Fill), s.Padding(12, 14), s.Radius(12),
				s.Background(iui.CardBg),
			)).Children(func() {
				ui.Row().Style(s.Of(
					s.Direction(s.Horizontal), s.Width(s.Fill),
					s.Align(s.Center), s.Gap(10),
				)).Children(func() {
					ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(2))).Children(func() {
						ui.Text(name).Style(s.Of(
							s.Font(iui.FontSans), s.FontSize(13.5), s.FontWeight(s.Semibold),
							s.TextColor(ink), s.SingleLine(true), s.Strikethrough(expired),
						))
						if when != "" {
							ui.Text(when).Style(s.Of(
								s.Font(iui.FontSans), s.FontSize(11.5), s.TextColor(iui.Dim),
								s.SingleLine(true),
							))
						}
					})
					ui.Text(formatCreditDelta(rec.Delta)).Style(s.Of(
						s.Font(iui.FontMono), s.FontSize(13), s.FontWeight(s.Semibold),
						s.TextColor(deltaInk), s.NoShrink(true),
					))
				})
			})
		}
		if hasMore.Get() {
			ui.Box().Style(s.Of(s.Width(s.Fill), s.Align(s.Center), s.PaddingTop(6))).Children(func() {
				iui.Button(locales.LoadMore(), iui.ButtonOptions{
					Size:     iui.SizeSmall,
					Disabled: loadingMore.Get(),
					OnClick:  func() { onMore(offset.Peek()) },
				})
			})
		}
	})
}
