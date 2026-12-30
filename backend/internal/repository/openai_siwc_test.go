package repository

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/pkg/openai"
)

func TestOpenAISIWCTokenRequest(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("User-Agent") != openai.SIWCAgentNameHint || r.Header.Get("Accept") != "application/json" {
			t.Fatalf("unexpected headers: %v", r.Header)
		}
		if err := r.ParseForm(); err != nil {
			t.Fatal(err)
		}
		if r.Form.Get("client_id") != "issued-client" || r.Form.Get("resource") != openai.SIWCResource {
			t.Fatalf("unexpected form: %v", r.Form)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"access_token":"at","refresh_token":"rt","id_token":"id","expires_in":3600,"scope":"openid chatgpt.tokens.use.direct"}`))
	}))
	defer server.Close()

	client := &openaiOAuthService{siwcTokenURL: server.URL}
	token, err := client.ExchangeSIWCCode(context.Background(), "code", "verifier", openai.SIWCRedirectURI, "", "issued-client")
	if err != nil {
		t.Fatal(err)
	}
	if token.AccessToken != "at" {
		t.Fatalf("unexpected token: %#v", token)
	}
	if _, err := client.RefreshSIWCToken(context.Background(), "rt", "", openai.SIWCDynamicClientID); err == nil {
		t.Fatal("expected dynamic client id rejection")
	}
}

func TestSafeSIWCOAuthErrorCodeAllowlistAndObjectSanitization(t *testing.T) {
	if got := safeSIWCOAuthErrorCode(`{"error":{"code":"refresh_token_reused","detail":"secret"}}`); got != "refresh_token_reused" {
		t.Fatalf("unexpected allowed refresh error code: %q", got)
	}
	if got := safeSIWCOAuthErrorCode(`{"error":"invalid_refresh_token"}`); got != "invalid_refresh_token" {
		t.Fatalf("unexpected allowed invalid refresh error code: %q", got)
	}
	if got := safeSIWCOAuthErrorCode(`{"error":{"message":"do not expose this object"}}`); got != "oauth_error" {
		t.Fatalf("object error should be sanitized, got %q", got)
	}
}

func TestOpenAISIWCTokenRequestHonorsCanceledContext(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		<-r.Context().Done()
	}))
	defer server.Close()

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	client := &openaiOAuthService{siwcTokenURL: server.URL}
	_, err := client.RefreshSIWCToken(ctx, "refresh", "", "issued-client")
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled, got %v", err)
	}
}
