package app

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"solian/internal/network"
	"solian/locales"

	"src.solsynth.dev/islandui/iuf/ui"
)

// securityStubSource stands in for network.Client on every account-security
// page, recording the mutations each page sends.
type securityStubSource struct {
	*fakeSource
	mu sync.Mutex

	factors           []network.AuthFactorRecord
	enabledFactors    []string
	disabledFactors   []string
	deletedFactors    []string
	passwordChanges   []string
	preferencesMode   string
	preferencesWrites []string

	sessions        []network.AuthSession
	children        map[string][]network.AuthSession
	sessionRevs     []string
	sessionFilters  []int
	devices         []network.AuthDevice
	deviceRenames   []string
	deviceRevs      []string
	contacts        []network.ContactMethod
	contactCreates  []string
	contactVerifies []string
	contactPrimary  []string
	contactPublic   []string
	contactDeletes  []string

	connections      []network.AccountConnection
	connectionVis    []string
	connectionRemove []string
	apps             []network.AuthorizedApp
	appRevokes       []string
	keys             []network.APIKey
	keyCreates       []string
	keyCreateToken   string
	keyRotates       []string
	keyRotateToken   string
	keyRevokes       []string
}

func (s *securityStubSource) calls(pick func(*securityStubSource) []string) []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), pick(s)...)
}

func stubSaw(src *securityStubSource, pick func(*securityStubSource) []string, want string) bool {
	for _, v := range src.calls(pick) {
		if strings.Contains(v, want) {
			return true
		}
	}
	return false
}

func (s *securityStubSource) ListAccountFactors(context.Context) ([]network.AuthFactorRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]network.AuthFactorRecord(nil), s.factors...), nil
}

func (s *securityStubSource) CreateAccountFactor(_ context.Context, factorType int, secret *string) (network.AuthFactorRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rec := network.AuthFactorRecord{ID: "f-new", Type: factorType, EnabledAt: new(testNow)}
	if factorType == network.AuthFactorTypeRecovery {
		rec.CreatedResponse = map[string]any{"recovery_code": "rc-123"}
	}
	if factorType == network.AuthFactorTypeTOTP {
		rec.EnabledAt = nil
		rec.CreatedResponse = map[string]any{"uri": "otpauth://totp/SolarNetwork:me?secret=ABC"}
	}
	s.factors = append(s.factors, rec)
	return rec, nil
}

func (s *securityStubSource) EnableAccountFactor(_ context.Context, id, code string) (network.AuthFactorRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.enabledFactors = append(s.enabledFactors, id+":"+code)
	var out network.AuthFactorRecord
	for i := range s.factors {
		if s.factors[i].ID == id {
			s.factors[i].EnabledAt = new(testNow)
			out = s.factors[i]
		}
	}
	return out, nil
}

func (s *securityStubSource) DisableAccountFactor(_ context.Context, id string) (network.AuthFactorRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.disabledFactors = append(s.disabledFactors, id)
	var out network.AuthFactorRecord
	for i := range s.factors {
		if s.factors[i].ID == id {
			s.factors[i].EnabledAt = nil
			out = s.factors[i]
		}
	}
	return out, nil
}

func (s *securityStubSource) DeleteAccountFactor(_ context.Context, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.deletedFactors = append(s.deletedFactors, id)
	return nil
}

func (s *securityStubSource) ChangeAccountPassword(_ context.Context, current, next string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.passwordChanges = append(s.passwordChanges, current+"->"+next)
	return nil
}

func (s *securityStubSource) GetSecurityPreferences(context.Context) (network.SecurityPreferences, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	mode := s.preferencesMode
	if mode == "" {
		mode = network.SecurityModeDefault
	}
	return network.SecurityPreferences{Mode: mode}, nil
}

func (s *securityStubSource) UpdateSecurityPreferences(_ context.Context, mode string) (network.SecurityPreferences, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.preferencesMode = mode
	s.preferencesWrites = append(s.preferencesWrites, mode)
	return network.SecurityPreferences{Mode: mode}, nil
}

