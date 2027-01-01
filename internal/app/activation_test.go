package app

import (
	"context"
	"errors"
	"sync"
	"testing"

	"solian/internal/network"
	"solian/locales"

	"src.solsynth.dev/islandui/iuf/ui"
)

type activationStubSource struct {
	*fakeSource
	mu           sync.Mutex
	progress     network.AccountActivationProgress
	progressErr  error
	progressCall int
	recheckCall  int
	recheckErr   error
	afterRecheck *network.AccountActivationProgress
	consumeErr   error
	afterConsume *network.AccountActivationProgress
	consumed     []string
}

var _ ActivationSource = (*activationStubSource)(nil)

func (s *activationStubSource) GetActivationProgress(ctx context.Context) (network.AccountActivationProgress, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.progressCall++
	if s.progressErr != nil {
		return network.AccountActivationProgress{}, s.progressErr
	}
	return s.progress, nil
}

func (s *activationStubSource) RecheckActivation(ctx context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.recheckCall++
	if s.recheckErr != nil {
		return s.recheckErr
	}
	if s.afterRecheck != nil {
		s.progress = *s.afterRecheck
	}
	return nil
}

func (s *activationStubSource) ConsumeRegistrationInvite(ctx context.Context, spell string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.consumed = append(s.consumed, spell)
	if s.consumeErr != nil {
		return s.consumeErr
	}
	if s.afterConsume != nil {
		s.progress = *s.afterConsume
	}
	return nil
}

func activationTestApp(t *testing.T, src Source) (*App, *ui.Tester) {
	t.Helper()
	app := NewApp(src, network.DefaultServer)
	app.applyToken("tok", "", false)
	app.openActivation()
	tt := ui.NewTesterWith(func() {
		app.activationPage(func() bool { return true })
	}, 1280, 900, ui.TesterOptions{Now: testNow})
	t.Cleanup(tt.Close)
	return app, tt
}

func TestActivationPageActivated(t *testing.T) {
	src := &activationStubSource{
		fakeSource: &fakeSource{},
		progress: network.AccountActivationProgress{
			IsActivated:               true,
			TestsEnabled:              true,
			HasVerifiedContact:        true,
			RequiredRequirementCount:  2,
			CompletedRequirementCount: 2,
			Tests: []network.ActivationTestRequirement{
				{Key: "entry", Title: "Entry quiz", Available: true, Passed: true, UsedAttemptCount: 1},
			},
		},
	}
	app, tt := activationTestApp(t, src)
	pumpUntil(t, tt, "activation active", func() bool {
		return app.nav.router.Path() == pathActivation &&
			tt.HasText(locales.ActivationActiveMessage())
	})
	for _, want := range []string{
		locales.ActivationTitle(),
		locales.ActivationActiveMessage(),
		locales.ActivationVerifyContact(),
		locales.ActivationComplete(),
		"Entry quiz",
		locales.ActivationPassed(),
		locales.ActivationRequirementCount("2", "2"),
	} {
		if !tt.HasText(want) {
			t.Fatalf("activated page missing %q; texts = %q", want, tt.Texts())
		}
	}
	for _, unwanted := range []string{
		locales.ActivationDescription(),
		locales.ActivationAffiliationTitle(),
		locales.ActivationTakeTest(),
	} {
		if tt.HasText(unwanted) {
			t.Fatalf("activated page showed %q", unwanted)
		}
	}
}

func TestActivationPageRequirementsAndTakeTest(t *testing.T) {
	maxAttempts := 2
	src := &activationStubSource{
		fakeSource: &fakeSource{},
		progress: network.AccountActivationProgress{
			TestsEnabled:              true,
			RequireVerifiedContact:    true,
			RequiredRequirementCount:  3,
			CompletedRequirementCount: 1,
			Tests: []network.ActivationTestRequirement{
				{Key: "entry-test", Title: "Entry quiz", Available: true, UsedAttemptCount: 0},
				{Key: "retry", Title: "Retry quiz", Available: true, MaxAttempts: &maxAttempts, UsedAttemptCount: 1},
				{Key: "maxed", Title: "Maxed quiz", Available: true, MaxAttempts: &maxAttempts, UsedAttemptCount: 2},
				{Key: "closed", Title: "Closed quiz", Available: false},
				{Key: "passed", Title: "Passed quiz", Available: true, Passed: true},
			},
		},
	}
	_, tt := activationTestApp(t, src)
	pumpUntil(t, tt, "activation requirements", func() bool {
		return tt.HasText(locales.ActivationDescription()) &&
			tt.HasText(locales.ActivationRequirementCount("1", "3"))
	})
	for _, want := range []string{
		locales.ActivationVerifyContact(),
		locales.ActivationVerifyContactHint(),
		"Entry quiz",
		"Retry quiz",
		"Maxed quiz",
		"Closed quiz",
		"Passed quiz",
		locales.ActivationRequired(),
		locales.ActivationRemainingAttempts("1", "2"),
		locales.ActivationMaxAttemptsReached(),
		locales.ActivationNotAvailable(),
		locales.ActivationPassed(),
		locales.ActivationTakeTest(),
		locales.ActivationAffiliationTitle(),
		locales.ActivationAffiliationHint(),
		locales.ActivationAffiliationPlaceholder(),
		locales.ActivationUseCode(),
	} {
		if !tt.HasText(want) {
			t.Fatalf("unactivated page missing %q; texts = %q", want, tt.Texts())
		}
	}
	if tt.HasText(locales.ActivationTestsBypassed()) {
		t.Fatalf("bypass message showed on a normal unactivated account")
	}

	if err := tt.Click(locales.ActivationTakeTest()); err != nil {
		t.Fatalf("take test: %v", err)
	}
	urls := tt.OpenedURLs()
	if len(urls) != 1 || urls[0] != "https://solian.app/accounts/tests/entry-test" {
		t.Fatalf("opened URLs = %q, want the entry test", urls)
	}
}

