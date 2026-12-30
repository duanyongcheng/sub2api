package service

import (
	"context"
	"crypto/subtle"
	"net/http"
	"net/url"
	"strings"
	"time"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/Wei-Shaw/sub2api/internal/pkg/openai"
)

// MergeOpenAIOAuthCredentials applies protocol metadata atomically during
// re-authentication and removes stale SIWC fields when returning to Codex.
func MergeOpenAIOAuthCredentials(existing, incoming map[string]any) map[string]any {
	merged := make(map[string]any, len(existing)+len(incoming))
	for key, value := range existing {
		merged[key] = value
	}
	for key, value := range incoming {
		if IsSensitiveCredentialKey(key) {
			if text, ok := value.(string); ok && strings.TrimSpace(text) == "" {
				continue
			}
		}
		merged[key] = value
	}
	incomingAuthMode := strings.TrimSpace(codexCredentialString(incoming, "auth_mode"))
	incomingReplacesAuth := openAIOAuthIncomingReplacesAuth(incoming)
	if strings.EqualFold(incomingAuthMode, OpenAIAuthModeSIWC) {
		purgeOpenAICrossProtocolCredentials(merged)
		merged["auth_mode"] = OpenAIAuthModeSIWC
		if clientID := strings.TrimSpace(codexCredentialString(incoming, "client_id")); clientID != "" {
			merged["client_id"] = clientID
		}
		if scope := strings.TrimSpace(codexCredentialString(incoming, "scope")); scope != "" {
			merged["scope"] = scope
		}
		if deviceID := strings.TrimSpace(codexCredentialString(incoming, "device_id")); deviceID != "" {
			merged["device_id"] = deviceID
		}
		return merged
	}
	if incomingReplacesAuth && incomingAuthMode == "" {
		existingAuthMode := strings.TrimSpace(codexCredentialString(existing, "auth_mode"))
		delete(merged, "auth_mode")
		delete(merged, "scope")
		delete(merged, "device_id")
		purgeOpenAICrossProtocolCredentials(merged)
		if existingAuthMode != "" || strings.TrimSpace(codexCredentialString(existing, "client_id")) != "" {
			clientID := strings.TrimSpace(codexCredentialString(incoming, "client_id"))
			if clientID == "" {
				clientID = openai.ClientID
			}
			merged["client_id"] = clientID
		}
		return merged
	}
	if incomingReplacesAuth && strings.EqualFold(strings.TrimSpace(codexCredentialString(existing, "auth_mode")), OpenAIAuthModeSIWC) {
		delete(merged, "auth_mode")
		delete(merged, "scope")
		delete(merged, "device_id")
		purgeOpenAICrossProtocolCredentials(merged)
		clientID := strings.TrimSpace(codexCredentialString(incoming, "client_id"))
		if clientID == "" {
			clientID = openai.ClientID
		}
		merged["client_id"] = clientID
	}
	return merged
}

// MergeOpenAIOAuthCredentialsForUpdate preserves full-object PUT deletion
// semantics while retaining SIWC protocol metadata for token-free config edits.
func MergeOpenAIOAuthCredentialsForUpdate(existing, incoming map[string]any) map[string]any {
	merged := MergePreservingSensitiveCreds(existing, incoming)
	incomingAuthMode := strings.TrimSpace(codexCredentialString(incoming, "auth_mode"))
	incomingReplacesAuth := openAIOAuthIncomingReplacesAuth(incoming)
	existingSIWC := strings.EqualFold(strings.TrimSpace(codexCredentialString(existing, "auth_mode")), OpenAIAuthModeSIWC)

	if strings.EqualFold(incomingAuthMode, OpenAIAuthModeSIWC) {
		purgeOpenAICrossProtocolCredentials(merged)
		merged["auth_mode"] = OpenAIAuthModeSIWC
		copyOpenAISIWCProtocolKey(merged, incoming, "client_id")
		copyOpenAISIWCProtocolKey(merged, incoming, "scope")
		copyOpenAISIWCProtocolKey(merged, incoming, "device_id")
		return merged
	}

	if existingSIWC && !incomingReplacesAuth && incomingAuthMode == "" {
		for _, key := range []string{"auth_mode", "client_id", "scope", "device_id"} {
			if value, ok := existing[key]; ok {
				merged[key] = value
			}
		}
		return merged
	}

	if existingSIWC && incomingReplacesAuth {
		delete(merged, "auth_mode")
		delete(merged, "scope")
		delete(merged, "device_id")
		clientID := strings.TrimSpace(codexCredentialString(incoming, "client_id"))
		if clientID == "" {
			clientID = openai.ClientID
		}
		merged["client_id"] = clientID
	}
	if (incomingReplacesAuth || incomingAuthMode != "") && !strings.EqualFold(incomingAuthMode, OpenAIAuthModeAgentIdentity) {
		purgeOpenAICrossProtocolCredentials(merged)
	}
	return merged
}