func (s *securityStubSource) ListAuthSessions(_ context.Context, _, _ int, sessionType *int) ([]network.AuthSession, int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	filter := -1
	if sessionType != nil {
		filter = *sessionType
	}
	s.sessionFilters = append(s.sessionFilters, filter)
	out := make([]network.AuthSession, 0, len(s.sessions))
	for _, sess := range s.sessions {
		if sessionType != nil && sess.Type != *sessionType {
			continue
		}
		out = append(out, sess)
	}
	return out, len(out), nil
}

func (s *securityStubSource) ListAuthSessionChildren(_ context.Context, parentID string, _, _ int) ([]network.AuthSession, int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	list := append([]network.AuthSession(nil), s.children[parentID]...)
	return list, len(list), nil
}

func (s *securityStubSource) RevokeAuthSession(_ context.Context, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sessionRevs = append(s.sessionRevs, id)
	return nil
}

func (s *securityStubSource) ListAuthDevices(context.Context, int, int) ([]network.AuthDevice, int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]network.AuthDevice(nil), s.devices...), len(s.devices), nil
}

func (s *securityStubSource) RevokeAuthDevice(_ context.Context, deviceID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.deviceRevs = append(s.deviceRevs, deviceID)
	return nil
}

func (s *securityStubSource) UpdateAuthDeviceLabel(_ context.Context, deviceID, label string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.deviceRenames = append(s.deviceRenames, deviceID+":"+label)
	for i := range s.devices {
		if s.devices[i].DeviceID == deviceID {
			s.devices[i].DeviceLabel = new(label)
		}
	}
	return nil
}

func (s *securityStubSource) ListContactMethods(context.Context) ([]network.ContactMethod, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]network.ContactMethod(nil), s.contacts...), nil
}

func (s *securityStubSource) CreateContactMethod(_ context.Context, contactType int, content string) (network.ContactMethod, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.contactCreates = append(s.contactCreates, content)
	rec := network.ContactMethod{ID: "c-new", Type: contactType, Content: content}
	s.contacts = append(s.contacts, rec)
	return rec, nil
}

func (s *securityStubSource) VerifyContactMethod(_ context.Context, id string) (network.ContactMethod, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.contactVerifies = append(s.contactVerifies, id)
	return network.ContactMethod{ID: id}, nil
}

func (s *securityStubSource) SetPrimaryContactMethod(_ context.Context, id string) (network.ContactMethod, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.contactPrimary = append(s.contactPrimary, id)
	return network.ContactMethod{ID: id, IsPrimary: true}, nil
}

func (s *securityStubSource) SetContactMethodPublic(_ context.Context, id string, isPublic bool) (network.ContactMethod, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.contactPublic = append(s.contactPublic, id+":"+boolText(isPublic))
	return network.ContactMethod{ID: id, IsPublic: isPublic}, nil
}

func (s *securityStubSource) DeleteContactMethod(_ context.Context, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.contactDeletes = append(s.contactDeletes, id)
	return nil
}

func (s *securityStubSource) ListAccountConnections(context.Context) ([]network.AccountConnection, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]network.AccountConnection(nil), s.connections...), nil
}

func (s *securityStubSource) RemoveAccountConnection(_ context.Context, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.connectionRemove = append(s.connectionRemove, id)
	return nil
}

func (s *securityStubSource) SetAccountConnectionVisibility(_ context.Context, id string, isPublic bool) (network.AccountConnection, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.connectionVis = append(s.connectionVis, id+":"+boolText(isPublic))
	for i := range s.connections {
		if s.connections[i].ID == id {
			s.connections[i].IsPublic = isPublic
			return s.connections[i], nil
		}
	}
	return network.AccountConnection{ID: id, IsPublic: isPublic}, nil
}

func (s *securityStubSource) ListAuthorizedApps(_ context.Context, _, _ int) ([]network.AuthorizedApp, int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]network.AuthorizedApp(nil), s.apps...), len(s.apps), nil
}

