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
	"src.solsynth.dev/islandui/iuf/ui/netimage"
)

var _ AccountPresenceSource = (*network.Client)(nil)

var presenceProgressMotion = ui.Animate(&ui.Transition{
	Animation: ui.Animation{Duration: time.Second, Ease: ui.Linear},
	Width:     true,
})

// startPresenceClock ticks a signal once a second for elapsed activity time
// and Spotify progress, posting on the UI context and stopping with ctx.
func startPresenceClock(c *ui.Context, ctx context.Context) *ui.Signal[time.Time] {
	sig := ui.NewSignal(c.Now())
	go func() {
		ticker := time.NewTicker(time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				c.Post(func() { sig.Set(c.Now()) })
			}
		}
	}()
	return sig
}

func presenceInt64(meta map[string]any, key string) (int64, bool) {
	if meta == nil {
		return 0, false
	}
	v, ok := meta[key]
	if !ok {
		return 0, false
	}
	switch n := v.(type) {
	case float64:
		return int64(n), true
	case int:
		return int64(n), true
	case int64:
		return n, true
	}
	return 0, false
}

func presenceClockText(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	total := int64(d / time.Second)
	h := total / 3600
	m := (total % 3600) / 60
	sec := total % 60
	return fmt.Sprintf("%02d:%02d:%02d", h, m, sec)
}

func presenceMMSS(ms int64) string {
	if ms < 0 {
		ms = 0
	}
	total := ms / 1000
	return fmt.Sprintf("%02d:%02d", total/60, total%60)
}

func presenceSpotifyProgress(act *network.AccountPresenceActivity, now time.Time) (fraction float32, currentMS, durationMS int64, ok bool) {
	if act == nil || act.ManualID != "spotify" || act.Meta == nil {
		return 0, 0, 0, false
	}
	progressMS, okP := presenceInt64(act.Meta, "progress_ms")
	durationMS, okD := presenceInt64(act.Meta, "track_duration_ms")
	if !okD || durationMS <= 0 {
		return 0, 0, 0, false
	}
	if !okP {
		progressMS = 0
	}
	elapsed := now.Sub(act.CreatedAt).Milliseconds()
	current := progressMS + elapsed
	if current < 0 {
		current = 0
	}
	current %= durationMS
	f := float32(current) / float32(durationMS)
	if f < 0 {
		f = 0
	}
	if f > 1 {
		f = 1
	}
	return f, current, durationMS, true
}

func presenceLinearBar(fraction float32, motion s.Attr) ui.Element {
	if fraction < 0 {
		fraction = 0
	}
	if fraction > 1 {
		fraction = 1
	}
	track := ui.Box().Style(s.Of(
		s.Direction(s.Horizontal), s.Width(s.Fill), s.Height(4), s.Radius(2),
		s.Background(iui.Base300), s.Overflow(s.Clip), s.Position(s.Relative),
	))
	track.Children(func() {
		ui.Box().Style(s.Of(
			s.Position(s.Absolute), s.Left(0), s.Top(0), s.Height(4), s.Radius(2),
			s.Width(s.Percent(fraction*100)), s.Background(iui.Primary), motion,
		))
	})
	return track
}

func presenceTiming(act *network.AccountPresenceActivity, now time.Time, compact bool) ui.Element {
	if fraction, currentMS, durationMS, ok := presenceSpotifyProgress(act, now); ok {
		if compact {
			col := ui.Column().Style(s.Of(s.Align(s.End), s.Gap(2), s.NoShrink(true)))
			col.Children(func() {
				ui.Text(presenceMMSS(currentMS)).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(11), s.TextColor(iui.Primary),
					s.TextAlign(s.End),
				))
				bar := ui.Box().Style(s.Of(s.Width(120), s.Height(4), s.NoShrink(true)))
				bar.Children(func() { presenceLinearBar(fraction, presenceProgressMotion) })
			})
			return col
		}
		col := ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(4)))
		col.Children(func() {
			presenceLinearBar(fraction, presenceProgressMotion)
			ui.Text(presenceMMSS(currentMS) + " / " + presenceMMSS(durationMS)).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Primary),
			))
		})
		return col
	}
	elapsed := presenceClockText(now.Sub(act.CreatedAt))
	return ui.Text(elapsed).Style(s.Of(
		s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Primary),
		s.NoShrink(true),
	))
}

func presenceArtworkElement(server string, act *network.AccountPresenceActivity, size, radius float32) ui.Element {
	box := ui.Box().Style(s.Of(
		s.Width(size), s.Height(size), s.NoShrink(true), s.Radius(radius),
		s.Overflow(s.Clip), s.Background(iui.Base300),
	))
	url := profilePresenceArtworkURL(server, act)
	if url == "" {
		if act != nil && act.ManualID == "steam" {
			box.Style(s.Of(s.Background(s.Hex("#1B2838")), s.Align(s.Center), s.Justify(s.Center)))
			box.Children(func() {
				iui.GlyphIcon(icons.MaterialSportsEsports).Element(18).Style(s.Of(
					s.Width(18), s.Height(18), s.TextColor(s.Hex("#ffffff")),
				))
			})
		}
		return box
	}
	box.Children(func() {
		netimage.Image(url, netimage.Options{
			Placeholder: iui.Base300, Fit: ui.Cover, MaxSide: int(max(size*2, 64)),
		}).Style(s.Of(s.Width(s.Fill), s.Height(s.Fill)))
	})
	return box
}

func presenceTimingSignal(act *network.AccountPresenceActivity, clock *ui.Signal[time.Time], compact bool) ui.Element {
	box := ui.Box().Style(s.Of(s.NoShrink(true)))
	if !compact {
		box.Style(s.Of(s.Width(s.Fill)))
	}
	box.Children(func() {
		ui.Dynamic(func() {
			now := clock.Get()
			presenceTiming(act, now, compact)
		})
	})
	return box
}