func TestActivationPageBypassAndRecheck(t *testing.T) {
	activated := network.AccountActivationProgress{
		IsActivated:               true,
		TestsEnabled:              true,
		HasVerifiedContact:        true,
		RequiredRequirementCount:  1,
		CompletedRequirementCount: 1,
	}
	src := &activationStubSource{
		fakeSource: &fakeSource{},
		progress: network.AccountActivationProgress{
			TestsEnabled:           true,
			TestsBypassed:          true,
			RequireVerifiedContact: true,
		},
		afterRecheck: &activated,
	}
	_, tt := activationTestApp(t, src)
	pumpUntil(t, tt, "activation bypass", func() bool {
		return tt.HasText(locales.ActivationTestsBypassed())
	})
	if tt.HasText(locales.ActivationAffiliationTitle()) {
		t.Fatalf("invite section showed when tests are bypassed")
	}
	if err := tt.Click(locales.Refresh()); err != nil {
		t.Fatalf("refresh activation: %v", err)
	}
	pumpUntil(t, tt, "activation rechecked", func() bool {
		src.mu.Lock()
		defer src.mu.Unlock()
		return src.recheckCall == 1 && tt.HasText(locales.ActivationActiveMessage())
	})
	if tt.HasText(locales.ActivationTestsBypassed()) {
		t.Fatalf("bypass message stayed after recheck")
	}
	if !tt.HasText(locales.ActivationRequirementCount("1", "1")) {
		t.Fatalf("progress count did not update; texts = %q", tt.Texts())
	}
}

func TestActivationPageInviteApplyAndError(t *testing.T) {
	applied := network.AccountActivationProgress{
		TestsEnabled:              true,
		RequireVerifiedContact:    true,
		RequiredRequirementCount:  2,
		CompletedRequirementCount: 1,
	}
	src := &activationStubSource{
		fakeSource: &fakeSource{},
		progress: network.AccountActivationProgress{
			TestsEnabled:             true,
			RequireVerifiedContact:   true,
			RequiredRequirementCount: 2,
		},
		afterConsume: &applied,
	}
	_, tt := activationTestApp(t, src)
	pumpUntil(t, tt, "invite section", func() bool {
		return tt.HasText(locales.ActivationAffiliationTitle())
	})
	if err := tt.Focus(locales.ActivationAffiliationPlaceholder()); err != nil {
		t.Fatalf("focus invite code: %v", err)
	}
	tt.Type("INVITE2027")
	if err := tt.Click(locales.ActivationUseCode()); err != nil {
		t.Fatalf("apply invite code: %v", err)
	}
	pumpUntil(t, tt, "invite applied", func() bool {
		src.mu.Lock()
		defer src.mu.Unlock()
		return len(src.consumed) == 1 && src.consumed[0] == "INVITE2027" &&
			tt.HasText(locales.ActivationInviteApplied()) &&
			tt.HasText(locales.ActivationRequirementCount("1", "2"))
	})

	// A rejected code keeps the field usable and shows the server error.
	src.mu.Lock()
	src.consumeErr = &network.APIError{
		Status:  400,
		Code:    "PASSPORT_AFFILIATION_INVITE_INVALID",
		Message: "邀请码无效或已用完",
	}
	src.mu.Unlock()
	if err := tt.Focus(locales.ActivationAffiliationPlaceholder()); err != nil {
		t.Fatalf("focus invite code again: %v", err)
	}
	tt.Type("BADCODE")
	if err := tt.Click(locales.ActivationUseCode()); err != nil {
		t.Fatalf("apply bad invite code: %v", err)
	}
	pumpUntil(t, tt, "invite error", func() bool {
		src.mu.Lock()
		defer src.mu.Unlock()
		return len(src.consumed) == 2 && src.consumed[1] == "BADCODE" &&
			tt.HasText("邀请码无效或已用完")
	})
	if tt.HasText(locales.ActivationInviteApplied()) {
		t.Fatalf("success message stayed after invite error")
	}
}

func TestActivationPageLoadErrorRetryAndSignIn(t *testing.T) {
	// Signed out: no activation source, prompt to sign in.
	signedOutApp, signedOutTT := activationTestApp(t, &fakeSource{})
	if signedOutApp.nav.router.Path() != pathActivation {
		t.Fatalf("router path = %q, want %q", signedOutApp.nav.router.Path(), pathActivation)
	}
	signedOutTT.Frame()
	for _, want := range []string{locales.SignIn(), locales.ActivationSignInBody(), locales.SettingsTitle()} {
		if !signedOutTT.HasText(want) {
			t.Fatalf("signed-out activation page missing %q; texts = %q", want, signedOutTT.Texts())
		}
	}

	// Load failure and retry.
	src := &activationStubSource{
		fakeSource:  &fakeSource{},
		progressErr: errors.New("network down"),
		progress: network.AccountActivationProgress{
			TestsEnabled:             true,
			RequiredRequirementCount: 1,
		},
	}
	_, tt := activationTestApp(t, src)
	pumpUntil(t, tt, "load error", func() bool {
		return tt.HasText(locales.ActivationLoadError()) && tt.HasText("network down")
	})
	src.mu.Lock()
	src.progressErr = nil
	src.mu.Unlock()
	if err := tt.Click(locales.Retry()); err != nil {
		t.Fatalf("retry activation: %v", err)
	}
	pumpUntil(t, tt, "retry loaded", func() bool {
		src.mu.Lock()
		defer src.mu.Unlock()
		return src.progressCall >= 2 && tt.HasText(locales.ActivationDescription())
	})
}
