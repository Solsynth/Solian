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

const (
	authGap          float32 = 16
	authGapSm        float32 = 8
	authFormMaxWidth float32 = 380
	authStepOffset   float32 = 30
	solianTermsURL           = "https://solsynth.dev/terms"
)

// authStepMotion matches Solian's SharedAxisTransition(horizontal) between
// login steps: smooth 260ms slide+fade in, 180ms slide+fade out.
var authStepMotion = ui.Animate(&ui.Transition{
	Animation:    ui.Animation{Duration: iui.DurationSlow, Ease: iui.EaseOut},
	Opacity:      true,
	Pose:         true,
	ExitDuration: iui.DurationBase,
	ExitEase:     iui.EaseIn,
})

// authShellAnim glides the centered form slot vertically when consecutive
// steps have different heights.
var authShellAnim = ui.Animation{Duration: iui.DurationSlow, Ease: iui.EaseMorph}

var authShellTransition = ui.Transition{
	Animation: authShellAnim,
	Position:  true,
	Height:    true,
}

// authProgressMotion animates the top linear progress bar across steps.
var authProgressMotion = ui.Animate(&ui.Transition{
	Animation: ui.Animation{Duration: iui.DurationBase, Ease: iui.EaseMorph},
	Width:     true,
	Opacity:   true,
	Colors:    true,
})

func factorIcon(factorType int) iui.Icon {
	switch factorType {
	case network.FactorPassword:
		return iui.GlyphIcon(icons.MaterialPassword)
	case network.FactorEmail:
		return iui.GlyphIcon(icons.MaterialMail)
	case network.FactorTOTP:
		return iui.GlyphIcon(icons.MaterialTimer)
	case network.FactorSMS:
		return iui.GlyphIcon(icons.MaterialLock)
	case network.FactorRecovery:
		return iui.GlyphIcon(icons.MaterialKey)
	default:
		return iui.GlyphIcon(icons.MaterialLock)
	}
}

func factorTitle(f network.AuthFactor) string {
	switch f.Type {
	case network.FactorPassword:
		return locales.LoginFactorPassword()
	case network.FactorEmail:
		return locales.LoginFactorEmail()
	case network.FactorTOTP:
		return locales.LoginFactorTOTP()
	case network.FactorSMS:
		return locales.LoginFactorPin()
	case network.FactorRecovery:
		return locales.LoginFactorRecovery()
	default:
		return f.DisplayLabel()
	}
}

func factorDescription(f network.AuthFactor) string {
	switch f.Type {
	case network.FactorPassword:
		return locales.LoginFactorPasswordDesc()
	case network.FactorEmail:
		return locales.LoginFactorEmailDesc()
	case network.FactorTOTP:
		return locales.LoginFactorTOTPDesc()
	case network.FactorSMS:
		return locales.LoginFactorPinDesc()
	case network.FactorRecovery:
		return locales.LoginFactorRecoveryDesc()
	default:
		return ""
	}
}

