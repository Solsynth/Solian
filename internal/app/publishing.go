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

// PublishingSource supplies the account's default publisher settings.
type PublishingSource interface {
	GetPublishingSettings(ctx context.Context) (network.PublishingSettings, error)
	UpdatePublishingSettings(ctx context.Context, postingID, replyID, fediverseID *string) (network.PublishingSettings, error)
	ListManagedPublishers(ctx context.Context) ([]network.Publisher, error)
}

type publishingState struct {
	open       *ui.Signal[bool]
	loading    *ui.Signal[bool]
	errMsg     *ui.Signal[string]
	settings   *ui.Signal[*network.PublishingSettings]
	publishers *ui.Signal[[]network.Publisher]
	pickerOpen *ui.Signal[bool]
	pickerKind *ui.Signal[string]
	busy       *ui.Signal[bool]
}

func newPublishingState() *publishingState {
	return &publishingState{
		open:       ui.NewSignal(false),
		loading:    ui.NewSignal(false),
		errMsg:     ui.NewSignal(""),
		settings:   ui.NewSignalFunc[*network.PublishingSettings](nil, nil),
		publishers: ui.NewSignalFunc[[]network.Publisher](nil, nil),
		pickerOpen: ui.NewSignal(false),
		pickerKind: ui.NewSignal("posting"),
		busy:       ui.NewSignal(false),
	}
}

func (a *App) openPublishingDialog(ps *publishingState, c *ui.Context) {
	ps.open.Set(true)
	a.loadPublishingSettings(ps, c)
}

func (a *App) loadPublishingSettings(ps *publishingState, c *ui.Context) {
	src, ok := a.session.source.(PublishingSource)
	if !ok {
		ps.loading.Set(false)
		ps.errMsg.Set(locales.ChatSignInBody())
		return
	}
	ps.loading.Set(true)
	ps.errMsg.Set("")
	go func() {
		settings, err := src.GetPublishingSettings(context.Background())
		pubs, pubErr := src.ListManagedPublishers(context.Background())
		c.Post(func() {
			ps.loading.Set(false)
			if err != nil {
				ps.errMsg.Set(err.Error())
				return
			}
			ps.settings.Set(&settings)
			if pubErr == nil {
				ps.publishers.Set(pubs)
			}
		})
	}()
}

func (a *App) publishingDialog(ps *publishingState, c *ui.Context) {
	iui.Dialog(ps.open, iui.DialogOptions{
		Title:      locales.DefaultPublisher(),
		CloseLabel: locales.Close(),
		MaxWidth:   480,
	}, func() {
		ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(14, 16, 16, 16), s.Gap(10))).Children(func() {
			ui.Text(locales.DefaultPublisherDescription()).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(13), s.TextColor(iui.Dim), s.LineHeight(1.4),
			))
			if msg := ps.errMsg.Get(); msg != "" {
				ui.Text(msg).Style(s.Of(s.Font(iui.FontSans), s.FontSize(12.5), s.TextColor(iui.Error)))
			}
			ui.Dynamic(func() {
				if ps.loading.Get() && ps.settings.Get() == nil {
					iui.LoadingSkeleton(iui.SkeletonOptions{Variant: iui.SkeletonRows, Rows: 2})
					return
				}
				st := ps.settings.Get()
				if st == nil {
					return
				}
				a.publishingRow(locales.DefaultPostingPublisher(), st.DefaultPostingPublisher, func() {
					ps.pickerKind.Set("posting")
					ps.pickerOpen.Set(true)
				})
				a.publishingRow(locales.DefaultReplyPublisher(), st.DefaultReplyPublisher, func() {
					ps.pickerKind.Set("reply")
					ps.pickerOpen.Set(true)
				})
				if st.DefaultFediversePublisher != nil {
					a.publishingRow(locales.DefaultFediversePublisher(), st.DefaultFediversePublisher, func() {
						ps.pickerKind.Set("fediverse")
						ps.pickerOpen.Set(true)
					})
				}
			})
		})
	})

	iui.Dialog(ps.pickerOpen, iui.DialogOptions{
		Title:      locales.DefaultPublisher(),
		CloseLabel: locales.Close(),
		MaxWidth:   440,
		Height:     480,
	}, func() {
		ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(8, 8, 12, 12), s.Gap(4))).Children(func() {
			ui.Dynamic(func() {
				for i := range ps.publishers.Get() {
					pub := ps.publishers.Get()[i]
					btn := ui.ButtonBase().Label(pub.DisplayName()).Style(s.Of(
						s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(10),
						s.Padding(8, 10), s.Radius(iui.RadiusControl), s.Background(s.Transparent),
						s.Hover(s.Background(iui.CardBgHover)), cardMotion,
					))
					btn.OnClick(func() { a.updatePublishingPublisher(ps, c, pub) })
					btn.Children(func() {
						ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(1))).Children(func() {
							ui.Text(pub.DisplayName()).Style(s.Of(
								s.Font(iui.FontSans), s.FontSize(13.5), s.FontWeight(s.Semibold),
								s.TextColor(iui.BaseContent), s.SingleLine(true),
							))
							ui.Text("@" + strings.TrimSpace(pub.Name)).Style(s.Of(
								s.Font(iui.FontSans), s.FontSize(11.5), s.TextColor(iui.Dim), s.SingleLine(true),
							))
						})
					})
				}
			})
		})
	})
}

func (a *App) publishingRow(label string, pub *network.Publisher, onClick func()) {
	row := ui.ButtonBase().Label(label).Style(s.Of(
		s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(10),
		s.Padding(10, 12), s.Radius(iui.RadiusCard), s.Background(iui.CardBg),
		s.Hover(s.Background(iui.CardBgHover)), cardMotion,
	))
	row.OnClick(onClick)
	row.Children(func() {
		ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(2))).Children(func() {
			ui.Text(label).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(13.5), s.FontWeight(s.Semibold),
				s.TextColor(iui.BaseContent),
			))
			sub := locales.None()
			if pub != nil && strings.TrimSpace(pub.Name) != "" {
				sub = "@" + pub.Name
			}
			ui.Text(sub).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Dim), s.SingleLine(true),
			))
		})
		iui.GlyphIcon(icons.MaterialChevronRight).Element(18).Style(s.Of(s.Width(18), s.Height(18), s.TextColor(iui.Faint)))
	})
}

func (a *App) updatePublishingPublisher(ps *publishingState, c *ui.Context, pub network.Publisher) {
	src, ok := a.session.source.(PublishingSource)
	if !ok || ps.busy.Peek() {
		return
	}
	ps.busy.Set(true)
	kind := ps.pickerKind.Peek()
	go func() {
		var (
			updated network.PublishingSettings
			err     error
		)
		switch kind {
		case "reply":
			updated, err = src.UpdatePublishingSettings(context.Background(), nil, &pub.ID, nil)
		case "fediverse":
			updated, err = src.UpdatePublishingSettings(context.Background(), nil, nil, &pub.ID)
		default:
			updated, err = src.UpdatePublishingSettings(context.Background(), &pub.ID, nil, nil)
		}
		c.Post(func() {
			ps.busy.Set(false)
			if err != nil {
				showSnackbar(c, err.Error())
				return
			}
			ps.settings.Set(&updated)
			ps.pickerOpen.Set(false)
			showSnackbar(c, locales.SettingsSaved())
		})
	}()
}
