package admin

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/openai"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

var siwcSwitchCodexOnlyKeys = []string{
	"privacy_mode",
	"openai_responses_flatten_namespaces",
	"codex_image_generation_bridge",
	"codex_image_generation_bridge_enabled",
	"codex_image_generation_explicit_tool_policy",
	"codex_video_read_bridge",
	"codex_video_read_bridge_enabled",
	"codex_cli_only",
	"codex_cli_only_allow_app_server",
	"codex_request_compression",
	"codex_fingerprint_mode",
	"codex_fingerprint_seed",
}

func siwcSwitchStoredExtra() map[string]any {
	extra := map[string]any{"base_rpm": 10, "codex_5h_used_percent": 40.0}
	for _, key := range siwcSwitchCodexOnlyKeys {
		extra[key] = true
	}
	return extra
}

func requireSIWCSwitchExtraClean(t *testing.T, extra map[string]any) {
	t.Helper()
	for _, key := range siwcSwitchCodexOnlyKeys {
		require.NotContains(t, extra, key)
	}
}

type siwcSwitchTokenInvalidator struct{ ids []int64 }

func (i *siwcSwitchTokenInvalidator) InvalidateToken(_ context.Context, account *service.Account) error {
	i.ids = append(i.ids, account.ID)
	return nil
}

// siwcSwitchAdminService emulates the persisted state transitions the
// handlers depend on: GetAccount returns the stored account and UpdateAccount
// applies the real credential merge used by adminServiceImpl.
type siwcSwitchAdminService struct {
	*stubAdminService
	stored        *service.Account
	extraUpdates  []map[string]any
	clearErrorIDs []int64
}

func (s *siwcSwitchAdminService) GetAccount(context.Context, int64) (*service.Account, error) {
	if s.stored == nil {
		return nil, errors.New("not found")
	}
	copied := *s.stored
	return &copied, nil
}

func (s *siwcSwitchAdminService) UpdateAccount(ctx context.Context, id int64, input *service.UpdateAccountInput) (*service.Account, error) {
	_, _ = s.stubAdminService.UpdateAccount(ctx, id, input)
	updated := *s.stored
	if len(input.Credentials) > 0 {
		updated.Credentials = service.MergeOpenAIOAuthCredentialsForUpdate(s.stored.Credentials, input.Credentials)
	}
	return &updated, nil
}

func (s *siwcSwitchAdminService) UpdateAccountExtra(_ context.Context, _ int64, updates map[string]any) error {
	s.extraUpdates = append(s.extraUpdates, updates)
	return nil
}

func (s *siwcSwitchAdminService) ClearAccountError(_ context.Context, id int64) (*service.Account, error) {
	s.clearErrorIDs = append(s.clearErrorIDs, id)
	return nil, nil
}

func newSIWCSwitchStoredCodex() *service.Account {
	return &service.Account{
		ID: 5, Platform: service.PlatformOpenAI, Type: service.AccountTypeOAuth, Status: service.StatusActive,
		Credentials: map[string]any{
			"access_token": "codex-access", "refresh_token": "codex-refresh", "client_id": openai.ClientID,
			"chatgpt_account_id": "acct-1", "organization_id": "org-old",
			"subscription_expires_at": "2027-01-01T00:00:00Z", "chatgpt_account_is_fedramp": true,
		},
		Extra: siwcSwitchStoredExtra(),
	}
}

