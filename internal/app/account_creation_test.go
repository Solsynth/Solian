package app

import (
	"context"
	"sync"
	"testing"
	"time"

	"solian/internal/network"
	"solian/locales"

	"src.solsynth.dev/islandui/iuf/ui"
)

type fakeAccountFlowSource struct {
	*fakeAuthSource

	mu            sync.Mutex
	account       *network.CurrentAccount
	validateCalls []network.ValidateAccountRequest
	createCalls   []network.CreateAccountRequest
	revoked       int
	savedStatus   *network.SetAccountStatusRequest
	deletedStatus int
}

func (f *fakeAccountFlowSource) GetCurrentAccount(ctx context.Context) (network.CurrentAccount, error) {
	if f.account != nil {
		return *f.account, nil
	}
	return f.fakeAuthSource.GetCurrentAccount(ctx)
}

func (f *fakeAccountFlowSource) ValidateAccount(ctx context.Context, req network.ValidateAccountRequest) error {
	f.mu.Lock()
	f.validateCalls = append(f.validateCalls, req)
	f.mu.Unlock()
	return nil
}

func (f *fakeAccountFlowSource) CreateAccount(ctx context.Context, req network.CreateAccountRequest) error {
	f.mu.Lock()
	f.createCalls = append(f.createCalls, req)
	f.mu.Unlock()
	return nil
}

func (f *fakeAccountFlowSource) RevokeCurrentSession(ctx context.Context) error {
	f.mu.Lock()
	f.revoked++
	f.mu.Unlock()
	return nil
}

func (f *fakeAccountFlowSource) SetAccountStatus(ctx context.Context, req network.SetAccountStatusRequest, isUpdate bool) (network.AccountStatus, error) {
	f.mu.Lock()
	cp := req
	f.savedStatus = &cp
	f.mu.Unlock()
	return network.AccountStatus{
		IsCustomized: true,
		Type:         req.Type,
		Label:        req.Label,
		Symbol:       req.Symbol,
	}, nil
}

func (f *fakeAccountFlowSource) DeleteAccountStatus(ctx context.Context) error {
	f.mu.Lock()
	f.deletedStatus++
	f.mu.Unlock()
	return nil
}

