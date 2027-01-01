package app

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"solian/internal/network"
	"solian/locales"

	"src.solsynth.dev/islandui/iuf/ui"
)

// webdavStubSource stands in for network.Client on the storage settings page,
// recording every mutation and letting tests inject failures.
type webdavStubSource struct {
	*fakeSource
	mu sync.Mutex

	webdavTokens []network.WebDAVToken
	s3Tokens     []network.S3Token
	pools        []network.FilePool

	webdavResults []network.WebDAVToken
	s3Results     []network.S3Token

	failWebdavList   bool
	failS3List       bool
	failWebdavCreate bool
	failS3Create     bool

	webdavCreates []string
	s3Creates     []string
	webdavDeletes []string
	s3Deletes     []string
}

func (s *webdavStubSource) set(fn func(*webdavStubSource)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	fn(s)
}

func (s *webdavStubSource) calls(pick func(*webdavStubSource) []string) []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), pick(s)...)
}

func webdavSaw(src *webdavStubSource, pick func(*webdavStubSource) []string, want string) bool {
	for _, v := range src.calls(pick) {
		if v == want {
			return true
		}
	}
	return false
}

func (s *webdavStubSource) ListWebDAVTokens(context.Context) ([]network.WebDAVToken, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.failWebdavList {
		return nil, errors.New("webdav list failed")
	}
	return append([]network.WebDAVToken(nil), s.webdavTokens...), nil
}

func (s *webdavStubSource) CreateWebDAVToken(_ context.Context, label string) (network.WebDAVToken, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.webdavCreates = append(s.webdavCreates, label)
	if s.failWebdavCreate {
		return network.WebDAVToken{}, errors.New("webdav create failed")
	}
	token := network.WebDAVToken{ID: "wd-new", Label: label, Secret: "wd-secret", CreatedAt: testNow}
	if len(s.webdavResults) > 0 {
		token = s.webdavResults[0]
		s.webdavResults = s.webdavResults[1:]
		token.Label = label
		if token.CreatedAt.IsZero() {
			token.CreatedAt = testNow
		}
	}
	s.webdavTokens = append(s.webdavTokens, token)
	return token, nil
}

func (s *webdavStubSource) DeleteWebDAVToken(_ context.Context, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.webdavDeletes = append(s.webdavDeletes, id)
	kept := s.webdavTokens[:0]
	for _, token := range s.webdavTokens {
		if token.ID != id {
			kept = append(kept, token)
		}
	}
	s.webdavTokens = kept
	return nil
}

func (s *webdavStubSource) ListS3Tokens(context.Context) ([]network.S3Token, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.failS3List {
		return nil, errors.New("s3 list failed")
	}
	return append([]network.S3Token(nil), s.s3Tokens...), nil
}

func (s *webdavStubSource) CreateS3Token(_ context.Context, label, poolID string) (network.S3Token, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.s3Creates = append(s.s3Creates, label+"|"+poolID)
	if s.failS3Create {
		return network.S3Token{}, errors.New("s3 create failed")
	}
	token := network.S3Token{ID: "s3-new", Label: label, AccessKey: "AKIA-NEW", SecretKey: "secret-new", CreatedAt: testNow}
	if len(s.s3Results) > 0 {
		token = s.s3Results[0]
		s.s3Results = s.s3Results[1:]
		token.Label = label
		if token.CreatedAt.IsZero() {
			token.CreatedAt = testNow
		}
	}
	if poolID != "" {
		p := poolID
		token.PoolID = &p
	}
	s.s3Tokens = append(s.s3Tokens, token)
	return token, nil
}

func (s *webdavStubSource) DeleteS3Token(_ context.Context, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.s3Deletes = append(s.s3Deletes, id)
	kept := s.s3Tokens[:0]
	for _, token := range s.s3Tokens {
		if token.ID != id {
			kept = append(kept, token)
		}
	}
	s.s3Tokens = kept
	return nil
}

func (s *webdavStubSource) ListFilePools(context.Context) ([]network.FilePool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]network.FilePool(nil), s.pools...), nil
}

func openWebdavPage(t *testing.T, source Source) *ui.Tester {
	t.Helper()
	app := NewApp(source, network.DefaultServer)
	tt := ui.NewTesterWith(func() { app.webdavPage(func() bool { return true }) }, 1040, 900, ui.TesterOptions{Now: testNow})
	t.Cleanup(tt.Close)
	return tt
}

func webdavTextCount(tt *ui.Tester, want string) int {
	n := 0
	for _, text := range tt.Texts() {
		if text == want {
			n++
		}
	}
	return n
}

