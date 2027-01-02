package ui

import (
	"strings"

	"solian/internal/network"
	"solian/locales"

	"src.solsynth.dev/islandui/iuf/blueprints/iui"
	"src.solsynth.dev/islandui/iuf/icons"
	s "src.solsynth.dev/islandui/iuf/style"
	"src.solsynth.dev/islandui/iuf/ui"
)

func discoveryTitle(kind string) string {
	switch kind {
	case "realm":
		return locales.SuggestedRealm()
	case "publisher":
		return locales.SuggestedPublisher()
	case "account":
		return locales.SuggestedPeople()
	case "article":
		return locales.DiscoverWebArticles()
	case "post":
		return locales.DiscoverShuffledPost()
	default:
		return locales.TimelineEventGeneric()
	}
}

func discoveryIcon(kind string) iui.Icon {
	switch kind {
	case "realm":
		return iui.GlyphIcon(icons.MaterialPublic)
	case "publisher":
		return iui.GlyphIcon(icons.MaterialAccountCircle)
	case "account":
		return iui.GlyphIcon(icons.MaterialPerson)
	case "article":
		return iui.GlyphIcon(icons.MaterialAutoStories)
	case "post":
		return iui.GlyphIcon(icons.MaterialShuffle)
	default:
		return iui.GlyphIcon(icons.MaterialExplore)
	}
}

func (t *timeline) discoveryCard(d *timelineDiscovery) {
	if d == nil || len(d.items) == 0 {
		return
	}
	card := ui.Column().BaseStyle(s.Of(
		s.Width(s.Fill), s.Padding(14, 16, 12, 16), s.Gap(10),
		s.Radius(iui.RadiusCard), s.Background(iui.CardBg),
		s.Font(iui.FontSans), s.TextColor(iui.BaseContent),
		cardMotion,
	))
	card.Children(func() {
		ui.Row().Style(s.Of(
			s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(8),
		)).Children(func() {
			discoveryIcon(d.kind).Element(19).Style(s.Of(s.Width(19), s.Height(19), s.NoShrink(true), s.TextColor(iui.Dim)))
			ui.Text(discoveryTitle(d.kind)).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(15.5), s.FontWeight(s.Bold),
				s.TextColor(iui.BaseContent), s.SingleLine(true),
			))
		})
		if d.kind == "post" {
			t.discoveryPosts(d)
			return
		}
		if len(d.items) == 1 {
			item := d.items[0]
			ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(8))).Children(func() {
				t.discoveryEntityCard(item, s.Fill)
				t.discoveryReasons(item.reasons)
			})
			return
		}
		iui.HScroll(iui.HScrollOptions{
			Gap:       12,
			PaddingX:  0,
			PaddingY:  2,
			Extent:    28,
			Step:      292,
			Color:     iui.CardBg,
			PrevLabel: locales.ScrollFeaturedPrev(),
			NextLabel: locales.ScrollFeaturedNext(),
			Content: func() {
				for _, item := range d.items {
					t.discoveryEntityCard(item, 280)
				}
			},
		})
	})
}

func (t *timeline) discoveryPosts(d *timelineDiscovery) {
	now := ui.Current().Now()
	iui.HScroll(iui.HScrollOptions{
		Gap:       12,
		PaddingX:  0,
		PaddingY:  2,
		Extent:    28,
		Step:      332,
		Color:     iui.CardBg,
		PrevLabel: locales.ScrollFeaturedPrev(),
		NextLabel: locales.ScrollFeaturedNext(),
		Content: func() {
			for _, item := range d.items {
				if item.post == nil {
					continue
				}
				post := *item.post
				ui.Box().Style(s.Of(s.Width(320), s.NoShrink(true))).Children(func() {
					t.owner.compactPostCard(post, now, iui.Base100, 0)
				})
			}
		},
	})
}

func (t *timeline) discoveryReasons(reasons []string) {
	if len(reasons) == 0 {
		reasons = []string{locales.DiscoverySuggestionReason()}
	}
	if len(reasons) > 3 {
		reasons = reasons[:3]
	}
	ui.Row().Style(s.Of(
		s.Direction(s.Horizontal), s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(8),
	)).Children(func() {
		iui.GlyphIcon(icons.MaterialLightbulb).Element(16).Style(s.Of(s.Width(16), s.Height(16), s.TextColor(iui.Dim)))
		for _, reason := range reasons {
			if strings.TrimSpace(reason) == "" {
				continue
			}
			ui.Text(reason).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Dim),
			))
		}
	})
}

func (t *timeline) discoveryEntityCard(item timelineDiscoveryItem, width s.Length) {
	switch {
	case item.realm != nil:
		t.discoveryRealmCard(*item.realm, width)
	case item.publisher != nil:
		t.discoveryPublisherCard(*item.publisher, width)
	case item.account != nil:
		t.discoveryAccountCard(*item.account, item.label, width)
	}
}

