package admin

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/openai"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type siwcHandlerOAuthClient struct {
	token *openai.TokenResponse
}

func (c *siwcHandlerOAuthClient) ExchangeCode(context.Context, string, string, string, string, string) (*openai.TokenResponse, error) {
	return nil, nil
}

func (c *siwcHandlerOAuthClient) RefreshToken(context.Context, string, string) (*openai.TokenResponse, error) {
	return nil, nil
}

func (c *siwcHandlerOAuthClient) RefreshTokenWithClientID(context.Context, string, string, string) (*openai.TokenResponse, error) {
	return nil, nil
}

func (c *siwcHandlerOAuthClient) ExchangeSIWCCode(context.Context, string, string, string, string, string) (*openai.TokenResponse, error) {
	return c.token, nil
}

func (c *siwcHandlerOAuthClient) RefreshSIWCToken(context.Context, string, string, string) (*openai.TokenResponse, error) {
	return c.token, nil
}

func siwcTestJWT(t *testing.T, nonce, audience string) string {
	t.Helper()
	header := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"none","typ":"JWT"}`))
	payload, err := json.Marshal(map[string]any{
		"aud":   audience,
		"nonce": nonce,
		"exp":   time.Now().Add(time.Hour).Unix(),
		"email": "siwc@example.com",
	})
	require.NoError(t, err)
	encodedPayload := base64.RawURLEncoding.EncodeToString(payload)
	return header + "." + encodedPayload + ".signature"
}

func TestOpenAISIWCOAuthHandlerGenerateAndExchangeCallback(t *testing.T) {
	gin.SetMode(gin.TestMode)
	client := &siwcHandlerOAuthClient{}
	oauthService := service.NewOpenAIOAuthService(nil, client)
	handler := NewOpenAIOAuthHandler(oauthService, newStubAdminService(), nil, nil)

	router := gin.New()
	router.POST("/generate", handler.GenerateAuthURL)
	router.POST("/exchange", handler.ExchangeCode)

	generateRecorder := httptest.NewRecorder()
	generateRequest := httptest.NewRequest(http.MethodPost, "/generate", strings.NewReader(`{"flow":"siwc"}`))
	generateRequest.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(generateRecorder, generateRequest)
	require.Equal(t, http.StatusOK, generateRecorder.Code)
	var generated struct {
		Data struct {
			AuthURL   string `json:"auth_url"`
			SessionID string `json:"session_id"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(generateRecorder.Body.Bytes(), &generated))
	require.NotEmpty(t, generated.Data.SessionID)
	authURL, err := url.Parse(generated.Data.AuthURL)
	require.NoError(t, err)
	require.Equal(t, openai.SIWCDynamicClientID, authURL.Query().Get("client_id"))
	require.NotEmpty(t, authURL.Query().Get("nonce"))
	state := authURL.Query().Get("state")
	nonce := authURL.Query().Get("nonce")
	issuedClientID := "issued-client-id"
	client.token = &openai.TokenResponse{
		AccessToken:  "access-token",
		RefreshToken: "refresh-token",
		IDToken:      siwcTestJWT(t, nonce, issuedClientID),
		ExpiresIn:    3600,
		Scope:        openai.SIWCScope,
	}

	callback := openai.SIWCRedirectURI + "?code=auth-code&state=" + url.QueryEscape(state) + "&client_id=" + url.QueryEscape(issuedClientID)
	exchangeRecorder := httptest.NewRecorder()
	exchangeBody := `{"session_id":"` + generated.Data.SessionID + `","code":"` + callback + `"}`
	exchangeRequest := httptest.NewRequest(http.MethodPost, "/exchange", strings.NewReader(exchangeBody))
	exchangeRequest.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(exchangeRecorder, exchangeRequest)
	require.Equal(t, http.StatusOK, exchangeRecorder.Code)
	require.Contains(t, exchangeRecorder.Body.String(), `"auth_mode":"siwc"`)
	require.Contains(t, exchangeRecorder.Body.String(), issuedClientID)
}

