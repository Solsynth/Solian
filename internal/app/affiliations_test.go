package app

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"solian/internal/network"
	"solian/locales"
)

type affiliationStubSource struct {
	*fakeSource
	mu          sync.Mutex
	spells      []network.AffiliationSpell
	results     map[string][]network.AffiliationResult
	createdWord string
	createdMax  *int
	createdSkip bool
	created     bool
	deletedIDs  []string
	purchase    network.AffiliationPurchase
	order       network.WalletOrder
	pinStatus   network.WalletPinStatus
	paidOrderID string
	paidPin     string
}

func (s *affiliationStubSource) ListAffiliationSpells(ctx context.Context, order string, desc bool, offset, take int) ([]network.AffiliationSpell, int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]network.AffiliationSpell(nil), s.spells...), len(s.spells), nil
}
func (s *affiliationStubSource) GetAffiliationSpell(ctx context.Context, id string) (network.AffiliationSpell, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, sp := range s.spells {
		if sp.ID == id {
			return sp, nil
		}
	}
	return network.AffiliationSpell{ID: id, Spell: "UNKNOWN"}, nil
}
func (s *affiliationStubSource) ListAffiliationResults(ctx context.Context, id string, desc bool, offset, take int) ([]network.AffiliationResult, int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	list := append([]network.AffiliationResult(nil), s.results[id]...)
	return list, len(list), nil
}
func (s *affiliationStubSource) CreateAffiliationSpell(ctx context.Context, spell string, maxUsages *int, skipTests bool) (network.AffiliationSpell, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.created = true
	s.createdWord = spell
	s.createdMax = maxUsages
	s.createdSkip = skipTests
	sp := network.AffiliationSpell{ID: "new-spell", Spell: spell, Type: 1, CreatedAt: testNow, UpdatedAt: testNow}
	s.spells = append(s.spells, sp)
	return sp, nil
}
func (s *affiliationStubSource) DeleteAffiliationSpell(ctx context.Context, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.deletedIDs = append(s.deletedIDs, id)
	return nil
}
func (s *affiliationStubSource) PurchaseAffiliationSpell(ctx context.Context) (network.AffiliationPurchase, error) {
	return s.purchase, nil
}
func (s *affiliationStubSource) GetWalletOrder(ctx context.Context, id string) (network.WalletOrder, error) {
	return s.order, nil
}
func (s *affiliationStubSource) GetWalletPinStatus(ctx context.Context) (network.WalletPinStatus, error) {
	return s.pinStatus, nil
}
func (s *affiliationStubSource) PayOrder(ctx context.Context, orderID, pin, payerWalletID string) (network.WalletOrder, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.paidOrderID = orderID
	s.paidPin = pin
	paid := s.order
	paid.Status = 1
	return paid, nil
}