func (s *securityStubSource) RevokeAuthorizedApp(_ context.Context, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.appRevokes = append(s.appRevokes, id)
	return nil
}

func (s *securityStubSource) ListAPIKeys(context.Context) ([]network.APIKey, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]network.APIKey(nil), s.keys...), nil
}

func (s *securityStubSource) CreateAPIKey(_ context.Context, label string, _ *time.Time) (network.CreatedAPIKey, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.keyCreates = append(s.keyCreates, label)
	token := s.keyCreateToken
	if token == "" {
		token = "solar_new_token"
	}
	s.keys = append(s.keys, network.APIKey{ID: "k-new", Label: label, CreatedAt: new(testNow)})
	return network.CreatedAPIKey{ID: "k-new", Label: label, Token: token, CreatedAt: new(testNow)}, nil
}

func (s *securityStubSource) RevokeAPIKey(_ context.Context, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.keyRevokes = append(s.keyRevokes, id)
	return nil
}

func (s *securityStubSource) RotateAPIKey(_ context.Context, id string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.keyRotates = append(s.keyRotates, id)
	token := s.keyRotateToken
	if token == "" {
		token = "solar_rotated_token"
	}
	return token, nil
}

func boolText(v bool) string {
	if v {
		return "true"
	}
	return "false"
}

func openSecurityPage(t *testing.T, src *securityStubSource, page func(*App)) *ui.Tester {
	t.Helper()
	app := NewApp(src, network.DefaultServer)
	tt := ui.NewTesterWith(func() { page(app) }, 1040, 900, ui.TesterOptions{Now: testNow})
	t.Cleanup(tt.Close)
	return tt
}

func accessCount(tt *ui.Tester, label string) int {
	n := 0
	for _, ai := range tt.AccessAll() {
		if ai.Name == label {
			n++
		}
	}
	return n
}

func TestAuthFactorsPageEnableDisableAndDelete(t *testing.T) {
	enabledAt := testNow.Add(-24 * time.Hour)
	src := &securityStubSource{
		fakeSource: &fakeSource{},
		factors: []network.AuthFactorRecord{
			{ID: "f1", Type: network.AuthFactorTypePassword, EnabledAt: &enabledAt},
			{ID: "f2", Type: network.AuthFactorTypeEmail},
		},
	}
	tt := openSecurityPage(t, src, func(a *App) { a.authFactorsPage(func() bool { return true }) })
	pumpUntil(t, tt, "factors list", func() bool {
		return tt.HasText(locales.AuthFactorPassword()) && tt.HasText(locales.AuthFactorEmail()) &&
			tt.HasText(locales.AuthFactorEnabled()) && tt.HasText(locales.AuthFactorDisabled())
	})

	// Disable the enabled password factor.
	if err := tt.Click(securityActionLabel(locales.AuthFactorDisable(), locales.AuthFactorPassword())); err != nil {
		t.Fatalf("click disable: %v", err)
	}
	pumpUntil(t, tt, "disable request", func() bool {
		return stubSaw(src, func(s *securityStubSource) []string { return s.disabledFactors }, "f1")
	})

	// Enable the email factor: it asks for the verification code first.
	if err := tt.Click(securityActionLabel(locales.AuthFactorEnable(), locales.AuthFactorEmail())); err != nil {
		t.Fatalf("click enable: %v", err)
	}
	pumpUntil(t, tt, "enable code dialog", func() bool {
		return tt.HasText(locales.AuthFactorEnableHint())
	})
	if err := tt.Focus(locales.AuthCodeLabel()); err != nil {
		t.Fatalf("focus enable code: %v", err)
	}
	tt.Type("654321")
	if err := tt.Click(locales.Confirm()); err != nil {
		t.Fatalf("submit enable code: %v", err)
	}
	pumpUntil(t, tt, "enable request", func() bool {
		return stubSaw(src, func(s *securityStubSource) []string { return s.enabledFactors }, "f2:654321")
	})

	// Delete the now-enabled email factor through its confirmation.
	pumpUntil(t, tt, "enable refreshes list", func() bool {
		return accessCount(tt, securityActionLabel(locales.AuthFactorDelete(), locales.AuthFactorEmail())) == 1
	})
	if err := tt.Click(securityActionLabel(locales.AuthFactorDelete(), locales.AuthFactorEmail())); err != nil {
		t.Fatalf("click delete factor: %v", err)
	}
	pumpUntil(t, tt, "delete confirmation", func() bool {
		return tt.HasText(locales.AuthFactorDeleteHint())
	})
	if err := tt.Click(locales.Delete()); err != nil {
		t.Fatalf("confirm delete factor: %v", err)
	}
	pumpUntil(t, tt, "delete request", func() bool {
		return stubSaw(src, func(s *securityStubSource) []string { return s.deletedFactors }, "f2")
	})
}