func openAIOAuthIncomingReplacesAuth(incoming map[string]any) bool {
	incomingAuthMode := strings.TrimSpace(codexCredentialString(incoming, "auth_mode"))
	return strings.TrimSpace(codexCredentialString(incoming, "access_token")) != "" ||
		strings.TrimSpace(codexCredentialString(incoming, "refresh_token")) != "" ||
		(incomingAuthMode != "" && !strings.EqualFold(incomingAuthMode, OpenAIAuthModeSIWC))
}

func copyOpenAISIWCProtocolKey(target, incoming map[string]any, key string) {
	if value := strings.TrimSpace(codexCredentialString(incoming, key)); value != "" {
		target[key] = value
	}
}

func purgeOpenAICrossProtocolCredentials(credentials map[string]any) {
	for _, key := range []string{"openai_auth_mode", "token_type", "agent_runtime_id", "agent_private_key", "task_id"} {
		delete(credentials, key)
	}
}

func codexCredentialString(credentials map[string]any, key string) string {
	if credentials == nil {
		return ""
	}
	value, ok := credentials[key]
	if !ok {
		return ""
	}
	if text, ok := value.(string); ok {
		return text
	}
	return ""
}

func (s *OpenAIOAuthService) parseSIWCCallback(input *OpenAIExchangeCodeInput, session *openai.OAuthSession) (string, string, error) {
	code := strings.TrimSpace(input.Code)
	state := strings.TrimSpace(input.State)
	clientID := strings.TrimSpace(input.ClientID)
	if input.RedirectURI != "" && input.RedirectURI != session.RedirectURI {
		return "", "", infraerrors.BadRequest("OPENAI_SIWC_CALLBACK_INVALID", "SIWC redirect_uri does not match the authorization session")
	}
	if strings.Contains(code, "://") {
		callback, err := url.Parse(code)
		expected, expectedErr := url.Parse(session.RedirectURI)
		if err != nil || expectedErr != nil || callback.User != nil || callback.Opaque != "" || callback.Fragment != "" ||
			callback.Scheme != expected.Scheme || !strings.EqualFold(callback.Host, expected.Host) || callback.Path != expected.Path {
			return "", "", infraerrors.BadRequest("OPENAI_SIWC_CALLBACK_INVALID", "SIWC callback URL does not match the authorization session")
		}
		values, err := url.ParseQuery(callback.RawQuery)
		if err != nil {
			return "", "", infraerrors.BadRequest("OPENAI_SIWC_CALLBACK_INVALID", "invalid SIWC callback query")
		}
		for _, key := range []string{"code", "state", "client_id", "error"} {
			if len(values[key]) > 1 {
				return "", "", infraerrors.BadRequest("OPENAI_SIWC_CALLBACK_INVALID", "duplicate SIWC callback parameter")
			}
		}
		if values.Get("error") != "" {
			return "", "", infraerrors.BadRequest("OPENAI_SIWC_ACCESS_DENIED", "SIWC authorization was not completed")
		}
		callbackState, callbackClientID := strings.TrimSpace(values.Get("state")), strings.TrimSpace(values.Get("client_id"))
		if (state != "" && state != callbackState) || (clientID != "" && clientID != callbackClientID) {
			return "", "", infraerrors.BadRequest("OPENAI_SIWC_CALLBACK_INVALID", "SIWC callback fields disagree")
		}
		code, state, clientID = strings.TrimSpace(values.Get("code")), callbackState, callbackClientID
	}
	if state == "" || subtle.ConstantTimeCompare([]byte(state), []byte(session.State)) != 1 {
		return "", "", infraerrors.BadRequest("OPENAI_OAUTH_INVALID_STATE", "invalid oauth state")
	}
	if code == "" {
		return "", "", infraerrors.BadRequest("OPENAI_SIWC_CODE_REQUIRED", "SIWC authorization code is required")
	}
	if clientID == "" || strings.EqualFold(clientID, openai.SIWCDynamicClientID) {
		return "", "", infraerrors.BadRequest("OPENAI_SIWC_CLIENT_ID_REQUIRED", "SIWC requires the issued client_id")
	}
	return code, clientID, nil
}