// loginContent is a 1:1 port of Solian's LoginContent
// (lib/auth/login_content.dart + auth_form_widgets.dart + auth_factor_widgets.dart),
// placed directly on the screen rather than inside a modal sheet.
func (a *App) loginContent(ctx context.Context) {
	c := ui.Current()

	stage := ui.NewSignal(loginStageAccount)
	stepGen := ui.NewSignal(0)
	stepDir := ui.NewSignal(float32(1))
	accountDraft := ui.NewSignal("")
	secretDraft := ui.NewSignal("")
	busy := ui.NewSignal(false)
	sendingCode := ui.NewSignal(false)
	errSig := ui.NewSignal("")
	challengeSig := ui.NewSignalFunc[*network.AuthChallenge](nil, nil)
	factorsSig := ui.NewSignalFunc[[]network.AuthFactor](nil, nil)
	pickedFactorSig := ui.NewSignalFunc[*network.AuthFactor](nil, nil)
	activeFactorSig := ui.NewSignalFunc[*network.AuthFactor](nil, nil)

	goStage := func(next loginStage, dir float32) {
		stepDir.Set(dir)
		stage.Set(next)
		stepGen.Set(stepGen.Peek() + 1)
	}

	resetLogin := func() {
		secretDraft.Set("")
		errSig.Set("")
		challengeSig.Set(nil)
		factorsSig.Set(nil)
		pickedFactorSig.Set(nil)
		activeFactorSig.Set(nil)
		busy.Set(false)
		sendingCode.Set(false)
		goStage(loginStageAccount, -1)
	}

	enterFactor := func(f network.AuthFactor) {
		auth, ok := a.session.source.(AuthSource)
		ch := challengeSig.Peek()
		if !ok || ch == nil {
			return
		}
		cp := f
		if !f.NeedsCodeRequest() {
			activeFactorSig.Set(&cp)
			secretDraft.Set("")
			errSig.Set("")
			goStage(loginStageVerify, 1)
			return
		}
		busy.Set(true)
		errSig.Set("")
		go func() {
			err := auth.RequestAuthFactorCode(ctx, ch.ID, f.ID)
			c.Post(func() {
				busy.Set(false)
				if err != nil {
					errSig.Set(err.Error())
					return
				}
				activeFactorSig.Set(&cp)
				secretDraft.Set("")
				goStage(loginStageVerify, 1)
				showSnackbar(c, locales.LoginCodeSent())
			})
		}()
	}

	startChallenge := func() {
		auth, ok := a.session.source.(AuthSource)
		if !ok {
			errSig.Set("Auth is not available")
			return
		}
		account := strings.TrimSpace(accountDraft.Peek())
		if account == "" || busy.Peek() {
			return
		}
		busy.Set(true)
		errSig.Set("")
		devID, devName := deviceInfo()
		go func() {
			ch, err := auth.CreateAuthChallenge(ctx, account, devID, devName)
			if err != nil {
				c.Post(func() {
					busy.Set(false)
					errSig.Set(err.Error())
				})
				return
			}
			factors, err := auth.ListAuthFactors(ctx, ch.ID)
			c.Post(func() {
				busy.Set(false)
				if err != nil {
					errSig.Set(err.Error())
					return
				}
				cp := ch
				challengeSig.Set(&cp)
				factorsSig.Set(factors)
				pickedFactorSig.Set(nil)
				avail := selectableFactors(factors, ch.BlacklistFactors)
				if len(avail) == 1 {
					enterFactor(avail[0])
				} else {
					goStage(loginStagePickFactor, 1)
				}
			})
		}()
	}

	requestCode := func() {
		auth, ok := a.session.source.(AuthSource)
		ch := challengeSig.Peek()
		f := activeFactorSig.Peek()
		if !ok || ch == nil || f == nil || sendingCode.Peek() || busy.Peek() {
			return
		}
		sendingCode.Set(true)
		go func() {
			err := auth.RequestAuthFactorCode(ctx, ch.ID, f.ID)
			c.Post(func() {
				sendingCode.Set(false)
				if err != nil {
					errSig.Set(err.Error())
					return
				}
				showSnackbar(c, locales.LoginCodeSent())
			})
		}()
	}

	verifyFactor := func() {
		auth, ok := a.session.source.(AuthSource)
		ch := challengeSig.Peek()
		f := activeFactorSig.Peek()
		secret := secretDraft.Peek()
		if !ok || ch == nil || f == nil || secret == "" || busy.Peek() {
			return
		}
		busy.Set(true)
		errSig.Set("")
		go func() {
			updated, err := auth.VerifyAuthFactor(ctx, ch.ID, f.ID, secret)
			if err != nil {
				c.Post(func() {
					busy.Set(false)
					errSig.Set(err.Error())
				})
				return
			}
			if updated.StepRemain > 0 {
				factors, _ := auth.ListAuthFactors(ctx, updated.ID)
				c.Post(func() {
					busy.Set(false)
					cp := updated
					challengeSig.Set(&cp)
					secretDraft.Set("")
					pickedFactorSig.Set(nil)
					if len(factors) > 0 {
						factorsSig.Set(factors)
					}
					avail := selectableFactors(factorsSig.Peek(), updated.BlacklistFactors)
					if len(avail) == 1 {
						enterFactor(avail[0])
					} else {
						activeFactorSig.Set(nil)
						goStage(loginStagePickFactor, 1)
					}
				})
				return
			}
			tok, err := auth.RedeemAuthChallenge(ctx, updated.ID)
			c.Post(func() {
				busy.Set(false)
				if err != nil {
					errSig.Set(err.Error())
					return
				}
				a.setSession(tok.Token, tok.RefreshToken)
				resetLogin()
				a.fetchCurrentAccount(c, false)
				a.realtime.refreshUnreadCounts(c)
				a.replaceRoute(pathAccountHub)
			})
		}()
	}

	ui.Column().Style(s.Of(s.Width(s.Fill), s.Grow(1), s.MinHeight(0))).Children(func() {
		// Top 4 DIP linear progress bar matching LoginContent's LinearProgressIndicator.
		ui.Box().Style(s.Of(
			s.Width(s.Fill), s.Height(4), s.Overflow(s.Clip),
			s.Dynamic(func() s.Attr {
				if busy.Get() || challengeSig.Get() != nil {
					return s.Of(s.Background(iui.RailActiveBg))
				}
				return s.Of(s.Background(s.Transparent))
			}),
			authProgressMotion,
		)).Children(func() {
			ui.Box().Style(s.Of(
				s.Height(4), s.Background(iui.Primary),
				s.Dynamic(func() s.Attr {
					if busy.Get() {
						return s.Of(s.Width(s.Percent(100)), s.Opacity(0.85))
					}
					ch := challengeSig.Get()
					if ch == nil {
						return s.Of(s.Width(0), s.Opacity(0))
					}
					total := ch.StepTotal
					if total <= 0 {
						total = ch.StepRemain
					}
					var pct float32
					if total > 0 {
						pct = (1 - float32(ch.StepRemain)/float32(total)) * 100
					}
					if pct < 0 {
						pct = 0
					}
					if pct > 100 {
						pct = 100
					}
					return s.Of(s.Width(s.Percent(pct)), s.Opacity(1))
				}),
				authProgressMotion,
			))
		})

		// AuthFormShell: scrollable, horizontally and vertically centered, maxWidth 380.
		sv := iui.ScrollView(iui.ScrollOptions{Extent: 28, Color: iui.Base100}, func() {
			ui.AnimatedView(authShellAnim, authShellTransition).Style(s.Of(
				s.Width(s.Fill), s.MinHeight(s.Percent(100)),
				s.Align(s.Center), s.Justify(s.Center),
				s.Padding(32, 24),
			)).Children(func() {
				// Directional SharedAxisTransition slot: ChildExit decides the
				// outgoing stage's exit direction at leave time (forward: -X,
				// backward: +X) while the incoming stage enters from the
				// opposite side (+X forward, -X backward).
				ui.Box().Style(s.Of(s.Width(s.Fill), s.MaxWidth(authFormMaxWidth))).ChildExit(
					s.Dynamic(func() s.Attr {
						return s.Of(s.X(-authStepOffset*stepDir.Get()), s.Opacity(0))
					}),
				).Children(func() {
					ui.Dynamic(func() {
						gen := stepGen.Get()
						curStage := stage.Get()
						dir := stepDir.Peek()
						animateEnter := gen > 0

						authStepContainer(animateEnter, dir, func() {
							switch curStage {
							case loginStagePickFactor:
								ui.Dynamic(func() {
									ch := challengeSig.Get()
									allFactors := factorsSig.Get()
									picked := pickedFactorSig.Get()
									isBusy := busy.Get()
									var blacklist []string
									stepRemain := 0
									if ch != nil {
										blacklist = ch.BlacklistFactors
										stepRemain = ch.StepRemain
									}
									avail := selectableFactors(allFactors, blacklist)
									pickedValid := false
									if picked != nil {
										for _, f := range avail {
											if f.ID == picked.ID {
												pickedValid = true
												break
											}
										}
									}

									authFormColumn(func() {
										authFormHeader(
											iui.GlyphIcon(icons.MaterialLock),
											locales.LoginPickFactor(),
											locales.LoginTrustPointsRequired(stepRemain),
										)

										authErrorBanner(errSig)

										if len(allFactors) == 0 {
											ui.Row().Style(s.Of(
												s.Direction(s.Horizontal), s.Width(s.Fill),
												s.Padding(16), s.Gap(12), s.Align(s.Center),
												s.Radius(iui.RadiusCard), s.Background(iui.CardBg),
											)).Children(func() {
												iui.GlyphIcon(icons.MaterialTimer).Element(20).Style(s.Of(s.Width(20), s.Height(20), s.TextColor(iui.Primary), s.NoShrink(true)))
												ui.Text(locales.LoginWaitingOtherDevice()).Style(s.Of(
													s.Font(iui.FontSans), s.FontSize(13.5), s.LineHeight(1.45),
													s.TextColor(iui.BaseContent), s.Grow(1), s.MinWidth(0),
												))
											})
										} else {
											authFactorRadioList(allFactors, picked, blacklist, !isBusy, func(f network.AuthFactor) {
												cp := f
												pickedFactorSig.Set(&cp)
											})
										}

										authFormActions(authActionsOptions{
											ShowBack:  true,
											BackLabel: locales.Back(),
											OnBack:    resetLogin,
											NextLabel: locales.LoginNext(),
											Busy:      isBusy || !pickedValid,
											OnNext: func() {
												if p := pickedFactorSig.Peek(); p != nil {
													enterFactor(*p)
												}
											},
										})
									})
								})

							case loginStageVerify:
								ui.Dynamic(func() {
									ch := challengeSig.Get()
									f := activeFactorSig.Get()
									isBusy := busy.Get()
									isSending := sendingCode.Get()
									if f == nil {
										authFormColumn(func() {
											authFormHeader(iui.GlyphIcon(icons.MaterialLock), locales.LoginInProgress(), "")
										})
										return
									}
									var blacklist []string
									if ch != nil {
										blacklist = ch.BlacklistFactors
									}
									canTryAnotherWay := len(selectableFactors(factorsSig.Get(), blacklist)) > 1

									authFormColumn(func() {
										authFormHeader(factorIcon(f.Type), factorTitle(*f), factorDescription(*f))

										authErrorBanner(errSig)

										if f.Type == network.FactorEmail || canTryAnotherWay {
											ui.Row().Style(s.Of(
												s.Direction(s.Horizontal), s.Width(s.Fill),
												s.Justify(s.End), s.Align(s.Center), s.Wrap(true), s.Gap(authGapSm),
											)).Children(func() {
												if f.Type == network.FactorEmail {
													authInlineAction(locales.LoginResendCode(), iui.GlyphIcon(icons.MaterialMail), !isBusy && !isSending, requestCode)
												}
												if canTryAnotherWay {
													authInlineAction(locales.LoginUseAnotherMethod(), iui.GlyphIcon(icons.MaterialSwapHoriz), !isBusy, func() {
														activeFactorSig.Set(nil)
														errSig.Set("")
														goStage(loginStagePickFactor, -1)
													})
												}
											})
										}

										fieldOpts := iui.FieldOptions{
											Disabled: isBusy,
										}
										switch f.Type {
										case network.FactorPassword:
											fieldOpts.Label = locales.LoginPassword()
											fieldOpts.Password = true
										case network.FactorRecovery:
											fieldOpts.Label = locales.LoginRecoveryCode()
										default:
											fieldOpts.Label = locales.LoginVerificationCode()
											fieldOpts.Placeholder = "000000"
										}
										tf := iui.TextField(secretDraft, fieldOpts)
										if tf.Input != nil {
											tf.Input.OnSubmit(verifyFactor)
										}

										authFormActions(authActionsOptions{
											ShowBack:  true,
											BackLabel: locales.Back(),
											OnBack: func() {
												if canTryAnotherWay {
													activeFactorSig.Set(nil)
													errSig.Set("")
													goStage(loginStagePickFactor, -1)
												} else {
													resetLogin()
												}
											},
											NextLabel: locales.LoginNext(),
											Busy:      isBusy,
											OnNext:    verifyFactor,
										})
									})
								})

							default:
								authFormColumn(func() {
									authFormHeader(iui.GlyphIcon(icons.MaterialLogin), locales.LoginGreeting(), "")

									authErrorBanner(errSig)

									tf := iui.TextField(accountDraft, iui.FieldOptions{
										Label: locales.LoginUsername(),
										Hint:  locales.LoginUsernameHint(),
									})
									if tf.Input != nil {
										tf.Input.OnSubmit(startChallenge)
									}

									ui.Dynamic(func() {
										isBusy := busy.Get()
										ui.Column().Style(s.Of(s.Width(s.Fill), s.Align(s.Stretch), s.Gap(authGap))).Children(func() {
											authAltMethodsRow(locales.LoginOr(), func() {
												authMethodIconButton(locales.LoginQrCode(), iui.GlyphIcon(icons.MaterialQrCode2), isBusy, func() {
													showSnackbar(c, locales.ComingSoon(locales.LoginQrCode()))
												})
												authMethodIconButton(locales.LoginPasskey(), iui.GlyphIcon(icons.MaterialFingerprint), isBusy, func() {
													showSnackbar(c, locales.ComingSoon(locales.LoginPasskey()))
												})
												authMethodIconButton(locales.LoginOverWeb(), iui.GlyphIcon(icons.MaterialTravelExplore), isBusy, func() {
													showSnackbar(c, locales.ComingSoon(locales.LoginOverWeb()))
												})
											})

											authFormActions(authActionsOptions{
												NextLabel: locales.LoginNext(),
												Busy:      isBusy,
												OnNext:    startChallenge,
											})

											// Secondary actions + terms acceptance footer.
											ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(authGapSm), s.Align(s.End))).Children(func() {
												authSecondaryAction(locales.LoginForgotPassword(), iui.GlyphIcon(icons.MaterialKeyOff), !isBusy, func() {
													showSnackbar(c, locales.ComingSoon(locales.LoginForgotPassword()))
												})
												authSecondaryAction(locales.LoginUseRecoveryCode(), iui.GlyphIcon(icons.MaterialKey), !isBusy, func() {
													showSnackbar(c, locales.ComingSoon(locales.LoginUseRecoveryCode()))
												})
												ui.Column().Style(s.Of(
													s.MaxWidth(320), s.Align(s.End), s.Gap(authGapSm), s.PaddingTop(4),
												)).Children(func() {
													ui.Text(locales.LoginTermsAgree()).Style(s.Of(
														s.Font(iui.FontSans), s.FontSize(12), s.LineHeight(1.45),
														s.TextColor(iui.Dim), s.TextAlign(s.End),
													))
													termsBtn := ui.ButtonBase().Label(locales.LoginTermsLink()).Style(s.Of(
														s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6),
														s.Padding(6, 8), s.Radius(iui.RadiusCapsule),
														s.Background(s.Transparent), s.TextColor(iui.Primary),
														s.Font(iui.FontSans), s.FontSize(13), s.FontWeight(s.Semibold),
														s.Hover(s.Background(iui.PrimarySoft)),
														cardMotion,
													))
													termsBtn.OnClick(func() { c.OpenURL(solianTermsURL) })
													termsBtn.Children(func() {
														ui.Text(locales.LoginTermsLink())
														iui.GlyphIcon(icons.MaterialOpenInNew).Element(16).Style(s.Of(s.Width(16), s.Height(16), s.NoShrink(true)))
													})
												})
											})
										})
									})
								})
							}
						})
					})
				})
			})
		})
		sv.Style(s.Of(s.Grow(1), s.MinHeight(0)))
	})
}