func TestWebDAVPageSignInAndRoute(t *testing.T) {
	// Without a WebDAV-capable source the page asks the visitor to sign in.
	tt := openWebdavPage(t, &fakeSource{})
	pumpUntil(t, tt, "webdav sign-in", func() bool {
		return tt.HasText(locales.SignIn()) && tt.HasText(locales.SettingsTitle())
	})

	// openWebDAV pushes the feature path.
	app, tt2 := newTestApp(&webdavStubSource{fakeSource: &fakeSource{}}, 1280, 900)
	t.Cleanup(tt2.Close)
	app.openWebDAV()
	if app.nav.router.Path() != pathWebDAV {
		t.Fatalf("openWebDAV path = %q, want %q", app.nav.router.Path(), pathWebDAV)
	}
}

func TestWebDAVPageListsTabsAndDeletes(t *testing.T) {
	created := testNow.Add(-48 * time.Hour)
	poolID := "pool-1"
	src := &webdavStubSource{
		fakeSource: &fakeSource{},
		webdavTokens: []network.WebDAVToken{
			{ID: "wd-1", Label: "MacBook", CreatedAt: created},
			{ID: "wd-2", Label: "Work Desktop", CreatedAt: created},
		},
		s3Tokens: []network.S3Token{
			{ID: "s3-1", Label: "rclone", PoolID: &poolID, CreatedAt: created},
			{ID: "s3-2", Label: "AWS CLI", CreatedAt: created},
		},
	}
	tt := openWebdavPage(t, src)
	pumpUntil(t, tt, "webdav tokens listed", func() bool {
		return tt.HasText("MacBook") && tt.HasText("Work Desktop") &&
			tt.HasText("wd-1") && tt.HasText("2026") &&
			tt.HasText(webdavText("webdavTab")) && tt.HasText(webdavText("s3Tab"))
	})

	// Switch to the S3 tab: both keys list and only the restricted one is badged.
	if err := tt.Click(webdavText("s3Tab")); err != nil {
		t.Fatalf("open S3 tab: %v", err)
	}
	pumpUntil(t, tt, "s3 tokens listed", func() bool {
		return tt.HasText("rclone") && tt.HasText("AWS CLI") &&
			tt.HasText(webdavText("s3TokenPoolRestricted")) && tt.HasText("2026")
	})
	if got := webdavTextCount(tt, webdavText("s3TokenPoolRestricted")); got != 1 {
		t.Fatalf("pool restricted badges = %d, want 1", got)
	}

	// Delete the restricted S3 token through its confirmation.
	s3Verb := webdavText("s3TokenDelete")
	if err := tt.Click(securityActionLabel(s3Verb, "rclone")); err != nil {
		t.Fatalf("click delete S3 token: %v", err)
	}
	pumpUntil(t, tt, "s3 delete confirmation", func() bool {
		return tt.HasText(webdavText("s3TokenDeleteHint"))
	})
	if err := tt.Click(s3Verb); err != nil {
		t.Fatalf("confirm delete S3 token: %v", err)
	}
	pumpUntil(t, tt, "s3 token deleted", func() bool {
		return webdavSaw(src, func(s *webdavStubSource) []string { return s.s3Deletes }, "s3-1") &&
			!tt.HasText("rclone") && tt.HasText("AWS CLI")
	})

	// Switch back to WebDAV and revoke a token.
	if err := tt.Click(webdavText("webdavTab")); err != nil {
		t.Fatalf("open WebDAV tab: %v", err)
	}
	pumpUntil(t, tt, "webdav tab restored", func() bool { return tt.HasText("MacBook") })
	wdVerb := webdavText("webdavTokenRevoke")
	if err := tt.Click(securityActionLabel(wdVerb, "MacBook")); err != nil {
		t.Fatalf("click revoke WebDAV token: %v", err)
	}
	pumpUntil(t, tt, "webdav revoke confirmation", func() bool {
		return tt.HasText(webdavText("webdavTokenRevokeHint"))
	})
	if err := tt.Click(wdVerb); err != nil {
		t.Fatalf("confirm revoke WebDAV token: %v", err)
	}
	pumpUntil(t, tt, "webdav token revoked", func() bool {
		return webdavSaw(src, func(s *webdavStubSource) []string { return s.webdavDeletes }, "wd-1") &&
			!tt.HasText("MacBook") && tt.HasText("Work Desktop")
	})
}