// presenceCompactView renders Solian's compact ActivityPresenceWidget row for
// the first active presence activity; empty lists render nothing.
func presenceCompactView(
	server string,
	activities *ui.Signal[[]network.AccountPresenceActivity],
	clock *ui.Signal[time.Time],
	padTop, padRight, padBottom, padLeft float32,
	onOpen func(),
) ui.Element {
	root := ui.Box().Style(s.Of(s.Width(s.Fill)))
	root.Children(func() {
		ui.Dynamic(func() {
			list := activities.Get()
			if len(list) == 0 {
				return
			}
			act := list[0]
			kind := act.Kind()
			title := strings.TrimSpace(act.Title)
			if title == "" {
				title = locales.Unknown()
			}
			row := ui.Row().Style(s.Of(
				s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(8),
				s.Padding(padTop, padRight, padBottom, padLeft), s.MinWidth(0),
			))
			if onOpen != nil {
				row.OnClick(onOpen)
			}
			row.Children(func() {
				if act.ManualID == "steam" && act.Meta != nil {
					presenceArtworkElement(server, &act, 32, 8)
				} else if url := profilePresenceArtworkURL(server, &act); url != "" {
					presenceArtworkElement(server, &act, 32, 8)
				}
				ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(1))).Children(func() {
					ui.Text(title).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Dim), s.SingleLine(true),
					))
					ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(4))).Children(func() {
						ui.Text(presenceActivityLabel(kind, true)).Style(s.Of(
							s.Font(iui.FontSans), s.FontSize(11), s.TextColor(iui.Dim),
						))
						presenceActivityIcon(kind).Element(15).Style(s.Of(
							s.Width(15), s.Height(15), s.TextColor(iui.Dim),
						))
					})
				})
				presenceTimingSignal(&act, clock, true)
			})
		})
	})
	return root
}

// presenceFullView renders Solian's full ActivityPresenceWidget list of cards.
func presenceFullView(
	server string,
	activities *ui.Signal[[]network.AccountPresenceActivity],
	clock *ui.Signal[time.Time],
	emptyTitle string,
) ui.Element {
	root := ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(8)))
	root.Children(func() {
		ui.Dynamic(func() {
			list := activities.Get()
			if len(list) == 0 {
				title := strings.TrimSpace(emptyTitle)
				if title == "" {
					iui.EmptyState(iui.EmptyStateOptions{
						Icon:  iui.GlyphIcon(icons.MaterialInbox),
						Title: locales.DataEmpty(),
					})
					return
				}
				ui.Text(title).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Dim),
				))
				return
			}
			for i := range list {
				act := list[i]
				presenceFullCard(server, &act, clock)
			}
		})
	})
	return root
}

func presenceFullCard(server string, act *network.AccountPresenceActivity, clock *ui.Signal[time.Time]) {
	kind := act.Kind()
	color := presenceActivityColor(kind)
	title := strings.TrimSpace(act.Title)
	if title == "" {
		title = locales.Unknown()
	}
	subtitle := strings.TrimSpace(act.Subtitle)
	caption := strings.TrimSpace(act.Caption)
	artURL := profilePresenceArtworkURL(server, act)

	card := ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Padding(12, 16), s.Gap(6), s.Radius(12),
		s.Background(iui.CardBg), s.Position(s.Relative),
	))
	card.Children(func() {
		if artURL != "" || (act.ManualID == "steam" && act.Meta != nil) {
			ui.Row().Style(s.Of(
				s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.End), s.Gap(8), s.PaddingTop(4), s.PaddingBottom(4),
			)).Children(func() {
				presenceArtworkElement(server, act, 64, 12)
			})
		}
		titleRow := ui.Row().Style(s.Of(
			s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(4), s.MinWidth(0),
		))
		titleRow.Children(func() {
			ui.Text(title).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(14), s.TextColor(iui.BaseContent), s.SingleLine(true),
			))
			if url := strings.TrimSpace(act.TitleURL); url != "" {
				profileExternalLink(url)
			}
		})
		ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(4))).Children(func() {
			ui.Text(presenceActivityLabel(kind, true)).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Dim),
			))
			presenceActivityIcon(kind).Element(16).Style(s.Of(
				s.Width(16), s.Height(16), s.TextColor(color),
			))
		})
		presenceTimingSignal(act, clock, false)
		if subtitle != "" {
			subRow := ui.Row().Style(s.Of(
				s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(4), s.MinWidth(0),
			))
			subRow.Children(func() {
				ui.Text(subtitle).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Dim), s.SingleLine(true),
				))
				url := strings.TrimSpace(act.SubtitleURL)
				if url == "" {
					url = strings.TrimSpace(act.TitleURL)
				}
				if url != "" {
					profileExternalLink(url)
				}
			})
		}
		if caption != "" {
			ui.Text(caption).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Dim), s.LineHeight(1.4),
			))
		}
		if act.ManualID == "spotify" {
			badge := ui.Box().Style(s.Of(
				s.Position(s.Absolute), s.Top(14), s.Right(16),
				s.Width(24), s.Height(24), s.Radius(12), s.NoShrink(true),
				s.Background(iui.Success.Alpha(0.18)), s.Align(s.Center), s.Justify(s.Center),
			)).Tooltip("Listening on Spotify")
			badge.Children(func() {
				iui.FilledGlyphIcon(icons.MaterialMusicNote).Element(14).Style(s.Of(
					s.Width(14), s.Height(14), s.TextColor(iui.Success),
				))
			})
		}
	})
}