func (t *timeline) discoveryRealmCard(realm network.Realm, width s.Length) {
	name := realm.DisplayName()
	if name == "" {
		name = "…"
	}
	card := ui.ButtonBase().Label(name).Style(s.Of(
		s.Direction(s.Horizontal), s.Width(width), s.NoShrink(width > 0 && width < 400),
		s.Align(s.Center), s.Justify(s.Start), s.Gap(10),
		s.Padding(12), s.Radius(iui.RadiusInput), s.Background(iui.Base100),
		s.Hover(s.Background(iui.CardBgHover)), s.Pressed(s.Background(iui.PillBg)),
		cardMotion,
	))
	card.OnClick(func() { t.owner.openRealm(realm) })
	card.Children(func() {
		avatar := ui.Box().Style(s.Of(s.Width(40), s.Height(40), s.NoShrink(true), s.Radius(20), s.Overflow(s.Clip)))
		avatar.Children(func() {
			remoteAvatar(name, network.RealmPictureURL(t.owner.session.Server, &realm), iui.AvatarOptions{Size: iui.AvatarMd, Blurhash: network.RealmPictureBlurHash(&realm)})
		})
		ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(1))).Children(func() {
			ui.Text(name).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(14), s.FontWeight(s.Semibold),
				s.TextColor(iui.BaseContent), s.SingleLine(true),
			))
			if strings.TrimSpace(realm.Slug) != "" {
				ui.Text("@" + strings.TrimSpace(realm.Slug)).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(11.5), s.TextColor(iui.Faint), s.SingleLine(true),
				))
			}
			if desc := strings.TrimSpace(realm.Description); desc != "" {
				ui.Text(desc).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Dim), s.MaxLines(2),
				))
			}
		})
	})
}

func (t *timeline) discoveryPublisherCard(pub network.Publisher, width s.Length) {
	name := pub.DisplayName()
	card := ui.ButtonBase().Label(name).Style(s.Of(
		s.Direction(s.Horizontal), s.Width(width), s.NoShrink(width > 0 && width < 400),
		s.Align(s.Center), s.Justify(s.Start), s.Gap(10),
		s.Padding(12), s.Radius(iui.RadiusInput), s.Background(iui.Base100),
		s.Hover(s.Background(iui.CardBgHover)), s.Pressed(s.Background(iui.PillBg)),
		cardMotion,
	))
	publisher := pub
	card.OnClick(func() { t.owner.openPublisher(&publisher) })
	card.Children(func() {
		avatar := ui.Box().Style(s.Of(s.Width(40), s.Height(40), s.NoShrink(true)))
		avatar.Children(func() { t.owner.avatar(&publisher, 40) })
		ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(1))).Children(func() {
			accountNameForPublisher(&publisher, s.Of(
				s.Font(iui.FontSans), s.FontSize(14), s.FontWeight(s.Semibold),
				s.TextColor(iui.BaseContent), s.SingleLine(true),
			))
			if handle := publisher.Handle(); handle != "" {
				ui.Text(handle).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(11.5), s.TextColor(iui.Faint), s.SingleLine(true),
				))
			}
			desc := strings.TrimSpace(publisher.Description)
			if desc == "" {
				desc = strings.TrimSpace(publisher.Bio)
			}
			if desc != "" {
				ui.Text(desc).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Dim), s.MaxLines(2),
				))
			}
		})
	})
}

func (t *timeline) discoveryAccountCard(acct network.Account, fallback string, width s.Length) {
	name := timelineAccountName(&acct)
	if name == "" {
		name = strings.TrimSpace(fallback)
	}
	if name == "" {
		name = "…"
	}
	card := ui.ButtonBase().Label(name).Style(s.Of(
		s.Direction(s.Horizontal), s.Width(width), s.NoShrink(width > 0 && width < 400),
		s.Align(s.Center), s.Justify(s.Start), s.Gap(10),
		s.Padding(12), s.Radius(iui.RadiusInput), s.Background(iui.Base100),
		s.Hover(s.Background(iui.CardBgHover)), s.Pressed(s.Background(iui.PillBg)),
		cardMotion,
	))
	account := acct
	if strings.TrimSpace(account.Name) != "" {
		card.OnClick(func() { t.owner.openAccount(account.Name) })
	}
	card.Children(func() {
		ui.Box().Style(s.Of(s.Width(40), s.Height(40), s.NoShrink(true))).Children(func() {
			t.accountAvatarEl(&account, 36)
		})
		ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(1))).Children(func() {
			accountNameForAccount(&account, name, s.Of(
				s.Font(iui.FontSans), s.FontSize(14), s.FontWeight(s.Semibold),
				s.TextColor(iui.BaseContent), s.SingleLine(true),
			))
			if strings.TrimSpace(account.Name) != "" {
				ui.Text("@" + strings.TrimSpace(account.Name)).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(11.5), s.TextColor(iui.Faint), s.SingleLine(true),
				))
			}
		})
	})
}