func TestApplyOAuthCredentialsSIWCSwitchFiltersExtraAndStaleSubject(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc := &siwcSwitchAdminService{stubAdminService: newStubAdminService(), stored: newSIWCSwitchStoredCodex()}
	invalidator := &siwcSwitchTokenInvalidator{}
	h := &AccountHandler{adminService: svc, tokenCacheInvalidator: invalidator}
	router := gin.New()
	router.POST("/accounts/:id/apply-oauth-credentials", h.ApplyOAuthCredentials)

	body := `{"type":"oauth","credentials":{"access_token":"siwc-access","refresh_token":"siwc-refresh","auth_mode":"siwc","client_id":"issued-client","scope":"openid chatgpt.tokens.use.direct","chatgpt_account_id":"acct-1"},"extra":{"privacy_mode":"training_off","codex_cli_only":true,"base_rpm":20}}`
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/accounts/5/apply-oauth-credentials", strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(recorder, request)

	require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
	credentials := svc.lastUpdateAccountInput.Credentials
	require.Equal(t, service.OpenAIAuthModeSIWC, credentials["auth_mode"])
	for _, key := range []string{"subscription_expires_at", "chatgpt_account_is_fedramp", "organization_id"} {
		require.NotContains(t, credentials, key)
	}
	require.Len(t, svc.extraUpdates, 1)
	requireSIWCSwitchExtraClean(t, svc.extraUpdates[0])
	require.Equal(t, float64(20), svc.extraUpdates[0]["base_rpm"])
	require.Equal(t, []int64{5}, svc.clearErrorIDs)
	require.Equal(t, []int64{5}, invalidator.ids)
}

func TestUpdateAccountInvalidatesTokenOnlyWhenGrantReplaced(t *testing.T) {
	gin.SetMode(gin.TestMode)
	cases := []struct {
		name       string
		body       string
		invalidate bool
	}{
		{"token replaced", `{"credentials":{"access_token":"new-access","refresh_token":"new-refresh"}}`, true},
		{"auth_mode switched", `{"credentials":{"auth_mode":"siwc","client_id":"issued-client","scope":"openid chatgpt.tokens.use.direct"}}`, true},
		{"config only", `{"credentials":{"model_mapping":{"a":"b"},"chatgpt_account_id":"acct-1","client_id":"app_EMoamEEZ73f0CkXaXp7hrann"}}`, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			svc := &siwcSwitchAdminService{stubAdminService: newStubAdminService(), stored: newSIWCSwitchStoredCodex()}
			invalidator := &siwcSwitchTokenInvalidator{}
			h := &AccountHandler{adminService: svc, tokenCacheInvalidator: invalidator}
			router := gin.New()
			router.PUT("/accounts/:id", h.Update)
			recorder := httptest.NewRecorder()
			request := httptest.NewRequest(http.MethodPut, "/accounts/5", strings.NewReader(tc.body))
			request.Header.Set("Content-Type", "application/json")
			router.ServeHTTP(recorder, request)
			require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
			if tc.invalidate {
				require.Equal(t, []int64{5}, invalidator.ids)
			} else {
				require.Empty(t, invalidator.ids)
			}
		})
	}
}

func siwcSwitchImportEntry(t *testing.T) codexImportEntry {
	return codexImportEntry{Index: 1, Value: map[string]any{
		"access_token":  buildCodexAccessToken(t, "acct-1", "user-1", time.Now().Add(time.Hour)),
		"refresh_token": "siwc-refresh",
		"auth_mode":     "siwc",
		"client_id":     "issued-client",
		"scope":         openai.SIWCScope,
	}}
}

func siwcSwitchImportAccount() service.Account {
	account := *newSIWCSwitchStoredCodex()
	account.Credentials["chatgpt_user_id"] = "user-1"
	return account
}

type siwcSwitchImportService struct {
	*codexImportMemoryAdminService
	clearErrorIDs []int64
}

func (s *siwcSwitchImportService) ClearAccountError(ctx context.Context, id int64) (*service.Account, error) {
	s.clearErrorIDs = append(s.clearErrorIDs, id)
	return s.GetAccount(ctx, id)
}

