package app

import (
	"context"
	"net/http"
	"net/url"
	"sync"
	"testing"

	"solian/internal/network"
	"solian/locales"

	"src.solsynth.dev/islandui/iuf/ui"
)

type oauthAuthorizeDecisionCall struct {
	Request network.OAuthAuthorizeRequest
	Approve bool
}

type oauthAuthorizeStubSource struct {
	*fakeSource
	mu sync.Mutex

	me network.CurrentAccount

	info       network.AuthorizeClientInfo
	infoErrors []error
	infoCalls  []network.OAuthAuthorizeRequest

	decision      network.OAuthAuthorizeResponse
	decisionErr   error
	decisionGate  chan struct{}
	decisionCalls []oauthAuthorizeDecisionCall

	device             network.DeviceAuthRequest
	deviceErr          error
	deviceCheckCalls   []string
	deviceActionErr    error
	deviceApproveCalls []string
	deviceDeclineCalls []string
}

func (s *oauthAuthorizeStubSource) GetAuthorizeClientInfo(ctx context.Context, params network.OAuthAuthorizeRequest) (network.AuthorizeClientInfo, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.infoCalls = append(s.infoCalls, params)
	var err error
	if len(s.infoErrors) > 0 {
		err = s.infoErrors[0]
		s.infoErrors = s.infoErrors[1:]
	}
	if err != nil {
		return network.AuthorizeClientInfo{}, err
	}
	return s.info, nil
}