func TestAuthSessionsPageListChildrenAndRevoke(t *testing.T) {
	src := &securityStubSource{
		fakeSource: &fakeSource{},
		sessions: []network.AuthSession{
			{ID: "s1", Label: new("Work laptop"), Type: network.SessionTypeLogin, IsCurrent: true, ChildrenCount: new(1)},
			{ID: "s2", Label: new("Phone"), Type: network.SessionTypeOAuth},
		},
		children: map[string][]network.AuthSession{
			"s1": {{ID: "c1", Label: new("Child app"), Type: network.SessionTypeOAuth}},
		},
	}
	tt := openSecurityPage(t, src, func(a *App) { a.authSessionsPage(func() bool { return true }) })
	pumpUntil(t, tt, "sessions list", func() bool {
		return tt.HasText("Work laptop") && tt.HasText("Phone") && tt.HasText(locales.AuthCurrentSession())
	})

	// Expand the child sessions.
	if err := tt.Click(securityActionLabel(locales.AuthSessionChildren(), "Work laptop")); err != nil {
		t.Fatalf("click children toggle: %v", err)
	}
	pumpUntil(t, tt, "child session", func() bool { return tt.HasText("Child app") })

	// Revoke the other session.
	if err := tt.Click(securityActionLabel(locales.AuthSessionLogout(), "Phone")); err != nil {
		t.Fatalf("click revoke session: %v", err)
	}
	pumpUntil(t, tt, "revoke confirmation", func() bool {
		return tt.HasText(locales.AuthSessionLogoutHint())
	})
	if err := tt.Click(locales.AuthSessionLogout()); err != nil {
		t.Fatalf("confirm revoke session: %v", err)
	}
	pumpUntil(t, tt, "revoke request", func() bool {
		return stubSaw(src, func(s *securityStubSource) []string { return s.sessionRevs }, "s2")
	})
}

