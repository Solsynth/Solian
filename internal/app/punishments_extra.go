package app

import (
	"context"
	"errors"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"

	"solian/internal/network"
	"solian/locales"

	"src.solsynth.dev/islandui/iuf/blueprints/iui"
	"src.solsynth.dev/islandui/iuf/icons"
	s "src.solsynth.dev/islandui/iuf/style"
	"src.solsynth.dev/islandui/iuf/ui"
)

// PunishmentAdminSource optionally supplies the account punishment endpoints
// (Solian's PunishmentService): the public overview banner, an account's
// punishments, and the admin create/delete actions. *network.Client
// implements it; stubs in tests may too.
type PunishmentAdminSource interface {
	GetAccountPunishmentOverview(ctx context.Context, username string) (*network.Punishment, error)
	ListAccountPunishments(ctx context.Context, name string, offset, take int) ([]network.Punishment, int, error)
	CreatePunishment(ctx context.Context, req network.CreatePunishmentRequest) (network.Punishment, error)
	UpdatePunishment(ctx context.Context, req network.UpdatePunishmentRequest) (network.Punishment, error)
	DeletePunishment(ctx context.Context, username, punishmentID string) error
	ListCreatedPunishments(ctx context.Context, offset, take int) ([]network.Punishment, int, error)
}

var _ PunishmentAdminSource = (*network.Client)(nil)

// punishmentText looks a punishment label up in the shared catalog. The
// punishment sheet keys live in locales/en.json and locales/zh-Hans.json;
// resolving them through the catalog keeps the sheets working whether or not
// a generated accessor has landed yet.
func punishmentText(key string) string {
	return locales.Catalog.Say(key, nil)
}

// punishmentFormat formats a punishment message with named arguments.
func punishmentFormat(key string, args map[string]any) string {
	return locales.Catalog.Say(key, args)
}

// punishmentDialogs owns the state of the standalone create-punishment
// dialog and the user punishments sheet. A page makes one with
// newPunishmentDialogs, mounts it with a.punishmentDialogViews and opens it
// from its actions with a.openPunishmentCreate / a.openUserPunishments.
type punishmentDialogs struct {
	ctx    context.Context
	cancel context.CancelFunc

	// Create dialog.
	createOpen    *ui.Signal[bool]
	createUser    *ui.Signal[string]
	createLocked  *ui.Signal[bool]
	createReason  *ui.Signal[string]
	createType    *ui.Signal[int]
	createDays    *ui.Signal[string]
	createBlocked *ui.Signal[[]string]
	createPerm    *ui.Signal[string]
	createCredit  *ui.Signal[string]
	createBusy    *ui.Signal[bool]
	createErr     *ui.Signal[string]

	// User sheet.
	userOpen      *ui.Signal[bool]
	userUsername  *ui.Signal[string]
	userOverview  *ui.Signal[*network.Punishment]
	userItems     *ui.Signal[[]network.Punishment]
	userTotal     *ui.Signal[int]
	userLoading   *ui.Signal[bool]
	userMoreBusy  *ui.Signal[bool]
	userHasMore   *ui.Signal[bool]
	userErr       *ui.Signal[string]
	userActionErr *ui.Signal[string]
	userGen       int
	userOffset    int

	// Confirm delete dialog, shared by the user sheet and the punishments
	// page's admin list.
	deleteOpen     *ui.Signal[bool]
	deleteTarget   *ui.Signal[*network.Punishment]
	deleteUsername string
	deleteBusy     *ui.Signal[bool]

	// onChanged runs after a punishment is created or deleted, so the
	// hosting page can refresh its list.
	onChanged func()
}

// newPunishmentDialogs creates the standalone dialog state. Pages that only
// need the dialogs can use app.mountPunishmentDialogs instead.
func newPunishmentDialogs() *punishmentDialogs {
	ctx, cancel := context.WithCancel(context.Background())
	return &punishmentDialogs{
		ctx:    ctx,
		cancel: cancel,

		createOpen:    ui.NewSignal(false),
		createUser:    ui.NewSignal(""),
		createLocked:  ui.NewSignal(false),
		createReason:  ui.NewSignal(""),
		createType:    ui.NewSignal(network.PunishmentTypeStrike),
		createDays:    ui.NewSignal(""),
		createBlocked: ui.NewSignalFunc[[]string](nil, nil),
		createPerm:    ui.NewSignal(""),
		createCredit:  ui.NewSignal(""),
		createBusy:    ui.NewSignal(false),
		createErr:     ui.NewSignal(""),

		userOpen:      ui.NewSignal(false),
		userUsername:  ui.NewSignal(""),
		userOverview:  ui.NewSignalFunc[*network.Punishment](nil, nil),
		userItems:     ui.NewSignalFunc[[]network.Punishment](nil, nil),
		userTotal:     ui.NewSignal(0),
		userLoading:   ui.NewSignal(false),
		userMoreBusy:  ui.NewSignal(false),
		userHasMore:   ui.NewSignal(false),
		userErr:       ui.NewSignal(""),
		userActionErr: ui.NewSignal(""),

		deleteOpen:   ui.NewSignal(false),
		deleteTarget: ui.NewSignalFunc[*network.Punishment](nil, nil),
		deleteBusy:   ui.NewSignal(false),
	}
}