func authStepContainer(animateEnter bool, dir float32, children func()) {
	st := s.Of(
		s.Width(s.Fill),
		authStepMotion,
		s.Exit(s.Opacity(0), s.X(-authStepOffset*dir)),
	)
	if animateEnter {
		st = s.Of(st, s.Enter(s.Opacity(0), s.X(authStepOffset*dir)))
	}
	ui.Box().Style(st).Children(children)
}

func authFormColumn(children func()) {
	ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Align(s.Stretch), s.Gap(authGap),
	)).Children(children)
}

// authFormHeader matches Solian's AuthFormHeader: 56px circular tonal icon
// avatar + 16px gap + headlineMedium title (+ optional 8px gap + subtitle).
func authFormHeader(icon iui.Icon, title, subtitle string) {
	ui.Column().Style(s.Of(s.Width(s.Fill), s.Align(s.Start))).Children(func() {
		ui.Box().Style(s.Of(
			s.Width(56), s.Height(56), s.Radius(28),
			s.Background(iui.RailActiveBg), s.TextColor(iui.RailActiveInk),
			s.Align(s.Center), s.Justify(s.Center),
		)).Children(func() {
			icon.Element(28).Style(s.Of(s.Width(28), s.Height(28)))
		})
		ui.Text(title).Style(s.Of(
			s.PaddingTop(authGap),
			s.Font(iui.FontSans), s.FontSize(26), s.FontWeight(s.Semibold),
			s.LineHeight(1.2), s.TextColor(iui.BaseContent),
		))
		if subtitle != "" {
			ui.Text(subtitle).Style(s.Of(
				s.PaddingTop(authGapSm),
				s.Font(iui.FontSans), s.FontSize(14), s.LineHeight(1.45),
				s.TextColor(iui.Dim),
			))
		}
	})
}