func (s *oauthAuthorizeStubSource) SubmitAuthorizeDecision(ctx context.Context, params network.OAuthAuthorizeRequest, approve bool) (network.OAuthAuthorizeResponse, error) {
	s.mu.Lock()
	gate := s.decisionGate
	s.decisionCalls = append(s.decisionCalls, oauthAuthorizeDecisionCall{Request: params, Approve: approve})
	s.mu.Unlock()
	if gate != nil {
		<-gate
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.decisionErr != nil {
		return network.OAuthAuthorizeResponse{}, s.decisionErr
	}
	return s.decision, nil
}

func (s *oauthAuthorizeStubSource) GetDeviceAuthRequest(ctx context.Context, userCode string) (network.DeviceAuthRequest, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.deviceCheckCalls = append(s.deviceCheckCalls, userCode)
	if s.deviceErr != nil {
		return network.DeviceAuthRequest{}, s.deviceErr
	}
	return s.device, nil
}

func (s *oauthAuthorizeStubSource) ApproveDeviceAuth(ctx context.Context, userCode string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.deviceApproveCalls = append(s.deviceApproveCalls, userCode)
	return s.deviceActionErr
}

func (s *oauthAuthorizeStubSource) DeclineDeviceAuth(ctx context.Context, userCode string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.deviceDeclineCalls = append(s.deviceDeclineCalls, userCode)
	return s.deviceActionErr
}

// oauthAuthorizeExactText reports whether tt shows want as a whole text. The
// tester's HasText matches substrings, and the consent action label shares a
// prefix with its outcome text.
func oauthAuthorizeExactText(tt *ui.Tester, want string) bool {
	for _, got := range tt.Texts() {
		if got == want {
			return true
		}
	}
	return false
}

func oauthAuthorizeTestQuery() url.Values {
	return url.Values{
		"client_id":             {"solian-cli"},
		"redirect_uri":          {"https://client.example/callback"},
		"scope":                 {"openid profile posts.create"},
		"state":                 {"st-1"},
		"response_type":         {"code"},
		"code_challenge":        {"ch-1"},
		"code_challenge_method": {"S256"},
	}
}

func oauthAuthorizeTestApp(t *testing.T, src *oauthAuthorizeStubSource, query url.Values, wide bool) (*App, *ui.Tester) {
	t.Helper()
	app := NewApp(src, network.DefaultServer)
	app.applyToken("tok", "", false)
	if src.me.Name != "" {
		me := src.me
		app.session.me.Set(&me)
	}
	app.openOAuthAuthorize(query)
	tt := ui.NewTesterWith(func() { app.oauthAuthorizePage(func() bool { return wide }) }, 1280, 900, ui.TesterOptions{Now: testNow})
	t.Cleanup(tt.Close)
	return app, tt
}

func TestOAuthAuthorizePageApproveShowsScopesAndRedirects(t *testing.T) {
	gate := make(chan struct{})
	var once sync.Once
	release := func() { once.Do(func() { close(gate) }) }
	t.Cleanup(release)

	src := &oauthAuthorizeStubSource{
		fakeSource: &fakeSource{},
		me:         network.CurrentAccount{ID: "u1", Name: "alicen", Nick: "Alice"},
		info: network.AuthorizeClientInfo{
			ClientID:    "solian-cli",
			ClientName:  "Solian CLI",
			HomeURI:     "https://solian.app",
			Description: "Command line client for Solar Network",
			Scopes:      []string{"openid", "posts.create", "custom.scope", "*"},
		},
		decision: network.OAuthAuthorizeResponse{
			RedirectURI: "https://client.example/callback?code=abc&state=st-1",
		},
		decisionGate: gate,
	}
	app, tt := oauthAuthorizeTestApp(t, src, oauthAuthorizeTestQuery(), true)

	pumpUntil(t, tt, "consent card", func() bool {
		return tt.HasText(locales.AuthorizeAppTitle()) &&
			tt.HasText(locales.AuthorizeAppGrantAccess()) &&
			tt.HasText("Solian CLI") &&
			tt.HasText(locales.AuthorizeAppWantsAccess()) &&
			tt.HasText("Command line client for Solar Network") &&
			tt.HasText("https://solian.app") &&
			tt.HasText("Alice") &&
			tt.HasText(locales.AuthorizeAppRequestedPermissions()) &&
			tt.HasText(locales.AuthorizeAppReviewHint("Solian CLI")) &&
			tt.HasText(locales.AuthorizeScopeOpenId()) &&
			tt.HasText(locales.AuthorizeScopePostsCreate()) &&
			tt.HasText("custom.scope") &&
			tt.HasText(locales.AuthorizeScopeAll()) &&
			tt.HasText(locales.AuthorizeAppApprove()) &&
			tt.HasText(locales.AuthorizeAppDeny())
	})

	src.mu.Lock()
	infoCalls := append([]network.OAuthAuthorizeRequest(nil), src.infoCalls...)
	src.mu.Unlock()
	wantReq := network.OAuthAuthorizeRequestFromQuery(oauthAuthorizeTestQuery())
	if len(infoCalls) != 1 || infoCalls[0] != wantReq {
		t.Fatalf("GetAuthorizeClientInfo calls = %+v, want [%+v]", infoCalls, wantReq)
	}

	// The home link opens the app's own site.
	if err := tt.Click("https://solian.app"); err != nil {
		t.Fatalf("open home link: %v", err)
	}
	if urls := tt.OpenedURLs(); len(urls) != 1 || urls[0] != "https://solian.app" {
		t.Fatalf("opened after home link = %v", urls)
	}

	// Approving locks both decisions while the server has not answered yet: a
	// press on Deny during the request must not start a second decision.
	if err := tt.Click(locales.AuthorizeAppApprove()); err != nil {
		t.Fatalf("click approve: %v", err)
	}
	pumpUntil(t, tt, "approval in flight", func() bool {
		src.mu.Lock()
		defer src.mu.Unlock()
		return len(src.decisionCalls) == 1
	})
	if err := tt.Click(locales.AuthorizeAppDeny()); err != nil {
		t.Fatalf("click deny while busy: %v", err)
	}
	tt.Frame()
	src.mu.Lock()
	busyCalls := append([]oauthAuthorizeDecisionCall(nil), src.decisionCalls...)
	src.mu.Unlock()
	if len(busyCalls) != 1 || !busyCalls[0].Approve {
		t.Fatalf("decisions while busy = %+v, want one approval", busyCalls)
	}

	release()
	wantRedirect := "https://client.example/callback?code=abc&state=st-1"
	pumpUntil(t, tt, "approved result", func() bool {
		src.mu.Lock()
		calls := append([]oauthAuthorizeDecisionCall(nil), src.decisionCalls...)
		src.mu.Unlock()
		return len(calls) == 1 &&
			calls[0].Approve &&
			calls[0].Request == wantReq &&
			tt.HasText(locales.AuthorizeAppApproved()) &&
			tt.HasText(locales.AuthorizeAppApprovedHint("Solian CLI")) &&
			tt.HasText(locales.AuthorizeAppRedirectHint()) &&
			tt.HasText(locales.OpenInBrowser()) &&
			tt.HasText(locales.Done())
	})
	opened := tt.OpenedURLs()
	if len(opened) != 2 || opened[0] != "https://solian.app" || opened[1] != wantRedirect {
		t.Fatalf("opened URLs = %v, want home then %q", opened, wantRedirect)
	}
	if oauthAuthorizeExactText(tt, locales.AuthorizeAppApprove()) || oauthAuthorizeExactText(tt, locales.AuthorizeAppDeny()) {
		t.Fatalf("pending decision controls still shown after approval; texts=%q", tt.Texts())
	}

	if err := tt.Click(locales.OpenInBrowser()); err != nil {
		t.Fatalf("open redirect again: %v", err)
	}
	if urls := tt.OpenedURLs(); len(urls) != 3 || urls[2] != wantRedirect {
		t.Fatalf("opened after open-in-browser = %v", urls)
	}

	if err := tt.Click(locales.Done()); err != nil {
		t.Fatalf("done: %v", err)
	}
	pumpUntil(t, tt, "done pops the page", func() bool { return app.nav.router.Path() == pathExplore })
}

func TestOAuthAuthorizePageDenyOnNarrowLayout(t *testing.T) {
	deniedRedirect := "https://client.example/callback?error=access_denied&state=st-1"
	src := &oauthAuthorizeStubSource{
		fakeSource: &fakeSource{},
		me:         network.CurrentAccount{ID: "u1", Name: "alicen", Nick: "Alice"},
		info: network.AuthorizeClientInfo{
			ClientID:   "solian-cli",
			ClientName: "Solian CLI",
			Scopes:     []string{"openid"},
		},
		decision: network.OAuthAuthorizeResponse{RedirectURI: deniedRedirect},
	}
	_, tt := oauthAuthorizeTestApp(t, src, oauthAuthorizeTestQuery(), false)
	pumpUntil(t, tt, "narrow consent card", func() bool {
		return tt.HasText("Solian CLI") &&
			tt.HasText(locales.AuthorizeScopeOpenId()) &&
			tt.HasText(locales.AuthorizeAppApprove()) &&
			tt.HasText(locales.AuthorizeAppDeny())
	})

	if err := tt.Click(locales.AuthorizeAppDeny()); err != nil {
		t.Fatalf("click deny: %v", err)
	}
	pumpUntil(t, tt, "denied result", func() bool {
		src.mu.Lock()
		calls := append([]oauthAuthorizeDecisionCall(nil), src.decisionCalls...)
		src.mu.Unlock()
		return len(calls) == 1 && !calls[0].Approve &&
			tt.HasText(locales.AuthorizeAppDeclined()) &&
			tt.HasText(locales.AuthorizeAppDeclinedHint("Solian CLI")) &&
			tt.HasText(locales.AuthorizeAppRedirectHint()) &&
			tt.HasText(locales.Done())
	})
	if urls := tt.OpenedURLs(); len(urls) != 1 || urls[0] != deniedRedirect {
		t.Fatalf("opened URLs after deny = %v, want [%q]", urls, deniedRedirect)
	}
	if oauthAuthorizeExactText(tt, locales.AuthorizeAppApprove()) || oauthAuthorizeExactText(tt, locales.AuthorizeAppDeny()) {
		t.Fatalf("pending decision controls still shown after denial; texts=%q", tt.Texts())
	}
}

func TestOAuthAuthorizePageLoadErrorRetryAndDecisionError(t *testing.T) {
	loadErr := &network.APIError{
		Status:  http.StatusBadRequest,
		Code:    "invalid_scope",
		Message: "The following scopes are not allowed for this client: admin",
	}
	actionErr := &network.APIError{Status: http.StatusForbidden, Code: "AUTH_SUDO_REQUIRED"}
	src := &oauthAuthorizeStubSource{
		fakeSource: &fakeSource{},
		me:         network.CurrentAccount{ID: "u1", Name: "alicen", Nick: "Alice"},
		info: network.AuthorizeClientInfo{
			ClientID:   "solian-cli",
			ClientName: "Solian CLI",
			Scopes:     []string{"openid"},
		},
		infoErrors:  []error{loadErr},
		decisionErr: actionErr,
		decision:    network.OAuthAuthorizeResponse{RedirectURI: "https://client.example/callback?code=ok"},
	}
	_, tt := oauthAuthorizeTestApp(t, src, oauthAuthorizeTestQuery(), true)

	pumpUntil(t, tt, "load failure", func() bool {
		return tt.HasText(locales.AuthorizeAppFailedTitle()) &&
			tt.HasText(loadErr.Message) &&
			tt.HasText(locales.Retry())
	})
	if oauthAuthorizeExactText(tt, locales.AuthorizeAppApprove()) || oauthAuthorizeExactText(tt, locales.AuthorizeAppDeny()) {
		t.Fatalf("consent actions shown while loading failed; texts=%q", tt.Texts())
	}

	if err := tt.Click(locales.Retry()); err != nil {
		t.Fatalf("retry load: %v", err)
	}
	pumpUntil(t, tt, "consent card after retry", func() bool {
		src.mu.Lock()
		calls := len(src.infoCalls)
		src.mu.Unlock()
		return calls == 2 &&
			tt.HasText("Solian CLI") &&
			tt.HasText(locales.AuthorizeAppApprove()) &&
			tt.HasText(locales.AuthorizeAppDeny())
	})

	// A failed decision keeps the request on screen with the server's reason and
	// leaves both actions reachable for another try.
	if err := tt.Click(locales.AuthorizeAppApprove()); err != nil {
		t.Fatalf("click approve with failing decision: %v", err)
	}
	wantActionErr := actionErr.Error()
	pumpUntil(t, tt, "decision error banner", func() bool {
		src.mu.Lock()
		calls := len(src.decisionCalls)
		src.mu.Unlock()
		return calls == 1 &&
			tt.HasText(wantActionErr) &&
			tt.HasText(locales.AuthorizeAppApprove()) &&
			tt.HasText(locales.AuthorizeAppDeny())
	})

	src.mu.Lock()
	src.decisionErr = nil
	src.mu.Unlock()
	if err := tt.Click(locales.AuthorizeAppApprove()); err != nil {
		t.Fatalf("click approve after error: %v", err)
	}
	pumpUntil(t, tt, "approved after retry", func() bool {
		src.mu.Lock()
		calls := append([]oauthAuthorizeDecisionCall(nil), src.decisionCalls...)
		src.mu.Unlock()
		return len(calls) == 2 && calls[1].Approve &&
			tt.HasText(locales.AuthorizeAppApproved()) &&
			tt.HasText(locales.AuthorizeAppApprovedHint("Solian CLI"))
	})
	if urls := tt.OpenedURLs(); len(urls) != 1 || urls[0] != "https://client.example/callback?code=ok" {
		t.Fatalf("opened URLs after approval = %v", urls)
	}
}

func TestOAuthAuthorizePageSignedOutRequestsSignIn(t *testing.T) {
	app := NewApp(network.NewClient("http://127.0.0.1:1"), "http://127.0.0.1:1")
	app.openOAuthAuthorize(oauthAuthorizeTestQuery())
	tt := ui.NewTesterWith(func() { app.oauthAuthorizePage(func() bool { return true }) }, 1280, 900, ui.TesterOptions{Now: testNow})
	defer tt.Close()

	pumpUntil(t, tt, "signed-out authorization state", func() bool {
		return tt.HasText(locales.AuthorizeAppTitle()) &&
			tt.HasText(locales.AuthorizeAppSignInTitle()) &&
			tt.HasText(locales.AuthorizeAppSignInHint()) &&
			tt.HasText(locales.SignIn())
	})
	if oauthAuthorizeExactText(tt, locales.AuthorizeAppApprove()) || oauthAuthorizeExactText(tt, locales.AuthorizeAppDeny()) {
		t.Fatalf("consent actions shown while signed out; texts=%q", tt.Texts())
	}

	if err := tt.Click(locales.SignIn()); err != nil {
		t.Fatalf("click sign in: %v", err)
	}
	pumpUntil(t, tt, "sign in route", func() bool { return app.nav.router.Path() == pathLogin })
}

func TestOAuthAuthorizePageNoScopesAndUnknownAppName(t *testing.T) {
	src := &oauthAuthorizeStubSource{
		fakeSource: &fakeSource{},
		info:       network.AuthorizeClientInfo{},
	}
	_, tt := oauthAuthorizeTestApp(t, src, url.Values{
		"client_id":     {"unknown-client"},
		"response_type": {"code"},
	}, true)
	pumpUntil(t, tt, "no-scopes consent card", func() bool {
		return tt.HasText(locales.AuthorizeAppUnknownName()) &&
			tt.HasText(locales.AuthorizeAppNoScopes()) &&
			tt.HasText(locales.AuthorizeAppReviewHint(locales.AuthorizeAppUnknownName()))
	})
}

func TestOAuthAuthorizePageDeviceFlow(t *testing.T) {
	src := &oauthAuthorizeStubSource{
		fakeSource: &fakeSource{},
		me:         network.CurrentAccount{ID: "u1", Name: "alicen", Nick: "Alice"},
		device: network.DeviceAuthRequest{
			UserCode:   "ABCD-EFGH",
			ClientID:   "solian-cli",
			ClientName: "Solian CLI",
			ClientSlug: "solian-cli",
			Scopes:     []string{"openid", "profile"},
			Status:     "pending",
		},
		info: network.AuthorizeClientInfo{
			ClientID:    "solian-cli",
			ClientName:  "Solian CLI",
			Description: "Command line client for Solar Network",
			Scopes:      []string{"openid", "profile"},
		},
	}
	app, tt := oauthAuthorizeTestApp(t, src, url.Values{"user_code": {"abcd efgh"}}, true)

	pumpUntil(t, tt, "device consent card", func() bool {
		return tt.HasText(locales.AccountQrDeviceAuthApprovalTitle()) &&
			tt.HasText("Solian CLI") &&
			tt.HasText("ABCD-EFGH") &&
			tt.HasText(locales.AuthorizeAppGrantAccess()) &&
			tt.HasText(locales.AuthorizeScopeOpenId()) &&
			tt.HasText(locales.AuthorizeScopeProfile()) &&
			tt.HasText(locales.AuthorizeAppApprove()) &&
			tt.HasText(locales.AuthorizeAppDeny())
	})

	src.mu.Lock()
	deviceChecks := append([]string(nil), src.deviceCheckCalls...)
	infoCalls := append([]network.OAuthAuthorizeRequest(nil), src.infoCalls...)
	src.mu.Unlock()
	if len(deviceChecks) != 1 || deviceChecks[0] != "ABCD-EFGH" {
		t.Fatalf("GetDeviceAuthRequest calls = %v, want [ABCD-EFGH]", deviceChecks)
	}
	if len(infoCalls) != 1 || infoCalls[0].ClientID != "solian-cli" || infoCalls[0].ResponseType != "code" {
		t.Fatalf("authorize lookup for device = %+v", infoCalls)
	}

	if err := tt.Click("ABCD-EFGH"); err != nil {
		t.Fatalf("copy user code: %v", err)
	}
	if got := tt.Clipboard(); got != "ABCD-EFGH" {
		t.Fatalf("user code clipboard = %q", got)
	}

	if err := tt.Click(locales.AuthorizeAppApprove()); err != nil {
		t.Fatalf("approve device: %v", err)
	}
	pumpUntil(t, tt, "device approved", func() bool {
		src.mu.Lock()
		calls := append([]string(nil), src.deviceApproveCalls...)
		src.mu.Unlock()
		return len(calls) == 1 && calls[0] == "ABCD-EFGH" &&
			tt.HasText(locales.AuthConsentDeviceAuthorized()) &&
			tt.HasText(locales.AuthConsentDeviceAuthorizedHint()) &&
			tt.HasText(locales.Done())
	})
	if oauthAuthorizeExactText(tt, locales.AuthorizeAppApprove()) || oauthAuthorizeExactText(tt, locales.AuthorizeAppDeny()) {
		t.Fatalf("pending controls still shown after device approval; texts=%q", tt.Texts())
	}
	if err := tt.Click(locales.Done()); err != nil {
		t.Fatalf("done after device approval: %v", err)
	}
	pumpUntil(t, tt, "device page pops", func() bool { return app.nav.router.Path() == pathExplore })
}

func TestOAuthAuthorizePageDeviceDeclineAndResolvedStates(t *testing.T) {
	query := url.Values{"user_code": {"ABCD-EFGH"}}
	device := network.DeviceAuthRequest{
		UserCode:   "ABCD-EFGH",
		ClientID:   "solian-cli",
		ClientName: "Solian CLI",
		ClientSlug: "solian-cli",
		Scopes:     []string{"openid"},
		Status:     "pending",
	}
	info := network.AuthorizeClientInfo{
		ClientID:   "solian-cli",
		ClientName: "Solian CLI",
		Scopes:     []string{"openid"},
	}

	t.Run("decline", func(t *testing.T) {
		src := &oauthAuthorizeStubSource{
			fakeSource: &fakeSource{},
			me:         network.CurrentAccount{ID: "u1", Name: "alicen", Nick: "Alice"},
			device:     device,
			info:       info,
		}
		_, tt := oauthAuthorizeTestApp(t, src, query, true)
		pumpUntil(t, tt, "pending device", func() bool { return tt.HasText(locales.AuthorizeAppDeny()) })
		if err := tt.Click(locales.AuthorizeAppDeny()); err != nil {
			t.Fatalf("deny device: %v", err)
		}
		pumpUntil(t, tt, "device declined", func() bool {
			src.mu.Lock()
			calls := append([]string(nil), src.deviceDeclineCalls...)
			src.mu.Unlock()
			return len(calls) == 1 && calls[0] == "ABCD-EFGH" &&
				tt.HasText(locales.AuthConsentRequestDenied()) &&
				tt.HasText(locales.AuthConsentRequestDeniedHint())
		})
		if oauthAuthorizeExactText(tt, locales.AuthorizeAppApprove()) || oauthAuthorizeExactText(tt, locales.AuthorizeAppDeny()) {
			t.Fatalf("pending controls still shown after device denial; texts=%q", tt.Texts())
		}
	})

	t.Run("already approved", func(t *testing.T) {
		approved := device
		approved.Status = "approved"
		src := &oauthAuthorizeStubSource{
			fakeSource: &fakeSource{},
			device:     approved,
			info:       info,
		}
		_, tt := oauthAuthorizeTestApp(t, src, query, true)
		pumpUntil(t, tt, "already approved device", func() bool {
			return tt.HasText(locales.AuthConsentDeviceAuthorized()) &&
				tt.HasText(locales.AuthConsentDeviceAuthorizedHint())
		})
		if oauthAuthorizeExactText(tt, locales.AuthorizeAppApprove()) || oauthAuthorizeExactText(tt, locales.AuthorizeAppDeny()) {
			t.Fatalf("pending controls shown for an already approved device; texts=%q", tt.Texts())
		}
	})

	t.Run("expired", func(t *testing.T) {
		expired := device
		expired.Status = "expired"
		src := &oauthAuthorizeStubSource{
			fakeSource: &fakeSource{},
			device:     expired,
			info:       info,
		}
		_, tt := oauthAuthorizeTestApp(t, src, query, true)
		pumpUntil(t, tt, "expired device", func() bool {
			return tt.HasText(locales.AuthConsentCodeExpired()) &&
				tt.HasText(locales.AuthConsentCodeExpiredHint())
		})
	})

	t.Run("invalid code", func(t *testing.T) {
		src := &oauthAuthorizeStubSource{
			fakeSource: &fakeSource{},
			deviceErr:  &network.APIError{Status: http.StatusNotFound},
		}
		_, tt := oauthAuthorizeTestApp(t, src, query, true)
		pumpUntil(t, tt, "invalid device code", func() bool {
			return tt.HasText(locales.AuthorizeAppFailedTitle()) &&
				tt.HasText(locales.AccountQrDeviceAuthInvalidCode()) &&
				tt.HasText(locales.Retry())
		})
	})
}