// setOnChanged registers a callback run after a create or delete succeeds.
func (pd *punishmentDialogs) setOnChanged(fn func()) {
	pd.onChanged = fn
}

// mountPunishmentDialogs creates the dialog state and mounts its overlays in
// the current view. Call it at the top of a page function (the way
// accountSettingsPage mounts its name-change dialog) and keep the returned
// value for the page's create/delete buttons.
func (a *App) mountPunishmentDialogs(c *ui.Context) *punishmentDialogs {
	pd := newPunishmentDialogs()
	a.punishmentDialogViews(pd, c)
	return pd
}

// punishmentDialogViews mounts the create dialog, the user punishments sheet
// and the shared delete confirmation in the current view.
func (a *App) punishmentDialogViews(pd *punishmentDialogs, c *ui.Context) {
	if pd == nil {
		return
	}
	ui.OnCleanup(pd.cancel)

	iui.Dialog(pd.createOpen, iui.DialogOptions{
		Title:      punishmentText("createPunishment"),
		CloseLabel: locales.Close(),
		MaxWidth:   500,
		MaxHeight:  840,
	}, func() {
		a.punishmentCreateDialogBody(pd, c)
	})

	iui.Dialog(pd.userOpen, iui.DialogOptions{
		Title:      locales.Punishments(),
		CloseLabel: locales.Close(),
		MaxWidth:   520,
		MaxHeight:  760,
	}, func() {
		a.punishmentUserSheetBody(pd, c)
	})

	ui.Dynamic(func() {
		iui.ConfirmAction(pd.deleteOpen, iui.ConfirmOptions{
			Title:        punishmentText("deletePunishment"),
			Body:         punishmentText("deletePunishmentConfirm"),
			Action:       punishmentText("deletePunishment"),
			CancelLabel:  locales.Cancel(),
			Tone:         iui.ToneDanger,
			Busy:         pd.deleteBusy.Get(),
			WorkingLabel: locales.Processing(),
			OnConfirm:    func() { a.deletePunishment(pd, c) },
			OnCancel: func() {
				pd.deleteOpen.Set(false)
				pd.deleteTarget.Set(nil)
			},
		})
	})
}

// punishmentAdminAllowed reports whether the signed-in account may manage
// punishments. Solian gates the sheets on is_superuser; the server still
// checks punishments.* permissions and answers 403 otherwise.
func (a *App) punishmentAdminAllowed() bool {
	me := a.session.me.Peek()
	return me != nil && me.IsSuperuser
}

// openPunishmentCreate opens the create dialog. A non-empty target locks the
// target to that username (opening from the user sheet); an empty target lets
// a superuser type one, while other accounts target themselves like Solian.
func (a *App) openPunishmentCreate(pd *punishmentDialogs, c *ui.Context, target string) {
	if pd == nil {
		return
	}
	target = strings.TrimPrefix(strings.TrimSpace(target), "@")
	locked := target != ""
	if target == "" {
		if me := a.session.me.Peek(); me != nil {
			if me.IsSuperuser {
				target = ""
				locked = false
			} else {
				target = strings.TrimSpace(me.Name)
				locked = true
			}
		}
	}
	pd.createUser.Set(target)
	pd.createLocked.Set(locked)
	pd.createReason.Set("")
	pd.createType.Set(network.PunishmentTypeStrike)
	pd.createDays.Set("")
	pd.createBlocked.Set(nil)
	pd.createPerm.Set("")
	pd.createCredit.Set("")
	pd.createErr.Set("")
	pd.createBusy.Set(false)
	pd.createOpen.Set(true)
}