func TestNormalizeCodexImportEntrySIWCFieldsAndValidation(t *testing.T) {
	valid, err := normalizeCodexImportEntry(codexImportEntry{Index: 1, Value: map[string]any{
		"access_token":  "access-token",
		"refresh_token": "refresh-token",
		"auth_mode":     "siwc",
		"client_id":     "issued-client",
		"scope":         openai.SIWCScope,
		"device_id":     "device-id",
	}})
	require.NoError(t, err)
	require.Equal(t, service.OpenAIAuthModeSIWC, valid.Credentials["auth_mode"])
	require.Equal(t, "issued-client", valid.Credentials["client_id"])
	require.Equal(t, openai.SIWCScope, valid.Credentials["scope"])
	require.Equal(t, "device-id", valid.Credentials["device_id"])

	for _, clientID := range []string{"", openai.SIWCDynamicClientID} {
		_, err := normalizeCodexImportEntry(codexImportEntry{Index: 1, Value: map[string]any{
			"access_token": "access-token", "refresh_token": "refresh-token", "auth_mode": "siwc", "client_id": clientID,
		}})
		require.Error(t, err)
	}
	_, err = normalizeCodexImportEntry(codexImportEntry{Index: 1, Value: map[string]any{
		"access_token": "access-token", "refresh_token": "refresh-token", "auth_mode": "siwc", "client_id": "issued-client", "scope": "openid profile",
	}})
	require.Error(t, err)
}

func TestNormalizeCodexImportEntrySIWCRequiresDirectScope(t *testing.T) {
	for name, value := range map[string]map[string]any{
		"missing scope": {"access_token": "access-token", "refresh_token": "refresh-token", "auth_mode": "siwc", "client_id": "issued-client"},
		"blank scope":   {"access_token": "access-token", "refresh_token": "refresh-token", "auth_mode": "siwc", "client_id": "issued-client", "scope": "   "},
		"nested credentials without scope": {"access_token": "access-token", "refresh_token": "refresh-token", "credentials": map[string]any{
			"auth_mode": "siwc", "client_id": "issued-client",
		}},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := normalizeCodexImportEntry(codexImportEntry{Index: 1, Value: value})
			require.Error(t, err)
			require.Contains(t, err.Error(), openai.SIWCDirectTokenScope)
		})
	}

	// scope is read from every supported location.
	for name, value := range map[string]map[string]any{
		"top-level":   {"access_token": "access-token", "refresh_token": "refresh-token", "auth_mode": "siwc", "client_id": "issued-client", "scope": openai.SIWCScope},
		"credentials": {"access_token": "access-token", "refresh_token": "refresh-token", "credentials": map[string]any{"auth_mode": "siwc", "client_id": "issued-client", "scope": openai.SIWCScope}},
		"tokens":      {"tokens": map[string]any{"access_token": "access-token", "refresh_token": "refresh-token", "auth_mode": "siwc", "client_id": "issued-client", "scope": openai.SIWCScope}},
	} {
		t.Run("accepts "+name, func(t *testing.T) {
			item, err := normalizeCodexImportEntry(codexImportEntry{Index: 1, Value: value})
			require.NoError(t, err)
			require.Equal(t, service.OpenAIAuthModeSIWC, item.Credentials["auth_mode"])
			require.Equal(t, openai.SIWCScope, item.Credentials["scope"])
		})
	}
}

