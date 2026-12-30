package service

// SIWC spec §6 regression tests (service layer, OAuth lifecycle):
// callback validation, nonce/state/audience/scope checks and refresh
// principal recovery. See .trellis/spec/backend/openai-siwc.md §3, §4, §6.

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"sync"
	"testing"
	"time"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/Wei-Shaw/sub2api/internal/pkg/openai"
	"github.com/stretchr/testify/require"
)

// siwcSpecOAuthClient is a configurable OpenAIOAuthClient + OpenAISIWCOAuthClient
// that records the arguments of every SIWC call.
type siwcSpecOAuthClient struct {
	mu sync.Mutex

	exchangeToken *openai.TokenResponse
	refreshToken  *openai.TokenResponse

	exchangeCalls []siwcSpecExchangeCall
	refreshCalls  []siwcSpecRefreshCall
	codexCalls    int
}

type siwcSpecExchangeCall struct {
	code, codeVerifier, redirectURI, proxyURL, clientID string
}

type siwcSpecRefreshCall struct {
	refreshToken, proxyURL, clientID string
}

func (c *siwcSpecOAuthClient) ExchangeCode(context.Context, string, string, string, string, string) (*openai.TokenResponse, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.codexCalls++
	return nil, errors.New("codex exchange must not be used for SIWC")
}

func (c *siwcSpecOAuthClient) RefreshToken(context.Context, string, string) (*openai.TokenResponse, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.codexCalls++
	return nil, errors.New("codex refresh must not be used for SIWC")
}

func (c *siwcSpecOAuthClient) RefreshTokenWithClientID(context.Context, string, string, string) (*openai.TokenResponse, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.codexCalls++
	return nil, errors.New("codex refresh must not be used for SIWC")
}

func (c *siwcSpecOAuthClient) ExchangeSIWCCode(_ context.Context, code, codeVerifier, redirectURI, proxyURL, clientID string) (*openai.TokenResponse, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.exchangeCalls = append(c.exchangeCalls, siwcSpecExchangeCall{code, codeVerifier, redirectURI, proxyURL, clientID})
	if c.exchangeToken == nil {
		return nil, errors.New("no exchange token configured")
	}
	token := *c.exchangeToken
	return &token, nil
}

func (c *siwcSpecOAuthClient) RefreshSIWCToken(_ context.Context, refreshToken, proxyURL, clientID string) (*openai.TokenResponse, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.refreshCalls = append(c.refreshCalls, siwcSpecRefreshCall{refreshToken, proxyURL, clientID})
	if c.refreshToken == nil {
		return nil, errors.New("no refresh token configured")
	}
	token := *c.refreshToken
	return &token, nil
}