// openUserPunishments opens the user punishments sheet for username,
// optionally showing overview immediately while the list loads.
func (a *App) openUserPunishments(pd *punishmentDialogs, c *ui.Context, username string, overview *network.Punishment) {
	if pd == nil {
		return
	}
	name := strings.TrimPrefix(strings.TrimSpace(username), "@")
	pd.userGen++
	pd.userUsername.Set(name)
	pd.userOverview.Set(overview)
	pd.userItems.Set(nil)
	pd.userTotal.Set(0)
	pd.userLoading.Set(false)
	pd.userMoreBusy.Set(false)
	pd.userHasMore.Set(false)
	pd.userErr.Set("")
	pd.userActionErr.Set("")
	pd.userOffset = 0
	pd.deleteOpen.Set(false)
	pd.deleteTarget.Set(nil)
	pd.userOpen.Set(true)
	if name == "" {
		pd.userErr.Set(punishmentText("selectAccountRequired"))
		return
	}
	a.fetchUserPunishments(pd, c, 0, false)
	a.fetchUserOverview(pd, c, name)
}

// reloadUserPunishments refetches the open sheet's list and overview.
func (a *App) reloadUserPunishments(pd *punishmentDialogs, c *ui.Context) {
	if pd == nil {
		return
	}
	name := strings.TrimSpace(pd.userUsername.Peek())
	if name == "" {
		return
	}
	pd.userGen++
	pd.userActionErr.Set("")
	a.fetchUserPunishments(pd, c, 0, false)
	a.fetchUserOverview(pd, c, name)
}

// fetchUserOverview updates the active punishment banner, ignoring failures:
// the overview is supplementary to the list (Solian swallows it too).
func (a *App) fetchUserOverview(pd *punishmentDialogs, c *ui.Context, name string) {
	src, ok := a.session.source.(PunishmentAdminSource)
	if !ok || a.session.source == nil {
		return
	}
	gen := pd.userGen
	go func() {
		ov, err := src.GetAccountPunishmentOverview(pd.ctx, name)
		if err != nil {
			return
		}
		c.Post(func() {
			if gen != pd.userGen {
				return
			}
			pd.userOverview.Set(ov)
		})
	}()
}

// fetchUserPunishments loads one page of the account's punishments.
func (a *App) fetchUserPunishments(pd *punishmentDialogs, c *ui.Context, offset int, appendMode bool) {
	name := strings.TrimSpace(pd.userUsername.Peek())
	src, ok := a.session.source.(PunishmentAdminSource)
	if !ok || a.session.source == nil {
		pd.userLoading.Set(false)
		pd.userMoreBusy.Set(false)
		if !appendMode {
			pd.userErr.Set(locales.PunishmentsSignInBody())
		}
		return
	}
	if appendMode {
		if pd.userMoreBusy.Peek() || !pd.userHasMore.Peek() {
			return
		}
		pd.userMoreBusy.Set(true)
	} else {
		pd.userLoading.Set(true)
		pd.userErr.Set("")
	}
	gen := pd.userGen
	go func() {
		const take = 20
		list, total, err := src.ListAccountPunishments(pd.ctx, name, offset, take)
		c.Post(func() {
			if gen != pd.userGen {
				return
			}
			pd.userLoading.Set(false)
			pd.userMoreBusy.Set(false)
			if err != nil {
				if appendMode {
					showSnackbar(c, punishmentErrorText(err))
					return
				}
				pd.userErr.Set(punishmentErrorText(err))
				return
			}
			if appendMode {
				merged := append(append([]network.Punishment(nil), pd.userItems.Peek()...), list...)
				pd.userItems.Set(merged)
			} else {
				pd.userItems.Set(list)
			}
			loaded := offset + len(list)
			if total > 0 {
				pd.userTotal.Set(total)
				pd.userHasMore.Set(loaded < total)
			} else {
				pd.userTotal.Set(loaded)
				pd.userHasMore.Set(len(list) == take)
			}
			pd.userOffset = loaded
		})
	}()
}

// confirmDeletePunishment asks before deleting p for username. It serves
// both the user sheet and the punishments page's admin list.
func (a *App) confirmDeletePunishment(pd *punishmentDialogs, c *ui.Context, username string, p network.Punishment) {
	if pd == nil || pd.deleteBusy.Peek() {
		return
	}
	pd.deleteUsername = strings.TrimPrefix(strings.TrimSpace(username), "@")
	pd.deleteTarget.Set(&p)
	pd.deleteOpen.Set(true)
}