func TestMergeCodexImportCredentialsSIWCBidirectional(t *testing.T) {
	oldSIWC := map[string]any{
		"auth_mode": "siwc", "client_id": "issued-client", "scope": openai.SIWCScope, "device_id": "device-id",
		"refresh_token": "old-refresh",
	}
	codexItem := &codexImportAccount{RefreshToken: "new-refresh", AuthMode: "", ClientID: openai.ClientID}
	merged := mergeCodexImportCredentials(oldSIWC, map[string]any{
		"access_token": "new-access", "refresh_token": "new-refresh", "client_id": openai.ClientID,
	}, codexItem)
	require.NotContains(t, merged, "auth_mode")
	require.NotContains(t, merged, "scope")
	require.NotContains(t, merged, "device_id")
	require.Equal(t, openai.ClientID, merged["client_id"])

	newSIWC := &codexImportAccount{RefreshToken: "siwc-refresh", AuthMode: service.OpenAIAuthModeSIWC, ClientID: "issued-client", Scope: openai.SIWCScope, DeviceID: "device-id"}
	merged = mergeCodexImportCredentials(map[string]any{"client_id": openai.ClientID}, map[string]any{
		"access_token": "siwc-access", "refresh_token": "siwc-refresh", "auth_mode": "siwc",
	}, newSIWC)
	require.Equal(t, service.OpenAIAuthModeSIWC, merged["auth_mode"])
	require.Equal(t, "issued-client", merged["client_id"])
	require.Equal(t, openai.SIWCScope, merged["scope"])
	require.Equal(t, "device-id", merged["device_id"])
}

func newOpenAISwitchHandler(t *testing.T, account *service.Account) (*gin.Engine, *stubAdminService) {
	t.Helper()
	stub := newStubAdminService()
	stub.getAccountResult = account
	handler := NewAccountHandler(stub, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil)
	router := gin.New()
	router.POST("/accounts/:id/apply-oauth-credentials", handler.ApplyOAuthCredentials)
	return router, stub
}

func TestApplyOAuthCredentialsSwitchesOpenAIProtocols(t *testing.T) {
	t.Run("codex to siwc", func(t *testing.T) {
		router, stub := newOpenAISwitchHandler(t, &service.Account{
			ID:       1,
			Platform: service.PlatformOpenAI,
			Type:     service.AccountTypeOAuth,
			Credentials: map[string]any{
				"access_token":  "old-access",
				"refresh_token": "old-refresh",
				"client_id":     openai.ClientID,
			},
		})
		recorder := httptest.NewRecorder()
		request := httptest.NewRequest(http.MethodPost, "/accounts/1/apply-oauth-credentials", strings.NewReader(`{"type":"oauth","credentials":{"access_token":"siwc-access","refresh_token":"siwc-refresh","auth_mode":"siwc","client_id":"issued-client","scope":"openid chatgpt.tokens.use.direct","device_id":"device-1"}}`))
		request.Header.Set("Content-Type", "application/json")
		router.ServeHTTP(recorder, request)

		require.Equal(t, http.StatusOK, recorder.Code)
		require.Equal(t, 1, stub.updateAccountCalls)
		credentials := stub.lastUpdateAccountInput.Credentials
		require.Equal(t, service.OpenAIAuthModeSIWC, credentials["auth_mode"])
		require.Equal(t, "issued-client", credentials["client_id"])
		require.Equal(t, "openid chatgpt.tokens.use.direct", credentials["scope"])
		require.Equal(t, "device-1", credentials["device_id"])
	})

	t.Run("siwc to codex", func(t *testing.T) {
		router, stub := newOpenAISwitchHandler(t, &service.Account{
			ID:       1,
			Platform: service.PlatformOpenAI,
			Type:     service.AccountTypeOAuth,
			Credentials: map[string]any{
				"access_token":  "old-access",
				"refresh_token": "old-refresh",
				"auth_mode":     service.OpenAIAuthModeSIWC,
				"client_id":     "issued-client",
				"scope":         openai.SIWCScope,
				"device_id":     "device-1",
			},
		})
		recorder := httptest.NewRecorder()
		request := httptest.NewRequest(http.MethodPost, "/accounts/1/apply-oauth-credentials", strings.NewReader(`{"type":"oauth","credentials":{"access_token":"codex-access","refresh_token":"codex-refresh"}}`))
		request.Header.Set("Content-Type", "application/json")
		router.ServeHTTP(recorder, request)

		require.Equal(t, http.StatusOK, recorder.Code)
		credentials := stub.lastUpdateAccountInput.Credentials
		require.NotContains(t, credentials, "auth_mode")
		require.NotContains(t, credentials, "scope")
		require.NotContains(t, credentials, "device_id")
		require.Equal(t, openai.ClientID, credentials["client_id"])
	})
}
