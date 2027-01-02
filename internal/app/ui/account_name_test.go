package ui

import (
	"testing"

	"solian/internal/network"

	"src.solsynth.dev/islandui/iuf/blueprints/iui"
	"src.solsynth.dev/islandui/iuf/icons"
	s "src.solsynth.dev/islandui/iuf/style"
	"src.solsynth.dev/islandui/iuf/ui"
)

func TestEffectiveUsernameColorTiers(t *testing.T) {
	named := &network.UsernameColor{Type: "plain", Value: "purple"}
	customHex := &network.UsernameColor{Type: "plain", Value: "#ff66aa"}
	grad := &network.UsernameColor{Type: "gradient", Direction: "to right", Colors: []string{"#ff0000", "#0000ff"}}

	// No subscription: never allowed.
	noSub := &network.Account{Profile: &network.AccountProfile{UsernameColor: named}}
	if noSub.EffectiveUsernameColor() != nil {
		t.Fatalf("expected nil without perk_subscription")
	}

	// Primary: only named plain colors.
	primary := &network.Account{
		PerkSubscription: &network.PerkSubscription{Identifier: "solian.stellar.primary"},
		Profile:          &network.AccountProfile{UsernameColor: named},
	}
	if primary.EffectiveUsernameColor() == nil {
		t.Fatalf("expected named plain color allowed on primary")
	}
	primary.Profile.UsernameColor = customHex
	if primary.EffectiveUsernameColor() != nil {
		t.Fatalf("expected custom hex disallowed on primary")
	}

	// Nova: any plain color, no gradient.
	nova := &network.Account{
		PerkSubscription: &network.PerkSubscription{Identifier: "solian.stellar.nova"},
		Profile:          &network.AccountProfile{UsernameColor: customHex},
	}
	if nova.EffectiveUsernameColor() == nil {
		t.Fatalf("expected custom hex allowed on nova")
	}
	nova.Profile.UsernameColor = grad
	if nova.EffectiveUsernameColor() != nil {
		t.Fatalf("expected gradient disallowed on nova")
	}

	// Supernova: plain and gradient allowed.
	supernova := &network.CurrentAccount{
		PerkSubscription: &network.PerkSubscription{Identifier: "solian.stellar.supernova"},
		Profile:          &network.CurrentAccountProfile{UsernameColor: grad},
	}
	if supernova.EffectiveUsernameColor() == nil {
		t.Fatalf("expected gradient allowed on supernova")
	}
}

func TestAccountNameRendersPlainAndGradient(t *testing.T) {
	stops := gradientStopsForUsernameColor(&network.UsernameColor{
		Type:      "gradient",
		Direction: "to left",
		Colors:    []string{"red", "#0000ff"},
	})
	if len(stops) != 2 || stops[0] != (rgbColor{0, 0, 255}) || stops[1] != usernamePlainColors["red"] {
		t.Fatalf("unexpected reversed gradient stops: %+v", stops)
	}

	if grad, ok := usernameGradient(&network.UsernameColor{
		Type:      "gradient",
		Direction: "to bottom right",
		Colors:    []string{"#ff0080", "#7928ca"},
	}); !ok || grad.Angle != 135 || len(grad.Stops) != 2 || grad.Stops[0].At != 0 || grad.Stops[1].At != 1 {
		t.Fatalf("unexpected linear gradient: ok=%v grad=%+v", ok, grad)
	}

	tt := ui.NewTester(func() {
		ui.Column().Style(s.Of(s.Gap(8))).Children(func() {
			accountNameForAccount(&network.Account{
				Name:             "alice",
				Nick:             "Alice",
				PerkSubscription: &network.PerkSubscription{Identifier: "solian.stellar.nova"},
				Profile: &network.AccountProfile{
					UsernameColor: &network.UsernameColor{Type: "plain", Value: "#ff66aa"},
				},
			}, "", s.Of(s.Font(iui.FontSans), s.FontSize(14), s.TextColor(iui.BaseContent)))

			accountNameForAccount(&network.Account{
				Name:             "bob",
				Nick:             "SolarBob",
				PerkSubscription: &network.PerkSubscription{Identifier: "solian.stellar.supernova"},
				Profile: &network.AccountProfile{
					UsernameColor: &network.UsernameColor{
						Type:      "gradient",
						Direction: "to right",
						Colors:    []string{"#ff0080", "#7928ca"},
					},
				},
			}, "", s.Of(s.Font(iui.FontSans), s.FontSize(16), s.FontWeight(s.Bold), s.TextColor(iui.BaseContent)))
		})
	}, 360, 140)

	if !tt.HasText("Alice") {
		t.Fatalf("expected plain colored name Alice")
	}
	if !tt.HasText("SolarBob") {
		t.Fatalf("expected gradient colored name SolarBob")
	}
}

func TestAccountNameBadgesAndDefaultMembershipColor(t *testing.T) {
	active := true
	inactive := false
	botID := "bot-1"

	// Default membership color when no custom username color is set.
	if col, ok := defaultMembershipNameColor(&network.PerkSubscription{Identifier: "solian.stellar.nova", IsActive: &active}); !ok || col != s.RGB(57, 197, 187) {
		t.Fatalf("nova default color = (%v, %v), want Miku teal", col, ok)
	}
	if _, ok := defaultMembershipNameColor(&network.PerkSubscription{Identifier: "solian.stellar.nova", IsActive: &inactive}); ok {
		t.Fatalf("inactive subscription should not produce default color")
	}

	// Sponsor badge color lerps from red (level 0) to gold (level 36).
	icon0, col0 := badgeVisual(network.AccountBadge{Type: "sponsor", Meta: map[string]any{"level": "0"}})
	icon36, col36 := badgeVisual(network.AccountBadge{Type: "sponsor", Meta: map[string]any{"level": "36"}})
	if icon0 != iui.FilledGlyphIcon(icons.MaterialFavorite) || icon36 != iui.FilledGlyphIcon(icons.MaterialFavorite) {
		t.Fatalf("expected the filled favorite icon for sponsor badge")
	}
	if col0 == col36 {
		t.Fatalf("expected sponsor badge color to change with level: %v == %v", col0, col36)
	}

	// Render full AccountName with Stellar membership, Verification, ActiveBadge, and Bot mark.
	tt := ui.NewTester(func() {
		accountNameForCurrent(&network.CurrentAccount{
			ID:               "u1",
			Name:             "icat",
			Nick:             "iCat",
			AutomatedID:      &botID,
			PerkSubscription: &network.PerkSubscription{Identifier: "solian.stellar.supernova", IsActive: &active},
			Profile: &network.CurrentAccountProfile{
				Verification: &network.VerificationMark{Type: 1, Title: "Verified", Description: "Official"},
				ActiveBadge:  &network.AccountBadge{ID: "b1", Type: "special.developer", Label: "Developer"},
			},
		}, "", s.Of(s.Font(iui.FontSans), s.FontSize(16), s.FontWeight(s.Bold), s.TextColor(iui.BaseContent)))
	}, 420, 80)

	if !tt.HasText("iCat") {
		t.Fatalf("expected AccountName with inline marks to render iCat")
	}
}