func TestWebDAVPageCreateValidationErrorAndSecretDialog(t *testing.T) {
	src := &webdavStubSource{
		fakeSource: &fakeSource{},
		webdavResults: []network.WebDAVToken{{
			ID: "wd-new", Secret: "wd-secret-abc", CreatedAt: testNow,
		}},
	}
	tt := openWebdavPage(t, src)
	pumpUntil(t, tt, "empty webdav state", func() bool {
		return tt.HasText(webdavText("webdavTokensEmpty")) && tt.HasText(webdavText("webdavTokensEmptyHint"))
	})

	// Opening the create dialog and submitting empty shows the label error.
	if err := tt.Click(locales.Create()); err != nil {
		t.Fatalf("open create WebDAV dialog: %v", err)
	}
	pumpUntil(t, tt, "create webdav dialog", func() bool {
		return tt.HasText(webdavText("webdavTokenCreate")) &&
			tt.HasText(webdavText("webdavTokenCreateDescription"))
	})
	if err := tt.Click(locales.Create()); err != nil {
		t.Fatalf("submit empty WebDAV label: %v", err)
	}
	pumpUntil(t, tt, "webdav label required", func() bool {
		return tt.HasText(webdavText("webdavTokenLabelRequired"))
	})
	if got := src.calls(func(s *webdavStubSource) []string { return s.webdavCreates }); len(got) != 0 {
		t.Fatalf("empty label sent create calls %v", got)
	}

	// A failed create keeps the dialog open with the server error.
	if err := tt.Focus(webdavText("webdavTokenLabel")); err != nil {
		t.Fatalf("focus WebDAV label: %v", err)
	}
	tt.Type("Laptop")
	src.set(func(s *webdavStubSource) { s.failWebdavCreate = true })
	if err := tt.Click(locales.Create()); err != nil {
		t.Fatalf("submit failing WebDAV create: %v", err)
	}
	pumpUntil(t, tt, "webdav create error", func() bool {
		return tt.HasText("webdav create failed") && tt.HasText(webdavText("webdavTokenCreate"))
	})
	if tt.HasText("wd-secret-abc") {
		t.Fatal("secret dialog shown after failed create")
	}

	// Retrying succeeds and displays the one-time secret with copy buttons.
	src.set(func(s *webdavStubSource) { s.failWebdavCreate = false })
	if err := tt.Click(locales.Create()); err != nil {
		t.Fatalf("submit WebDAV create: %v", err)
	}
	pumpUntil(t, tt, "webdav secret dialog", func() bool {
		return tt.HasText("wd-secret-abc") && tt.HasText("wd-new") &&
			tt.HasText(webdavText("webdavTokenCreated")) &&
			tt.HasText(webdavText("webdavTokenCreatedDescription")) &&
			tt.HasText(webdavText("webdavTokenSaveWarning"))
	})
	idLabel := webdavText("webdavTokenId")
	if err := tt.Click(webdavCopyLabel(idLabel)); err != nil {
		t.Fatalf("copy WebDAV token id: %v", err)
	}
	pumpUntil(t, tt, "webdav token id copied", func() bool { return tt.Clipboard() == "wd-new" })
	secretLabel := webdavText("webdavTokenValue")
	if err := tt.Click(webdavCopyLabel(secretLabel)); err != nil {
		t.Fatalf("copy WebDAV token secret: %v", err)
	}
	pumpUntil(t, tt, "webdav token secret copied", func() bool { return tt.Clipboard() == "wd-secret-abc" })

	if err := tt.Click(locales.Done()); err != nil {
		t.Fatalf("close secret dialog: %v", err)
	}
	pumpUntil(t, tt, "created webdav token listed", func() bool {
		return tt.HasText("Laptop") &&
			webdavSaw(src, func(s *webdavStubSource) []string { return s.webdavCreates }, "Laptop")
	})
}