// deletePunishment runs the confirmed delete and refreshes the open sheet.
func (a *App) deletePunishment(pd *punishmentDialogs, c *ui.Context) {
	if pd.deleteBusy.Peek() {
		return
	}
	target := pd.deleteTarget.Peek()
	if target == nil {
		pd.deleteOpen.Set(false)
		return
	}
	username := strings.TrimSpace(pd.deleteUsername)
	if username == "" {
		username = strings.TrimSpace(pd.userUsername.Peek())
	}
	src, ok := a.session.source.(PunishmentAdminSource)
	if !ok || a.session.source == nil || username == "" {
		pd.deleteOpen.Set(false)
		showSnackbar(c, locales.PunishmentsSignInBody())
		return
	}
	p := *target
	pd.deleteBusy.Set(true)
	go func() {
		err := src.DeletePunishment(pd.ctx, username, p.ID)
		c.Post(func() {
			pd.deleteBusy.Set(false)
			pd.deleteOpen.Set(false)
			pd.deleteTarget.Set(nil)
			if err != nil {
				msg := punishmentErrorText(err)
				if pd.userOpen.Peek() {
					pd.userActionErr.Set(msg)
				}
				showSnackbar(c, msg)
				return
			}
			if pd.userOpen.Peek() && strings.EqualFold(strings.TrimSpace(pd.userUsername.Peek()), username) {
				a.reloadUserPunishments(pd, c)
			}
			if pd.onChanged != nil {
				pd.onChanged()
			}
			showSnackbar(c, punishmentText("punishmentDeleted"))
		})
	}()
}

// submitPunishmentCreate validates and sends the create request.
func (a *App) submitPunishmentCreate(pd *punishmentDialogs, c *ui.Context) {
	if pd.createBusy.Peek() {
		return
	}
	reason := strings.TrimSpace(pd.createReason.Peek())
	if reason == "" {
		pd.createErr.Set(punishmentText("punishmentReasonRequired"))
		return
	}
	username := strings.TrimPrefix(strings.TrimSpace(pd.createUser.Peek()), "@")
	if username == "" {
		if me := a.session.me.Peek(); me != nil && !me.IsSuperuser {
			username = strings.TrimSpace(me.Name)
		}
	}
	if username == "" {
		pd.createErr.Set(punishmentText("selectAccountRequired"))
		return
	}
	var expired *time.Time
	if raw := strings.TrimSpace(pd.createDays.Peek()); raw != "" {
		days, err := strconv.Atoi(raw)
		if err != nil || days <= 0 {
			pd.createErr.Set(punishmentText("punishmentDurationInvalid"))
			return
		}
		at := c.Now().Add(time.Duration(days) * 24 * time.Hour)
		expired = &at
	}
	var credit *float64
	if raw := strings.TrimSpace(pd.createCredit.Peek()); raw != "" {
		v, err := strconv.ParseFloat(raw, 64)
		if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
			pd.createErr.Set(punishmentText("punishmentCreditInvalid"))
			return
		}
		credit = &v
	}
	kind := pd.createType.Peek()
	req := network.CreatePunishmentRequest{
		Username:              username,
		Reason:                reason,
		Type:                  kind,
		ExpiredAt:             expired,
		SocialCreditReduction: credit,
	}
	if kind == network.PunishmentTypePermissionModification {
		req.BlockedPermissions = append([]string{}, pd.createBlocked.Peek()...)
	}
	src, ok := a.session.source.(PunishmentAdminSource)
	if !ok || a.session.source == nil {
		pd.createErr.Set(locales.PunishmentsSignInBody())
		return
	}
	pd.createErr.Set("")
	pd.createBusy.Set(true)
	go func() {
		_, err := src.CreatePunishment(pd.ctx, req)
		c.Post(func() {
			pd.createBusy.Set(false)
			if err != nil {
				pd.createErr.Set(punishmentErrorText(err))
				return
			}
			pd.createOpen.Set(false)
			if pd.userOpen.Peek() && strings.EqualFold(strings.TrimSpace(pd.userUsername.Peek()), username) {
				a.reloadUserPunishments(pd, c)
			}
			if pd.onChanged != nil {
				pd.onChanged()
			}
			showSnackbar(c, punishmentText("punishmentCreated"))
		})
	}()
}

// addBlockedPermission appends the permission draft to the create dialog's
// blocked permissions list, skipping blanks and duplicates.
func addBlockedPermission(pd *punishmentDialogs) {
	perm := strings.TrimSpace(pd.createPerm.Peek())
	if perm == "" {
		return
	}
	cur := pd.createBlocked.Peek()
	for _, existing := range cur {
		if existing == perm {
			pd.createPerm.Set("")
			return
		}
	}
	next := append(append([]string(nil), cur...), perm)
	pd.createBlocked.Set(next)
	pd.createPerm.Set("")
}

// removeBlockedPermission removes one blocked permission chip.
func removeBlockedPermission(pd *punishmentDialogs, perm string) {
	cur := pd.createBlocked.Peek()
	next := make([]string, 0, len(cur))
	for _, existing := range cur {
		if existing != perm {
			next = append(next, existing)
		}
	}
	pd.createBlocked.Set(next)
}

