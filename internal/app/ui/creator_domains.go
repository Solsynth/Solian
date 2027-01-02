package ui

import (
	"context"
	"fmt"
	"strings"
	"time"

	"solian/internal/network"
	"solian/locales"

	"src.solsynth.dev/islandui/iuf/blueprints/iui"
	"src.solsynth.dev/islandui/iuf/icons"
	s "src.solsynth.dev/islandui/iuf/style"
	"src.solsynth.dev/islandui/iuf/ui"
)

// openPublisherDomains pushes a publisher's verified-domains page.
func (a *App) openPublisherDomains(name string) {
	name = strings.TrimSpace(name)
	if name == "" {
		return
	}
	a.pushRoute(publisherDomainsPath(name))
}

// publisherDomainsPage renders Solian's CreatorDomainManageScreen.
func (a *App) publisherDomainsPage(pubName string, wide func() bool) {
	pubName = strings.TrimPrefix(strings.TrimSpace(pubName), "@")
	a.creatorSplitPage(wide, pubName, func() {
		a.publisherDomainsContent(pubName)
	})
}

// publisherDomainStatus maps a domain verification status to its glyph,
// tone, and localized label.
func publisherDomainStatus(status int) (iui.Icon, s.Color, string) {
	switch status {
	case network.PublisherDomainVerified:
		return iui.FilledGlyphIcon(icons.MaterialVerified), iui.Success, locales.DomainStatusVerified()
	case network.PublisherDomainFailed:
		return iui.GlyphIcon(icons.MaterialError), iui.Error, locales.DomainStatusFailed()
	case network.PublisherDomainRevoked:
		return iui.GlyphIcon(icons.MaterialBlock), iui.Dim, locales.DomainStatusRevoked()
	default:
		return iui.GlyphIcon(icons.MaterialSchedule), iui.Primary, locales.DomainStatusPending()
	}
}

// publisherDomainRecordText formats a domain's verification record for the
// clipboard, so a publisher can keep or share the state they were shown.
func publisherDomainRecordText(pubName string, d network.PublisherDomain) string {
	var b strings.Builder
	fmt.Fprintf(&b, "publisher=%s\n", strings.TrimPrefix(strings.TrimSpace(pubName), "@"))
	fmt.Fprintf(&b, "domain=%s\n", d.Domain)
	fmt.Fprintf(&b, "status=%d\n", d.Status)
	if d.VerifiedAt != nil {
		fmt.Fprintf(&b, "verified_at=%s\n", d.VerifiedAt.UTC().Format(time.RFC3339))
	}
	if d.LastCheckedAt != nil {
		fmt.Fprintf(&b, "last_checked_at=%s\n", d.LastCheckedAt.UTC().Format(time.RFC3339))
	}
	fmt.Fprintf(&b, "failed_attempts=%d\n", d.FailedAttempts)
	if d.LastError != nil && strings.TrimSpace(*d.LastError) != "" {
		fmt.Fprintf(&b, "last_error=%s\n", strings.TrimSpace(*d.LastError))
	}
	if d.FeedURL != nil && strings.TrimSpace(*d.FeedURL) != "" {
		fmt.Fprintf(&b, "feed_url=%s\n", strings.TrimSpace(*d.FeedURL))
	}
	return strings.TrimRight(b.String(), "\n")
}