func TestWebDAVPageS3CreateWithPoolRestriction(t *testing.T) {
	pool2 := "pool-2"
	src := &webdavStubSource{
		fakeSource: &fakeSource{},
		pools: []network.FilePool{
			{ID: "pool-1", Name: "Archive Pool"},
			{ID: "pool-2", Name: "Cold Storage"},
		},
		s3Results: []network.S3Token{
			{ID: "s3-new-1", AccessKey: "AKIAFIRST", SecretKey: "secret-first", PoolID: &pool2, CreatedAt: testNow},
			{ID: "s3-new-2", AccessKey: "AKIASECOND", SecretKey: "secret-second", CreatedAt: testNow},
		},
	}
	tt := openWebdavPage(t, src)
	pumpUntil(t, tt, "webdav loaded", func() bool { return tt.HasText(webdavText("webdavTokensEmpty")) })
	if err := tt.Click(webdavText("s3Tab")); err != nil {
		t.Fatalf("open S3 tab: %v", err)
	}
	pumpUntil(t, tt, "empty S3 state", func() bool {
		return tt.HasText(webdavText("s3TokensEmpty")) && tt.HasText(webdavText("s3TokensEmptyHint"))
	})

	// Restrict the new key to one pool.
	if err := tt.Click(locales.Create()); err != nil {
		t.Fatalf("open create S3 dialog: %v", err)
	}
	pumpUntil(t, tt, "S3 create dialog with pools", func() bool {
		return tt.HasText(webdavText("s3TokenCreate")) &&
			tt.HasText(webdavText("s3TokenCreateDescription")) &&
			tt.HasText(webdavText("s3TokenAllPools")) &&
			tt.HasText(webdavText("s3TokenPoolRestrictionHint")) &&
			tt.HasText("Archive Pool") && tt.HasText("Cold Storage")
	})
	if err := tt.Focus(webdavText("s3TokenLabel")); err != nil {
		t.Fatalf("focus S3 label: %v", err)
	}
	tt.Type("rclone backup")
	if err := tt.Click("Cold Storage"); err != nil {
		t.Fatalf("pick Cold Storage pool: %v", err)
	}
	if err := tt.Click(locales.Create()); err != nil {
		t.Fatalf("submit restricted S3 create: %v", err)
	}
	pumpUntil(t, tt, "S3 credentials dialog", func() bool {
		return tt.HasText("AKIAFIRST") && tt.HasText("secret-first") &&
			tt.HasText(webdavText("s3TokenCreated")) &&
			tt.HasText(webdavText("s3TokenCreatedDescription")) &&
			tt.HasText(webdavText("s3TokenSaveWarning"))
	})
	if !webdavSaw(src, func(s *webdavStubSource) []string { return s.s3Creates }, "rclone backup|pool-2") {
		t.Fatalf("S3 create calls = %v, want restricted pool-2", src.calls(func(s *webdavStubSource) []string { return s.s3Creates }))
	}
	if err := tt.Click(webdavCopyLabel(webdavText("s3TokenAccessKey"))); err != nil {
		t.Fatalf("copy S3 access key: %v", err)
	}
	pumpUntil(t, tt, "S3 access key copied", func() bool { return tt.Clipboard() == "AKIAFIRST" })
	if err := tt.Click(webdavCopyLabel(webdavText("s3TokenSecretKey"))); err != nil {
		t.Fatalf("copy S3 secret key: %v", err)
	}
	pumpUntil(t, tt, "S3 secret key copied", func() bool { return tt.Clipboard() == "secret-first" })
	if err := tt.Click(locales.Done()); err != nil {
		t.Fatalf("close S3 credentials dialog: %v", err)
	}
	pumpUntil(t, tt, "restricted S3 token listed", func() bool {
		return tt.HasText("rclone backup") && tt.HasText(webdavText("s3TokenPoolRestricted"))
	})

	// Without a pool the token applies to all pools and carries no badge.
	if err := tt.Click(locales.Create()); err != nil {
		t.Fatalf("open second create S3 dialog: %v", err)
	}
	pumpUntil(t, tt, "second S3 create dialog", func() bool {
		return tt.HasText(webdavText("s3TokenCreate")) && tt.HasText("Cold Storage")
	})
	if err := tt.Focus(webdavText("s3TokenLabel")); err != nil {
		t.Fatalf("focus second S3 label: %v", err)
	}
	tt.Type("CLI")
	if err := tt.Click(locales.Create()); err != nil {
		t.Fatalf("submit unrestricted S3 create: %v", err)
	}
	pumpUntil(t, tt, "second S3 credentials dialog", func() bool {
		return tt.HasText("AKIASECOND") && tt.HasText("secret-second")
	})
	if !webdavSaw(src, func(s *webdavStubSource) []string { return s.s3Creates }, "CLI|") {
		t.Fatalf("S3 create calls = %v, want unrestricted CLI", src.calls(func(s *webdavStubSource) []string { return s.s3Creates }))
	}
	if err := tt.Click(locales.Done()); err != nil {
		t.Fatalf("close second S3 credentials dialog: %v", err)
	}
	pumpUntil(t, tt, "unrestricted S3 token listed", func() bool {
		return tt.HasText("CLI") && tt.HasText("rclone backup")
	})
	if got := webdavTextCount(tt, webdavText("s3TokenPoolRestricted")); got != 1 {
		t.Fatalf("pool restricted badges = %d, want 1", got)
	}
}