// punishmentOverviewTitle names the active punishment banner.
func punishmentOverviewTitle(kind int) string {
	switch kind {
	case network.PunishmentTypeBlockLogin:
		return punishmentText("punishmentOverviewBlockLogin")
	case network.PunishmentTypeDisableAccount:
		return punishmentText("punishmentOverviewDisableAccount")
	case network.PunishmentTypePermissionModification:
		return punishmentText("punishmentOverviewPermissionModification")
	case network.PunishmentTypeStrike:
		return punishmentText("punishmentOverviewStrike")
	default:
		return locales.Punishment()
	}
}

// punishmentErrorText turns API failures into copy the sheets can show:
// 403 says the account lacks permission, 404 without a server message says
// the server does not offer the action, and everything else keeps the
// server's message.
func punishmentErrorText(err error) string {
	if err == nil {
		return ""
	}
	var apiErr *network.APIError
	if errors.As(err, &apiErr) {
		switch apiErr.Status {
		case http.StatusUnauthorized:
			return locales.SignIn()
		case http.StatusForbidden:
			return punishmentText("permissionDenied")
		case http.StatusNotFound:
			if msg := strings.TrimSpace(apiErr.Message); msg != "" {
				return msg
			}
			return punishmentText("punishmentActionUnavailable")
		}
		if msg := strings.TrimSpace(apiErr.Message); msg != "" {
			return msg
		}
	}
	return err.Error()
}

// punishmentSectionLabel is the bold caption above a create-dialog field.
func punishmentSectionLabel(text string) {
	ui.Text(text).Style(s.Of(
		s.Font(iui.FontSans), s.FontSize(13), s.FontWeight(s.Bold), s.TextColor(iui.BaseContent),
	))
}

