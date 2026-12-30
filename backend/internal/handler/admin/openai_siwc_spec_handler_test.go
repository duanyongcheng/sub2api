package admin

// SIWC spec §6 regression tests (admin handler layer): config-only updates,
// Spark shadow conflict HTTP 400 responses, and SIWC callback/claim error
// propagation. Reuses helpers from openai_siwc_handler_test.go and
// admin_service_stub_test.go. See .trellis/spec/backend/openai-siwc.md §4-§7.

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/Wei-Shaw/sub2api/internal/pkg/openai"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

// siwcSpecAdminService wraps stubAdminService so PUT /accounts/:id exercises
// service.MergeOpenAIOAuthCredentialsForUpdate and DTO credential redaction.
type siwcSpecAdminService struct {
	*stubAdminService
}

func (s *siwcSpecAdminService) UpdateAccount(ctx context.Context, id int64, input *service.UpdateAccountInput) (*service.Account, error) {
	if _, err := s.stubAdminService.UpdateAccount(ctx, id, input); err != nil {
		return nil, err
	}
	if s.getAccountResult == nil {
		return &service.Account{ID: id, Name: input.Name, Status: service.StatusActive}, nil
	}
	updated := *s.getAccountResult
	if input.Name != "" {
		updated.Name = input.Name
	}
	if input.Credentials != nil {
		updated.Credentials = service.MergeOpenAIOAuthCredentialsForUpdate(s.getAccountResult.Credentials, input.Credentials)
	}
	return &updated, nil
}

func siwcSpecExistingHandlerAccount() *service.Account {
	return &service.Account{
		ID:       7,
		Name:     "siwc-account",
		Platform: service.PlatformOpenAI,
		Type:     service.AccountTypeOAuth,
		Status:   service.StatusActive,
		Credentials: map[string]any{
			"access_token":  "secret-siwc-access",
			"refresh_token": "secret-siwc-refresh",
			"auth_mode":     service.OpenAIAuthModeSIWC,
			"client_id":     "issued-client-7",
			"scope":         openai.SIWCScope,
			"device_id":     "device-7",
		},
	}
}

func TestSIWCSpecHandlerUpdateAccountPreservesSIWCOnConfigOnlyEdit(t *testing.T) {
	// spec §4/§5/§6: a config-only PUT /accounts/:id edit omits tokens and
	// auth_mode, preserves stored SIWC metadata (auth_mode, issued client_id,
	// scope, device_id), and redacts sensitive tokens in the HTTP response.
	gin.SetMode(gin.TestMode)
	baseStub := newStubAdminService()
	baseStub.getAccountResult = siwcSpecExistingHandlerAccount()
	svc := &siwcSpecAdminService{stubAdminService: baseStub}
	handler := NewAccountHandler(svc, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil)

	router := gin.New()
	router.PUT("/accounts/:id", handler.Update)
	router.POST("/accounts/:id/apply-oauth-credentials", handler.ApplyOAuthCredentials)

	putRecorder := httptest.NewRecorder()
	putReq := httptest.NewRequest(http.MethodPut, "/accounts/7", strings.NewReader(`{"name":"siwc-edited","credentials":{"model_mapping":{"gpt-5":"gpt-5.4"}}}`))
	putReq.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(putRecorder, putReq)

	require.Equal(t, http.StatusOK, putRecorder.Code)
	require.Equal(t, 1, baseStub.updateAccountCalls)
	body := putRecorder.Body.Bytes()
	require.Equal(t, service.OpenAIAuthModeSIWC, gjson.GetBytes(body, "data.credentials.auth_mode").String())
	require.Equal(t, "issued-client-7", gjson.GetBytes(body, "data.credentials.client_id").String())
	require.Equal(t, openai.SIWCScope, gjson.GetBytes(body, "data.credentials.scope").String())
	require.Equal(t, "device-7", gjson.GetBytes(body, "data.credentials.device_id").String())
	require.Equal(t, "gpt-5.4", gjson.GetBytes(body, "data.credentials.model_mapping.gpt-5").String())
	require.NotEqual(t, "secret-siwc-access", gjson.GetBytes(body, "data.credentials.access_token").String())
	require.NotEqual(t, "secret-siwc-refresh", gjson.GetBytes(body, "data.credentials.refresh_token").String())

	// spec §7: token-free map without auth_mode sent through ApplyOAuthCredentials
	// also preserves SIWC metadata rather than resetting client_id to Codex.
	applyRecorder := httptest.NewRecorder()
	applyReq := httptest.NewRequest(http.MethodPost, "/accounts/7/apply-oauth-credentials", strings.NewReader(`{"type":"oauth","credentials":{"header_overrides":{"x-custom":"1"}}}`))
	applyReq.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(applyRecorder, applyReq)

	require.Equal(t, http.StatusOK, applyRecorder.Code)
	merged := baseStub.lastUpdateAccountInput.Credentials
	require.Equal(t, service.OpenAIAuthModeSIWC, merged["auth_mode"])
	require.Equal(t, "issued-client-7", merged["client_id"])
	require.Equal(t, openai.SIWCScope, merged["scope"])
	require.Equal(t, "device-7", merged["device_id"])
}