func (a *App) publisherDomainsContent(pubName string) {
	c := ui.Current()
	src, hasSource := a.session.Source.(PublisherDomainSource)
	authed := a.creatorAuthed()
	canFetch := hasSource && authed

	loading := ui.NewSignal(canFetch)
	errMsg := ui.NewSignal("")
	domains := ui.NewSignalFunc[[]network.PublisherDomain](nil, nil)

	addOpen := ui.NewSignal(false)
	addInput := ui.NewSignal("")
	addErr := ui.NewSignal("")
	adding := ui.NewSignal(false)

	deleteOpen := ui.NewSignal(false)
	deleteTarget := ui.NewSignalFunc[*network.PublisherDomain](nil, nil)
	rechecking := ui.NewSignal("")

	ctx, cancel := context.WithCancel(context.Background())
	ui.OnCleanup(cancel)

	fetch := func() {
		go func() {
			list, err := src.ListPublisherDomains(ctx, pubName)
			c.Post(func() {
				loading.Set(false)
				if err != nil {
					errMsg.Set(err.Error())
					return
				}
				errMsg.Set("")
				domains.Set(list)
			})
		}()
	}
	load := func() {
		if !canFetch {
			return
		}
		loading.Set(true)
		errMsg.Set("")
		fetch()
	}
	// The initial fetch starts from the body, so it must not write signals
	// there: loading already starts true when canFetch.
	if canFetch {
		fetch()
	}

	openAdd := func() {
		if !canFetch {
			return
		}
		addInput.Set("")
		addErr.Set("")
		adding.Set(false)
		addOpen.Set(true)
	}

	submitAdd := func() {
		if !canFetch || adding.Peek() {
			return
		}
		domain := strings.TrimSpace(addInput.Peek())
		if domain == "" {
			addErr.Set(locales.DomainFieldRequired())
			return
		}
		adding.Set(true)
		addErr.Set("")
		go func() {
			_, err := src.AddPublisherDomain(ctx, pubName, domain)
			c.Post(func() {
				adding.Set(false)
				if err != nil {
					addErr.Set(err.Error())
					return
				}
				addOpen.Set(false)
				showSnackbar(c, locales.DomainAdded())
				load()
			})
		}()
	}

	recheckDomain := func(d network.PublisherDomain) {
		if !canFetch || rechecking.Peek() != "" {
			return
		}
		rechecking.Set(d.ID)
		go func() {
			_, err := src.RecheckPublisherDomain(ctx, pubName, d.ID)
			c.Post(func() {
				rechecking.Set("")
				if err != nil {
					showSnackbar(c, err.Error())
					return
				}
				showSnackbar(c, locales.DomainRechecked())
				load()
			})
		}()
	}

	deleteDomain := func(d network.PublisherDomain) {
		if !canFetch {
			return
		}
		go func() {
			err := src.DeletePublisherDomain(ctx, pubName, d.ID)
			c.Post(func() {
				if err != nil {
					showSnackbar(c, err.Error())
					return
				}
				showSnackbar(c, locales.DomainRemoved())
				load()
			})
		}()
	}

	page := ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Height(s.Fill),
	))
	page.Children(func() {
		a.subPageHeader(locales.VerifiedDomains(), iui.GlyphIcon(icons.MaterialPublic), func() {
			iui.PillButton(locales.AddDomain(), iui.GlyphIcon(icons.MaterialAdd), iui.ButtonOptions{
				Size:     iui.SizeSmall,
				Disabled: !canFetch,
				OnClick:  openAdd,
			})
		})
		host := ui.Box().Style(s.Of(s.Grow(1), s.Width(s.Fill), s.MinHeight(0), s.Align(s.Center)))
		host.Children(func() {
			feedColumn(func() {
				sv := iui.ScrollView(iui.ScrollOptions{Extent: 28, Color: iui.Base100}, func() {
					ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(4, 0, 32, 96), s.Gap(12))).Children(func() {
						ui.Dynamic(func() {
							if !canFetch {
								a.creatorSignInEmpty()
								return
							}
							iui.ConsolePanel(iui.PanelOptions{
								Title:       locales.DomainVerificationTitle(),
								Description: locales.DomainVerificationHint(pubName),
								Icon:        iui.GlyphIcon(icons.MaterialDns),
							}, nil)
							if loading.Get() {
								iui.LoadingSkeleton(iui.SkeletonOptions{Variant: iui.SkeletonFeed, Rows: 2})
								return
							}
							if msg := errMsg.Get(); msg != "" {
								iui.EmptyState(iui.EmptyStateOptions{
									Icon:  iui.GlyphIcon(icons.MaterialWarning),
									Title: locales.FailedDomains(),
									Body:  msg,
									Action: func() {
										iui.ButtonPrimary(locales.Retry(), iui.ButtonOptions{
											Size:    iui.SizeSmall,
											OnClick: load,
										})
									},
								})
								return
							}
							items := domains.Get()
							if len(items) == 0 {
								iui.EmptyState(iui.EmptyStateOptions{
									Icon:  iui.GlyphIcon(icons.MaterialPublic),
									Title: locales.DomainEmpty(),
									Body:  locales.DomainEmptyHint(),
								})
								return
							}
							now := c.Now()
							busyID := rechecking.Get()
							for i := range items {
								d := items[i]
								a.publisherDomainRow(c, pubName, d, now, busyID == d.ID, func() {
									recheckDomain(d)
								}, func() {
									target := d
									deleteTarget.Set(&target)
									deleteOpen.Set(true)
								})
							}
						})
					})
				})
				sv.Style(s.Of(s.Grow(1), s.MinHeight(0)))
			})
		})

		// Add-domain dialog.
		iui.Dialog(addOpen, iui.DialogOptions{
			Title:      locales.AddDomain(),
			CloseLabel: locales.Close(),
			MaxWidth:   440,
			MaxHeight:  420,
		}, func() {
			ui.Dynamic(func() {
				ui.Column().Style(s.Of(
					s.Width(s.Fill), s.Padding(14, 16, 16, 16), s.Gap(12),
				)).Children(func() {
					iui.TextField(addInput, iui.FieldOptions{
						Label:       locales.DomainFieldLabel(),
						Placeholder: locales.DomainFieldPlaceholder(),
						Size:        iui.FieldMedium,
					})
					ui.Text(locales.DomainVerificationHint(pubName)).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(12), s.LineHeight(1.45), s.TextColor(iui.Dim),
					))
					if msg := addErr.Get(); msg != "" {
						ui.Text(msg).Style(s.Of(
							s.Font(iui.FontSans), s.FontSize(12.5), s.TextColor(iui.Error),
						))
					}
					ui.Row().Style(s.Of(
						s.Direction(s.Horizontal), s.Width(s.Fill),
						s.Justify(s.End), s.Align(s.Center), s.Gap(8),
					)).Children(func() {
						iui.Button(locales.Cancel(), iui.ButtonOptions{
							Kind:    iui.KindQuiet,
							Size:    iui.SizeXSmall,
							OnClick: func() { addOpen.Set(false) },
						})
						label := locales.Confirm()
						if adding.Get() {
							label = locales.Processing()
						}
						iui.ButtonPrimary(label, iui.ButtonOptions{
							Size:     iui.SizeXSmall,
							Disabled: adding.Get(),
							OnClick:  submitAdd,
						})
					})
				})
			})
		})

		// Remove-domain confirmation.
		ui.Dynamic(func() {
			target := deleteTarget.Get()
			body := ""
			if target != nil {
				body = locales.DomainRemoveConfirm(target.Domain)
			}
			iui.ConfirmAction(deleteOpen, iui.ConfirmOptions{
				Title:       locales.RemoveDomain(),
				Body:        body,
				Action:      locales.Delete(),
				CancelLabel: locales.Cancel(),
				Tone:        iui.ToneDanger,
				OnConfirm: func() {
					deleteOpen.Set(false)
					if t := deleteTarget.Peek(); t != nil {
						deleteDomain(*t)
					}
				},
				OnCancel: func() { deleteOpen.Set(false) },
			})
		})
	})
}