func TestAuthDevicesPageRenameAndRevoke(t *testing.T) {
	src := &securityStubSource{
		fakeSource: &fakeSource{},
		devices: []network.AuthDevice{{
			ID: "d-row", DeviceID: "dev-1", DeviceName: "MacBook", Platform: 4, IsOnline: true,
			Sessions: []network.AuthSession{{ID: "s1", Type: network.SessionTypeLogin, IsCurrent: true}},
		}},
	}
	tt := openSecurityPage(t, src, func(a *App) { a.authDevicesPage(func() bool { return true }) })
	pumpUntil(t, tt, "device list", func() bool {
		return tt.HasText("MacBook") && tt.HasText(locales.AuthDeviceCurrent())
	})

	// Rename the device.
	if err := tt.Click(securityActionLabel(locales.AuthDeviceEditLabel(), "MacBook")); err != nil {
		t.Fatalf("click rename: %v", err)
	}
	pumpUntil(t, tt, "rename dialog", func() bool {
		return tt.HasText(securityActionLabel(locales.AuthDeviceLabelTitle(), "MacBook"))
	})
	if err := tt.Focus(locales.Name()); err != nil {
		t.Fatalf("focus label field: %v", err)
	}
	tt.Type("Studio Mac")
	if err := tt.Click(locales.Save()); err != nil {
		t.Fatalf("save label: %v", err)
	}
	pumpUntil(t, tt, "rename request", func() bool {
		return stubSaw(src, func(s *securityStubSource) []string { return s.deviceRenames }, "dev-1:Studio Mac")
	})

	// Revoke the renamed device.
	pumpUntil(t, tt, "device reloaded with new name", func() bool { return tt.HasText("Studio Mac") })
	if err := tt.Click(securityActionLabel(locales.AuthDeviceLogout(), "Studio Mac")); err != nil {
		t.Fatalf("click device logout: %v", err)
	}
	pumpUntil(t, tt, "device logout confirmation", func() bool {
		return tt.HasText(locales.AuthDeviceLogoutHint())
	})
	if err := tt.Click(locales.AuthDeviceLogout()); err != nil {
		t.Fatalf("confirm device logout: %v", err)
	}
	pumpUntil(t, tt, "device revoke request", func() bool {
		return stubSaw(src, func(s *securityStubSource) []string { return s.deviceRevs }, "dev-1")
	})
}

func TestContactsPageListCreateAndDelete(t *testing.T) {
	verifiedAt := testNow.Add(-48 * time.Hour)
	src := &securityStubSource{
		fakeSource: &fakeSource{},
		contacts: []network.ContactMethod{{
			ID: "c1", Type: network.ContactTypeEmail, Content: "me@example.com",
			VerifiedAt: &verifiedAt, IsPrimary: true, IsPublic: true,
		}},
	}
	tt := openSecurityPage(t, src, func(a *App) { a.contactsPage(func() bool { return true }) })
	pumpUntil(t, tt, "contacts list", func() bool {
		return tt.HasText("me@example.com") && tt.HasText(locales.ContactMethodVerified()) &&
			tt.HasText(locales.ContactMethodPrimary()) && tt.HasText(locales.ContactMethodPublic())
	})

	// Delete the contact through its confirmation.
	if err := tt.Click(securityActionLabel(locales.ContactMethodDelete(), "me@example.com")); err != nil {
		t.Fatalf("click delete contact: %v", err)
	}
	pumpUntil(t, tt, "contact delete confirmation", func() bool {
		return tt.HasText(locales.ContactMethodDeleteHint())
	})
	if err := tt.Click(locales.ContactMethodDelete()); err != nil {
		t.Fatalf("confirm delete contact: %v", err)
	}
	pumpUntil(t, tt, "contact delete request", func() bool {
		return stubSaw(src, func(s *securityStubSource) []string { return s.contactDeletes }, "c1")
	})

	// Add a phone contact.
	if err := tt.Click(locales.Create()); err != nil {
		t.Fatalf("open new contact: %v", err)
	}
	pumpUntil(t, tt, "new contact dialog", func() bool {
		return tt.HasText(locales.ContactMethodNew()) && tt.HasText(locales.ContactMethodTypeEmail())
	})
	if err := tt.Click(securityActionLabel(locales.ContactMethodType(), locales.ContactMethodTypePhone())); err != nil {
		t.Fatalf("pick phone type: %v", err)
	}
	if err := tt.Focus(locales.ContactMethod()); err != nil {
		t.Fatalf("focus phone field: %v", err)
	}
	tt.Type("15551234")
	if err := tt.Click(locales.Create()); err != nil {
		t.Fatalf("submit contact: %v", err)
	}
	pumpUntil(t, tt, "contact create request", func() bool {
		return stubSaw(src, func(s *securityStubSource) []string { return s.contactCreates }, "15551234")
	})
}