func TestSIWCSpecHandlerRejectsSIWCSparkShadowConflicts(t *testing.T) {
	// spec §3/§4/§5/§6: SIWC conversion for an account with Spark shadow
	// children, or Spark shadow creation for a SIWC parent, returns HTTP 400
	// with OPENAI_SIWC_SPARK_SHADOW_CONFLICT.
	gin.SetMode(gin.TestMode)
	conflictErr := infraerrors.New(http.StatusBadRequest, "OPENAI_SIWC_SPARK_SHADOW_CONFLICT", "cannot combine SIWC with Spark shadow accounts")

	t.Run("re-auth apply-oauth-credentials returns 400 OPENAI_SIWC_SPARK_SHADOW_CONFLICT", func(t *testing.T) {
		router, stub := newOpenAISwitchHandler(t, &service.Account{
			ID:       1,
			Platform: service.PlatformOpenAI,
			Type:     service.AccountTypeOAuth,
			Credentials: map[string]any{
				"access_token":  "codex-access",
				"refresh_token": "codex-refresh",
				"client_id":     openai.ClientID,
			},
		})
		stub.updateAccountErr = conflictErr

		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/accounts/1/apply-oauth-credentials", strings.NewReader(
			`{"type":"oauth","credentials":{"access_token":"siwc-access","refresh_token":"siwc-refresh","auth_mode":"siwc","client_id":"issued-client","scope":"openid chatgpt.tokens.use.direct"},"extra":{"note":"must-not-write"}}`,
		))
		req.Header.Set("Content-Type", "application/json")
		router.ServeHTTP(rec, req)

		require.Equal(t, http.StatusBadRequest, rec.Code)
		require.Equal(t, "OPENAI_SIWC_SPARK_SHADOW_CONFLICT", gjson.GetBytes(rec.Body.Bytes(), "reason").String())
		require.Zero(t, stub.updateAccountExtraCalls, "failed SIWC conversion must not persist extra updates")
	})

	t.Run("PUT update account returns 400 OPENAI_SIWC_SPARK_SHADOW_CONFLICT", func(t *testing.T) {
		stub := newStubAdminService()
		stub.updateAccountErr = conflictErr
		handler := NewAccountHandler(stub, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil)
		router := gin.New()
		router.PUT("/accounts/:id", handler.Update)

		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPut, "/accounts/1", strings.NewReader(
			`{"credentials":{"access_token":"siwc-access","auth_mode":"siwc","client_id":"issued-client"}}`,
		))
		req.Header.Set("Content-Type", "application/json")
		router.ServeHTTP(rec, req)

		require.Equal(t, http.StatusBadRequest, rec.Code)
		require.Equal(t, "OPENAI_SIWC_SPARK_SHADOW_CONFLICT", gjson.GetBytes(rec.Body.Bytes(), "reason").String())
	})

	t.Run("POST shadow on SIWC parent returns 400 OPENAI_SIWC_SPARK_SHADOW_CONFLICT", func(t *testing.T) {
		stub := newStubAdminService()
		stub.createSparkShadowErr = conflictErr
		oauthHandler := NewOpenAIOAuthHandler(nil, stub, nil, nil)
		router := gin.New()
		router.POST("/accounts/:id/shadow", oauthHandler.CreateShadow)

		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/accounts/7/shadow", strings.NewReader(`{"name":"spark-child","concurrency":1}`))
		req.Header.Set("Content-Type", "application/json")
		router.ServeHTTP(rec, req)

		require.Equal(t, http.StatusBadRequest, rec.Code)
		require.Equal(t, "OPENAI_SIWC_SPARK_SHADOW_CONFLICT", gjson.GetBytes(rec.Body.Bytes(), "reason").String())
	})
}