func (s *OpenAIOAuthService) exchangeSIWCCode(ctx context.Context, input *OpenAIExchangeCodeInput, session *openai.OAuthSession) (*OpenAITokenInfo, error) {
	code, clientID, err := s.parseSIWCCallback(input, session)
	if err != nil {
		return nil, err
	}
	client, ok := s.oauthClient.(OpenAISIWCOAuthClient)
	if !ok {
		return nil, infraerrors.New(http.StatusServiceUnavailable, "OPENAI_SIWC_UNAVAILABLE", "SIWC OAuth is unavailable")
	}
	proxyURL := session.ProxyURL
	if input.ProxyID != nil {
		proxy, proxyErr := s.proxyRepo.GetByID(ctx, *input.ProxyID)
		if proxyErr != nil {
			return nil, infraerrors.Newf(http.StatusBadRequest, "OPENAI_OAUTH_PROXY_NOT_FOUND", "proxy not found: %v", proxyErr)
		}
		if proxy != nil {
			proxyURL = proxy.URL()
		}
	}
	token, err := client.ExchangeSIWCCode(ctx, code, session.CodeVerifier, session.RedirectURI, proxyURL, clientID)
	if err != nil {
		return nil, err
	}
	if err := openai.ValidateSIWCTokenResponse(token, true); err != nil {
		return nil, infraerrors.New(http.StatusBadGateway, "OPENAI_SIWC_GRANT_INVALID", err.Error())
	}
	claims, err := openai.ParseIDToken(token.IDToken)
	if err != nil || claims == nil || session.Nonce == "" || subtle.ConstantTimeCompare([]byte(claims.Nonce), []byte(session.Nonce)) != 1 {
		return nil, infraerrors.New(http.StatusBadGateway, "OPENAI_SIWC_NONCE_INVALID", "SIWC ID token does not match the authorization nonce")
	}
	if !containsString(claims.Aud, clientID) {
		return nil, infraerrors.New(http.StatusBadGateway, "OPENAI_SIWC_AUDIENCE_INVALID", "SIWC ID token audience does not match the issued client_id")
	}
	s.sessionStore.Delete(input.SessionID)
	return siwcTokenInfo(token, clientID, session.DeviceID), nil
}

func (s *OpenAIOAuthService) refreshSIWCAccountToken(ctx context.Context, account *Account, proxyURL string) (*OpenAITokenInfo, error) {
	clientID := strings.TrimSpace(account.GetCredential("client_id"))
	refreshToken := strings.TrimSpace(account.GetCredential("refresh_token"))
	if clientID == "" || strings.EqualFold(clientID, openai.SIWCDynamicClientID) || refreshToken == "" {
		return nil, infraerrors.BadRequest("OPENAI_SIWC_CREDENTIALS_MISSING", "SIWC requires its issued client_id and refresh_token")
	}
	client, ok := s.oauthClient.(OpenAISIWCOAuthClient)
	if !ok {
		return nil, infraerrors.New(http.StatusServiceUnavailable, "OPENAI_SIWC_UNAVAILABLE", "SIWC OAuth is unavailable")
	}
	token, err := client.RefreshSIWCToken(ctx, refreshToken, proxyURL, clientID)
	if err != nil {
		return nil, err
	}
	if err := openai.ValidateSIWCTokenResponse(token, false); err != nil {
		return nil, infraerrors.New(http.StatusBadGateway, "OPENAI_SIWC_GRANT_INVALID", err.Error())
	}
	info := siwcTokenInfo(token, clientID, account.GetCredential("device_id"))
	return info, nil
}

func siwcTokenInfo(token *openai.TokenResponse, clientID, deviceID string) *OpenAITokenInfo {
	info := &OpenAITokenInfo{
		AccessToken: token.AccessToken, RefreshToken: token.RefreshToken, IDToken: token.IDToken,
		ExpiresIn: token.ExpiresIn, ExpiresAt: time.Now().Unix() + token.ExpiresIn,
		ClientID: clientID, AuthMode: OpenAIAuthModeSIWC, Scope: token.Scope, DeviceID: deviceID,
	}
	if claims, err := openai.ParseIDToken(token.IDToken); err == nil {
		fillOpenAITokenInfoFromClaims(info, claims)
	}
	fillMissingOpenAITokenInfoFromAccessToken(info, token.AccessToken)
	return info
}

func fillMissingOpenAITokenInfoFromAccessToken(info *OpenAITokenInfo, accessToken string) {
	if info == nil || strings.TrimSpace(accessToken) == "" {
		return
	}
	claims, err := openai.DecodeIDToken(accessToken)
	if err != nil {
		return
	}
	fillOpenAITokenInfoFromClaims(info, claims)
}

func fillOpenAITokenInfoFromClaims(info *OpenAITokenInfo, claims *openai.IDTokenClaims) {
	if info == nil || claims == nil {
		return
	}
	user := claims.GetUserInfo()
	if info.Email == "" {
		info.Email = user.Email
	}
	if info.ChatGPTAccountID == "" {
		info.ChatGPTAccountID = user.ChatGPTAccountID
	}
	if info.ChatGPTUserID == "" {
		info.ChatGPTUserID = user.ChatGPTUserID
	}
	if info.OrganizationID == "" {
		info.OrganizationID = user.OrganizationID
	}
	if info.OrganizationID == "" && claims.OpenAIAuth != nil {
		info.OrganizationID = claims.OpenAIAuth.POID
	}
	if info.ChatGPTUserID == "" && claims.OpenAIAuth != nil {
		info.ChatGPTUserID = claims.OpenAIAuth.UserID
	}
	if info.PlanType == "" {
		info.PlanType = user.PlanType
	}
}

func containsString(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}