// authAltMethodsRow matches Solian's AuthAltMethodsRow: left label (maxWidth
// 120) + hairline divider + circular tonal method icon buttons.
func authAltMethodsRow(label string, buttons func()) {
	ui.Row().Style(s.Of(
		s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center),
	)).Children(func() {
		ui.Box().Style(s.Of(s.MaxWidth(120), s.NoShrink(true))).Children(func() {
			ui.Text(label).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(12), s.FontWeight(s.Medium),
				s.LineHeight(1.35), s.TextColor(iui.Dim), s.MaxLines(2),
			))
		})
		ui.Box().Style(s.Of(s.Width(12), s.NoShrink(true)))
		ui.Box().Style(s.Of(s.Grow(1), s.Height(1), s.Background(iui.LineSoft)))
		ui.Box().Style(s.Of(s.Width(12), s.NoShrink(true)))
		ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(authGapSm), s.NoShrink(true))).Children(buttons)
	})
}

// authMethodIconButton matches Solian's AuthMethodIconButton: 40×40 circular
// filled-tonal icon button with 18px icon and tooltip.
func authMethodIconButton(tooltip string, icon iui.Icon, disabled bool, onClick func()) {
	btn := ui.ButtonBase().Label(tooltip).Tooltip(tooltip).Style(s.Of(
		s.Width(40), s.Height(40), s.Radius(20), s.NoShrink(true),
		s.Align(s.Center), s.Justify(s.Center),
		s.Background(iui.RailActiveBg), s.TextColor(iui.RailActiveInk),
		s.Hover(s.Background(iui.PillBg)),
		s.Pressed(s.Background(iui.Base300)),
		s.Disabled(s.Opacity(0.5)),
		cardMotion,
	))
	if disabled {
		btn.Disabled(true)
	}
	if onClick != nil {
		btn.OnClick(onClick)
	}
	btn.Children(func() {
		icon.Element(18).Style(s.Of(s.Width(18), s.Height(18)))
	})
}

