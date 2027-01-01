package app

import (
	"context"
	"errors"
	"strings"

	"solian/internal/network"
	"solian/locales"

	"src.solsynth.dev/islandui/iuf/blueprints/iui"
	"src.solsynth.dev/islandui/iuf/icons"
	s "src.solsynth.dev/islandui/iuf/style"
	"src.solsynth.dev/islandui/iuf/ui"
)

// SudoSource starts and completes a session elevation challenge.
type SudoSource interface {
	CreateSudoChallenge(ctx context.Context) (network.AuthChallenge, error)
	ListAuthFactors(ctx context.Context, challengeID string) ([]network.AuthFactor, error)
	RequestAuthFactorCode(ctx context.Context, challengeID, factorID string) error
	VerifyAuthFactor(ctx context.Context, challengeID, factorID, secret string) (network.AuthChallenge, error)
}

// sudoPrompt drives the step-up elevation dialog reused by gated actions.
type sudoPrompt struct {
	open      *ui.Signal[bool]
	loading   *ui.Signal[bool]
	factors   *ui.Signal[[]network.AuthFactor]
	challenge *ui.Signal[*network.AuthChallenge]
	picked    *ui.Signal[*network.AuthFactor]
	step      *ui.Signal[int]
	secret    *ui.Signal[string]
	errMsg    *ui.Signal[string]
	busy      *ui.Signal[bool]
	onDone    func()
	onErr     func(error)
}

func newSudoPrompt() *sudoPrompt {
	return &sudoPrompt{
		open:      ui.NewSignal(false),
		loading:   ui.NewSignal(false),
		factors:   ui.NewSignalFunc[[]network.AuthFactor](nil, nil),
		challenge: ui.NewSignal[*network.AuthChallenge](nil),
		picked:    ui.NewSignalFunc[*network.AuthFactor](nil, nil),
		step:      ui.NewSignal(0),
		secret:    ui.NewSignal(""),
		errMsg:    ui.NewSignal(""),
		busy:      ui.NewSignal(false),
	}
}

// isSudoRequired reports whether err is Stargate refusing a gated action until
// the session is elevated.
func isSudoRequired(err error) bool {
	var apiErr *network.APIError
	return errors.As(err, &apiErr) && apiErr.Status == 403 && apiErr.Code == "AUTH_SUDO_REQUIRED"
}

func isSudoNoFactors(err error) bool {
	var apiErr *network.APIError
	return errors.As(err, &apiErr) && apiErr.Status == 403 && apiErr.Code == "AUTH_NO_AUTH_FACTORS"
}

func sudoFactorLabel(f network.AuthFactor) string {
	switch f.Type {
	case network.FactorPassword:
		return locales.LoginFactorPassword()
	case network.FactorEmail:
		return locales.LoginFactorEmail()
	case network.FactorTOTP:
		return locales.LoginFactorTOTP()
	case network.FactorRecovery:
		return locales.LoginFactorRecovery()
	case network.FactorSMS:
		return locales.AuthFactorSMS()
	}
	if l := strings.TrimSpace(f.DisplayLabel()); l != "" {
		return l
	}
	return locales.Verification()
}

// runWithSudo runs action; when the server answers AUTH_SUDO_REQUIRED it opens
// the elevation prompt and retries action once after confirmation.
func (a *App) runWithSudo(
	c *ui.Context,
	sp *sudoPrompt,
	action func(context.Context) error,
	onOK func(),
	onErr func(error),
) {
	var run func(bool)
	run = func(retried bool) {
		go func() {
			err := action(context.Background())
			c.Post(func() {
				if err == nil {
					if onOK != nil {
						onOK()
					}
					return
				}
				if isSudoRequired(err) && !retried {
					a.startSudoPrompt(c, sp, func() { run(true) }, onErr)
					return
				}
				if onErr != nil {
					onErr(err)
				}
			})
		}()
	}
	run(false)
}

