package app

import (
	"context"
	"strings"
	"time"

	"solian/internal/network"
	"solian/locales"

	"src.solsynth.dev/islandui/iuf/blueprints/iui"
	"src.solsynth.dev/islandui/iuf/i18n"
	"src.solsynth.dev/islandui/iuf/icons"
	s "src.solsynth.dev/islandui/iuf/style"
	"src.solsynth.dev/islandui/iuf/ui"
)

// pathWebDAV is the storage settings page: WebDAV tokens, S3 access keys and
// their pool restrictions (Solian's StorageSettingsSheet).
const pathWebDAV = "/account/me/security/webdav"

// WebDAVSource supplies the signed-in account's WebDAV tokens and S3 access
// keys plus the storage pools an S3 key can be restricted to. *network.Client
// implements it.
type WebDAVSource interface {
	ListWebDAVTokens(ctx context.Context) ([]network.WebDAVToken, error)
	CreateWebDAVToken(ctx context.Context, label string) (network.WebDAVToken, error)
	DeleteWebDAVToken(ctx context.Context, id string) error
	ListS3Tokens(ctx context.Context) ([]network.S3Token, error)
	CreateS3Token(ctx context.Context, label, poolID string) (network.S3Token, error)
	DeleteS3Token(ctx context.Context, id string) error
	ListFilePools(ctx context.Context) ([]network.FilePool, error)
}

// Compile-time proof that the real client backs the storage settings page.
var _ WebDAVSource = (*network.Client)(nil)

// webdavText looks up a storage-settings message in the shared catalog, so
// the page works whether or not a generated accessor has landed yet.
func webdavText(key string) string {
	return locales.Catalog.Say(key, nil)
}

// webdavFormat formats a storage-settings message with its named arguments.
func webdavFormat(key string, args map[string]any) string {
	return locales.Catalog.Say(key, args)
}

// webdavCreatedOn renders the "Created on <date>" line of a token row, falling
// back to the bare date when the catalog entry is not present yet.
func webdavCreatedOn(locale string, createdAt time.Time, key string) string {
	date := i18n.FormatDate(locale, createdAt, i18n.DateOptions{Skeleton: "yMMMd"})
	if text := webdavFormat(key, map[string]any{"date": date}); text != "" && text != key {
		return text
	}
	return date
}

// webdavTokenTitle picks the display name of a token, falling back to its ID.
func webdavTokenTitle(label, id string) string {
	if l := strings.TrimSpace(label); l != "" {
		return l
	}
	return id
}

// webdavCopyLabel names a copy button for one secret field so each field's
// button stays distinct to assistive tech and tests.
func webdavCopyLabel(field string) string {
	return locales.Copy() + ": " + field
}

// webdavSecretField is one labeled secret value shown in the created dialog.
type webdavSecretField struct {
	Label string
	Value string
}

// openWebDAV pushes the WebDAV / S3 token settings page.
func (a *App) openWebDAV() { a.pushRoute(pathWebDAV) }

// webdavTokenCard renders one WebDAV token row with its revoke action.
func webdavTokenCard(c *ui.Context, token network.WebDAVToken, onRevoke func()) {
	title := webdavTokenTitle(token.Label, token.ID)
	meta := webdavCreatedOn(c.Locale(), token.CreatedAt, "webdavTokenCreatedOn")
	if id := strings.TrimSpace(token.ID); id != "" {
		meta = id + " · " + meta
	}
	verb := webdavText("webdavTokenRevoke")
	securityCard(func() {
		securityRowHead(iui.GlyphIcon(icons.MaterialKey), iui.Primary, title, meta, nil)
		securityActions(func() {
			securityActionButton(securityActionLabel(verb, title), verb, iui.GlyphIcon(icons.MaterialDelete), true, onRevoke)
		})
	})
}