type authActionsOptions struct {
	ShowBack  bool
	BackLabel string
	OnBack    func()
	NextLabel string
	Busy      bool
	OnNext    func()
}

// authFormActions matches Solian's AuthFormActions: optional left Back text
// button + right-aligned primary FilledButton.icon with trailing chevron.
func authFormActions(o authActionsOptions) {
	ui.Row().Style(s.Of(
		s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center),
		s.Justify(s.SpaceBetween),
	)).Children(func() {
		if o.ShowBack {
			backBtn := ui.ButtonBase().Label(o.BackLabel).Style(s.Of(
				s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(4),
				s.MinHeight(40), s.Padding(8, 14, 8, 10), s.Radius(iui.RadiusCapsule),
				s.Background(s.Transparent), s.TextColor(iui.Primary),
				s.Font(iui.FontSans), s.FontSize(13.5), s.FontWeight(s.Semibold),
				s.Hover(s.Background(iui.PrimarySoft)),
				s.Disabled(s.Opacity(0.5)),
				cardMotion,
			))
			if o.Busy {
				backBtn.Disabled(true)
			}
			if o.OnBack != nil {
				backBtn.OnClick(o.OnBack)
			}
			backBtn.Children(func() {
				iui.GlyphIcon(icons.MaterialChevronLeft).Element(18).Style(s.Of(s.Width(18), s.Height(18), s.NoShrink(true)))
				ui.Text(o.BackLabel)
			})
		} else {
			ui.Box().Style(s.Of(s.Grow(1)))
		}

		nextBtn := ui.ButtonBase().Label(o.NextLabel).Style(s.Of(
			s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6),
			s.MinHeight(44), s.Padding(10, 16, 10, 22), s.Radius(iui.RadiusCapsule),
			s.Background(iui.Primary), s.TextColor(iui.PrimaryContent),
			s.Font(iui.FontSans), s.FontSize(13.5), s.FontWeight(s.Semibold),
			s.Hover(s.Background(iui.Primary.Alpha(0.88))),
			s.Pressed(s.Background(iui.Primary.Alpha(0.76)), s.Y(1)),
			s.Disabled(s.Opacity(0.5)),
			cardMotion,
		))
		if o.Busy {
			nextBtn.Disabled(true)
		}
		if o.OnNext != nil {
			nextBtn.OnClick(o.OnNext)
		}
		nextBtn.Children(func() {
			ui.Text(o.NextLabel)
			iui.GlyphIcon(icons.MaterialChevronRight).Element(18).Style(s.Of(s.Width(18), s.Height(18), s.NoShrink(true)))
		})
	})
}