func (a *App) publisherDomainRow(c *ui.Context, pubName string, d network.PublisherDomain, now time.Time, rechecking bool, onRecheck, onDelete func()) {
	icon, tone, statusLabel := publisherDomainStatus(d.Status)
	card := ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Padding(12, 14), s.Radius(iui.RadiusCard),
		s.Background(iui.CardBg), s.Gap(4), s.Font(iui.FontSans),
	))
	card.Children(func() {
		ui.Row().Style(s.Of(
			s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Start), s.Gap(10),
		)).Children(func() {
			ui.Box().Style(s.Of(
				s.Width(28), s.Height(28), s.NoShrink(true), s.Radius(14),
				s.Background(tone.Alpha(0.12)), s.Align(s.Center), s.Justify(s.Center),
			)).Children(func() {
				icon.Element(17).Style(s.Of(s.Width(17), s.Height(17), s.TextColor(tone)))
			})
			ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(3))).Children(func() {
				ui.Text(d.Domain).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(14.5), s.FontWeight(s.Semibold),
					s.TextColor(iui.BaseContent), s.SingleLine(true),
				))
				ui.Text(statusLabel).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(tone),
				))
				if d.VerifiedAt != nil {
					ui.Text(locales.DomainVerifiedAt(relativeTime(c.Locale(), now, *d.VerifiedAt))).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(11.5), s.TextColor(iui.Dim),
					))
				}
				if d.LastCheckedAt != nil {
					ui.Text(locales.DomainLastChecked(relativeTime(c.Locale(), now, *d.LastCheckedAt))).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(11.5), s.TextColor(iui.Dim),
					))
				}
				if d.FailedAttempts > 0 {
					ui.Text(locales.DomainFailedAttempts(d.FailedAttempts)).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(11.5), s.TextColor(iui.Dim),
					))
				}
				if d.LastError != nil && strings.TrimSpace(*d.LastError) != "" {
					ui.Text(strings.TrimSpace(*d.LastError)).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(11.5), s.TextColor(iui.Error),
					))
				}
			})
			ui.Row().Style(s.Of(
				s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(2), s.NoShrink(true),
			)).Children(func() {
				iui.CopyButton(publisherDomainRecordText(pubName, d), iui.CopyOptions{
					Label:       locales.CopyDomainRecord(d.Domain),
					CopiedLabel: locales.CopiedToClipboard(),
				})
				iui.IconButton(locales.RecheckDomainNamed(d.Domain), iui.GlyphIcon(icons.MaterialRefresh), iui.ButtonOptions{
					Kind:     iui.KindQuiet,
					Size:     iui.SizeXSmall,
					Disabled: rechecking,
					OnClick:  onRecheck,
				})
				iui.IconButton(locales.RemoveDomainNamed(d.Domain), iui.GlyphIcon(icons.MaterialDelete), iui.ButtonOptions{
					Kind:    iui.KindQuiet,
					Size:    iui.SizeXSmall,
					OnClick: onDelete,
				})
			})
		})
	})
}