// siwcSpecJWT builds an unsigned JWT whose payload is claims. Audience may be
// a string or a []string so both OIDC encodings can be exercised.
func siwcSpecJWT(t *testing.T, claims map[string]any) string {
	t.Helper()
	if _, ok := claims["exp"]; !ok {
		claims["exp"] = time.Now().Add(time.Hour).Unix()
	}
	header := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"none","typ":"JWT"}`))
	payload, err := json.Marshal(claims)
	require.NoError(t, err)
	return header + "." + base64.RawURLEncoding.EncodeToString(payload) + ".signature"
}

func requireSIWCSpecReason(t *testing.T, err error, reason string) {
	t.Helper()
	require.Error(t, err)
	require.Equal(t, reason, infraerrors.Reason(err), "unexpected error: %v", err)
}

// ---------------------------------------------------------------------------
// parseSIWCCallback
// ---------------------------------------------------------------------------

const (
	siwcSpecState    = "state-123"
	siwcSpecClientID = "issued-client-abc"
)

func siwcSpecSession() *openai.OAuthSession {
	return &openai.OAuthSession{
		State:        siwcSpecState,
		CodeVerifier: "verifier",
		ClientID:     openai.SIWCDynamicClientID,
		RedirectURI:  openai.SIWCRedirectURI,
		Flow:         OpenAIAuthFlowSIWC,
		Nonce:        "nonce-xyz",
		DeviceID:     "device-1",
		CreatedAt:    time.Now(),
	}
}

func siwcSpecCallbackURL(rawQuery string) string {
	return openai.SIWCRedirectURI + "?" + rawQuery
}

func siwcSpecGoodQuery() string {
	return "code=auth-code&state=" + siwcSpecState + "&client_id=" + siwcSpecClientID
}

func TestSIWCSpecParseCallbackAcceptsFullLoopbackCallback(t *testing.T) {
	// spec §5 good case: one code, one state and one issued client_id.
	svc := &OpenAIOAuthService{}
	code, clientID, err := svc.parseSIWCCallback(&OpenAIExchangeCodeInput{Code: siwcSpecCallbackURL(siwcSpecGoodQuery())}, siwcSpecSession())
	require.NoError(t, err)
	require.Equal(t, "auth-code", code)
	require.Equal(t, siwcSpecClientID, clientID)

	// spec §5 good case: fields supplied separately (no pasted URL).
	code, clientID, err = svc.parseSIWCCallback(&OpenAIExchangeCodeInput{Code: "auth-code", State: siwcSpecState, ClientID: siwcSpecClientID, RedirectURI: openai.SIWCRedirectURI}, siwcSpecSession())
	require.NoError(t, err)
	require.Equal(t, "auth-code", code)
	require.Equal(t, siwcSpecClientID, clientID)

	// Bare authorization codes with dots/underscores/hyphens must never be mistaken for URLs.
	code, clientID, err = svc.parseSIWCCallback(&OpenAIExchangeCodeInput{Code: "ac_123-xyz.456_ABC", State: siwcSpecState, ClientID: siwcSpecClientID, RedirectURI: openai.SIWCRedirectURI}, siwcSpecSession())
	require.NoError(t, err)
	require.Equal(t, "ac_123-xyz.456_ABC", code)
	require.Equal(t, siwcSpecClientID, clientID)
}

func TestSIWCSpecParseCallbackRejectsInvalidCallbacks(t *testing.T) {
	svc := &OpenAIOAuthService{}
	good := siwcSpecGoodQuery()
	tests := []struct {
		name   string
		input  *OpenAIExchangeCodeInput
		reason string
	}{
		// spec §4: wrong redirect URI → OPENAI_SIWC_CALLBACK_INVALID.
		{"redirect_uri field mismatch", &OpenAIExchangeCodeInput{Code: "auth-code", State: siwcSpecState, ClientID: siwcSpecClientID, RedirectURI: "http://localhost:1455/auth/callback"}, "OPENAI_SIWC_CALLBACK_INVALID"},
		{"callback scheme mismatch", &OpenAIExchangeCodeInput{Code: "https://127.0.0.1:1455/auth/callback?" + good}, "OPENAI_SIWC_CALLBACK_INVALID"},
		{"callback host mismatch", &OpenAIExchangeCodeInput{Code: "http://127.0.0.2:1455/auth/callback?" + good}, "OPENAI_SIWC_CALLBACK_INVALID"},
		{"callback port mismatch", &OpenAIExchangeCodeInput{Code: "http://127.0.0.1:1456/auth/callback?" + good}, "OPENAI_SIWC_CALLBACK_INVALID"},
		{"callback path mismatch", &OpenAIExchangeCodeInput{Code: "http://127.0.0.1:1455/auth/other?" + good}, "OPENAI_SIWC_CALLBACK_INVALID"},
		// spec §4: fragment → OPENAI_SIWC_CALLBACK_INVALID.
		{"callback with fragment", &OpenAIExchangeCodeInput{Code: siwcSpecCallbackURL(good) + "#frag"}, "OPENAI_SIWC_CALLBACK_INVALID"},
		// spec §4: userinfo is not part of a valid loopback callback.
		{"callback with userinfo", &OpenAIExchangeCodeInput{Code: "http://user:pass@127.0.0.1:1455/auth/callback?" + good}, "OPENAI_SIWC_CALLBACK_INVALID"},
		// spec §4: opaque URL → OPENAI_SIWC_CALLBACK_INVALID.
		{"opaque callback url", &OpenAIExchangeCodeInput{Code: "http:opaque://127.0.0.1:1455/auth/callback?" + good}, "OPENAI_SIWC_CALLBACK_INVALID"},
		// spec §4: duplicate parameter → OPENAI_SIWC_CALLBACK_INVALID.
		{"duplicate code", &OpenAIExchangeCodeInput{Code: siwcSpecCallbackURL(good + "&code=other")}, "OPENAI_SIWC_CALLBACK_INVALID"},
		{"duplicate state", &OpenAIExchangeCodeInput{Code: siwcSpecCallbackURL(good + "&state=" + siwcSpecState)}, "OPENAI_SIWC_CALLBACK_INVALID"},
		{"duplicate client_id", &OpenAIExchangeCodeInput{Code: siwcSpecCallbackURL(good + "&client_id=" + siwcSpecClientID)}, "OPENAI_SIWC_CALLBACK_INVALID"},
		{"duplicate error", &OpenAIExchangeCodeInput{Code: siwcSpecCallbackURL("error=access_denied&error=access_denied&state=" + siwcSpecState)}, "OPENAI_SIWC_CALLBACK_INVALID"},
		// spec §4: OAuth error → OPENAI_SIWC_ACCESS_DENIED.
		{"oauth error access_denied", &OpenAIExchangeCodeInput{Code: siwcSpecCallbackURL("error=access_denied&error_description=user+cancelled&state=" + siwcSpecState)}, "OPENAI_SIWC_ACCESS_DENIED"},
		// spec §4: separate fields disagreeing with the pasted callback.
		{"state field disagrees with callback", &OpenAIExchangeCodeInput{Code: siwcSpecCallbackURL(good), State: "other-state"}, "OPENAI_SIWC_CALLBACK_INVALID"},
		{"client_id field disagrees with callback", &OpenAIExchangeCodeInput{Code: siwcSpecCallbackURL(good), ClientID: "other-client"}, "OPENAI_SIWC_CALLBACK_INVALID"},
		// spec §4: state absent / mismatched → OPENAI_OAUTH_INVALID_STATE.
		{"callback state absent", &OpenAIExchangeCodeInput{Code: siwcSpecCallbackURL("code=auth-code&client_id=" + siwcSpecClientID)}, "OPENAI_OAUTH_INVALID_STATE"},
		{"callback state mismatch", &OpenAIExchangeCodeInput{Code: siwcSpecCallbackURL("code=auth-code&state=forged&client_id=" + siwcSpecClientID)}, "OPENAI_OAUTH_INVALID_STATE"},
		{"field state absent", &OpenAIExchangeCodeInput{Code: "auth-code", ClientID: siwcSpecClientID}, "OPENAI_OAUTH_INVALID_STATE"},
		// spec §6 callback validation: callback without code → OPENAI_SIWC_CODE_REQUIRED.
		{"callback missing code", &OpenAIExchangeCodeInput{Code: siwcSpecCallbackURL("state=" + siwcSpecState + "&client_id=" + siwcSpecClientID)}, "OPENAI_SIWC_CODE_REQUIRED"},
		{"callback empty code", &OpenAIExchangeCodeInput{Code: siwcSpecCallbackURL("code=&state=" + siwcSpecState + "&client_id=" + siwcSpecClientID)}, "OPENAI_SIWC_CODE_REQUIRED"},
		{"field missing code", &OpenAIExchangeCodeInput{Code: "", State: siwcSpecState, ClientID: siwcSpecClientID}, "OPENAI_SIWC_CODE_REQUIRED"},
		// spec §4: issued client_id absent or dynamic_agent_client → OPENAI_SIWC_CLIENT_ID_REQUIRED.
		{"callback client_id absent", &OpenAIExchangeCodeInput{Code: siwcSpecCallbackURL("code=auth-code&state=" + siwcSpecState)}, "OPENAI_SIWC_CLIENT_ID_REQUIRED"},
		{"callback client_id empty", &OpenAIExchangeCodeInput{Code: siwcSpecCallbackURL("code=auth-code&state=" + siwcSpecState + "&client_id=")}, "OPENAI_SIWC_CLIENT_ID_REQUIRED"},
		{"callback client_id dynamic", &OpenAIExchangeCodeInput{Code: siwcSpecCallbackURL("code=auth-code&state=" + siwcSpecState + "&client_id=" + openai.SIWCDynamicClientID)}, "OPENAI_SIWC_CLIENT_ID_REQUIRED"},
		{"callback client_id dynamic mixed case", &OpenAIExchangeCodeInput{Code: siwcSpecCallbackURL("code=auth-code&state=" + siwcSpecState + "&client_id=Dynamic_Agent_Client")}, "OPENAI_SIWC_CLIENT_ID_REQUIRED"},
		{"field client_id empty", &OpenAIExchangeCodeInput{Code: "auth-code", State: siwcSpecState}, "OPENAI_SIWC_CLIENT_ID_REQUIRED"},
		{"field client_id dynamic", &OpenAIExchangeCodeInput{Code: "auth-code", State: siwcSpecState, ClientID: openai.SIWCDynamicClientID}, "OPENAI_SIWC_CLIENT_ID_REQUIRED"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, _, err := svc.parseSIWCCallback(tt.input, siwcSpecSession())
			requireSIWCSpecReason(t, err, tt.reason)
			require.Equal(t, http.StatusBadRequest, infraerrors.Code(err))
		})
	}
}

func TestSIWCSpecParseCallbackRejectsOpaqueURLWithoutAuthority(t *testing.T) {
	// spec §4: "SIWC callback has a ... opaque URL ... → Reject with
	// OPENAI_SIWC_CALLBACK_INVALID". A scheme:opaque or authority-less callback
	// (no "//") pasted into the code field must be rejected with
	// OPENAI_SIWC_CALLBACK_INVALID rather than falling through as a raw code string.
	svc := &OpenAIOAuthService{}
	for _, rawCallback := range []string{
		"http:127.0.0.1:1455/auth/callback?" + siwcSpecGoodQuery(),
		"https:localhost:1455/auth/callback?" + siwcSpecGoodQuery(),
		"http:/auth/callback?" + siwcSpecGoodQuery(),
		"urn:ietf:wg:oauth:2.0:oob?" + siwcSpecGoodQuery(),
	} {
		_, _, err := svc.parseSIWCCallback(&OpenAIExchangeCodeInput{
			Code: rawCallback,
		}, siwcSpecSession())
		requireSIWCSpecReason(t, err, "OPENAI_SIWC_CALLBACK_INVALID")

		_, _, err = svc.parseSIWCCallback(&OpenAIExchangeCodeInput{
			Code:     rawCallback,
			State:    siwcSpecState,
			ClientID: siwcSpecClientID,
		}, siwcSpecSession())
		requireSIWCSpecReason(t, err, "OPENAI_SIWC_CALLBACK_INVALID")
	}
}

// ---------------------------------------------------------------------------
// ExchangeCode (SIWC flow)
// ---------------------------------------------------------------------------

type siwcSpecAuthSession struct {
	svc       *OpenAIOAuthService
	client    *siwcSpecOAuthClient
	sessionID string
	state     string
	nonce     string
}

func newSIWCSpecAuthSession(t *testing.T) *siwcSpecAuthSession {
	t.Helper()
	client := &siwcSpecOAuthClient{}
	svc := NewOpenAIOAuthService(nil, client)
	t.Cleanup(svc.Stop)
	result, err := svc.GenerateAuthURLWithFlow(context.Background(), nil, "", PlatformOpenAI, OpenAIAuthFlowSIWC)
	require.NoError(t, err)
	authURL, err := url.Parse(result.AuthURL)
	require.NoError(t, err)
	// spec §3: authorization begins with the dynamic client identifier only.
	require.Equal(t, openai.SIWCDynamicClientID, authURL.Query().Get("client_id"))
	state, nonce := authURL.Query().Get("state"), authURL.Query().Get("nonce")
	require.NotEmpty(t, state)
	require.NotEmpty(t, nonce)
	return &siwcSpecAuthSession{svc: svc, client: client, sessionID: result.SessionID, state: state, nonce: nonce}
}

func (s *siwcSpecAuthSession) exchange(t *testing.T, token *openai.TokenResponse) (*OpenAITokenInfo, error) {
	t.Helper()
	s.client.exchangeToken = token
	callback := openai.SIWCRedirectURI + "?code=auth-code&state=" + url.QueryEscape(s.state) + "&client_id=" + url.QueryEscape(siwcSpecClientID)
	return s.svc.ExchangeCode(context.Background(), &OpenAIExchangeCodeInput{SessionID: s.sessionID, Code: callback})
}

func siwcSpecGrant(idToken string) *openai.TokenResponse {
	return &openai.TokenResponse{
		AccessToken:  "siwc-access",
		RefreshToken: "siwc-refresh",
		IDToken:      idToken,
		ExpiresIn:    3600,
		Scope:        openai.SIWCScope,
	}
}

func TestSIWCSpecExchangeCodeAcceptsStringAndArrayAudience(t *testing.T) {
	// spec §3: aud must contain the issued client identifier, whether it is a
	// string or an array.
	for _, tc := range []struct {
		name string
		aud  any
	}{
		{"string audience", siwcSpecClientID},
		{"array audience", []string{"https://api.openai.com/v1", siwcSpecClientID}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			session := newSIWCSpecAuthSession(t)
			info, err := session.exchange(t, siwcSpecGrant(siwcSpecJWT(t, map[string]any{"aud": tc.aud, "nonce": session.nonce, "email": "siwc@example.com"})))
			require.NoError(t, err)
			require.Equal(t, OpenAIAuthModeSIWC, info.AuthMode)
			require.Equal(t, siwcSpecClientID, info.ClientID)
			require.Equal(t, "siwc@example.com", info.Email)
			// spec §3: token exchange uses the issued non-empty client_id, never the bootstrap client.
			require.Len(t, session.client.exchangeCalls, 1)
			require.Equal(t, siwcSpecClientID, session.client.exchangeCalls[0].clientID)
			require.Equal(t, "auth-code", session.client.exchangeCalls[0].code)
			require.Equal(t, openai.SIWCRedirectURI, session.client.exchangeCalls[0].redirectURI)
			require.Zero(t, session.client.codexCalls)
		})
	}
}

func TestSIWCSpecExchangeCodeRejectsNonceMismatch(t *testing.T) {
	// spec §4: ID token nonce does not match → OPENAI_SIWC_NONCE_INVALID.
	for _, tc := range []struct {
		name  string
		nonce any
	}{
		{"different nonce", "attacker-nonce"},
		{"missing nonce", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			session := newSIWCSpecAuthSession(t)
			claims := map[string]any{"aud": siwcSpecClientID}
			if tc.nonce != nil {
				claims["nonce"] = tc.nonce
			}
			_, err := session.exchange(t, siwcSpecGrant(siwcSpecJWT(t, claims)))
			requireSIWCSpecReason(t, err, "OPENAI_SIWC_NONCE_INVALID")
		})
	}
}

func TestSIWCSpecExchangeCodeRejectsAudienceWithoutIssuedClient(t *testing.T) {
	// spec §4: ID token audience omits the issued client identifier →
	// OPENAI_SIWC_AUDIENCE_INVALID, for both string and array encodings.
	for _, tc := range []struct {
		name string
		aud  any
	}{
		{"string audience other client", "other-client"},
		{"string audience dynamic bootstrap client", openai.SIWCDynamicClientID},
		{"array audience without issued client", []string{"https://api.openai.com/v1", "other-client"}},
		{"empty array audience", []string{}},
		{"missing audience", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			session := newSIWCSpecAuthSession(t)
			claims := map[string]any{"nonce": session.nonce}
			if tc.aud != nil {
				claims["aud"] = tc.aud
			}
			_, err := session.exchange(t, siwcSpecGrant(siwcSpecJWT(t, claims)))
			requireSIWCSpecReason(t, err, "OPENAI_SIWC_AUDIENCE_INVALID")
		})
	}
}

func TestSIWCSpecExchangeCodeRejectsGrantWithoutDirectScope(t *testing.T) {
	// spec §4: token scope omits chatgpt.tokens.use.direct → reject the grant as invalid.
	for _, scope := range []string{"", "openid profile email offline_access resource.invoke", "chatgpt.tokens.use"} {
		t.Run("scope="+scope, func(t *testing.T) {
			session := newSIWCSpecAuthSession(t)
			grant := siwcSpecGrant(siwcSpecJWT(t, map[string]any{"aud": siwcSpecClientID, "nonce": session.nonce}))
			grant.Scope = scope
			info, err := session.exchange(t, grant)
			require.Nil(t, info)
			requireSIWCSpecReason(t, err, "OPENAI_SIWC_GRANT_INVALID")
		})
	}
}

// ---------------------------------------------------------------------------
// RefreshAccountToken → refreshSIWCAccountToken
// ---------------------------------------------------------------------------

func siwcSpecRefreshAccount() *Account {
	return &Account{
		ID: 21, Platform: PlatformOpenAI, Type: AccountTypeOAuth,
		Credentials: map[string]any{
			"auth_mode":     OpenAIAuthModeSIWC,
			"client_id":     siwcSpecClientID,
			"refresh_token": "old-refresh",
			"access_token":  "old-access",
			"device_id":     "device-7",
			"scope":         openai.SIWCScope,
		},
	}
}

func TestSIWCSpecRefreshRecoversPrincipalFromAccessTokenWithoutIDToken(t *testing.T) {
	// spec §6 "refresh principal recovery": a refresh response without
	// id_token still yields email / chatgpt_account_id / organization_id /
	// plan_type decoded from the access token.
	accessToken := siwcSpecJWT(t, map[string]any{
		"aud":   []string{openai.SIWCResource},
		"email": "siwc-refresh@example.com",
		"https://api.openai.com/auth": map[string]any{
			"chatgpt_account_id": "acct-123",
			"chatgpt_user_id":    "user-123",
			"chatgpt_plan_type":  "plus",
			"poid":               "org-456",
		},
	})
	client := &siwcSpecOAuthClient{refreshToken: &openai.TokenResponse{
		AccessToken:  accessToken,
		RefreshToken: "new-refresh",
		ExpiresIn:    3600,
		Scope:        openai.SIWCScope,
	}}
	svc := NewOpenAIOAuthService(nil, client)
	t.Cleanup(svc.Stop)

	info, err := svc.RefreshAccountToken(context.Background(), siwcSpecRefreshAccount())
	require.NoError(t, err)
	require.Empty(t, info.IDToken)
	require.Equal(t, "siwc-refresh@example.com", info.Email)
	require.Equal(t, "acct-123", info.ChatGPTAccountID)
	require.Equal(t, "user-123", info.ChatGPTUserID)
	require.Equal(t, "org-456", info.OrganizationID)
	require.Equal(t, "plus", info.PlanType)
	// spec §3: refresh keeps the SIWC protocol metadata and the issued client_id.
	require.Equal(t, OpenAIAuthModeSIWC, info.AuthMode)
	require.Equal(t, siwcSpecClientID, info.ClientID)
	require.Equal(t, "device-7", info.DeviceID)
	require.Equal(t, "new-refresh", info.RefreshToken)
	require.Len(t, client.refreshCalls, 1)
	require.Equal(t, siwcSpecRefreshCall{refreshToken: "old-refresh", clientID: siwcSpecClientID}, client.refreshCalls[0])
	require.Zero(t, client.codexCalls, "SIWC accounts must not use the Codex refresh endpoint")
}

func TestSIWCSpecRefreshRecoversOrganizationFromDefaultOrganizationClaim(t *testing.T) {
	// spec §6 "refresh principal recovery": organizations[] in the access
	// token is honored when poid is absent.
	accessToken := siwcSpecJWT(t, map[string]any{
		"email": "org@example.com",
		"https://api.openai.com/auth": map[string]any{
			"chatgpt_account_id": "acct-org",
			"chatgpt_plan_type":  "team",
			"organizations": []map[string]any{
				{"id": "org-secondary", "is_default": false},
				{"id": "org-default", "is_default": true},
			},
		},
	})
	client := &siwcSpecOAuthClient{refreshToken: &openai.TokenResponse{AccessToken: accessToken, RefreshToken: "rt", ExpiresIn: 60, Scope: openai.SIWCScope}}
	svc := NewOpenAIOAuthService(nil, client)
	t.Cleanup(svc.Stop)

	info, err := svc.RefreshAccountToken(context.Background(), siwcSpecRefreshAccount())
	require.NoError(t, err)
	require.Equal(t, "org@example.com", info.Email)
	require.Equal(t, "acct-org", info.ChatGPTAccountID)
	require.Equal(t, "org-default", info.OrganizationID)
	require.Equal(t, "team", info.PlanType)
}

func TestSIWCSpecRefreshRecoversEmailFromAccessTokenProfileClaim(t *testing.T) {
	// spec §6 "refresh principal recovery": OpenAI access tokens carry the
	// e-mail under the "https://api.openai.com/profile" claim rather than a
	// top-level "email"; a refresh without id_token must still recover it.
	accessToken := siwcSpecJWT(t, map[string]any{
		"https://api.openai.com/profile": map[string]any{"email": "profile@example.com", "email_verified": true},
		"https://api.openai.com/auth":    map[string]any{"chatgpt_account_id": "acct-p", "chatgpt_plan_type": "pro", "poid": "org-p"},
	})
	client := &siwcSpecOAuthClient{refreshToken: &openai.TokenResponse{AccessToken: accessToken, RefreshToken: "rt", ExpiresIn: 60, Scope: openai.SIWCScope}}
	svc := NewOpenAIOAuthService(nil, client)
	t.Cleanup(svc.Stop)

	info, err := svc.RefreshAccountToken(context.Background(), siwcSpecRefreshAccount())
	require.NoError(t, err)
	require.Equal(t, "profile@example.com", info.Email)

	// When top-level email is also present, top-level email takes precedence.
	client.refreshToken = &openai.TokenResponse{
		AccessToken: siwcSpecJWT(t, map[string]any{
			"email":                          "top@example.com",
			"https://api.openai.com/profile": map[string]any{"email": "profile@example.com", "email_verified": true},
			"https://api.openai.com/auth":    map[string]any{"chatgpt_account_id": "acct-p"},
		}),
		RefreshToken: "rt-2",
		ExpiresIn:    60,
		Scope:        openai.SIWCScope,
	}
	info, err = svc.RefreshAccountToken(context.Background(), siwcSpecRefreshAccount())
	require.NoError(t, err)
	require.Equal(t, "top@example.com", info.Email)
}

func TestSIWCSpecRefreshRequiresIssuedClientAndDirectScope(t *testing.T) {
	// spec §3: refresh requires the issued non-empty client_id (never the
	// dynamic bootstrap client).
	for _, clientID := range []string{"", openai.SIWCDynamicClientID} {
		t.Run("client_id="+clientID, func(t *testing.T) {
			client := &siwcSpecOAuthClient{}
			svc := NewOpenAIOAuthService(nil, client)
			t.Cleanup(svc.Stop)
			account := siwcSpecRefreshAccount()
			account.Credentials["client_id"] = clientID
			_, err := svc.RefreshAccountToken(context.Background(), account)
			requireSIWCSpecReason(t, err, "OPENAI_SIWC_CREDENTIALS_MISSING")
			require.Empty(t, client.refreshCalls)
		})
	}

	// spec §4: a refreshed grant without chatgpt.tokens.use.direct is rejected.
	client := &siwcSpecOAuthClient{refreshToken: &openai.TokenResponse{AccessToken: "at", RefreshToken: "rt", ExpiresIn: 60, Scope: "openid offline_access"}}
	svc := NewOpenAIOAuthService(nil, client)
	t.Cleanup(svc.Stop)
	_, err := svc.RefreshAccountToken(context.Background(), siwcSpecRefreshAccount())
	requireSIWCSpecReason(t, err, "OPENAI_SIWC_GRANT_INVALID")
}