// authSecondaryAction matches Solian's AuthSecondaryAction: right-aligned
// compact text button in onSurfaceVariant with trailing 18px icon.
func authSecondaryAction(label string, icon iui.Icon, enabled bool, onClick func()) {
	btn := ui.ButtonBase().Label(label).Style(s.Of(
		s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8),
		s.Padding(8, 12), s.Radius(iui.RadiusCapsule),
		s.Background(s.Transparent), s.TextColor(iui.Dim),
		s.Font(iui.FontSans), s.FontSize(13), s.FontWeight(s.Medium),
		s.Hover(s.Background(iui.Base300Soft), s.TextColor(iui.BaseContent)),
		s.Disabled(s.Opacity(0.5)),
		cardMotion,
	))
	if !enabled {
		btn.Disabled(true)
	}
	if onClick != nil {
		btn.OnClick(onClick)
	}
	btn.Children(func() {
		ui.Text(label)
		if icon != (iui.Icon{}) {
			icon.Element(18).Style(s.Of(s.Width(18), s.Height(18), s.NoShrink(true)))
		}
	})
}

func authInlineAction(label string, icon iui.Icon, enabled bool, onClick func()) {
	btn := ui.ButtonBase().Label(label).Style(s.Of(
		s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6),
		s.Padding(6, 10), s.Radius(iui.RadiusCapsule),
		s.Background(s.Transparent), s.TextColor(iui.Primary),
		s.Font(iui.FontSans), s.FontSize(12.5), s.FontWeight(s.Semibold),
		s.Hover(s.Background(iui.PrimarySoft)),
		s.Disabled(s.Opacity(0.5)),
		cardMotion,
	))
	if !enabled {
		btn.Disabled(true)
	}
	if onClick != nil {
		btn.OnClick(onClick)
	}
	btn.Children(func() {
		if icon != (iui.Icon{}) {
			icon.Element(16).Style(s.Of(s.Width(16), s.Height(16), s.NoShrink(true)))
		}
		ui.Text(label)
	})
}

