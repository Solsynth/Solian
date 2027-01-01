package app

import (
	"context"
	"net/mail"
	"net/url"
	"regexp"
	"strings"

	"solian/assets"
	"solian/internal/network"
	"solian/locales"

	"src.solsynth.dev/islandui/iuf/blueprints/iui"
	"src.solsynth.dev/islandui/iuf/icons"
	s "src.solsynth.dev/islandui/iuf/style"
	"src.solsynth.dev/islandui/iuf/ui"
)

// AccountCreationSource optionally implements Stargate's account validation and
// registration endpoints. *network.Client implements this.
type AccountCreationSource interface {
	ValidateAccount(ctx context.Context, req network.ValidateAccountRequest) error
	CreateAccount(ctx context.Context, req network.CreateAccountRequest) error
}

type createAccountStage uint8

const (
	createStageEmail createAccountStage = iota
	createStagePassword
	createStageProfile
	createStageTerms
	createStageComplete
)

var (
	usernamePattern      = regexp.MustCompile(`^[A-Za-z0-9_-]{2,256}$`)
	usernameCleanPattern = regexp.MustCompile(`[^A-Za-z0-9_-]`)
	reLower              = regexp.MustCompile(`[a-z]`)
	reUpper              = regexp.MustCompile(`[A-Z]`)
	reDigit              = regexp.MustCompile(`\d`)
	reSymbol             = regexp.MustCompile(`[^A-Za-z0-9]`)
)

type oidcProvider struct {
	key   string
	label string
}

var createAccountProviders = []oidcProvider{
	{key: "github", label: "GitHub"},
	{key: "google", label: "Google"},
	{key: "apple", label: "Apple"},
}

func suggestUsername(email string) string {
	prefix := strings.TrimSpace(email)
	if at := strings.IndexByte(prefix, '@'); at >= 0 {
		prefix = prefix[:at]
	}
	cleaned := usernameCleanPattern.ReplaceAllString(prefix, "")
	if len(cleaned) < 2 {
		return ""
	}
	if len(cleaned) > 32 {
		return cleaned[:32]
	}
	return cleaned
}

func isValidEmail(raw string) bool {
	email := strings.TrimSpace(raw)
	if email == "" || strings.ContainsAny(email, " \t\r\n") {
		return false
	}
	addr, err := mail.ParseAddress(email)
	if err != nil || addr.Address != email {
		return false
	}
	at := strings.LastIndexByte(email, '@')
	if at <= 0 || at >= len(email)-1 {
		return false
	}
	domain := email[at+1:]
	dot := strings.LastIndexByte(domain, '.')
	return dot > 0 && dot < len(domain)-1
}

func passwordStrength(value string) int {
	if value == "" {
		return 0
	}
	if len(value) < 8 {
		return 1
	}
	score := 1
	if len(value) >= 12 {
		score++
	}
	classes := 0
	for _, re := range []*regexp.Regexp{reLower, reUpper, reDigit, reSymbol} {
		if re.MatchString(value) {
			classes++
		}
	}
	if classes >= 2 {
		score++
	}
	if score > 3 {
		return 3
	}
	return score
}

func serverLanguageCode(locale string) string {
	if strings.HasPrefix(strings.ToLower(locale), "zh") {
		return "zh-hans"
	}
	return "en-us"
}

