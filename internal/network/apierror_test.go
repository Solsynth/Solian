package network

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestAPIErrorFromServerPayload(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"code":"WALLET_NOT_FOUND","message":"Wallet was not found.","status":404}`))
	}))
	defer srv.Close()

	_, err := NewClient(srv.URL).ListWallets(context.Background())
	if err == nil {
		t.Fatal("ListWallets succeeded on a 404")
	}
	var apiErr *APIError
	if !errors.As(err, &apiErr) {
		t.Fatalf("error = %#v, want *APIError", err)
	}
	if apiErr.Status != http.StatusNotFound || apiErr.Code != "WALLET_NOT_FOUND" ||
		apiErr.Message != "Wallet was not found." || apiErr.Path != "/stargate/wallets/all" {
		t.Fatalf("APIError = %+v", apiErr)
	}
	if err.Error() != "Wallet was not found." {
		t.Fatalf("Error() = %q, want the server's message", err.Error())
	}
	if Temporary(err) {
		t.Fatal("a 404 is retryable")
	}
}

func TestAPIErrorFallbackAndTemporary(t *testing.T) {
	bad := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "nope", http.StatusBadGateway)
	}))
	defer bad.Close()
	_, err := NewClient(bad.URL).ListPosts(context.Background(), Query{})
	var apiErr *APIError
	if !errors.As(err, &apiErr) || apiErr.Status != http.StatusBadGateway || apiErr.Message != "" {
		t.Fatalf("error = %#v, want a 502 APIError without a server message", err)
	}
	if !strings.Contains(err.Error(), "502") {
		t.Fatalf("Error() = %q, want the HTTP status", err.Error())
	}
	if !Temporary(err) {
		t.Fatal("a 502 should be retryable")
	}

	if Temporary(&APIError{Status: http.StatusTooManyRequests}) != true {
		t.Error("429 should be retryable")
	}
	if Temporary(&APIError{Status: http.StatusUnauthorized}) != false {
		t.Error("401 should not be retryable")
	}
	if Temporary(context.Canceled) != false {
		t.Error("a canceled context should not be retryable")
	}

	junk := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("not json"))
	}))
	defer junk.Close()
	_, err = NewClient(junk.URL).ListPosts(context.Background(), Query{})
	var decodeErr *DecodeError
	if !errors.As(err, &decodeErr) {
		t.Fatalf("error = %#v, want *DecodeError", err)
	}
	if Temporary(err) {
		t.Fatal("a decode error should not be retryable")
	}
}