func TestAffiliationsPageListDetailAndCreate(t *testing.T) {
	affected := testNow.Add(-2 * time.Hour)
	max := 5
	created := testNow.Add(-24 * time.Hour)
	src := &affiliationStubSource{
		fakeSource: &fakeSource{},
		spells: []network.AffiliationSpell{
			{ID: "s1", Spell: "SAVE10", Type: 1, Meta: map[string]any{"max_usages": float64(5)}, CreatedAt: created, UpdatedAt: created},
			{ID: "s2", Spell: "WELCOME", Type: 0, AffectedAt: &affected, CreatedAt: created, UpdatedAt: created},
		},
		results: map[string][]network.AffiliationResult{
			"s1": {{ID: "r1", ResourceIdentifier: "alice@example.com", SpellID: "s1", CreatedAt: created, UpdatedAt: created}},
		},
	}
	_ = max
	app, tt := newTestApp(src, 1280, 900)
	tt.Frame()
	app.session.me.Set(&network.CurrentAccount{ID: "u1", Name: "me", IsSuperuser: true})
	tt.Frame()
	app.openAffiliations()
	pumpUntil(t, tt, "affiliations loaded", func() bool {
		return tt.HasText("SAVE10") && tt.HasText("WELCOME") &&
			tt.HasText(locales.AffiliationSortByDate()) && tt.HasText(locales.AffiliationSortByUsage())
	})
	for _, want := range []string{
		locales.AffiliationStatusActive(), locales.AffiliationStatusUsed(),
		locales.AffiliationKindTracking(), locales.AffiliationTypeInvite(),
		locales.AffiliationCreate(),
	} {
		if !tt.HasText(want) {
			t.Fatalf("affiliations list missing %q; texts=%q", want, tt.Texts())
		}
	}

	// Open the tracking spell's detail: shows usage and results.
	if err := tt.Click("SAVE10"); err != nil {
		t.Fatalf("open spell detail: %v", err)
	}
	pumpUntil(t, tt, "affiliation detail", func() bool {
		return strings.HasPrefix(app.nav.router.Path(), pathAffiliations+"/") &&
			tt.HasText(locales.AffiliationDetail()) && tt.HasText("alice@example.com") &&
			tt.HasText(locales.AffiliationUsageLimit("5"))
	})
	// Copy the spell word from the hero.
	if err := tt.Click(locales.AffiliationCopyWord()); err != nil {
		t.Fatalf("copy spell: %v", err)
	}
	if got := tt.Clipboard(); got != "SAVE10" {
		t.Fatalf("clipboard = %q, want SAVE10", got)
	}
	app.popRoute()
	pumpUntil(t, tt, "back to affiliations", func() bool { return app.nav.router.Path() == pathAffiliations })

	// Create a tracking spell through the dialog.
	if err := tt.Click(locales.AffiliationCreate()); err != nil {
		t.Fatalf("open create dialog: %v", err)
	}
	pumpUntil(t, tt, "create dialog", func() bool {
		return tt.HasText(locales.AffiliationCustomWord()) && tt.HasText(locales.AffiliationSkipTests())
	})
	if err := tt.Focus(locales.AffiliationCustomWord()); err != nil {
		t.Fatalf("focus word: %v", err)
	}
	tt.Type("INVITE2027")
	if err := tt.Focus(locales.AffiliationMaxUsages()); err != nil {
		t.Fatalf("focus max usages: %v", err)
	}
	tt.Type("3")
	if err := tt.Click(locales.Create()); err != nil {
		t.Fatalf("submit create: %v", err)
	}
	pumpUntil(t, tt, "spell created", func() bool {
		src.mu.Lock()
		defer src.mu.Unlock()
		return src.created && src.createdWord == "INVITE2027" && src.createdMax != nil &&
			*src.createdMax == 3 && src.createdSkip && tt.HasText("INVITE2027")
	})
}

func TestAffiliationsPurchaseAndPayment(t *testing.T) {
	src := &affiliationStubSource{
		fakeSource: &fakeSource{},
		purchase:   network.AffiliationPurchase{PurchaseID: "p1", OrderID: "o1", Amount: 100},
		order: network.WalletOrder{
			ID: "o1", Amount: 100, Currency: "points", Remarks: "Registration invite",
		},
		pinStatus: network.WalletPinStatus{HasPin: true, ValidationRequired: true},
	}
	app, tt := newTestApp(src, 1280, 900)
	tt.Frame()
	app.session.me.Set(&network.CurrentAccount{ID: "u1", Name: "me"})
	tt.Frame()
	app.openAffiliations()
	pumpUntil(t, tt, "affiliations empty", func() bool {
		return tt.HasText(locales.AffiliationEmpty()) && tt.HasText(locales.AffiliationPurchase())
	})
	if err := tt.Click(locales.AffiliationPurchase()); err != nil {
		t.Fatalf("open purchase dialog: %v", err)
	}
	pumpUntil(t, tt, "purchase dialog", func() bool {
		return tt.HasText(locales.AffiliationPurchaseRequirementsTitle()) &&
			tt.HasText(locales.AffiliationPurchaseCostValue())
	})
	if err := tt.Click(locales.AffiliationPurchase()); err != nil {
		t.Fatalf("click dialog purchase: %v", err)
	}
	pumpUntil(t, tt, "purchase confirm", func() bool { return tt.HasText(locales.AffiliationPurchaseConfirm()) })
	if err := tt.Click(locales.AffiliationConfirmPurchase()); err != nil {
		t.Fatalf("confirm purchase: %v", err)
	}
	pumpUntil(t, tt, "payment dialog", func() bool {
		return tt.HasText(locales.PaymentTitle()) && tt.HasText(locales.PaymentPayNow())
	})
	// The payment dialog is also loading the PIN requirement first.
	pumpUntil(t, tt, "pin field", func() bool { return tt.HasText(locales.PaymentPin()) })
	if err := tt.Focus(locales.PaymentPin()); err != nil {
		t.Fatalf("focus pin: %v", err)
	}
	tt.Type("123456")
	if err := tt.Click(locales.PaymentPayNow()); err != nil {
		t.Fatalf("pay: %v", err)
	}
	pumpUntil(t, tt, "paid", func() bool {
		src.mu.Lock()
		defer src.mu.Unlock()
		return src.paidOrderID == "o1" && src.paidPin == "123456" &&
			!tt.HasText(locales.PaymentPayNow())
	})
}

var _ = strings.TrimSpace