// punishmentCreateDialogBody renders Solian's PunishmentCreateSheet fields.
func (a *App) punishmentCreateDialogBody(pd *punishmentDialogs, c *ui.Context) {
	isAdmin := a.punishmentAdminAllowed()
	ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(16), s.Gap(12))).Children(func() {
		ui.Dynamic(func() {
			if !isAdmin {
				return
			}
			if pd.createLocked.Get() {
				name := strings.TrimSpace(pd.createUser.Get())
				ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(6))).Children(func() {
					punishmentSectionLabel(punishmentText("targetAccount"))
					tile := ui.Row().Style(s.Of(
						s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(10),
						s.Padding(10, 12), s.Radius(iui.RadiusCard), s.Background(iui.CardBg),
					))
					tile.Children(func() {
						wrapper := ui.Box().Style(s.Of(s.Width(32), s.Height(32), s.NoShrink(true)))
						wrapper.Children(func() {
							iui.UserAvatar(name, nil, iui.AvatarOptions{Size: iui.AvatarMd})
						})
						ui.Text("@" + name).Style(s.Of(
							s.Font(iui.FontSans), s.FontSize(14), s.FontWeight(s.Semibold),
							s.TextColor(iui.BaseContent), s.SingleLine(true),
						))
					})
				})
				return
			}
			iui.TextField(pd.createUser, iui.FieldOptions{
				Label:       punishmentText("targetAccount"),
				Placeholder: punishmentText("selectAccount"),
				Size:        iui.FieldMedium,
			})
		})

		iui.TextArea(pd.createReason, iui.FieldOptions{
			Label:       punishmentText("punishmentReason"),
			Placeholder: punishmentText("punishmentReasonHint"),
			Size:        iui.FieldMedium,
		})

		ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(8))).Children(func() {
			punishmentSectionLabel(punishmentText("punishmentType"))
			ui.Dynamic(func() {
				cur := pd.createType.Get()
				ui.Row().Style(s.Of(
					s.Direction(s.Horizontal), s.Wrap(true), s.GapX(8), s.GapY(8), s.Width(s.Fill),
				)).Children(func() {
					for _, kind := range []int{
						network.PunishmentTypeStrike,
						network.PunishmentTypeBlockLogin,
						network.PunishmentTypeDisableAccount,
						network.PunishmentTypePermissionModification,
					} {
						t := kind
						icon, _, title := punishmentStyle(t)
						selected := cur == t
						bg := iui.CardBg
						ink := iui.Dim
						if selected {
							bg = iui.Primary.Alpha(0.16)
							ink = iui.Primary
						}
						chip := ui.ButtonBase().Label(title).Style(s.Of(
							s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6),
							s.Padding(6, 12), s.Radius(iui.RadiusCapsule),
							s.Background(bg), s.TextColor(ink),
							s.Font(iui.FontSans), s.FontSize(12.5), s.FontWeight(s.Medium),
							cardMotion,
						))
						chip.OnClick(func() {
							pd.createType.Set(t)
							pd.createErr.Set("")
						})
						chip.Children(func() {
							icon.Element(16).Style(s.Of(s.Width(16), s.Height(16), s.TextColor(ink)))
							ui.Text(title)
						})
					}
				})
			})
		})

		ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(6))).Children(func() {
			ui.Row().Style(s.Of(
				s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween),
			)).Children(func() {
				punishmentSectionLabel(punishmentText("punishmentExpiresAt"))
				ui.Text(punishmentText("optionalField")).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Dim),
				))
			})
			iui.TextField(pd.createDays, iui.FieldOptions{
				Label:       punishmentText("punishmentDurationDays"),
				Placeholder: punishmentText("punishmentDurationHint"),
				Size:        iui.FieldMedium,
			})
		})

		ui.Dynamic(func() {
			if pd.createType.Get() != network.PunishmentTypePermissionModification {
				return
			}
			ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(8))).Children(func() {
				punishmentSectionLabel(locales.PunishmentBlockedPermissions())
				ui.Text(punishmentText("punishmentBlockedPermissionsHint")).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Dim), s.LineHeight(1.4),
				))
				ui.Row().Style(s.Of(
					s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(8),
				)).Children(func() {
					field := iui.TextField(pd.createPerm, iui.FieldOptions{
						Label:       punishmentText("punishmentPermissionKey"),
						Placeholder: "chat.send, drive.*",
						Size:        iui.FieldMedium,
					})
					field.Style(s.Of(s.Grow(1), s.MinWidth(0)))
					iui.Button(locales.Add(), iui.ButtonOptions{
						Size:    iui.SizeSmall,
						OnClick: func() { addBlockedPermission(pd) },
					})
				})
				if perms := pd.createBlocked.Get(); len(perms) > 0 {
					ui.Row().Style(s.Of(
						s.Direction(s.Horizontal), s.Wrap(true), s.GapX(6), s.GapY(6), s.Width(s.Fill),
					)).Children(func() {
						for _, raw := range perms {
							perm := raw
							pill := ui.Row().Style(s.Of(
								s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(2),
								s.Padding(0, 4, 0, 8), s.Radius(iui.RadiusCapsule),
								s.Background(iui.Error.Alpha(0.12)),
							))
							pill.Children(func() {
								ui.Text(perm).Style(s.Of(
									s.Font(iui.FontMono), s.FontSize(11.5), s.TextColor(iui.Error),
								))
								iui.IconButton(punishmentText("removePermission"), iui.GlyphIcon(icons.MaterialClose), iui.ButtonOptions{
									Size:    iui.SizeXSmall,
									OnClick: func() { removeBlockedPermission(pd, perm) },
								})
							})
						}
					})
				}
			})
		})

		iui.TextField(pd.createCredit, iui.FieldOptions{
			Label:       punishmentText("socialCreditReduction"),
			Hint:        punishmentText("optionalField"),
			Placeholder: punishmentText("punishmentCreditHint"),
			Size:        iui.FieldMedium,
		})

		ui.Dynamic(func() {
			if msg := pd.createErr.Get(); msg != "" {
				iui.Note(iui.ToneDanger, msg)
			}
		})

		ui.Dynamic(func() {
			busy := pd.createBusy.Get()
			ui.Row().Style(s.Of(
				s.Direction(s.Horizontal), s.Width(s.Fill), s.Justify(s.End), s.Align(s.Center), s.Gap(8),
				s.PaddingTop(2),
			)).Children(func() {
				iui.Button(locales.Cancel(), iui.ButtonOptions{
					Size:     iui.SizeSmall,
					Disabled: busy,
					OnClick: func() {
						pd.createOpen.Set(false)
						pd.createErr.Set("")
					},
				})
				label := locales.Create()
				if busy {
					label = locales.Processing()
				}
				iui.ButtonPrimary(label, iui.ButtonOptions{
					Size:     iui.SizeSmall,
					Disabled: busy,
					OnClick:  func() { a.submitPunishmentCreate(pd, c) },
				})
			})
		})
	})
}

// punishmentOverviewBanner is Solian's active-punishment callout card.
func (a *App) punishmentOverviewBanner(c *ui.Context, ov network.Punishment) {
	icon, _, _ := punishmentStyle(ov.Type)
	card := ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Padding(14), s.Gap(8), s.Radius(iui.RadiusCard),
		s.Background(iui.Error.Alpha(0.12)),
		contentMotion, s.Enter(s.Opacity(0), s.Y(6)), s.Exit(s.Opacity(0)),
	))
	card.Children(func() {
		ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8))).Children(func() {
			icon.Element(20).Style(s.Of(s.Width(20), s.Height(20), s.TextColor(iui.Error), s.NoShrink(true)))
			ui.Text(punishmentOverviewTitle(ov.Type)).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(14), s.FontWeight(s.Bold), s.TextColor(iui.Error),
			))
		})
		if reason := strings.TrimSpace(ov.Reason); reason != "" {
			ui.Text(reason).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(13), s.LineHeight(1.4), s.TextColor(iui.BaseContent),
			))
		}
		if ov.ExpiredAt != nil {
			ui.Text(punishmentFormat("punishmentOverviewExpires", map[string]any{
				"time": absoluteTime(c.Locale(), *ov.ExpiredAt),
			})).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Dim),
			))
		}
	})
}