// webdavS3TokenCard renders one S3 token row with its pool restriction badge
// and delete action.
func webdavS3TokenCard(c *ui.Context, token network.S3Token, onDelete func()) {
	title := webdavTokenTitle(token.Label, token.ID)
	meta := webdavCreatedOn(c.Locale(), token.CreatedAt, "s3TokenCreatedOn")
	restricted := token.PoolID != nil && strings.TrimSpace(*token.PoolID) != ""
	var trailing func()
	if restricted {
		trailing = func() {
			securityBadge(webdavText("s3TokenPoolRestricted"), iui.Secondary, iui.Secondary.Alpha(0.14))
		}
	}
	verb := webdavText("s3TokenDelete")
	securityCard(func() {
		securityRowHead(iui.GlyphIcon(icons.MaterialCloud), iui.Secondary, title, meta, trailing)
		securityActions(func() {
			securityActionButton(securityActionLabel(verb, title), verb, iui.GlyphIcon(icons.MaterialDelete), true, onDelete)
		})
	})
}

// webdavPoolChips renders the S3 pool restriction selection: "All Pools" plus
// one chip per storage pool.
func webdavPoolChips(selected *ui.Signal[string], pools []network.FilePool) {
	current := strings.TrimSpace(selected.Get())
	ui.Row().Style(s.Of(
		s.Direction(s.Horizontal), s.Wrap(true), s.Width(s.Fill), s.GapX(6), s.GapY(6),
	)).Children(func() {
		securityFilterChip(current == "", webdavText("s3TokenAllPools"), func() {
			selected.Set("")
		})
		for _, pool := range pools {
			p := pool
			securityFilterChip(current == p.ID, p.Name, func() {
				selected.Set(p.ID)
			})
		}
	})
}

// webdavSecretDialog shows the one-time credentials of a freshly created token
// with a copy button per value and the save-once warning.
func webdavSecretDialog(
	open *ui.Signal[bool],
	title, description, warning *ui.Signal[string],
	fields *ui.Signal[[]webdavSecretField],
) {
	ui.Dynamic(func() {
		iui.Dialog(open, iui.DialogOptions{
			Title:      title.Get(),
			CloseLabel: locales.Close(),
			MaxWidth:   460,
		}, func() {
			ui.Column().Style(s.Of(
				s.Width(s.Fill), s.Padding(14, 16, 16, 16), s.Gap(12),
			)).Children(func() {
				ui.Text(description.Get()).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(13), s.TextColor(iui.Dim), s.LineHeight(1.45),
				))
				for _, entry := range fields.Get() {
					field := entry
					ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(6))).Children(func() {
						ui.Text(field.Label).Style(s.Of(
							s.Font(iui.FontSans), s.FontSize(11.5), s.FontWeight(s.Semibold),
							s.TextColor(iui.Dim),
						))
						ui.Row().Style(s.Of(
							s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(8),
							s.Padding(10, 12), s.Radius(iui.RadiusCard), s.Background(iui.CardBg),
						)).Children(func() {
							ui.Text(field.Value).Style(s.Of(
								s.Font(iui.FontMono), s.FontSize(12.5), s.TextColor(iui.BaseContent),
								s.LineHeight(1.4), s.Grow(1), s.MinWidth(0),
							))
							iui.CopyButton(field.Value, iui.CopyOptions{
								Label:       webdavCopyLabel(field.Label),
								CopiedLabel: locales.CopiedToClipboard(),
							})
						})
					})
				}
				ui.Text(warning.Get()).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(12.5), s.TextColor(iui.Error), s.LineHeight(1.4),
				))
				ui.Row().Style(s.Of(
					s.Direction(s.Horizontal), s.Width(s.Fill), s.Justify(s.End), s.Gap(8),
				)).Children(func() {
					iui.ButtonPrimary(locales.Done(), iui.ButtonOptions{
						Size:    iui.SizeSmall,
						OnClick: func() { open.Set(false) },
					})
				})
			})
		})
	})
}

