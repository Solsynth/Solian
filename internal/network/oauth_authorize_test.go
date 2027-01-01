package network

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strings"
	"testing"
)

func TestGetAuthorizeClientInfoRequestAndModel(t *testing.T) {
	var gotMethod, gotPath, gotAuth string
	var gotQuery url.Values
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod, gotPath = r.Method, r.URL.Path
		gotQuery = r.URL.Query()
		gotAuth = r.Header.Get("Authorization")
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, `{
			"client_id": "solian-cli",
			"client_name": "Solian CLI",
			"home_uri": "https://solian.app",
			"policy_uri": "https://solian.app/privacy",
			"description": "Command line client",
			"picture": {"id": "pic-1", "name": "icon.png"},
			"scopes": ["openid", "profile", "posts.create"],
			"state": "st-1",
			"nonce": "n-1",
			"code_challenge": "ch-1",
			"code_challenge_method": "S256"
		}`)
	}))
	defer srv.Close()

	c := NewClient(srv.URL)
	c.SetToken("tok-1")
	req := OAuthAuthorizeRequestFromQuery(url.Values{
		"client_id":             {"solian-cli"},
		"redirect_uri":          {"https://app.example/cb"},
		"scope":                 {"openid profile posts.create"},
		"state":                 {"st-1"},
		"response_type":         {"code"},
		"code_challenge":        {"ch-1"},
		"code_challenge_method": {"S256"},
		"user_code":             {"abcd-efgh"},
	})
	info, err := c.GetAuthorizeClientInfo(context.Background(), req)
	if err != nil {
		t.Fatalf("GetAuthorizeClientInfo: %v", err)
	}

	if gotMethod != http.MethodGet || gotPath != "/stargate/auth/open/authorize" {
		t.Fatalf("request = %s %s", gotMethod, gotPath)
	}
	if gotAuth != "Bearer tok-1" {
		t.Fatalf("Authorization = %q", gotAuth)
	}
	wantQuery := url.Values{
		"client_id":             {"solian-cli"},
		"redirect_uri":          {"https://app.example/cb"},
		"scope":                 {"openid profile posts.create"},
		"state":                 {"st-1"},
		"response_type":         {"code"},
		"code_challenge":        {"ch-1"},
		"code_challenge_method": {"S256"},
	}
	if !reflect.DeepEqual(gotQuery, wantQuery) {
		t.Fatalf("query = %v, want %v (the device user code must not be sent)", gotQuery, wantQuery)
	}

	if info.ClientID != "solian-cli" || info.DisplayName() != "Solian CLI" {
		t.Fatalf("client identity = %q / %q", info.ClientID, info.DisplayName())
	}
	if info.HomeURI != "https://solian.app" || info.PolicyURI != "https://solian.app/privacy" {
		t.Fatalf("links = %q, %q", info.HomeURI, info.PolicyURI)
	}
	if info.Description != "Command line client" {
		t.Fatalf("description = %q", info.Description)
	}
	if info.Picture == nil || info.Picture.ID != "pic-1" {
		t.Fatalf("picture = %+v", info.Picture)
	}
	if got := info.ScopeList(); !reflect.DeepEqual(got, []string{"openid", "profile", "posts.create"}) {
		t.Fatalf("scopes = %v", got)
	}
	if info.State != "st-1" || info.CodeChallenge != "ch-1" || info.CodeChallengeMethod != "S256" {
		t.Fatalf("echoed fields = %q, %q, %q", info.State, info.CodeChallenge, info.CodeChallengeMethod)
	}
}

func TestAuthorizeClientInfoFallbacks(t *testing.T) {
	info := AuthorizeClientInfo{ClientSlug: "fallback-slug", Scope: "openid  email"}
	if got := info.DisplayName(); got != "fallback-slug" {
		t.Fatalf("DisplayName = %q", got)
	}
	if got := info.ScopeList(); !reflect.DeepEqual(got, []string{"openid", "email"}) {
		t.Fatalf("ScopeList = %v", got)
	}
	req := OAuthAuthorizeRequestFromQuery(url.Values{
		"clientId":            {"camel-client"},
		"redirectUri":         {"https://app.example/cb"},
		"responseType":        {"code"},
		"codeChallenge":       {"ch-2"},
		"codeChallengeMethod": {"plain"},
		"userCode":            {"BCDF-GHJK"},
	})
	want := OAuthAuthorizeRequest{
		ClientID:            "camel-client",
		RedirectURI:         "https://app.example/cb",
		ResponseType:        "code",
		CodeChallenge:       "ch-2",
		CodeChallengeMethod: "plain",
		UserCode:            "BCDF-GHJK",
	}
	if req != want {
		t.Fatalf("OAuthAuthorizeRequestFromQuery = %+v, want %+v", req, want)
	}
	if got := req.Query().Get("user_code"); got != "" {
		t.Fatalf("Query sent user_code = %q", got)
	}
}