func TestConnectionsPageVisibilityDeleteAndImmutable(t *testing.T) {
	src := &securityStubSource{
		fakeSource: &fakeSource{},
		connections: []network.AccountConnection{
			{ID: "k1", Provider: "github", ProvidedIdentifier: "alice", IsPublic: true},
			{ID: "k2", Provider: "apple", ProvidedIdentifier: "reg", RegisteredAt: &testNow},
		},
	}
	tt := openSecurityPage(t, src, func(a *App) { a.connectionsPage(func() bool { return true }) })
	pumpUntil(t, tt, "connections list", func() bool {
		return tt.HasText(locales.AccountConnectionProviderGithub()) &&
			tt.HasText(locales.AccountConnectionProviderApple()) &&
			tt.HasText(locales.AccountConnectionPublic())
	})

	// The registration connection cannot be deleted; only one delete action.
	deleteLabel := securityActionLabel(locales.AccountConnectionDelete(), locales.AccountConnectionProviderGithub())
	if got := accessCount(tt, deleteLabel); got != 1 {
		t.Fatalf("delete actions for connections = %d, want only the removable one", got)
	}
	registeredDelete := securityActionLabel(locales.AccountConnectionDelete(), locales.AccountConnectionProviderApple())
	if got := accessCount(tt, registeredDelete); got != 0 {
		t.Fatalf("registered connection exposes %d delete actions, want 0", got)
	}

	// Make the GitHub connection private.
	if err := tt.Click(securityActionLabel(locales.AccountConnectionMakePrivate(), locales.AccountConnectionProviderGithub())); err != nil {
		t.Fatalf("click make private: %v", err)
	}
	pumpUntil(t, tt, "visibility update", func() bool {
		return stubSaw(src, func(s *securityStubSource) []string { return s.connectionVis }, "k1:false")
	})

	// Remove it after the reload shows the private state.
	pumpUntil(t, tt, "private state", func() bool {
		return accessCount(tt, securityActionLabel(locales.AccountConnectionMakePublic(), locales.AccountConnectionProviderGithub())) == 1
	})
	if err := tt.Click(deleteLabel); err != nil {
		t.Fatalf("click delete connection: %v", err)
	}
	pumpUntil(t, tt, "connection delete confirmation", func() bool {
		return tt.HasText(locales.AccountConnectionDeleteHint())
	})
	if err := tt.Click(locales.AccountConnectionDelete()); err != nil {
		t.Fatalf("confirm delete connection: %v", err)
	}
	pumpUntil(t, tt, "connection remove request", func() bool {
		return stubSaw(src, func(s *securityStubSource) []string { return s.connectionRemove }, "k1")
	})
}

func TestSecurityPreferencesPageUpdatesMode(t *testing.T) {
	src := &securityStubSource{fakeSource: &fakeSource{}, preferencesMode: network.SecurityModeDefault}
	tt := openSecurityPage(t, src, func(a *App) { a.securityPreferencesPage(func() bool { return true }) })
	pumpUntil(t, tt, "security preferences", func() bool {
		return tt.HasText(locales.SecurityModeDefault()) && tt.HasText(locales.SecurityModeLockdown()) &&
			tt.HasText(locales.SecurityModeLockoff()) && tt.HasText(locales.SecurityModeLockdownDescription())
	})
	if err := tt.Click(locales.SecurityModeLockdown()); err != nil {
		t.Fatalf("click lockdown mode: %v", err)
	}
	pumpUntil(t, tt, "mode update", func() bool {
		return stubSaw(src, func(s *securityStubSource) []string { return s.preferencesWrites }, "lockdown")
	})
}