// authErrorBanner matches Solian's AuthErrorBanner: errorContainer card with
// leading error icon and message.
func authErrorBanner(errSig *ui.Signal[string]) {
	ui.Show(func() bool { return errSig.Get() != "" }, func() {
		ui.Row().Style(s.Of(
			s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(12),
			s.Padding(12), s.Radius(iui.RadiusControl),
			s.Background(iui.ErrorTint), s.TextColor(iui.Error),
			cardMotion,
			s.Enter(s.Opacity(0), s.Y(-4)),
			s.Exit(s.Opacity(0), s.Y(-4)),
		)).Children(func() {
			iui.GlyphIcon(icons.MaterialError).Element(20).Style(s.Of(s.Width(20), s.Height(20), s.TextColor(iui.Error), s.NoShrink(true)))
			ui.Text(errSig).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(13), s.LineHeight(1.45),
				s.TextColor(iui.Error), s.Grow(1), s.MinWidth(0),
			))
		})
	})
}

// authFactorRadioList matches Solian's AuthFactorRadioList: AuthSectionCard
// holding RadioListTile rows with leading primary icon, title/description,
// and trailing radio indicator. Blacklisted factors stay visible but disabled.
func authFactorRadioList(
	factors []network.AuthFactor,
	selected *network.AuthFactor,
	blacklisted []string,
	enabled bool,
	onSelect func(network.AuthFactor),
) {
	ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Radius(iui.RadiusCard), s.Background(iui.CardBg),
		s.Overflow(s.Clip),
	)).Children(func() {
		for _, item := range factors {
			f := item
			isBlacklisted := false
			for _, id := range blacklisted {
				if id == f.ID {
					isBlacklisted = true
					break
				}
			}
			isSelected := selected != nil && selected.ID == f.ID
			canSelect := enabled && !isBlacklisted
			title := factorTitle(f)
			desc := factorDescription(f)

			row := ui.ButtonBase().Label(title).Style(s.Of(
				s.Direction(s.Horizontal), s.Width(s.Fill), s.Padding(14, 16), s.Gap(14),
				s.Align(s.Center), s.Background(s.Transparent),
				s.Hover(s.Background(iui.CardBgHover)),
				s.Disabled(s.Opacity(0.45)),
				cardMotion,
			))
			if !canSelect {
				row.Disabled(true)
			}
			if canSelect && onSelect != nil {
				row.OnClick(func() { onSelect(f) })
			}
			row.Children(func() {
				factorIcon(f.Type).Element(22).Style(s.Of(s.Width(22), s.Height(22), s.TextColor(iui.Primary), s.NoShrink(true)))
				ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(2))).Children(func() {
					ui.Text(title).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(14.5), s.FontWeight(s.Semibold),
						s.LineHeight(1.3), s.TextColor(iui.BaseContent),
					))
					if desc != "" {
						ui.Text(desc).Style(s.Of(
							s.Font(iui.FontSans), s.FontSize(12.5), s.LineHeight(1.4),
							s.TextColor(iui.Dim),
						))
					}
				})
				// Trailing radio ring.
				borderCol := iui.Line
				if isSelected {
					borderCol = iui.Primary
				}
				ui.Box().Style(s.Of(
					s.Width(20), s.Height(20), s.Radius(10), s.NoShrink(true),
					s.BorderWidth(2), s.BorderColor(borderCol),
					s.Align(s.Center), s.Justify(s.Center),
				)).Children(func() {
					if isSelected {
						ui.Box().Style(s.Of(
							s.Width(10), s.Height(10), s.Radius(5),
							s.Background(iui.Primary),
						))
					}
				})
			})
		}
	})
}