func TestImportCodexSessionsSIWCSwitchPurgesExtraAndClearsError(t *testing.T) {
	svc := &siwcSwitchImportService{codexImportMemoryAdminService: newCodexImportMemoryAdminService([]service.Account{siwcSwitchImportAccount()})}
	invalidator := &siwcSwitchTokenInvalidator{}
	h := &AccountHandler{adminService: svc, tokenCacheInvalidator: invalidator}

	result, err := h.importCodexSessions(context.Background(), CodexSessionImportRequest{SkipDefaultGroupBind: boolPtr(true)}, []codexImportEntry{siwcSwitchImportEntry(t)})
	require.NoError(t, err)
	require.Equal(t, 1, result.Updated, "%+v", result)
	input := svc.updatedAccounts[0].input
	require.Equal(t, service.OpenAIAuthModeSIWC, input.Credentials["auth_mode"])
	requireSIWCSwitchExtraClean(t, input.Extra)
	require.Equal(t, 10, input.Extra["base_rpm"])
	require.Contains(t, input.Extra, "codex_5h_used_percent", "same ChatGPT account keeps quota")
	for _, key := range []string{"subscription_expires_at", "chatgpt_account_is_fedramp", "organization_id"} {
		require.NotContains(t, input.Credentials, key)
	}
	require.Equal(t, []int64{5}, svc.clearErrorIDs)
	require.Equal(t, []int64{5}, invalidator.ids)

	// Reverse import (siwc -> codex) also purges stale organization_id / fedramp.
	backToCodex := mergeCodexImportCredentials(
		map[string]any{
			"auth_mode": "siwc", "client_id": "issued-client", "scope": openai.SIWCScope,
			"chatgpt_account_id": "acct-1", "organization_id": "org-siwc", "chatgpt_account_is_fedramp": true,
		},
		map[string]any{"access_token": "codex-access", "refresh_token": "codex-refresh", "chatgpt_account_id": "acct-1"},
		&codexImportAccount{AccessToken: "codex-access", RefreshToken: "codex-refresh"},
	)
	require.NotContains(t, backToCodex, "auth_mode")
	require.NotContains(t, backToCodex, "organization_id")
	require.NotContains(t, backToCodex, "chatgpt_account_is_fedramp")
}

func TestImportCodexSessionsSameGrantDoesNotClearError(t *testing.T) {
	token := buildCodexAccessToken(t, "acct-1", "user-1", time.Now().Add(time.Hour))
	account := siwcSwitchImportAccount()
	account.Credentials["access_token"] = token
	svc := &siwcSwitchImportService{codexImportMemoryAdminService: newCodexImportMemoryAdminService([]service.Account{account})}
	h := &AccountHandler{adminService: svc}
	_, err := h.importCodexSessions(context.Background(), CodexSessionImportRequest{SkipDefaultGroupBind: boolPtr(true)}, []codexImportEntry{
		{Index: 1, Value: map[string]any{"access_token": token, "refresh_token": "codex-refresh"}},
	})
	require.NoError(t, err)
	require.Len(t, svc.updatedAccounts, 1)
	require.Empty(t, svc.clearErrorIDs)
	require.Contains(t, svc.updatedAccounts[0].input.Extra, "privacy_mode", "no protocol switch keeps Codex extra")
}

type siwcSwitchScopedService struct {
	*scopedCodexMemoryService
	clearErrorIDs []int64
}

func (s *siwcSwitchScopedService) ClearAccountError(ctx context.Context, id int64) (*service.Account, error) {
	s.clearErrorIDs = append(s.clearErrorIDs, id)
	return s.GetAccount(ctx, id)
}

func TestScopedCodexImportSIWCSwitchPurgesExtraAndClearsError(t *testing.T) {
	memory := &scopedCodexMemoryService{codexImportMemoryAdminService: newCodexImportMemoryAdminService([]service.Account{siwcSwitchImportAccount()})}
	svc := &siwcSwitchScopedService{scopedCodexMemoryService: memory}
	h := &AccountHandler{adminService: svc}
	req := scopedCodexSessionImportRequest{CodexSessionImportRequest: CodexSessionImportRequest{GroupIDs: []int64{1}}}

	result, err := h.importScopedCodexSessions(context.Background(), svc, req, []codexImportEntry{siwcSwitchImportEntry(t)})
	require.NoError(t, err)
	require.Equal(t, 1, result.Updated, "%+v", result)
	input := memory.updatedAccounts[0].input
	require.Equal(t, service.OpenAIAuthModeSIWC, input.Credentials["auth_mode"])
	requireSIWCSwitchExtraClean(t, input.Extra)
	require.Equal(t, 10, input.Extra["base_rpm"])
	require.NotContains(t, input.Credentials, "subscription_expires_at")
	require.Equal(t, []int64{5}, svc.clearErrorIDs)
}