// punishmentUserSheetBody renders Solian's UserPunishmentsSheet: the active
// overview, total count, the account's punishments and admin actions.
func (a *App) punishmentUserSheetBody(pd *punishmentDialogs, c *ui.Context) {
	canManage := a.punishmentAdminAllowed()
	ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(16), s.Gap(12))).Children(func() {
		ui.Dynamic(func() {
			name := strings.TrimSpace(pd.userUsername.Get())
			if name == "" {
				return
			}
			ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6))).Children(func() {
				iui.GlyphIcon(icons.MaterialPerson).Element(15).Style(s.Of(s.Width(15), s.Height(15), s.TextColor(iui.Dim)))
				ui.Text("@" + name).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(12.5), s.FontWeight(s.Medium), s.TextColor(iui.Dim),
				))
			})
		})

		ui.Dynamic(func() {
			if ov := pd.userOverview.Get(); ov != nil {
				a.punishmentOverviewBanner(c, *ov)
			}
		})

		ui.Dynamic(func() {
			total := pd.userTotal.Get()
			if canManage {
				ui.Row().Style(s.Of(
					s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center),
					s.Justify(s.SpaceBetween), s.Gap(8),
				)).Children(func() {
					if total > 0 {
						ui.Text(punishmentFormat("punishmentTotalCount", map[string]any{"count": total})).Style(s.Of(
							s.Font(iui.FontSans), s.FontSize(12.5), s.TextColor(iui.Dim),
						))
					} else {
						ui.Box().Style(s.Of(s.Grow(1)))
					}
					iui.Button(punishmentText("createPunishment"), iui.ButtonOptions{
						Kind: iui.KindPrimary,
						Size: iui.SizeSmall,
						OnClick: func() {
							a.openPunishmentCreate(pd, c, pd.userUsername.Peek())
						},
					})
				})
				return
			}
			if total > 0 {
				ui.Text(punishmentFormat("punishmentTotalCount", map[string]any{"count": total})).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(12.5), s.TextColor(iui.Dim),
				))
			}
		})

		ui.Dynamic(func() {
			if msg := pd.userActionErr.Get(); msg != "" {
				iui.Note(iui.ToneDanger, msg)
			}
		})

		ui.Dynamic(func() {
			items := pd.userItems.Get()
			loading := pd.userLoading.Get()
			errMsg := pd.userErr.Get()
			switch {
			case loading && len(items) == 0:
				iui.LoadingSkeleton(iui.SkeletonOptions{Variant: iui.SkeletonRows, Rows: 4})
			case errMsg != "" && len(items) == 0:
				ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(10), s.Align(s.Center))).Children(func() {
					iui.Note(iui.ToneDanger, errMsg)
					iui.ButtonPrimary(locales.Retry(), iui.ButtonOptions{
						Size:    iui.SizeSmall,
						OnClick: func() { a.reloadUserPunishments(pd, c) },
					})
				})
			case len(items) == 0:
				iui.EmptyState(iui.EmptyStateOptions{
					Icon:  iui.FilledGlyphIcon(icons.MaterialVerified),
					Title: locales.NoPunishmentsFound(),
				})
			default:
				now := c.Now()
				for _, raw := range items {
					item := raw
					var onDelete func()
					if canManage {
						onDelete = func() {
							a.confirmDeletePunishment(pd, c, pd.userUsername.Peek(), item)
						}
					}
					a.punishmentSheetCard(c, now, item, canManage, onDelete)
				}
				if pd.userHasMore.Get() {
					ui.Box().Style(s.Of(s.Width(s.Fill), s.Align(s.Center), s.PaddingTop(4))).Children(func() {
						iui.Button(locales.LoadMore(), iui.ButtonOptions{
							Size:     iui.SizeSmall,
							Disabled: pd.userMoreBusy.Get(),
							OnClick:  func() { a.fetchUserPunishments(pd, c, pd.userOffset, true) },
						})
					})
				}
			}
		})
	})
}