func TestCreateAccountFlow(t *testing.T) {
	src := &fakeAccountFlowSource{
		fakeAuthSource: &fakeAuthSource{
			extendedSource: &extendedSource{fakeSource: &fakeSource{}},
		},
	}
	app := NewApp(src, "https://api.solian.app")
	tt := ui.NewTesterWith(app.View, 1280, 860, ui.TesterOptions{
		Now: time.Date(2026, 4, 20, 12, 0, 0, 0, time.UTC),
	})

	// Open Account tab -> _UnauthorizedAccountScreen.
	if err := tt.Click(locales.NavAccount()); err != nil {
		t.Fatalf("open account tab: %v", err)
	}
	pumpUntil(t, tt, "unauthorized account screen", func() bool {
		return tt.HasText(locales.CreateAccount()) &&
			tt.HasText(locales.CreateAccountDescription()) &&
			tt.HasText(locales.LoginTitle()) &&
			tt.HasText(locales.LoginDescription())
	})

	// Click Create Account card -> Stage 0 (Email & OIDC).
	if err := tt.Click(locales.CreateAccount()); err != nil {
		t.Fatalf("open create account: %v", err)
	}
	pumpUntil(t, tt, "create account stage 0", func() bool {
		return tt.HasText(locales.CreateAccountContinueWith("GitHub")) &&
			tt.HasText(locales.CreateAccountContinueWith("Google")) &&
			tt.HasText(locales.CreateAccountContinueWith("Apple")) &&
			tt.HasText(locales.CreateAccountOrWithEmail()) &&
			tt.HasText(locales.CreateAccountHaveInviteCode())
	})

	// Invalid email with '+' displays problem message.
	if err := tt.Focus(locales.CreateAccountEmail()); err != nil {
		t.Fatalf("focus email: %v", err)
	}
	tt.Type("alice+tag@example.com")
	pumpUntil(t, tt, "plus email warning", func() bool {
		return tt.HasText(locales.CreateAccountEmailPlusProblem())
	})

	// Replace with valid email and advance to Stage 1 (Password).
	tt.Click(locales.CreateAccountEmail())
	for range 25 {
		tt.Key(0, ui.KeyBackspace)
	}
	tt.Type("alice@example.com")
	pumpUntil(t, tt, "valid email clears warning", func() bool {
		return !tt.HasText(locales.CreateAccountEmailPlusProblem())
	})
	if err := tt.Click(locales.LoginNext()); err != nil {
		t.Fatalf("next from email: %v", err)
	}
	pumpUntil(t, tt, "create account stage 1 (password)", func() bool {
		return tt.HasText(locales.LoginPassword()) &&
			tt.HasText(locales.LoginFactorPasswordDesc())
	})
	if !tt.Animating() {
		t.Fatalf("expected stage 0 -> 1 transition to animate")
	}
	tt.Advance(400 * time.Millisecond)

	// Short password shows error; strong password shows strength meter.
	pwField, ok := tt.AccessByRole(ui.RoleTextField, locales.LoginPassword())
	if !ok {
		t.Fatalf("password text field not found")
	}
	tt.ClickAt(ui.Point{
		X: pwField.Bounds.X + pwField.Bounds.W/2,
		Y: pwField.Bounds.Y + pwField.Bounds.H/2,
	})
	tt.Type("ab")
	pumpUntil(t, tt, "short password warning", func() bool {
		return tt.HasText(locales.CreateAccountPasswordTooShort())
	})
	tt.Type("cdef123456!A")
	pumpUntil(t, tt, "strong password label", func() bool {
		return tt.HasText(locales.CreateAccountPasswordStrong())
	})
	if err := tt.Click(locales.LoginNext()); err != nil {
		t.Fatalf("next from password: %v", err)
	}
	pumpUntil(t, tt, "create account stage 2 (profile)", func() bool {
		return tt.HasText(locales.CreateAccountProfile()) &&
			tt.HasText(locales.CreateAccountUsernamePreview("alice"))
	})
	tt.Advance(400 * time.Millisecond)

	// Enter nickname and advance to Stage 3 (Terms).
	if err := tt.Focus(locales.CreateAccountNicknameLabel()); err != nil {
		t.Fatalf("focus nickname: %v", err)
	}
	tt.Type("Alice")
	if err := tt.Click(locales.LoginNext()); err != nil {
		t.Fatalf("next from profile: %v", err)
	}
	pumpUntil(t, tt, "create account stage 3 (terms)", func() bool {
		return tt.HasText(locales.CreateAccountToS()) &&
			tt.HasText(locales.CreateAccountAgreeTerms()) &&
			tt.HasText(locales.CreateAccountConfirmEmail())
	})
	tt.Advance(400 * time.Millisecond)

	// Agree to terms and advance to Stage 4 (Complete).
	if err := tt.Click(locales.CreateAccountAgreeTerms()); err != nil {
		t.Fatalf("check agree terms: %v", err)
	}
	if err := tt.Click(locales.LoginNext()); err != nil {
		t.Fatalf("next from terms: %v", err)
	}
	pumpUntil(t, tt, "create account stage 4 (complete)", func() bool {
		return tt.HasText(locales.CreateAccountAlmostThere())
	})
	tt.Advance(400 * time.Millisecond)

	// Submit account creation -> Post-Create Confirmation Dialog. The page
	// header shows the same words as the submit button, so pick the button
	// by its role.
	btn, ok := tt.AccessByRole(ui.RoleButton, locales.CreateAccount())
	if !ok {
		t.Fatalf("submit button missing; texts = %q", tt.Texts())
	}
	b := btn.Bounds
	tt.ClickAt(ui.Point{X: float32(b.X + b.W/2), Y: float32(b.Y + b.H/2)})
	pumpUntil(t, tt, "post create dialog", func() bool {
		return tt.HasText(locales.PostCreateAccountTitle()) &&
			tt.HasText(locales.PostCreateAccountNext1()) &&
			tt.HasText(locales.PostCreateAccountNext2())
	})

	src.mu.Lock()
	if len(src.validateCalls) != 2 {
		t.Fatalf("validateCalls = %d, want 2", len(src.validateCalls))
	}
	if len(src.createCalls) != 1 || src.createCalls[0].Name != "alice" || src.createCalls[0].Nick != "Alice" || src.createCalls[0].Email != "alice@example.com" {
		t.Fatalf("unexpected createCalls: %+v", src.createCalls)
	}
	src.mu.Unlock()

	// Click Login in post-create dialog -> transitions to Login screen.
	if err := tt.Click(locales.LoginTitle()); err != nil {
		t.Fatalf("click login in post-create modal: %v", err)
	}
	pumpUntil(t, tt, "login screen after registration", func() bool {
		return tt.HasText(locales.LoginGreeting()) && tt.HasText(locales.LoginUsername())
	})
}

