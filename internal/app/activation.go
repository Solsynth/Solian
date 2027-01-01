package app

import (
	"context"
	"net/url"
	"strconv"
	"strings"

	"solian/internal/network"
	"solian/locales"

	"src.solsynth.dev/islandui/iuf/blueprints/iui"
	"src.solsynth.dev/islandui/iuf/icons"
	s "src.solsynth.dev/islandui/iuf/style"
	"src.solsynth.dev/islandui/iuf/ui"
)

// pathActivation is Solian's account activation requirements route
// (/accounts/me/activation).
const pathActivation = "/account/me/activation"

// ActivationSource supplies the signed-in account's activation requirements,
// the recheck trigger, and registration invite consumption.
type ActivationSource interface {
	GetActivationProgress(ctx context.Context) (network.AccountActivationProgress, error)
	RecheckActivation(ctx context.Context) error
	ConsumeRegistrationInvite(ctx context.Context, spell string) error
}

var _ ActivationSource = (*network.Client)(nil)

// openActivation pushes the account activation page.
func (a *App) openActivation() {
	a.pushRoute(pathActivation)
}

// activationTestURL is the Solian web exam URL for one activation test key.
func activationTestURL(key string) string {
	return "https://solian.app/accounts/tests/" + url.PathEscape(key)
}

// activationTestDetail is the requirement tile subtitle for one test.
func activationTestDetail(test network.ActivationTestRequirement) string {
	switch {
	case test.Passed:
		return locales.ActivationPassed()
	case !test.Available:
		return locales.ActivationNotAvailable()
	case test.MaxAttempts != nil && test.UsedAttemptCount >= *test.MaxAttempts:
		return locales.ActivationMaxAttemptsReached()
	case test.MaxAttempts != nil:
		return locales.ActivationRemainingAttempts(
			strconv.Itoa(test.UsedAttemptCount),
			strconv.Itoa(*test.MaxAttempts),
		)
	default:
		return locales.ActivationRequired()
	}
}

// activationTestCanTake reports whether the row shows the "take test" action.
func activationTestCanTake(p network.AccountActivationProgress, test network.ActivationTestRequirement) bool {
	if p.IsActivated || test.Passed || !test.Available {
		return false
	}
	return test.MaxAttempts == nil || test.UsedAttemptCount < *test.MaxAttempts
}

// activationFraction is the requirement progress bar value in 0..1.
func activationFraction(p network.AccountActivationProgress) float64 {
	if p.RequiredRequirementCount <= 0 {
		return 0
	}
	f := float64(p.CompletedRequirementCount) / float64(p.RequiredRequirementCount)
	if f < 0 {
		return 0
	}
	if f > 1 {
		return 1
	}
	return f
}

// activationMessage renders an inline activation status row (active state,
// bypass note).
func activationMessage(icon iui.Icon, text string) {
	ui.Row().Style(s.Of(
		s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Start),
		s.Gap(12), s.Padding(2, 4),
	)).Children(func() {
		icon.Element(22).Style(s.Of(s.Width(22), s.Height(22), s.NoShrink(true), s.TextColor(iui.Primary)))
		ui.Text(text).Style(s.Of(
			s.Font(iui.FontSans), s.FontSize(13.5), s.LineHeight(1.45),
			s.TextColor(iui.BaseContent), s.Grow(1),
		))
	})
}

// activationSeparator draws the hairline between requirement rows.
func activationSeparator() {
	ui.Box().Style(s.Of(s.Width(s.Fill), s.Height(1), s.Background(iui.LineSoft)))
}

// activationRequirementRow renders one activation requirement row: a contact
// check or an entry test with its status and optional take-test action.
func activationRequirementRow(icon iui.Icon, title, detail string, complete bool, onTake func()) {
	row := ui.Row().Style(s.Of(
		s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center),
		s.Padding(12, 16), s.Gap(12),
	))
	row.Children(func() {
		ink := iui.Dim
		if complete {
			ink = iui.Primary
		}
		ui.Box().Style(s.Of(
			s.Width(40), s.Height(40), s.NoShrink(true), s.Radius(20),
			s.Background(ink.Alpha(0.12)), s.Align(s.Center), s.Justify(s.Center),
		)).Children(func() {
			icon.Element(20).Style(s.Of(s.Width(20), s.Height(20), s.TextColor(ink)))
		})
		ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(2))).Children(func() {
			ui.Text(title).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(14), s.FontWeight(s.Semibold),
				s.TextColor(iui.BaseContent),
			))
			ui.Text(detail).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(12.5), s.LineHeight(1.35),
				s.TextColor(iui.Dim),
			))
		})
		switch {
		case onTake != nil:
			iui.Button(locales.ActivationTakeTest(), iui.ButtonOptions{
				Size:    iui.SizeSmall,
				OnClick: onTake,
			})
		case complete:
			iui.GlyphIcon(icons.MaterialCheck).Element(20).Style(s.Of(
				s.Width(20), s.Height(20), s.NoShrink(true), s.TextColor(iui.Primary),
			))
		default:
			iui.GlyphIcon(icons.MaterialRadioButtonUnchecked).Element(20).Style(s.Of(
				s.Width(20), s.Height(20), s.NoShrink(true), s.TextColor(iui.Dim),
			))
		}
	})
}