// punishmentSheetMeta is the small icon-and-caption row used by the cards.
func punishmentSheetMeta(icon iui.Icon, text string, ink s.Color) {
	ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6))).Children(func() {
		icon.Element(13).Style(s.Of(s.Width(13), s.Height(13), s.TextColor(ink), s.NoShrink(true)))
		ui.Text(text).Style(s.Of(
			s.Font(iui.FontSans), s.FontSize(12), s.TextColor(ink), s.SingleLine(true),
		))
	})
}

// punishmentSheetCard renders one punishment (Solian's PunishmentCard) with
// an optional delete action for admins.
func (a *App) punishmentSheetCard(c *ui.Context, now time.Time, p network.Punishment, canDelete bool, onDelete func()) {
	icon, ink, title := punishmentStyle(p.Type)
	shortID := p.ID
	if len(shortID) > 8 {
		shortID = shortID[:8]
	}
	card := ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Radius(iui.RadiusCard), s.Background(iui.CardBg),
		s.Padding(14, 16), s.Gap(10),
		contentMotion, s.Enter(s.Opacity(0), s.Y(6)), s.Exit(s.Opacity(0)),
	))
	card.Children(func() {
		ui.Row().Style(s.Of(
			s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Start), s.Gap(12),
		)).Children(func() {
			ui.Box().Style(s.Of(
				s.Width(40), s.Height(40), s.NoShrink(true), s.Radius(20),
				s.Background(ink.Alpha(0.15)), s.Align(s.Center), s.Justify(s.Center),
			)).Children(func() {
				icon.Element(20).Style(s.Of(s.Width(20), s.Height(20), s.TextColor(ink)))
			})
			ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(2))).Children(func() {
				ui.Text(title).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(14.5), s.FontWeight(s.Bold),
					s.TextColor(iui.BaseContent),
				))
				idBtn := ui.ButtonBase().Label("#" + shortID).Style(s.Of(
					s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(4),
					s.Background(s.Transparent), s.Padding(0), s.Width(s.Fit),
				))
				idBtn.OnClick(func() {
					c.WriteClipboard(p.ID)
					showSnackbar(c, locales.CopiedToClipboard())
				})
				idBtn.Children(func() {
					ui.Text("#" + shortID).Style(s.Of(
						s.Font(iui.FontMono), s.FontSize(10.5), s.TextColor(iui.Dim),
					))
					iui.GlyphIcon(icons.MaterialContentCopy).Element(11).Style(s.Of(s.Width(11), s.Height(11), s.TextColor(iui.Dim)))
				})
				ui.Text(absoluteTime(c.Locale(), p.CreatedAt)).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Dim),
				))
			})
			if canDelete && onDelete != nil {
				iui.IconButton(punishmentText("deletePunishment"), iui.GlyphIcon(icons.MaterialDelete), iui.ButtonOptions{
					Size:    iui.SizeXSmall,
					OnClick: onDelete,
				})
			}
		})
		if reason := strings.TrimSpace(p.Reason); reason != "" {
			ui.Text(reason).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(13), s.LineHeight(1.4),
				s.TextColor(iui.BaseContent),
			))
		}
		if p.ExpiredAt != nil {
			remaining := p.ExpiredAt.Sub(now)
			expired := remaining <= 0
			ink2 := iui.Dim
			text := ""
			if expired {
				ink2 = iui.Error
				text = locales.PunishmentExpired()
			} else {
				hours := int(remaining.Hours())
				days := hours / 24
				hours %= 24
				switch {
				case days > 0:
					text = locales.DaysRemaining(days)
				case hours > 0:
					text = locales.HoursRemaining(hours)
				default:
					text = locales.LessThanHourRemaining()
				}
			}
			punishmentSheetMeta(iui.GlyphIcon(icons.MaterialSchedule), text, ink2)
			if !expired {
				ui.Text(locales.PunishmentExpiresAtTime(absoluteTime(c.Locale(), *p.ExpiredAt))).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(11), s.TextColor(iui.Dim), s.Padding(0, 16),
				))
			}
		}
		if len(p.BlockedPermissions) > 0 {
			ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(4))).Children(func() {
				ui.Text(locales.PunishmentBlockedPermissions()).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(12), s.FontWeight(s.Semibold),
					s.TextColor(iui.Dim),
				))
				ui.Row().Style(s.Of(
					s.Direction(s.Horizontal), s.Wrap(true), s.GapX(6), s.GapY(4),
				)).Children(func() {
					for _, perm := range p.BlockedPermissions {
						ui.Text(perm).Style(s.Of(
							s.Font(iui.FontMono), s.FontSize(11), s.TextColor(iui.Error),
							s.Padding(2, 6), s.Radius(6), s.Background(iui.Error.Alpha(0.12)),
						))
					}
				})
			})
		}
	})
}
