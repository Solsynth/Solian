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

type sudoAccountsStub struct {
	*fakeSource
	mu           sync.Mutex
	deleteCalls  int
	sudoStarted  int
	verifiedWith string
}

func (s *sudoAccountsStub) RequestDeleteCurrentAccount(ctx context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.deleteCalls++
	if s.deleteCalls == 1 {
		return &network.APIError{Status: 403, Code: "AUTH_SUDO_REQUIRED", Message: "sudo required"}
	}
	return nil
}
func (s *sudoAccountsStub) CreateSudoChallenge(ctx context.Context) (network.AuthChallenge, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sudoStarted++
	return network.AuthChallenge{ID: "sc1", StepTotal: 1, StepRemain: 1}, nil
}
func (s *sudoAccountsStub) ListAuthFactors(ctx context.Context, challengeID string) ([]network.AuthFactor, error) {
	return []network.AuthFactor{{ID: "f1", Type: network.FactorPassword, Label: "Password"}}, nil
}
func (s *sudoAccountsStub) RequestAuthFactorCode(ctx context.Context, challengeID, factorID string) error {
	return nil
}
func (s *sudoAccountsStub) VerifyAuthFactor(ctx context.Context, challengeID, factorID, secret string) (network.AuthChallenge, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.verifiedWith = secret
	if secret != "hunter2" {
		return network.AuthChallenge{}, errors.New("wrong password")
	}
	return network.AuthChallenge{ID: challengeID, StepTotal: 1, StepRemain: 0}, nil
}

func TestAccountDeletionElevatesWithSudoAndRetries(t *testing.T) {
	src := &sudoAccountsStub{fakeSource: &fakeSource{}}
	app, tt := newTestApp(src, 1280, 900)
	tt.Frame()
	app.session.me.Set(&network.CurrentAccount{ID: "u1", Name: "me", Nick: "Me"})
	tt.Frame()
	app.openAccountSettings()
	pumpUntil(t, tt, "settings danger", func() bool { return tt.HasText(locales.AccountDeletion()) })
	tt.Scroll(ui.Point{X: 900, Y: 500}, 0, 800)
	tt.Frame()
	if err := tt.Click(locales.AccountDeletion()); err != nil {
		t.Fatalf("open delete confirm: %v", err)
	}
	pumpUntil(t, tt, "delete confirm", func() bool { return tt.HasText(locales.AccountDeletionHint()) })
	if err := tt.Click(locales.AccountDeletion()); err != nil {
		t.Fatalf("confirm delete: %v", err)
	}
	pumpUntil(t, tt, "sudo prompt", func() bool {
		return tt.HasText(locales.SudoPromptTitle()) && tt.HasText(locales.LoginFactorPassword())
	})
	if err := tt.Focus(locales.LoginFactorPassword()); err != nil {
		t.Fatalf("focus password: %v", err)
	}
	tt.Type("hunter2")
	if err := tt.Click(locales.Verify()); err != nil {
		t.Fatalf("verify sudo: %v", err)
	}
	pumpUntil(t, tt, "deleted after sudo", func() bool {
		src.mu.Lock()
		defer src.mu.Unlock()
		return src.deleteCalls == 2 && src.sudoStarted == 1 && src.verifiedWith == "hunter2" &&
			tt.HasText(locales.AccountDeletionSent())
	})
}