// activationInviteCard renders the registration invitation code section:
// title, hint, code field, apply button, and error/success feedback.
func activationInviteCard(
	inviteCode *ui.Signal[string],
	inviteBusy *ui.Signal[bool],
	inviteErr *ui.Signal[string],
	inviteSuccess *ui.Signal[string],
	consume func(),
) {
	card := ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Radius(iui.RadiusCard), s.Background(iui.CardBg),
		s.Padding(16), s.Gap(10),
	))
	card.Children(func() {
		ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(4))).Children(func() {
			ui.Text(locales.ActivationAffiliationTitle()).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(15), s.FontWeight(s.Bold),
				s.TextColor(iui.BaseContent),
			))
			ui.Text(locales.ActivationAffiliationHint()).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(12.5), s.LineHeight(1.45),
				s.TextColor(iui.Dim),
			))
		})
		ui.Row().Style(s.Of(
			s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(8),
		)).Children(func() {
			field := iui.TextField(inviteCode, iui.FieldOptions{
				Label: locales.ActivationAffiliationPlaceholder(),
				Size:  iui.FieldSmall,
			})
			field.Style(s.Of(s.Grow(1), s.MinWidth(0)))
			ui.Dynamic(func() {
				code := strings.TrimSpace(inviteCode.Get())
				iui.Button(locales.ActivationUseCode(), iui.ButtonOptions{
					Kind:     iui.KindOutline,
					Disabled: code == "" || inviteBusy.Get(),
					OnClick:  consume,
				})
			})
		})
		ui.Dynamic(func() {
			if msg := inviteErr.Get(); msg != "" {
				ui.Text(msg).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(12), s.LineHeight(1.4),
					s.TextColor(iui.Error),
				))
				return
			}
			if msg := inviteSuccess.Get(); msg != "" {
				ui.Text(msg).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(12), s.LineHeight(1.4),
					s.TextColor(iui.Primary),
				))
			}
		})
	})
}

// activationContent renders the loaded activation requirements matching
// Solian's AccountActivationScreen body.
func activationContent(
	c *ui.Context,
	p network.AccountActivationProgress,
	inviteCode *ui.Signal[string],
	inviteBusy *ui.Signal[bool],
	inviteErr *ui.Signal[string],
	inviteSuccess *ui.Signal[string],
	consume func(),
) {
	if p.IsActivated {
		activationMessage(iui.FilledGlyphIcon(icons.MaterialCheckCircle), locales.ActivationActiveMessage())
	} else {
		ui.Text(locales.ActivationDescription()).Style(s.Of(
			s.Font(iui.FontSans), s.FontSize(13.5), s.LineHeight(1.45),
			s.TextColor(iui.Dim),
		))
	}

	card := ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Radius(iui.RadiusCard), s.Background(iui.CardBg), s.Overflow(s.Clip),
	))
	card.Children(func() {
		ui.Column().Style(s.Of(
			s.Width(s.Fill), s.Padding(12, 16, 10, 16), s.Gap(6),
		)).Children(func() {
			ui.ProgressBar(func() float64 { return activationFraction(p) }).Style(s.Of(
				s.Width(s.Fill), s.Height(5), s.TextColor(iui.Primary),
			))
			ui.Text(locales.ActivationRequirementCount(
				strconv.Itoa(p.CompletedRequirementCount),
				strconv.Itoa(p.RequiredRequirementCount),
			)).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Dim),
			))
		})

		contactIcon := iui.GlyphIcon(icons.MaterialMail)
		contactDetail := locales.ActivationVerifyContactHint()
		if p.HasVerifiedContact {
			contactIcon = iui.GlyphIcon(icons.MaterialContactMail)
			contactDetail = locales.ActivationComplete()
		}
		activationRequirementRow(
			contactIcon,
			locales.ActivationVerifyContact(),
			contactDetail,
			p.HasVerifiedContact,
			nil,
		)

		for i := range p.Tests {
			test := p.Tests[i]
			activationSeparator()
			title := strings.TrimSpace(test.Title)
			if title == "" {
				title = test.Key
			}
			var onTake func()
			if activationTestCanTake(p, test) {
				key := test.Key
				onTake = func() { c.OpenURL(activationTestURL(key)) }
			}
			activationRequirementRow(
				iui.GlyphIcon(icons.MaterialQuiz),
				title,
				activationTestDetail(test),
				test.Passed,
				onTake,
			)
		}
	})

	if p.TestsBypassed {
		activationMessage(iui.GlyphIcon(icons.MaterialInfo), locales.ActivationTestsBypassed())
	}
	if !p.IsActivated && !p.TestsBypassed {
		activationInviteCard(inviteCode, inviteBusy, inviteErr, inviteSuccess, consume)
	}
}