func TestAccountHubSignedInSolianSections(t *testing.T) {
	acc := &network.CurrentAccount{
		ID:   "u1",
		Name: "icat",
		Nick: "iCat",
		Profile: &network.CurrentAccountProfile{
			Bio:              "Building Solar Network",
			Level:            15,
			Experience:       12500,
			LevelingProgress: 0.65,
		},
	}
	src := &fakeAccountFlowSource{
		fakeAuthSource: &fakeAuthSource{
			extendedSource: &extendedSource{fakeSource: &fakeSource{}},
		},
		account: acc,
	}
	app := NewApp(src, "https://api.solian.app")
	app.setSession("tok-signed-in", "ref-1")
	app.session.me.Set(acc)
	tt := ui.NewTesterWith(app.View, 1280, 900, ui.TesterOptions{
		Now: time.Date(2026, 4, 20, 12, 0, 0, 0, time.UTC),
	})

	if err := tt.Click(locales.NavAccount()); err != nil {
		t.Fatalf("open account tab: %v", err)
	}
	pumpUntil(t, tt, "signed-in account hub sections", func() bool {
		return tt.HasText("iCat") &&
			tt.HasText("@icat") &&
			tt.HasText(locales.AccountActivationAlert()) &&
			tt.HasText(locales.StatusCreate()) &&
			tt.HasText(locales.LevelingProgressLevel(15)) &&
			tt.HasText(locales.LevelingStage2()) &&
			tt.HasText("12.5K") &&
			tt.HasText(locales.NotificationsTitle()) &&
			tt.HasText(locales.AccountProgress()) &&
			tt.HasText(locales.AccountQrCode()) &&
			tt.HasText(locales.AccountPulsar()) &&
			tt.HasText(locales.AccountAppSettings()) &&
			tt.HasText(locales.AccountSettings()) &&
			tt.HasText(locales.AboutTitle()) &&
			tt.HasText(locales.SignOut())
	})

	// Open Status Creation dialog and save a custom status.
	if err := tt.Click(locales.StatusCreate()); err != nil {
		t.Fatalf("open status dialog: %v", err)
	}
	pumpUntil(t, tt, "status dialog", func() bool {
		return tt.HasText(locales.StatusLabelField()) && tt.HasText(locales.StatusSave())
	})
	if err := tt.Focus(locales.StatusLabelField()); err != nil {
		t.Fatalf("focus status label: %v", err)
	}
	tt.Type("Coding SolianNext")
	if err := tt.Click(locales.StatusSave()); err != nil {
		t.Fatalf("save status: %v", err)
	}
	pumpUntil(t, tt, "custom status displayed", func() bool {
		return tt.HasText("Coding SolianNext")
	})

	// Let the status-saved snackbar dismiss, scroll to bottom, and sign out.
	tt.Advance(5 * time.Second)
	tt.Scroll(ui.Point{X: 300, Y: 400}, 0, 1400)
	tt.Advance(200 * time.Millisecond)
	if err := tt.Click(locales.SignOut()); err != nil {
		t.Fatalf("click sign out: %v", err)
	}
	pumpUntil(t, tt, "unauthorized screen after sign out", func() bool {
		return tt.HasText(locales.CreateAccount()) && tt.HasText(locales.LoginTitle())
	})
	pumpUntil(t, tt, "session revoked", func() bool {
		src.mu.Lock()
		defer src.mu.Unlock()
		return src.revoked == 1
	})
}