func TestAuthorizedAppsPageListAndRevoke(t *testing.T) {
	src := &securityStubSource{
		fakeSource: &fakeSource{},
		apps: []network.AuthorizedApp{{
			ID: "aa1", AppID: "app-1", Type: network.AuthorizedAppTypeOidc,
			AppName: new("Notes"), AppDescription: new("Take notes"),
			Scopes: []string{"profile.read", "posts.write"}, LastUsedAt: &testNow,
		}},
	}
	tt := openSecurityPage(t, src, func(a *App) { a.authorizedAppsPage(func() bool { return true }) })
	pumpUntil(t, tt, "authorized apps list", func() bool {
		return tt.HasText("Notes") && tt.HasText("Take notes") &&
			tt.HasText("profile.read") && tt.HasText("posts.write")
	})
	if err := tt.Click(securityActionLabel(locales.Deauthorize(), "Notes")); err != nil {
		t.Fatalf("click deauthorize: %v", err)
	}
	pumpUntil(t, tt, "deauthorize confirmation", func() bool {
		return tt.HasText(locales.AuthorizedAppDeauthorizeHint())
	})
	if err := tt.Click(locales.Deauthorize()); err != nil {
		t.Fatalf("confirm deauthorize: %v", err)
	}
	pumpUntil(t, tt, "revoke authorized app", func() bool {
		return stubSaw(src, func(s *securityStubSource) []string { return s.appRevokes }, "aa1")
	})
}

func TestAPIKeysPageCreateShowsSecretRotateAndRevoke(t *testing.T) {
	created := testNow.Add(-72 * time.Hour)
	src := &securityStubSource{
		fakeSource: &fakeSource{},
		keys:       []network.APIKey{{ID: "k1", Label: "CI", CreatedAt: &created}},
	}
	tt := openSecurityPage(t, src, func(a *App) { a.apiKeysPage(func() bool { return true }) })
	pumpUntil(t, tt, "api keys list", func() bool { return tt.HasText("CI") })

	// Create a key: the token is shown once by the secret dialog.
	if err := tt.Click(locales.Create()); err != nil {
		t.Fatalf("open create key dialog: %v", err)
	}
	pumpUntil(t, tt, "create key dialog", func() bool { return tt.HasText(locales.ApiKeyNew()) })
	if err := tt.Focus(locales.ApiKeyLabel()); err != nil {
		t.Fatalf("focus key label: %v", err)
	}
	tt.Type("Backup")
	if err := tt.Click(locales.Create()); err != nil {
		t.Fatalf("submit create key: %v", err)
	}
	pumpUntil(t, tt, "created secret displayed", func() bool {
		return tt.HasText("solar_new_token") && tt.HasText(locales.ApiKeyCreatedHint())
	})
	if err := tt.Click(locales.Confirm()); err != nil {
		t.Fatalf("close secret dialog: %v", err)
	}
	pumpUntil(t, tt, "new key listed", func() bool {
		return tt.HasText("Backup") && tt.HasText("CI")
	})

	// Rotate the key: the new token is shown once as well.
	if err := tt.Click(securityActionLabel(locales.ApiKeyRotate(), "Backup")); err != nil {
		t.Fatalf("click rotate key: %v", err)
	}
	pumpUntil(t, tt, "rotate confirmation", func() bool { return tt.HasText(locales.ApiKeyRotateHint()) })
	if err := tt.Click(locales.ApiKeyRotate()); err != nil {
		t.Fatalf("confirm rotate: %v", err)
	}
	pumpUntil(t, tt, "rotated secret displayed", func() bool { return tt.HasText("solar_rotated_token") })
	pumpUntil(t, tt, "rotate request", func() bool {
		return stubSaw(src, func(s *securityStubSource) []string { return s.keyRotates }, "k-new")
	})
	if err := tt.Click(locales.Confirm()); err != nil {
		t.Fatalf("close rotated secret dialog: %v", err)
	}

	// Revoke the key.
	if err := tt.Click(securityActionLabel(locales.ApiKeyRevoke(), "Backup")); err != nil {
		t.Fatalf("click revoke key: %v", err)
	}
	pumpUntil(t, tt, "revoke confirmation", func() bool { return tt.HasText(locales.ApiKeyRevokeHint()) })
	if err := tt.Click(locales.ApiKeyRevoke()); err != nil {
		t.Fatalf("confirm revoke: %v", err)
	}
	pumpUntil(t, tt, "revoke request", func() bool {
		return stubSaw(src, func(s *securityStubSource) []string { return s.keyRevokes }, "k-new")
	})
}
