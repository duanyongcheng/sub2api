package repository

import (
	"context"
	"net/http"
	"net/url"
	"strings"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/Wei-Shaw/sub2api/internal/pkg/openai"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/tidwall/gjson"
)

var _ service.OpenAISIWCOAuthClient = (*openaiOAuthService)(nil)

func (s *openaiOAuthService) ExchangeSIWCCode(ctx context.Context, code, codeVerifier, redirectURI, proxyURL, clientID string) (*openai.TokenResponse, error) {
	form := url.Values{
		"grant_type":    {"authorization_code"},
		"client_id":     {strings.TrimSpace(clientID)},
		"code":          {code},
		"code_verifier": {codeVerifier},
		"redirect_uri":  {redirectURI},
		"resource":      {openai.SIWCResource},
	}
	return s.requestSIWCToken(ctx, form, proxyURL, true)
}

func (s *openaiOAuthService) RefreshSIWCToken(ctx context.Context, refreshToken, proxyURL, clientID string) (*openai.TokenResponse, error) {
	form := url.Values{
		"grant_type":    {"refresh_token"},
		"client_id":     {strings.TrimSpace(clientID)},
		"refresh_token": {refreshToken},
		"resource":      {openai.SIWCResource},
	}
	return s.requestSIWCToken(ctx, form, proxyURL, false)
}

func (s *openaiOAuthService) requestSIWCToken(ctx context.Context, form url.Values, proxyURL string, requireIDToken bool) (*openai.TokenResponse, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	clientID := strings.TrimSpace(form.Get("client_id"))
	if clientID == "" || strings.EqualFold(clientID, openai.SIWCDynamicClientID) {
		return nil, infraerrors.BadRequest("OPENAI_SIWC_CLIENT_ID_REQUIRED", "SIWC requires the issued client_id")
	}
	client, err := createOpenAIReqClient(proxyURL)
	if err != nil {
		return nil, infraerrors.Newf(http.StatusBadGateway, "OPENAI_OAUTH_CLIENT_INIT_FAILED", "create HTTP client: %v", err)
	}
	endpoint := strings.TrimSpace(s.siwcTokenURL)
	if endpoint == "" {
		endpoint = openai.SIWCTokenURL
	}
	var token openai.TokenResponse
	resp, err := client.R().SetContext(ctx).
		SetHeader("User-Agent", openai.SIWCAgentNameHint).
		SetHeader("Accept", "application/json").
		SetFormDataFromValues(form).SetSuccessResult(&token).Post(endpoint)
	if err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return nil, ctxErr
		}
		if shouldReturnOpenAINoProxyHint(ctx, proxyURL, err) {
			return nil, newOpenAINoProxyHintError(err)
		}
		return nil, infraerrors.Newf(http.StatusBadGateway, "OPENAI_OAUTH_REQUEST_FAILED", "SIWC token request failed: %v", err)
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if !resp.IsSuccessState() {
		code := safeSIWCOAuthErrorCode(resp.String())
		return nil, infraerrors.Newf(http.StatusBadGateway, "OPENAI_SIWC_TOKEN_FAILED", "SIWC token request failed: status %d, code %s", resp.StatusCode, code)
	}
	if err := openai.ValidateSIWCTokenResponse(&token, requireIDToken); err != nil {
		return nil, infraerrors.New(http.StatusBadGateway, "OPENAI_SIWC_GRANT_INVALID", err.Error())
	}
	return &token, nil
}

func safeSIWCOAuthErrorCode(raw string) string {
	for _, path := range []string{"error.code", "error"} {
		value := gjson.Get(raw, path)
		if value.Type != gjson.String {
			continue
		}
		code := strings.TrimSpace(value.String())
		switch code {
		case "invalid_grant", "invalid_client", "invalid_request", "unauthorized_client", "unsupported_grant_type", "invalid_scope", "access_denied", "temporarily_unavailable", "invalid_refresh_token", "token_expired", "refresh_token_reused", "refresh_token_invalidated", "app_session_terminated":
			return code
		}
	}
	return "oauth_error"
}