func TestSIWCSpecHandlerExchangeCodePropagatesValidationErrors(t *testing.T) {
	// spec §4/§6: handler generate/exchange endpoints surface structured SIWC
	// validation reasons for invalid flow, bad callbacks, and invalid grants.
	gin.SetMode(gin.TestMode)
	client := &siwcHandlerOAuthClient{}
	oauthService := service.NewOpenAIOAuthService(nil, client)
	t.Cleanup(oauthService.Stop)
	handler := NewOpenAIOAuthHandler(oauthService, newStubAdminService(), nil, nil)

	router := gin.New()
	router.POST("/generate", handler.GenerateAuthURL)
	router.POST("/exchange", handler.ExchangeCode)

	genInvalid := httptest.NewRecorder()
	genInvalidReq := httptest.NewRequest(http.MethodPost, "/generate", strings.NewReader(`{"flow":"unknown"}`))
	genInvalidReq.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(genInvalid, genInvalidReq)
	require.Equal(t, http.StatusBadRequest, genInvalid.Code)
	require.Equal(t, "OPENAI_OAUTH_FLOW_INVALID", gjson.GetBytes(genInvalid.Body.Bytes(), "reason").String())

	newSession := func(t *testing.T) (sessionID, state, nonce string) {
		t.Helper()
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/generate", strings.NewReader(`{"flow":"siwc"}`))
		req.Header.Set("Content-Type", "application/json")
		router.ServeHTTP(rec, req)
		require.Equal(t, http.StatusOK, rec.Code)
		var resp struct {
			Data struct {
				AuthURL   string `json:"auth_url"`
				SessionID string `json:"session_id"`
			} `json:"data"`
		}
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &resp))
		u, err := url.Parse(resp.Data.AuthURL)
		require.NoError(t, err)
		return resp.Data.SessionID, u.Query().Get("state"), u.Query().Get("nonce")
	}

	cases := []struct {
		name       string
		build      func(sessionID, state, nonce string) string
		token      func(nonce string) *openai.TokenResponse
		wantStatus int
		wantReason string
	}{
		{
			name: "access denied callback",
			build: func(sid, state, _ string) string {
				cb := openai.SIWCRedirectURI + "?error=access_denied&state=" + url.QueryEscape(state)
				return `{"session_id":"` + sid + `","code":"` + cb + `"}`
			},
			wantStatus: http.StatusBadRequest,
			wantReason: "OPENAI_SIWC_ACCESS_DENIED",
		},
		{
			name: "dynamic bootstrap client rejected",
			build: func(sid, state, _ string) string {
				cb := openai.SIWCRedirectURI + "?code=auth-code&state=" + url.QueryEscape(state) + "&client_id=" + openai.SIWCDynamicClientID
				return `{"session_id":"` + sid + `","code":"` + cb + `"}`
			},
			wantStatus: http.StatusBadRequest,
			wantReason: "OPENAI_SIWC_CLIENT_ID_REQUIRED",
		},
		{
			name: "nonce mismatch rejected",
			build: func(sid, state, _ string) string {
				cb := openai.SIWCRedirectURI + "?code=auth-code&state=" + url.QueryEscape(state) + "&client_id=issued-client"
				return `{"session_id":"` + sid + `","code":"` + cb + `"}`
			},
			token: func(_ string) *openai.TokenResponse {
				return &openai.TokenResponse{
					AccessToken:  "at",
					RefreshToken: "rt",
					IDToken:      siwcTestJWT(t, "wrong-nonce", "issued-client"),
					ExpiresIn:    3600,
					Scope:        openai.SIWCScope,
				}
			},
			wantStatus: http.StatusBadGateway,
			wantReason: "OPENAI_SIWC_NONCE_INVALID",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			sid, state, nonce := newSession(t)
			if tc.token != nil {
				client.token = tc.token(nonce)
			}
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodPost, "/exchange", strings.NewReader(tc.build(sid, state, nonce)))
			req.Header.Set("Content-Type", "application/json")
			router.ServeHTTP(rec, req)
			require.Equal(t, tc.wantStatus, rec.Code)
			require.Equal(t, tc.wantReason, gjson.GetBytes(rec.Body.Bytes(), "reason").String())
		})
	}
}