func TestSubmitAuthorizeDecisionFormAndRedirect(t *testing.T) {
	var forms []url.Values
	var auths []string
	var contentTypes []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/stargate/auth/open/authorize" {
			t.Errorf("request = %s %s", r.Method, r.URL.Path)
		}
		contentTypes = append(contentTypes, r.Header.Get("Content-Type"))
		auths = append(auths, r.Header.Get("Authorization"))
		if err := r.ParseForm(); err != nil {
			t.Errorf("ParseForm: %v", err)
		}
		forms = append(forms, r.PostForm)
		w.Header().Set("Content-Type", "application/json")
		if r.PostForm.Get("authorize") == "true" {
			io.WriteString(w, `{"redirect_uri":"https://app.example/cb?code=abc&state=st-1"}`)
			return
		}
		// camelCase redirectUri, as older deployments answered.
		io.WriteString(w, `{"redirectUri":"https://app.example/cb?error=access_denied&state=st-1"}`)
	}))
	defer srv.Close()

	c := NewClient(srv.URL)
	c.SetToken("tok-2")
	req := OAuthAuthorizeRequest{
		ClientID:            "solian-cli",
		RedirectURI:         "https://app.example/cb",
		Scope:               "openid profile",
		State:               "st-1",
		ResponseType:        "code",
		Nonce:               "n-1",
		CodeChallenge:       "ch-1",
		CodeChallengeMethod: "S256",
	}

	approved, err := c.SubmitAuthorizeDecision(context.Background(), req, true)
	if err != nil {
		t.Fatalf("SubmitAuthorizeDecision(approve): %v", err)
	}
	if got := approved.RedirectURL(req); got != "https://app.example/cb?code=abc&state=st-1" {
		t.Fatalf("approved redirect = %q", got)
	}

	denied, err := c.SubmitAuthorizeDecision(context.Background(), req, false)
	if err != nil {
		t.Fatalf("SubmitAuthorizeDecision(deny): %v", err)
	}
	if got := denied.RedirectURL(req); got != "https://app.example/cb?error=access_denied&state=st-1" {
		t.Fatalf("denied redirect = %q", got)
	}

	if len(forms) != 2 {
		t.Fatalf("forms = %d, want 2", len(forms))
	}
	for i, ct := range contentTypes {
		if !strings.HasPrefix(ct, "application/x-www-form-urlencoded") {
			t.Fatalf("form %d Content-Type = %q", i, ct)
		}
		if auths[i] != "Bearer tok-2" {
			t.Fatalf("form %d Authorization = %q", i, auths[i])
		}
	}
	wantApprove := url.Values{
		"authorize":             {"true"},
		"client_id":             {"solian-cli"},
		"redirect_uri":          {"https://app.example/cb"},
		"scope":                 {"openid profile"},
		"state":                 {"st-1"},
		"response_type":         {"code"},
		"nonce":                 {"n-1"},
		"code_challenge":        {"ch-1"},
		"code_challenge_method": {"S256"},
	}
	if !reflect.DeepEqual(forms[0], wantApprove) {
		t.Fatalf("approve form = %v, want %v", forms[0], wantApprove)
	}
	wantDeny := url.Values{}
	for k, v := range wantApprove {
		wantDeny[k] = v
	}
	wantDeny.Set("authorize", "false")
	if !reflect.DeepEqual(forms[1], wantDeny) {
		t.Fatalf("deny form = %v, want %v", forms[1], wantDeny)
	}
}

func TestOAuthAuthorizeResponseRedirectURL(t *testing.T) {
	req := OAuthAuthorizeRequest{RedirectURI: "https://app.example/cb?keep=1"}
	bare := OAuthAuthorizeResponse{Code: "abc", State: "st-1"}
	got, err := url.Parse(bare.RedirectURL(req))
	if err != nil {
		t.Fatalf("parse redirect: %v", err)
	}
	if got.Host != "app.example" || got.Path != "/cb" {
		t.Fatalf("redirect base = %q", got.String())
	}
	q := got.Query()
	if q.Get("code") != "abc" || q.Get("state") != "st-1" || q.Get("keep") != "1" {
		t.Fatalf("redirect query = %v", q)
	}
	if got := (OAuthAuthorizeResponse{}).RedirectURL(req); got != "" {
		t.Fatalf("empty answer redirect = %q", got)
	}
	if got := (OAuthAuthorizeResponse{Code: "abc"}).RedirectURL(OAuthAuthorizeRequest{}); got != "" {
		t.Fatalf("no redirect_uri base = %q", got)
	}
}

func TestOAuthAuthorizeErrorPayload(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		io.WriteString(w, `{"error":"invalid_scope","error_description":"The following scopes are not allowed for this client: admin"}`)
	}))
	defer srv.Close()

	c := NewClient(srv.URL)
	_, err := c.GetAuthorizeClientInfo(context.Background(), OAuthAuthorizeRequest{ClientID: "solian-cli", ResponseType: "code", Scope: "admin"})
	var apiErr *APIError
	if !errors.As(err, &apiErr) {
		t.Fatalf("error = %v, want *APIError", err)
	}
	if apiErr.Status != http.StatusBadRequest {
		t.Fatalf("Status = %d", apiErr.Status)
	}
	if apiErr.Code != "invalid_scope" {
		t.Fatalf("Code = %q", apiErr.Code)
	}
	if apiErr.Message != "The following scopes are not allowed for this client: admin" {
		t.Fatalf("Message = %q", apiErr.Message)
	}
	if got := err.Error(); got != apiErr.Message {
		t.Fatalf("Error() = %q", got)
	}
}