type siwcSwitchRefreshClient struct {
	codexCalls []string
	siwcCalls  []string
}

func (c *siwcSwitchRefreshClient) ExchangeCode(context.Context, string, string, string, string, string) (*openai.TokenResponse, error) {
	return nil, errors.New("unused")
}

func (c *siwcSwitchRefreshClient) RefreshToken(context.Context, string, string) (*openai.TokenResponse, error) {
	return nil, errors.New("unused")
}

func (c *siwcSwitchRefreshClient) RefreshTokenWithClientID(_ context.Context, _ string, _ string, clientID string) (*openai.TokenResponse, error) {
	c.codexCalls = append(c.codexCalls, clientID)
	return nil, errors.New("codex refresh must not be used for SIWC")
}

func (c *siwcSwitchRefreshClient) ExchangeSIWCCode(context.Context, string, string, string, string, string) (*openai.TokenResponse, error) {
	return nil, errors.New("unused")
}

func (c *siwcSwitchRefreshClient) RefreshSIWCToken(_ context.Context, _ string, _ string, clientID string) (*openai.TokenResponse, error) {
	c.siwcCalls = append(c.siwcCalls, clientID)
	return &openai.TokenResponse{AccessToken: "siwc-access", RefreshToken: "siwc-refresh", ExpiresIn: 3600, Scope: openai.SIWCScope}, nil
}

func TestOpenAIRefreshTokenEndpointRoutesSIWC(t *testing.T) {
	gin.SetMode(gin.TestMode)
	cases := []struct {
		name       string
		body       string
		status     int
		contains   string
		siwcCalls  int
		codexCalls int
	}{
		{"siwc with issued client", `{"refresh_token":"rt","auth_mode":"siwc","client_id":"issued-client","device_id":"device-1"}`, http.StatusOK, `"auth_mode":"siwc"`, 1, 0},
		{"siwc without client", `{"refresh_token":"rt","auth_mode":"siwc"}`, http.StatusBadRequest, "OPENAI_SIWC_CLIENT_ID_REQUIRED", 0, 0},
		{"dynamic bootstrap client", `{"refresh_token":"rt","client_id":"dynamic_agent_client"}`, http.StatusBadRequest, "OPENAI_SIWC_CLIENT_ID_REQUIRED", 0, 0},
		{"unknown auth mode", `{"refresh_token":"rt","auth_mode":"bogus"}`, http.StatusBadRequest, "OPENAI_REFRESH_AUTH_MODE_UNSUPPORTED", 0, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			client := &siwcSwitchRefreshClient{}
			oauthService := service.NewOpenAIOAuthService(nil, client)
			defer oauthService.Stop()
			handler := NewOpenAIOAuthHandler(oauthService, newStubAdminService(), nil, nil)
			router := gin.New()
			router.POST("/refresh-token", handler.RefreshToken)
			recorder := httptest.NewRecorder()
			request := httptest.NewRequest(http.MethodPost, "/refresh-token", strings.NewReader(tc.body))
			request.Header.Set("Content-Type", "application/json")
			router.ServeHTTP(recorder, request)
			require.Equal(t, tc.status, recorder.Code, recorder.Body.String())
			require.Contains(t, recorder.Body.String(), tc.contains)
			require.Len(t, client.siwcCalls, tc.siwcCalls)
			require.Len(t, client.codexCalls, tc.codexCalls)
		})
	}
}