func (a *App) startSudoPrompt(c *ui.Context, sp *sudoPrompt, onDone func(), onErr func(error)) {
	src, ok := a.session.source.(SudoSource)
	if !ok {
		if onErr != nil {
			onErr(errors.New(locales.SudoUnavailable()))
		}
		return
	}
	sp.open.Set(true)
	sp.loading.Set(true)
	sp.errMsg.Set("")
	sp.step.Set(0)
	sp.picked.Set(nil)
	sp.secret.Set("")
	sp.factors.Set(nil)
	go func() {
		ch, err := src.CreateSudoChallenge(context.Background())
		if err != nil {
			c.Post(func() {
				sp.loading.Set(false)
				if isSudoNoFactors(err) {
					sp.errMsg.Set(locales.SudoNoFactors())
				} else {
					sp.errMsg.Set(err.Error())
				}
				if onErr != nil {
					onErr(err)
				}
			})
			return
		}
		factors, err := src.ListAuthFactors(context.Background(), ch.ID)
		c.Post(func() {
			sp.loading.Set(false)
			if err != nil {
				sp.errMsg.Set(err.Error())
				if onErr != nil {
					onErr(err)
				}
				return
			}
			factors = filterSudoFactors(factors, ch.BlacklistFactors)
			cp := ch
			sp.challenge.Set(&cp)
			sp.factors.Set(factors)
			if len(factors) == 1 {
				sp.picked.Set(&factors[0])
				sp.step.Set(1)
			}
		})
	}()
	// Remember what to do after elevation via a small field on the prompt? The
	// caller passes callbacks through sudoOnDone signals; keep them off signals
	// by closing over the dialog's retry click.
	sp.onDone = onDone
	sp.onErr = onErr
}

func filterSudoFactors(factors []network.AuthFactor, blacklist []string) []network.AuthFactor {
	if len(blacklist) == 0 {
		return factors
	}
	blocked := map[string]bool{}
	for _, id := range blacklist {
		blocked[id] = true
	}
	out := make([]network.AuthFactor, 0, len(factors))
	for _, f := range factors {
		if !blocked[f.ID] && f.Type != network.FactorInApp && f.Type != network.FactorNFC && f.Type != network.FactorPasskey {
			out = append(out, f)
		}
	}
	return out
}

func (a *App) sudoPromptDialog(sp *sudoPrompt) {
	c := ui.Current()
	iui.Dialog(sp.open, iui.DialogOptions{
		Title:      locales.SudoPromptTitle(),
		CloseLabel: locales.Close(),
		MaxWidth:   420,
	}, func() {
		ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(14, 16, 16, 18), s.Gap(12))).Children(func() {
			ui.Text(locales.SudoPromptDescription()).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(13), s.TextColor(iui.Dim), s.LineHeight(1.4),
			))
			if msg := sp.errMsg.Get(); msg != "" {
				ui.Text(msg).Style(s.Of(s.Font(iui.FontSans), s.FontSize(12.5), s.TextColor(iui.Error)))
			}
			ui.Dynamic(func() {
				if sp.loading.Get() {
					iui.LoadingSkeleton(iui.SkeletonOptions{Variant: iui.SkeletonRows, Rows: 2})
					return
				}
				if sp.step.Get() == 0 {
					factors := sp.factors.Get()
					if len(factors) == 0 {
						ui.Text(locales.SudoNoFactors()).Style(s.Of(
							s.Font(iui.FontSans), s.FontSize(13), s.TextColor(iui.Error),
						))
						return
					}
					for i := range factors {
						f := factors[i]
						btn := ui.ButtonBase().Label(sudoFactorLabel(f)).Style(s.Of(
							s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(10),
							s.Padding(9, 11), s.Radius(iui.RadiusControl), s.Background(iui.CardBg),
							s.Hover(s.Background(iui.CardBgHover)), cardMotion,
						))
						btn.OnClick(func() { a.pickSudoFactor(sp, c, f) })
						btn.Children(func() {
							ui.Text(sudoFactorLabel(f)).Style(s.Of(
								s.Font(iui.FontSans), s.FontSize(13.5), s.FontWeight(s.Semibold),
								s.TextColor(iui.BaseContent), s.Grow(1),
							))
							iui.GlyphIcon(icons.MaterialChevronRight).Element(18).Style(s.Of(s.Width(18), s.Height(18), s.TextColor(iui.Dim)))
						})
					}
					return
				}
				f := sp.picked.Get()
				if f == nil {
					return
				}
				label := locales.AuthCodeLabel()
				password := f.Type == network.FactorPassword
				if password {
					label = locales.LoginFactorPassword()
				}
				field := iui.TextField(sp.secret, iui.FieldOptions{
					Label:    label,
					Password: password,
					Size:     iui.FieldMedium,
				})
				field.Style(s.Of(s.Width(s.Fill)))
				ui.Row().Style(s.Of(
					s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(8),
				)).Children(func() {
					iui.Button(locales.Cancel(), iui.ButtonOptions{
						Size: iui.SizeSmall,
						OnClick: func() {
							sp.step.Set(0)
							sp.picked.Set(nil)
							sp.secret.Set("")
							sp.errMsg.Set("")
						},
					})
					ui.Box().Style(s.Of(s.Grow(1)))
					submitLabel := locales.Verify()
					if sp.busy.Get() {
						submitLabel = locales.Processing()
					}
					iui.ButtonPrimary(submitLabel, iui.ButtonOptions{
						Size:     iui.SizeSmall,
						Disabled: sp.busy.Get(),
						OnClick:  func() { a.submitSudoFactor(sp, c, *f) },
					})
				})
			})
		})
	})
}