// createAccountPage renders Solian's CreateAccountScreen + CreateAccountContent
// 1:1 (lib/auth/create_account.dart + lib/auth/create_account_content.dart).
func (a *App) createAccountPage(wide func() bool) {
	c := ui.Current()
	ctx, cancel := context.WithCancel(context.Background())
	ui.OnCleanup(cancel)

	stage := ui.NewSignal(createStageEmail)
	stepGen := ui.NewSignal(0)
	stepDir := ui.NewSignal(float32(1))
	busy := ui.NewSignal(false)
	errSig := ui.NewSignal("")

	emailDraft := ui.NewSignal("")
	spellDraft := ui.NewSignal("")
	showInvite := ui.NewSignal(false)
	passwordDraft := ui.NewSignal("")
	showPassword := ui.NewSignal(false)
	usernameDraft := ui.NewSignal("")
	nicknameDraft := ui.NewSignal("")
	termsAccepted := ui.NewSignal(false)
	postCreateOpen := ui.NewSignal(false)

	goStage := func(next createAccountStage, dir float32) {
		errSig.Set("")
		stepDir.Set(dir)
		stage.Set(next)
		stepGen.Set(stepGen.Peek() + 1)
	}

	launchOIDC := func(provider string) {
		devID, _ := deviceInfo()
		q := url.Values{}
		q.Set("returnUrl", "solian://auth/callback")
		q.Set("deviceId", devID)
		q.Set("flow", "login")
		target := a.session.server + "/stargate/auth/login/" + provider + "?" + q.Encode()
		c.OpenURL(target)
	}

	validateEmailStep := func() {
		email := strings.TrimSpace(emailDraft.Peek())
		spell := strings.TrimSpace(spellDraft.Peek())
		hasEmail := email != ""
		hasSpell := spell != ""
		if hasEmail && (strings.Contains(email, "+") || !isValidEmail(email)) {
			return
		}
		if !hasEmail && !hasSpell {
			return
		}
		if busy.Peek() {
			return
		}
		advance := func() {
			if strings.TrimSpace(usernameDraft.Peek()) == "" {
				if suggested := suggestUsername(email); suggested != "" {
					usernameDraft.Set(suggested)
				}
			}
			goStage(createStagePassword, 1)
		}
		src, ok := a.session.source.(AccountCreationSource)
		if !ok {
			advance()
			return
		}
		busy.Set(true)
		errSig.Set("")
		req := network.ValidateAccountRequest{}
		if hasEmail {
			req.Email = email
		}
		if hasSpell {
			req.AffiliationSpell = spell
		}
		go func() {
			err := src.ValidateAccount(ctx, req)
			c.Post(func() {
				busy.Set(false)
				if err != nil {
					errSig.Set(err.Error())
					return
				}
				advance()
			})
		}()
	}

	validatePasswordStep := func() {
		pw := passwordDraft.Peek()
		if len(pw) < 4 || len(pw) > 128 || busy.Peek() {
			return
		}
		goStage(createStageProfile, 1)
	}

	validateProfileStep := func() {
		username := strings.TrimSpace(usernameDraft.Peek())
		nickname := strings.TrimSpace(nicknameDraft.Peek())
		if username == "" || nickname == "" || !usernamePattern.MatchString(username) || busy.Peek() {
			return
		}
		src, ok := a.session.source.(AccountCreationSource)
		if !ok {
			goStage(createStageTerms, 1)
			return
		}
		busy.Set(true)
		errSig.Set("")
		go func() {
			err := src.ValidateAccount(ctx, network.ValidateAccountRequest{Name: username})
			c.Post(func() {
				busy.Set(false)
				if err != nil {
					errSig.Set(err.Error())
					return
				}
				goStage(createStageTerms, 1)
			})
		}()
	}

	validateTermsStep := func() {
		if !termsAccepted.Peek() || busy.Peek() {
			return
		}
		goStage(createStageComplete, 1)
	}

	submitCreateAccount := func() {
		if busy.Peek() {
			return
		}
		src, ok := a.session.source.(AccountCreationSource)
		if !ok {
			errSig.Set("Account creation is not available")
			return
		}
		req := network.CreateAccountRequest{
			Name:             strings.TrimSpace(usernameDraft.Peek()),
			Nick:             strings.TrimSpace(nicknameDraft.Peek()),
			Email:            strings.TrimSpace(emailDraft.Peek()),
			Password:         passwordDraft.Peek(),
			AffiliationSpell: strings.TrimSpace(spellDraft.Peek()),
			Language:         serverLanguageCode(c.Locale()),
		}
		busy.Set(true)
		errSig.Set("")
		go func() {
			err := src.CreateAccount(ctx, req)
			c.Post(func() {
				busy.Set(false)
				if err != nil {
					errSig.Set(err.Error())
					return
				}
				postCreateOpen.Set(true)
			})
		}()
	}

	// Post-create confirmation dialog matching _PostCreateModal.
	iui.Dialog(postCreateOpen, iui.DialogOptions{
		Title:      locales.PostCreateAccountTitle(),
		CloseLabel: locales.Close(),
		MaxWidth:   400,
		MaxHeight:  440,
	}, func() {
		hasEmail := strings.TrimSpace(emailDraft.Peek()) != ""
		ui.Column().Style(s.Of(
			s.Width(s.Fill), s.Padding(24), s.Gap(16), s.Align(s.Stretch),
		)).Children(func() {
			ui.Box().Style(s.Of(s.Width(s.Fill), s.Align(s.Center))).Children(func() {
				iui.GlyphIcon(icons.MaterialCelebration).Element(48).Style(s.Of(s.Width(48), s.Height(48), s.TextColor(iui.Primary)))
			})
			ui.Text(locales.PostCreateAccountTitle()).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(22), s.FontWeight(s.Semibold),
				s.TextColor(iui.BaseContent), s.TextAlign(s.Center),
			))
			ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(8))).Children(func() {
				ui.Text(locales.PostCreateAccountNext()).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(15), s.FontWeight(s.Semibold),
					s.TextColor(iui.BaseContent),
				))
				if hasEmail {
					authBulletPoint(func() {
						ui.Text(locales.PostCreateAccountNext1()).Style(s.Of(
							s.Font(iui.FontSans), s.FontSize(13.5), s.LineHeight(1.45), s.TextColor(iui.Dim),
						))
					})
				}
				authBulletPoint(func() {
					ui.Text(locales.PostCreateAccountNext2()).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(13.5), s.LineHeight(1.45), s.TextColor(iui.Dim),
					))
				})
			})
			loginBtn := ui.ButtonBase().Label(locales.LoginTitle()).Style(s.Of(
				s.Direction(s.Horizontal), s.Width(s.Fill), s.MinHeight(44),
				s.Align(s.Center), s.Justify(s.Center), s.Gap(8),
				s.Radius(iui.RadiusCapsule), s.Background(iui.Primary), s.TextColor(iui.PrimaryContent),
				s.Font(iui.FontSans), s.FontSize(14), s.FontWeight(s.Semibold),
				s.Hover(s.Background(iui.Primary.Alpha(0.88))),
				s.Pressed(s.Background(iui.Primary.Alpha(0.76))),
				cardMotion,
			))
			loginBtn.OnClick(func() {
				postCreateOpen.Set(false)
				a.popRoute()
				a.openLogin()
			})
			loginBtn.Children(func() {
				iui.GlyphIcon(icons.MaterialLogin).Element(18).Style(s.Of(s.Width(18), s.Height(18)))
				ui.Text(locales.LoginTitle())
			})
		})
	})

	page := ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Height(s.Fill), s.Background(iui.Base100),
	))
	page.Children(func() {
		a.subPageHeader(locales.CreateAccount(), iui.GlyphIcon(icons.MaterialPersonAdd), nil)

		// Top 4 DIP linear progress bar matching CreateAccountContent (period / 5).
		ui.Box().Style(s.Of(
			s.Width(s.Fill), s.Height(4), s.Overflow(s.Clip),
			s.Background(iui.RailActiveBg),
			authProgressMotion,
		)).Children(func() {
			ui.Box().Style(s.Of(
				s.Height(4), s.Background(iui.Primary),
				s.Dynamic(func() s.Attr {
					if busy.Get() {
						return s.Of(s.Width(s.Percent(100)), s.Opacity(0.85))
					}
					pct := float32(stage.Get()) / 5.0 * 100.0
					return s.Of(s.Width(s.Percent(pct)), s.Opacity(1))
				}),
				authProgressMotion,
			))
		})

		sv := iui.ScrollView(iui.ScrollOptions{Extent: 28, Color: iui.Base100}, func() {
			ui.AnimatedView(authShellAnim, authShellTransition).Style(s.Of(
				s.Width(s.Fill), s.MinHeight(s.Percent(100)),
				s.Align(s.Center), s.Justify(s.Center),
				s.Padding(32, 24),
			)).Children(func() {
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
							case createStagePassword:
								authFormColumn(func() {
									authFormHeader(
										iui.GlyphIcon(icons.MaterialPassword),
										locales.LoginPassword(),
										locales.LoginFactorPasswordDesc(),
									)
									authErrorBanner(errSig)

									ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(authGapSm))).Children(func() {
										ui.Dynamic(func() {
											vis := showPassword.Get()
											pw := passwordDraft.Peek()
											invalid := pw != "" && (len(pw) < 4 || len(pw) > 128)
											ui.Row().Style(s.Of(
												s.Direction(s.Horizontal), s.Width(s.Fill),
												s.Align(s.Center), s.Gap(6),
											)).Children(func() {
												ui.Box().Style(s.Of(s.Grow(1), s.MinWidth(0))).Children(func() {
													tf := iui.TextField(passwordDraft, iui.FieldOptions{
														Label:    locales.LoginPassword(),
														Password: !vis,
														Invalid:  invalid,
													})
													if tf.Input != nil {
														tf.Input.OnSubmit(validatePasswordStep)
													}
												})
												tip := locales.CreateAccountShowPassword()
												icon := iui.GlyphIcon(icons.MaterialVisibility)
												if vis {
													tip = locales.CreateAccountHidePassword()
													icon = iui.GlyphIcon(icons.MaterialVisibilityOff)
												}
												toggleBtn := ui.ButtonBase().Label(tip).Tooltip(tip).Style(s.Of(
													s.Width(40), s.Height(40), s.Radius(20), s.NoShrink(true),
													s.Align(s.Center), s.Justify(s.Center),
													s.Background(s.Transparent), s.TextColor(iui.Dim),
													s.Hover(s.Background(iui.PillBg), s.TextColor(iui.BaseContent)),
													cardMotion,
												))
												toggleBtn.OnClick(func() { showPassword.Set(!showPassword.Peek()) })
												toggleBtn.Children(func() {
													icon.Element(20).Style(s.Of(s.Width(20), s.Height(20)))
												})
											})
										})

										ui.Dynamic(func() {
											pw := passwordDraft.Get()
											if pw == "" {
												return
											}
											if len(pw) < 4 {
												ui.Text(locales.CreateAccountPasswordTooShort()).Style(s.Of(
													s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Error),
												))
												return
											}
											if len(pw) > 128 {
												ui.Text(locales.CreateAccountPasswordTooLong()).Style(s.Of(
													s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Error),
												))
												return
											}
											strength := passwordStrength(pw)
											var strengthLabel string
											var strengthColor s.Color
											switch strength {
											case 1:
												strengthLabel = locales.CreateAccountPasswordWeak()
												strengthColor = iui.Error
											case 2:
												strengthLabel = locales.CreateAccountPasswordFair()
												strengthColor = iui.Warning
											default:
												strengthLabel = locales.CreateAccountPasswordStrong()
												strengthColor = iui.Primary
											}
											ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Width(s.Fill), s.Gap(4))).Children(func() {
												for bar := 1; bar <= 3; bar++ {
													bg := iui.LineSoft
													if bar <= strength {
														bg = strengthColor
													}
													ui.Box().Style(s.Of(
														s.Grow(1), s.Height(4), s.Radius(2), s.Background(bg),
														authProgressMotion,
													))
												}
											})
											ui.Text(strengthLabel).Style(s.Of(
												s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Dim),
											))
										})
									})

									ui.Dynamic(func() {
										pw := passwordDraft.Get()
										valid := len(pw) >= 4 && len(pw) <= 128
										authFormActions(authActionsOptions{
											ShowBack:  true,
											BackLabel: locales.Back(),
											OnBack:    func() { goStage(createStageEmail, -1) },
											NextLabel: locales.LoginNext(),
											Busy:      busy.Get() || !valid,
											OnNext:    validatePasswordStep,
										})
									})
								})

							case createStageProfile:
								authFormColumn(func() {
									authFormHeader(
										iui.GlyphIcon(icons.MaterialPerson),
										locales.CreateAccountProfile(),
										locales.CreateAccountProfileDesc(),
									)
									authErrorBanner(errSig)

									tfUser := iui.TextField(usernameDraft, iui.FieldOptions{
										Label: locales.CreateAccountUsernameLabel(),
									})
									if tfUser.Input != nil {
										tfUser.Input.OnSubmit(validateProfileStep)
									}
									ui.Dynamic(func() {
										u := strings.TrimSpace(usernameDraft.Get())
										if u != "" && !usernamePattern.MatchString(u) {
											ui.Text(locales.CreateAccountUsernameProblem()).Style(s.Of(
												s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Error),
											))
											return
										}
										helper := locales.CreateAccountUsernameCannotChange()
										if len(u) >= 2 && usernamePattern.MatchString(u) {
											helper = locales.CreateAccountUsernamePreview(u)
										}
										ui.Text(helper).Style(s.Of(
											s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Dim),
										))
									})

									tfNick := iui.TextField(nicknameDraft, iui.FieldOptions{
										Label: locales.CreateAccountNicknameLabel(),
									})
									if tfNick.Input != nil {
										tfNick.Input.OnSubmit(validateProfileStep)
									}

									ui.Dynamic(func() {
										u := strings.TrimSpace(usernameDraft.Get())
										n := strings.TrimSpace(nicknameDraft.Get())
										valid := u != "" && n != "" && usernamePattern.MatchString(u)
										authFormActions(authActionsOptions{
											ShowBack:  true,
											BackLabel: locales.Back(),
											OnBack:    func() { goStage(createStagePassword, -1) },
											NextLabel: locales.LoginNext(),
											Busy:      busy.Get() || !valid,
											OnNext:    validateProfileStep,
										})
									})
								})

							case createStageTerms:
								hasEmail := strings.TrimSpace(emailDraft.Peek()) != ""
								authFormColumn(func() {
									authFormHeader(
										iui.GlyphIcon(icons.MaterialDescription),
										locales.CreateAccountToS(),
										locales.CreateAccountNotice(),
									)
									authErrorBanner(errSig)

									// AuthSectionCard with bullet notices.
									ui.Column().Style(s.Of(
										s.Width(s.Fill), s.Padding(16, 16, 12, 16), s.Gap(authGapSm),
										s.Radius(iui.RadiusCard), s.Background(iui.CardBg),
									)).Children(func() {
										ui.Text(locales.CreateAccountNotice()).Style(s.Of(
											s.Font(iui.FontSans), s.FontSize(13.5), s.FontWeight(s.Semibold),
											s.TextColor(iui.BaseContent),
										))
										authBulletPoint(func() {
											ui.Text(locales.CreateAccountTermAgreeBullet()).Style(s.Of(
												s.Font(iui.FontSans), s.FontSize(13), s.LineHeight(1.45), s.TextColor(iui.Dim),
											))
											termsLink := ui.ButtonBase().Label(locales.LoginTermsLink()).Style(s.Of(
												s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(4),
												s.Padding(4, 0), s.Background(s.Transparent), s.TextColor(iui.Primary),
												s.Font(iui.FontSans), s.FontSize(13), s.FontWeight(s.Semibold),
												s.Hover(s.TextColor(iui.Primary.Alpha(0.75))),
												iui.ButtonMotion,
											))
											termsLink.OnClick(func() { c.OpenURL(solianTermsURL) })
											termsLink.Children(func() {
												ui.Text(locales.LoginTermsLink())
												iui.GlyphIcon(icons.MaterialOpenInNew).Element(15).Style(s.Of(s.Width(15), s.Height(15)))
											})
										})
										if hasEmail {
											authBulletPoint(func() {
												ui.Text(locales.CreateAccountConfirmEmail()).Style(s.Of(
													s.Font(iui.FontSans), s.FontSize(13), s.LineHeight(1.45), s.TextColor(iui.Dim),
												))
											})
										}
										authBulletPoint(func() {
											ui.Text(locales.CreateAccountNoAltAccounts()).Style(s.Of(
												s.Font(iui.FontSans), s.FontSize(13), s.LineHeight(1.45), s.TextColor(iui.Dim),
											))
										})
									})

									// CheckboxListTile card.
									ui.Dynamic(func() {
										checked := termsAccepted.Get()
										row := ui.ButtonBase().Label(locales.CreateAccountAgreeTerms()).Style(s.Of(
											s.Direction(s.Horizontal), s.Width(s.Fill),
											s.Padding(12, 16), s.Gap(12), s.Align(s.Center),
											s.Radius(iui.RadiusCard), s.Background(iui.CardBg),
											s.Hover(s.Background(iui.CardBgHover)),
											cardMotion,
										))
										row.OnClick(func() { termsAccepted.Set(!termsAccepted.Peek()) })
										row.Children(func() {
											boxBg := s.Transparent
											boxBorder := iui.Dim
											if checked {
												boxBg = iui.Primary
												boxBorder = iui.Primary
											}
											ui.Box().Style(s.Of(
												s.Width(20), s.Height(20), s.Radius(4), s.NoShrink(true),
												s.BorderWidth(2), s.BorderColor(boxBorder), s.Background(boxBg),
												s.Align(s.Center), s.Justify(s.Center),
												cardMotion,
											)).Children(func() {
												if checked {
													iui.GlyphIcon(icons.MaterialCheck).Element(14).Style(s.Of(s.Width(14), s.Height(14), s.TextColor(iui.PrimaryContent)))
												}
											})
											ui.Text(locales.CreateAccountAgreeTerms()).Style(s.Of(
												s.Font(iui.FontSans), s.FontSize(13.5), s.LineHeight(1.4),
												s.TextColor(iui.BaseContent), s.Grow(1), s.MinWidth(0),
											))
										})
									})

									ui.Dynamic(func() {
										authFormActions(authActionsOptions{
											ShowBack:  true,
											BackLabel: locales.Back(),
											OnBack:    func() { goStage(createStageProfile, -1) },
											NextLabel: locales.LoginNext(),
											Busy:      busy.Get() || !termsAccepted.Get(),
											OnNext:    validateTermsStep,
										})
									})
								})

							case createStageComplete:
								authFormColumn(func() {
									authFormHeader(
										iui.FilledGlyphIcon(icons.MaterialCheckCircle),
										locales.CreateAccountAlmostThere(),
										locales.CreateAccountAlmostThereHint(),
									)
									authErrorBanner(errSig)

									// Fallback to web registration if server requires a browser captcha.
									ui.Show(func() bool { return errSig.Get() != "" }, func() {
										ui.Column().Style(s.Of(
											s.Width(s.Fill), s.Padding(12, 14), s.Gap(8),
											s.Radius(iui.RadiusCard), s.Background(iui.CardBg),
										)).Children(func() {
											ui.Text(locales.CreateAccountCaptchaNotice()).Style(s.Of(
												s.Font(iui.FontSans), s.FontSize(12.5), s.LineHeight(1.45), s.TextColor(iui.Dim),
											))
											iui.Button(locales.CreateAccountOpenWebRegister(), iui.ButtonOptions{
												Size: iui.SizeSmall,
												OnClick: func() {
													c.OpenURL("https://solian.app/auth/create-account")
												},
											})
										})
									})

									ui.Dynamic(func() {
										isBusy := busy.Get()
										ui.Row().Style(s.Of(
											s.Direction(s.Horizontal), s.Width(s.Fill),
											s.Align(s.Center), s.Justify(s.SpaceBetween),
										)).Children(func() {
											backBtn := ui.ButtonBase().Label(locales.Back()).Disabled(isBusy).Style(s.Of(
												s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(4),
												s.MinHeight(40), s.Padding(8, 14, 8, 10), s.Radius(iui.RadiusCapsule),
												s.Background(s.Transparent), s.TextColor(iui.Primary),
												s.Font(iui.FontSans), s.FontSize(13.5), s.FontWeight(s.Semibold),
												s.Hover(s.Background(iui.PrimarySoft)),
												s.Disabled(s.Opacity(0.5)),
												cardMotion,
											))
											backBtn.OnClick(func() { goStage(createStageTerms, -1) })
											backBtn.Children(func() {
												iui.GlyphIcon(icons.MaterialChevronLeft).Element(18).Style(s.Of(s.Width(18), s.Height(18)))
												ui.Text(locales.Back())
											})

											submitBtn := ui.ButtonBase().Label(locales.CreateAccount()).Disabled(isBusy).Style(s.Of(
												s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8),
												s.MinHeight(44), s.Padding(10, 20, 10, 16), s.Radius(iui.RadiusCapsule),
												s.Background(iui.Primary), s.TextColor(iui.PrimaryContent),
												s.Font(iui.FontSans), s.FontSize(13.5), s.FontWeight(s.Semibold),
												s.Hover(s.Background(iui.Primary.Alpha(0.88))),
												s.Pressed(s.Background(iui.Primary.Alpha(0.76)), s.Y(1)),
												s.Disabled(s.Opacity(0.5)),
												cardMotion,
											))
											submitBtn.OnClick(submitCreateAccount)
											submitBtn.Children(func() {
												iui.GlyphIcon(icons.MaterialPersonAdd).Element(18).Style(s.Of(s.Width(18), s.Height(18)))
												ui.Text(locales.CreateAccount())
											})
										})
									})
								})

							default: // createStageEmail
								authFormColumn(func() {
									authFormHeader(
										iui.GlyphIcon(icons.MaterialMail),
										locales.CreateAccount(),
										locales.CreateAccountDescription(),
									)
									authErrorBanner(errSig)

									// OIDC provider buttons (GitHub, Google, Apple).
									ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(authGapSm))).Children(func() {
										for _, p := range createAccountProviders {
											prov := p
											btn := ui.ButtonBase().Label(locales.CreateAccountContinueWith(prov.label)).Style(s.Of(
												s.Direction(s.Horizontal), s.Width(s.Fill), s.MinHeight(42),
												s.Padding(8, 16), s.Gap(10),
												s.Align(s.Center), s.Justify(s.Center),
												s.Radius(iui.RadiusCapsule),
												s.BorderWidth(1), s.BorderColor(iui.Line),
												s.Background(s.Transparent), s.TextColor(iui.BaseContent),
												s.Font(iui.FontSans), s.FontSize(13.5), s.FontWeight(s.Medium),
												s.Hover(s.Background(iui.PillBg)),
												s.Pressed(s.Background(iui.Base300)),
												cardMotion,
											))
											btn.OnClick(func() { launchOIDC(prov.key) })
											btn.Children(func() {
												if icon := assets.OIDCProviderIcon(prov.key); icon != nil {
													ui.Icon(icon).Style(s.Of(s.Width(18), s.Height(18), s.TextColor(iui.BaseContent)))
												}
												ui.Text(locales.CreateAccountContinueWith(prov.label))
											})
										}
									})

									// Divider: Or continue with email.
									ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center))).Children(func() {
										ui.Box().Style(s.Of(s.Grow(1), s.Height(1), s.Background(iui.LineSoft)))
										ui.Text(locales.CreateAccountOrWithEmail()).Style(s.Of(
											s.Padding(0, 12), s.Font(iui.FontSans), s.FontSize(12),
											s.FontWeight(s.Medium), s.TextColor(iui.Dim), s.NoShrink(true),
										))
										ui.Box().Style(s.Of(s.Grow(1), s.Height(1), s.Background(iui.LineSoft)))
									})

									// Email field.
									tfEmail := iui.TextField(emailDraft, iui.FieldOptions{
										Label: locales.CreateAccountEmail(),
									})
									if tfEmail.Input != nil {
										tfEmail.Input.OnSubmit(validateEmailStep)
									}
									ui.Dynamic(func() {
										em := strings.TrimSpace(emailDraft.Get())
										if em == "" {
											return
										}
										if strings.Contains(em, "+") {
											ui.Text(locales.CreateAccountEmailPlusProblem()).Style(s.Of(
												s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Error),
											))
										} else if !isValidEmail(em) {
											ui.Text(locales.CreateAccountEmailInvalid()).Style(s.Of(
												s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Error),
											))
										}
									})

									// Invite code / Affiliation spell field or reveal button.
									ui.Dynamic(func() {
										if showInvite.Get() || strings.TrimSpace(spellDraft.Get()) != "" {
											tfSpell := iui.TextField(spellDraft, iui.FieldOptions{
												Label: locales.CreateAccountAffiliationSpell(),
												Hint:  locales.CreateAccountAffiliationSpellHint(),
											})
											if tfSpell.Input != nil {
												tfSpell.Input.OnSubmit(validateEmailStep)
											}
											return
										}
										ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Width(s.Fill), s.Justify(s.End))).Children(func() {
											authInlineAction(locales.CreateAccountHaveInviteCode(), iui.Icon{}, !busy.Get(), func() {
												showInvite.Set(true)
											})
										})
									})

									ui.Dynamic(func() {
										em := strings.TrimSpace(emailDraft.Get())
										sp := strings.TrimSpace(spellDraft.Get())
										hasEmail := em != ""
										hasSpell := sp != ""
										emailValid := hasSpell
										if hasEmail {
											emailValid = !strings.Contains(em, "+") && isValidEmail(em)
										}
										authFormActions(authActionsOptions{
											NextLabel: locales.LoginNext(),
											Busy:      busy.Get() || !emailValid,
											OnNext:    validateEmailStep,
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

func authBulletPoint(children func()) {
	ui.Row().Style(s.Of(
		s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Start),
		s.Padding(3, 0), s.Gap(10),
	)).Children(func() {
		ui.Box().Style(s.Of(
			s.Width(6), s.Height(6), s.Radius(3), s.MarginTop(7),
			s.Background(iui.Dim), s.NoShrink(true),
		))
		ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(2))).Children(children)
	})
}