// webdavPage renders Solian's storage settings: WebDAV tokens and S3 access
// keys, switching between them with the shared SegmentedTabs. Each tab lists
// its tokens, creates new ones (S3 optionally restricted to a storage pool)
// and confirms deletion before revoking.
func (a *App) webdavPage(wide func() bool) {
	c := ui.Current()
	src, hasSource := a.session.source.(WebDAVSource)
	canFetch := securityCanFetch(a, hasSource)

	tab := ui.NewSignal("webdav")

	webdavTokens := ui.NewSignalFunc[[]network.WebDAVToken](nil, nil)
	webdavLoading := ui.NewSignal(canFetch)
	webdavErr := ui.NewSignal("")

	s3Tokens := ui.NewSignalFunc[[]network.S3Token](nil, nil)
	s3Loading := ui.NewSignal(canFetch)
	s3Err := ui.NewSignal("")

	pools := ui.NewSignalFunc[[]network.FilePool](nil, nil)

	createOpen := ui.NewSignal(false)
	createKind := ui.NewSignal("webdav")
	createLabel := ui.NewSignal("")
	createPool := ui.NewSignal("")
	createErr := ui.NewSignal("")
	createBusy := ui.NewSignal(false)

	secretOpen := ui.NewSignal(false)
	secretTitle := ui.NewSignal("")
	secretBody := ui.NewSignal("")
	secretWarning := ui.NewSignal("")
	secretFields := ui.NewSignalFunc[[]webdavSecretField](nil, nil)

	deleteOpen := ui.NewSignal(false)
	deleteKind := ui.NewSignal("webdav")
	deleteID := ui.NewSignal("")
	deleteName := ui.NewSignal("")

	ctx, cancel := context.WithCancel(context.Background())
	ui.OnCleanup(cancel)

	wdGen := 0
	loadWebDAV := func() {
		if !canFetch {
			return
		}
		webdavLoading.Set(true)
		webdavErr.Set("")
		wdGen++
		gen := wdGen
		go func() {
			list, err := src.ListWebDAVTokens(ctx)
			c.Post(func() {
				if gen != wdGen {
					return
				}
				webdavLoading.Set(false)
				if err != nil {
					webdavErr.Set(err.Error())
					return
				}
				webdavTokens.Set(list)
			})
		}()
	}

	s3Gen := 0
	loadS3 := func() {
		if !canFetch {
			return
		}
		s3Loading.Set(true)
		s3Err.Set("")
		s3Gen++
		gen := s3Gen
		go func() {
			list, err := src.ListS3Tokens(ctx)
			c.Post(func() {
				if gen != s3Gen {
					return
				}
				s3Loading.Set(false)
				if err != nil {
					s3Err.Set(err.Error())
					return
				}
				s3Tokens.Set(list)
			})
		}()
	}

	poolsLoading := false
	loadPools := func() {
		if !hasSource || poolsLoading {
			return
		}
		poolsLoading = true
		go func() {
			list, err := src.ListFilePools(ctx)
			c.Post(func() {
				poolsLoading = false
				if err != nil {
					return
				}
				if list == nil {
					list = []network.FilePool{}
				}
				pools.Set(list)
			})
		}()
	}

	if canFetch {
		loadWebDAV()
		loadS3()
	}

	loadActive := func() {
		if tab.Peek() == "s3" {
			loadS3()
			return
		}
		loadWebDAV()
	}

	showWebdavSecret := func(token network.WebDAVToken) {
		secretTitle.Set(webdavText("webdavTokenCreated"))
		secretBody.Set(webdavText("webdavTokenCreatedDescription"))
		secretWarning.Set(webdavText("webdavTokenSaveWarning"))
		fields := make([]webdavSecretField, 0, 2)
		if strings.TrimSpace(token.ID) != "" {
			fields = append(fields, webdavSecretField{Label: webdavText("webdavTokenId"), Value: token.ID})
		}
		if token.Secret != "" {
			fields = append(fields, webdavSecretField{Label: webdavText("webdavTokenValue"), Value: token.Secret})
		}
		secretFields.Set(fields)
		secretOpen.Set(true)
	}

	showS3Secret := func(token network.S3Token) {
		secretTitle.Set(webdavText("s3TokenCreated"))
		secretBody.Set(webdavText("s3TokenCreatedDescription"))
		secretWarning.Set(webdavText("s3TokenSaveWarning"))
		fields := make([]webdavSecretField, 0, 2)
		if token.AccessKey != "" {
			fields = append(fields, webdavSecretField{Label: webdavText("s3TokenAccessKey"), Value: token.AccessKey})
		}
		if token.SecretKey != "" {
			fields = append(fields, webdavSecretField{Label: webdavText("s3TokenSecretKey"), Value: token.SecretKey})
		}
		secretFields.Set(fields)
		secretOpen.Set(true)
	}

	openCreate := func() {
		kind := tab.Peek()
		if kind != "s3" {
			kind = "webdav"
		}
		createKind.Set(kind)
		createLabel.Set("")
		createPool.Set("")
		createErr.Set("")
		createBusy.Set(false)
		createOpen.Set(true)
		if kind == "s3" {
			loadPools()
		}
	}

	submitCreate := func() {
		if createBusy.Peek() {
			return
		}
		kind := createKind.Peek()
		label := strings.TrimSpace(createLabel.Peek())
		if label == "" {
			if kind == "s3" {
				createErr.Set(webdavText("s3TokenLabelRequired"))
			} else {
				createErr.Set(webdavText("webdavTokenLabelRequired"))
			}
			return
		}
		createBusy.Set(true)
		createErr.Set("")
		poolID := ""
		if kind == "s3" {
			poolID = strings.TrimSpace(createPool.Peek())
		}
		var webdavCreated network.WebDAVToken
		var s3Created network.S3Token
		go func() {
			var err error
			if kind == "s3" {
				s3Created, err = src.CreateS3Token(ctx, label, poolID)
			} else {
				webdavCreated, err = src.CreateWebDAVToken(ctx, label)
			}
			c.Post(func() {
				createBusy.Set(false)
				if err != nil {
					createErr.Set(err.Error())
					return
				}
				createOpen.Set(false)
				if kind == "s3" {
					loadS3()
					showS3Secret(s3Created)
					return
				}
				loadWebDAV()
				showWebdavSecret(webdavCreated)
			})
		}()
	}

	doDelete := func(kind, id string) {
		go func() {
			var err error
			if kind == "s3" {
				err = src.DeleteS3Token(ctx, id)
			} else {
				err = src.DeleteWebDAVToken(ctx, id)
			}
			c.Post(func() {
				if err != nil {
					showSnackbar(c, err.Error())
					return
				}
				if kind == "s3" {
					loadS3()
					showSnackbar(c, webdavText("s3TokenDeleted"))
					return
				}
				loadWebDAV()
				showSnackbar(c, webdavText("webdavTokenRevoked"))
			})
		}()
	}

	askDelete := func(kind, id, name string) {
		deleteKind.Set(kind)
		deleteID.Set(id)
		deleteName.Set(name)
		deleteOpen.Set(true)
	}

	webdavList := func() {
		securityListBody(func() (bool, string, bool, func()) {
			return webdavLoading.Get(), webdavErr.Get(), len(webdavTokens.Get()) == 0, loadWebDAV
		}, iui.GlyphIcon(icons.MaterialKeyOff), webdavText("webdavTokensEmpty"), webdavText("webdavTokensEmptyHint"), func() {
			for _, item := range webdavTokens.Get() {
				token := item
				title := webdavTokenTitle(token.Label, token.ID)
				webdavTokenCard(c, token, func() {
					askDelete("webdav", token.ID, title)
				})
			}
		})
	}

	s3List := func() {
		securityListBody(func() (bool, string, bool, func()) {
			return s3Loading.Get(), s3Err.Get(), len(s3Tokens.Get()) == 0, loadS3
		}, iui.GlyphIcon(icons.MaterialCloudOff), webdavText("s3TokensEmpty"), webdavText("s3TokensEmptyHint"), func() {
			for _, item := range s3Tokens.Get() {
				token := item
				title := webdavTokenTitle(token.Label, token.ID)
				webdavS3TokenCard(c, token, func() {
					askDelete("s3", token.ID, title)
				})
			}
		})
	}

	title := webdavText("storageSettings")
	a.securityShell(title, iui.GlyphIcon(icons.MaterialCloudSync), func() {
		headerIcon(locales.Refresh(), iui.GlyphIcon(icons.MaterialRefresh), loadActive)
		if canFetch {
			headerIcon(locales.Create(), iui.GlyphIcon(icons.MaterialAdd), openCreate)
		}
	}, func() {
		if !canFetch {
			a.securitySignIn(iui.GlyphIcon(icons.MaterialCloudSync), webdavText("storageSettingsDescription"))
			return
		}
		ui.Column().Style(s.Of(
			s.Width(s.Fill), s.Height(s.Fill), s.Gap(10),
		)).Children(func() {
			ui.Column().Style(s.Of(s.Width(s.Fill), s.NoShrink(true), s.PaddingBottom(8))).Children(func() {
				iui.SegmentedTabs(tab, []iui.Tab{
					{Key: "webdav", Label: webdavText("webdavTab")},
					{Key: "s3", Label: webdavText("s3Tab")},
				}, iui.TabBoxOptions{Label: title})
			})
			ui.Box().Style(s.Of(s.Grow(1), s.Width(s.Fill), s.MinHeight(0))).Children(func() {
				sv := iui.ScrollView(iui.ScrollOptions{Extent: 28, Color: iui.Base100}, func() {
					ui.Column().Style(s.Of(
						s.Width(s.Fill), s.Padding(4, 0, 28, 0), s.Gap(10),
					)).Children(func() {
						ui.Dynamic(func() {
							if tab.Get() == "s3" {
								s3List()
								return
							}
							webdavList()
						})
					})
				})
				sv.Style(s.Of(s.Grow(1), s.MinHeight(0)))
			})
		})
	})

	// Create token dialog.
	ui.Dynamic(func() {
		kind := createKind.Get()
		dialogTitle := webdavText("webdavTokenCreate")
		description := webdavText("webdavTokenCreateDescription")
		labelText := webdavText("webdavTokenLabel")
		labelHint := webdavText("webdavTokenLabelHint")
		if kind == "s3" {
			dialogTitle = webdavText("s3TokenCreate")
			description = webdavText("s3TokenCreateDescription")
			labelText = webdavText("s3TokenLabel")
			labelHint = webdavText("s3TokenLabelHint")
		}
		iui.Dialog(createOpen, iui.DialogOptions{
			Title:      dialogTitle,
			CloseLabel: locales.Close(),
			MaxWidth:   480,
		}, func() {
			ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(14, 16, 16, 16), s.Gap(12))).Children(func() {
				ui.Text(description).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(13), s.TextColor(iui.Dim), s.LineHeight(1.45),
				))
				field := iui.TextField(createLabel, iui.FieldOptions{
					Label:       labelText,
					Placeholder: labelHint,
					Size:        iui.FieldMedium,
				})
				field.Style(s.Of(s.Width(s.Fill)))
				if kind == "s3" {
					ui.Dynamic(func() {
						list := pools.Get()
						if len(list) == 0 {
							return
						}
						ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(6))).Children(func() {
							ui.Text(webdavText("s3TokenPoolRestriction")).Style(s.Of(
								s.Font(iui.FontSans), s.FontSize(12.5), s.FontWeight(s.Semibold),
								s.TextColor(iui.BaseContent),
							))
							ui.Text(webdavText("s3TokenPoolRestrictionHint")).Style(s.Of(
								s.Font(iui.FontSans), s.FontSize(11.5), s.TextColor(iui.Dim), s.LineHeight(1.35),
							))
							webdavPoolChips(createPool, list)
						})
					})
				}
				securityFormFoot(createErr, createBusy, locales.Cancel(), locales.Create(),
					func() { createOpen.Set(false) },
					submitCreate,
				)
			})
		})
	})

	// Delete / revoke confirmation.
	ui.Dynamic(func() {
		kind := deleteKind.Get()
		subject := strings.TrimSpace(deleteName.Get())
		if subject == "" {
			subject = title
		}
		verb := webdavText("webdavTokenRevoke")
		hint := webdavText("webdavTokenRevokeHint")
		if kind == "s3" {
			verb = webdavText("s3TokenDelete")
			hint = webdavText("s3TokenDeleteHint")
		}
		iui.ConfirmAction(deleteOpen, iui.ConfirmOptions{
			Title:       securityActionLabel(verb, subject),
			Body:        hint,
			Action:      verb,
			CancelLabel: locales.Cancel(),
			Tone:        iui.ToneDanger,
			OnConfirm: func() {
				deleteOpen.Set(false)
				doDelete(kind, deleteID.Peek())
			},
			OnCancel: func() { deleteOpen.Set(false) },
		})
	})

	webdavSecretDialog(secretOpen, secretTitle, secretBody, secretWarning, secretFields)
}