func (a *App) pickSudoFactor(sp *sudoPrompt, c *ui.Context, f network.AuthFactor) {
	src, ok := a.session.source.(SudoSource)
	if !ok {
		return
	}
	sp.picked.Set(&f)
	sp.secret.Set("")
	sp.errMsg.Set("")
	sp.step.Set(1)
	if !f.NeedsCodeRequest() && f.Type != network.FactorSMS {
		return
	}
	sp.busy.Set(true)
	ch := sp.challenge.Peek()
	if ch == nil {
		sp.busy.Set(false)
		return
	}
	go func() {
		err := src.RequestAuthFactorCode(context.Background(), ch.ID, f.ID)
		c.Post(func() {
			sp.busy.Set(false)
			if err != nil {
				var apiErr *network.APIError
				if !errors.As(err, &apiErr) || apiErr.Status != 400 {
					sp.errMsg.Set(err.Error())
				}
			}
		})
	}()
}

func (a *App) submitSudoFactor(sp *sudoPrompt, c *ui.Context, f network.AuthFactor) {
	src, ok := a.session.source.(SudoSource)
	if !ok || sp.busy.Peek() {
		return
	}
	secret := strings.TrimSpace(sp.secret.Peek())
	if secret == "" {
		sp.errMsg.Set(locales.AuthCodeLabel())
		return
	}
	sp.busy.Set(true)
	sp.errMsg.Set("")
	ch := sp.challenge.Peek()
	if ch == nil {
		sp.busy.Set(false)
		return
	}
	go func() {
		next, err := src.VerifyAuthFactor(context.Background(), ch.ID, f.ID, secret)
		c.Post(func() {
			sp.busy.Set(false)
			if err != nil {
				sp.errMsg.Set(err.Error())
				return
			}
			ncp := next
			sp.challenge.Set(&ncp)
			if next.StepRemain > 0 {
				factors := filterSudoFactors(sp.factors.Peek(), next.BlacklistFactors)
				sp.factors.Set(factors)
				sp.step.Set(0)
				sp.picked.Set(nil)
				sp.secret.Set("")
				if len(factors) == 1 {
					sp.picked.Set(&factors[0])
					sp.step.Set(1)
				}
				return
			}
			sp.open.Set(false)
			showSnackbar(c, locales.SudoGranted())
			if sp.onDone != nil {
				sp.onDone()
			}
		})
	}()
}