// activationPage renders Solian's AccountActivationScreen: progress
// requirements, entry tests with take-test links, bypass note, recheck
// refresh, and registration invitation redemption.
func (a *App) activationPage(wide func() bool) {
	c := ui.Current()
	src, hasSource := a.session.source.(ActivationSource)
	authed := strings.TrimSpace(a.session.token) != "" || (hasSource && a.session.source != nil && isStubSource(a.session.source))
	canFetch := hasSource && authed

	progress := ui.NewSignalFunc[*network.AccountActivationProgress](nil, nil)
	loading := ui.NewSignal(canFetch)
	errMsg := ui.NewSignal("")
	refreshing := ui.NewSignal(false)

	inviteCode := ui.NewSignal("")
	inviteBusy := ui.NewSignal(false)
	inviteErr := ui.NewSignal("")
	inviteSuccess := ui.NewSignal("")

	ctx, cancel := context.WithCancel(context.Background())
	ui.OnCleanup(cancel)

	load := func() {
		if !canFetch {
			return
		}
		loading.Set(true)
		errMsg.Set("")
		go func() {
			p, err := src.GetActivationProgress(ctx)
			c.Post(func() {
				loading.Set(false)
				if err != nil {
					errMsg.Set(err.Error())
					return
				}
				cp := p
				progress.Set(&cp)
				errMsg.Set("")
			})
		}()
	}

	refresh := func() {
		if !canFetch || loading.Peek() || refreshing.Peek() {
			return
		}
		refreshing.Set(true)
		go func() {
			if err := src.RecheckActivation(ctx); err != nil {
				c.Post(func() {
					refreshing.Set(false)
					showSnackbar(c, err.Error())
				})
				return
			}
			p, err := src.GetActivationProgress(ctx)
			c.Post(func() {
				refreshing.Set(false)
				if err != nil {
					errMsg.Set(err.Error())
					return
				}
				cp := p
				progress.Set(&cp)
				errMsg.Set("")
			})
		}()
	}

	consumeInvite := func() {
		code := strings.TrimSpace(inviteCode.Peek())
		if !canFetch || code == "" || inviteBusy.Peek() {
			return
		}
		inviteBusy.Set(true)
		inviteErr.Set("")
		inviteSuccess.Set("")
		go func() {
			if err := src.ConsumeRegistrationInvite(ctx, code); err != nil {
				c.Post(func() {
					inviteBusy.Set(false)
					inviteErr.Set(err.Error())
				})
				return
			}
			_ = src.RecheckActivation(ctx)
			p, err := src.GetActivationProgress(ctx)
			c.Post(func() {
				inviteBusy.Set(false)
				inviteCode.Set("")
				activated := false
				if err == nil {
					cp := p
					progress.Set(&cp)
					errMsg.Set("")
					activated = p.IsActivated
				}
				if activated {
					inviteSuccess.Set(locales.ActivationInviteActivated())
				} else {
					inviteSuccess.Set(locales.ActivationInviteApplied())
				}
			})
		}()
	}

	if canFetch {
		load()
	}

	page := ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Height(s.Fill), s.Background(iui.Base100),
	))
	page.Children(func() {
		a.subPageHeader(locales.ActivationTitle(), iui.FilledGlyphIcon(icons.MaterialTaskAlt), func() {
			if canFetch {
				headerIcon(locales.Refresh(), iui.GlyphIcon(icons.MaterialRefresh), refresh)
			}
		})
		host := ui.Box().Style(s.Of(
			s.Grow(1), s.Width(s.Fill), s.MinHeight(0), s.Align(s.Center),
		))
		host.Children(func() {
			feedColumn(func() {
				if !canFetch {
					a.securitySignIn(iui.FilledGlyphIcon(icons.MaterialTaskAlt), locales.ActivationSignInBody())
					return
				}
				sv := iui.ScrollView(iui.ScrollOptions{Extent: 28, Color: iui.Base100}, func() {
					ui.Column().Style(s.Of(
						s.Width(s.Fill), s.Padding(4, 0, 0, 32), s.Gap(12),
					)).Children(func() {
						ui.Dynamic(func() {
							switch {
							case loading.Get():
								iui.LoadingSkeleton(iui.SkeletonOptions{Variant: iui.SkeletonFeed, Rows: 4})
							case errMsg.Get() != "":
								iui.EmptyState(iui.EmptyStateOptions{
									Icon:  iui.GlyphIcon(icons.MaterialWarning),
									Title: locales.ActivationLoadError(),
									Body:  errMsg.Get(),
									Action: func() {
										iui.ButtonPrimary(locales.Retry(), iui.ButtonOptions{
											Size:    iui.SizeSmall,
											OnClick: load,
										})
									},
								})
							default:
								p := progress.Get()
								if p == nil {
									iui.LoadingSkeleton(iui.SkeletonOptions{Variant: iui.SkeletonFeed, Rows: 4})
									return
								}
								activationContent(c, *p, inviteCode, inviteBusy, inviteErr, inviteSuccess, consumeInvite)
							}
						})
					})
				})
				sv.Style(s.Of(s.Grow(1), s.MinHeight(0)))
			})
		})
	})
}