func TestWebDAVPageErrorsRetryAndEmptyStates(t *testing.T) {
	src := &webdavStubSource{
		fakeSource:     &fakeSource{},
		failWebdavList: true,
		failS3List:     true,
	}
	tt := openWebdavPage(t, src)
	pumpUntil(t, tt, "webdav list error", func() bool {
		return tt.HasText("webdav list failed") && tt.HasText(locales.Retry())
	})

	// The S3 tab carries its own error and retry.
	if err := tt.Click(webdavText("s3Tab")); err != nil {
		t.Fatalf("open S3 tab while failing: %v", err)
	}
	pumpUntil(t, tt, "S3 list error", func() bool {
		return tt.HasText("s3 list failed") && tt.HasText(locales.Retry())
	})
	src.set(func(s *webdavStubSource) { s.failS3List = false })
	if err := tt.Click(locales.Retry()); err != nil {
		t.Fatalf("retry S3 list: %v", err)
	}
	pumpUntil(t, tt, "S3 empty state", func() bool {
		return tt.HasText(webdavText("s3TokensEmpty")) && tt.HasText(webdavText("s3TokensEmptyHint"))
	})

	// Retrying the WebDAV tab reveals its empty state too.
	if err := tt.Click(webdavText("webdavTab")); err != nil {
		t.Fatalf("back to WebDAV tab: %v", err)
	}
	pumpUntil(t, tt, "webdav list error again", func() bool { return tt.HasText("webdav list failed") })
	src.set(func(s *webdavStubSource) { s.failWebdavList = false })
	if err := tt.Click(locales.Retry()); err != nil {
		t.Fatalf("retry WebDAV list: %v", err)
	}
	pumpUntil(t, tt, "webdav empty state", func() bool {
		return tt.HasText(webdavText("webdavTokensEmpty")) && tt.HasText(webdavText("webdavTokensEmptyHint"))
	})
}

func TestWebDAVPageS3CreateError(t *testing.T) {
	src := &webdavStubSource{
		fakeSource: &fakeSource{},
		pools:      []network.FilePool{{ID: "pool-1", Name: "Archive Pool"}},
	}
	src.failS3Create = true
	tt := openWebdavPage(t, src)
	pumpUntil(t, tt, "webdav empty state", func() bool { return tt.HasText(webdavText("webdavTokensEmpty")) })
	if err := tt.Click(webdavText("s3Tab")); err != nil {
		t.Fatalf("open S3 tab: %v", err)
	}
	pumpUntil(t, tt, "s3 empty state", func() bool { return tt.HasText(webdavText("s3TokensEmpty")) })
	if err := tt.Click(locales.Create()); err != nil {
		t.Fatalf("open create S3 dialog: %v", err)
	}
	pumpUntil(t, tt, "S3 create dialog", func() bool {
		return tt.HasText(webdavText("s3TokenCreate")) && tt.HasText("Archive Pool")
	})
	// Empty label is rejected in-dialog without a request.
	if err := tt.Click(locales.Create()); err != nil {
		t.Fatalf("submit empty S3 label: %v", err)
	}
	pumpUntil(t, tt, "S3 label required", func() bool {
		return tt.HasText(webdavText("s3TokenLabelRequired"))
	})
	// A server failure keeps the dialog open showing the error.
	if err := tt.Focus(webdavText("s3TokenLabel")); err != nil {
		t.Fatalf("focus S3 label: %v", err)
	}
	tt.Type("rclone")
	if err := tt.Click(locales.Create()); err != nil {
		t.Fatalf("submit failing S3 create: %v", err)
	}
	pumpUntil(t, tt, "S3 create error", func() bool {
		return tt.HasText("s3 create failed") && tt.HasText(webdavText("s3TokenCreate"))
	})
	if !webdavSaw(src, func(s *webdavStubSource) []string { return s.s3Creates }, "rclone|") {
		t.Fatalf("S3 create calls = %v", src.calls(func(s *webdavStubSource) []string { return s.s3Creates }))
	}
	// Nothing was created and no credentials dialog opened.
	if strings.Contains(strings.Join(tt.Texts(), "|"), "AKIA-NEW") || tt.HasText("secret-new") {
		t.Fatalf("credentials shown after failed S3 create; texts=%q", tt.Texts())
	}
}
