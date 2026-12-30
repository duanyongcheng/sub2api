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
		if incomingReplacesAuth {
			// A fresh SIWC grant replaces the subject; never inherit the
			// previous grant's account / subscription attributes.
			PurgeOpenAIOAuthStaleSubjectCredentials(merged, existing, incoming)
		}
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
		PurgeOpenAIOAuthStaleSubjectCredentials(merged, existing, incoming)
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
		delete(merged, "scope")
		delete(merged, "device_id")
		if !strings.EqualFold(incomingAuthMode, OpenAIAuthModeAgentIdentity) && !isOpenAIPersonalAccessTokenAuthMode(incomingAuthMode) {
			delete(merged, "auth_mode")
			purgeOpenAICrossProtocolCredentials(merged)
			clientID := strings.TrimSpace(codexCredentialString(incoming, "client_id"))
			if clientID == "" {
				clientID = openai.ClientID
			}
			merged["client_id"] = clientID
		}
		PurgeOpenAIOAuthStaleSubjectCredentials(merged, existing, incoming)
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
		if incomingReplacesAuth {
			PurgeOpenAIOAuthStaleSubjectCredentials(merged, existing, incoming)
		}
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
	if (incomingReplacesAuth || incomingAuthMode != "") &&
		!strings.EqualFold(incomingAuthMode, OpenAIAuthModeAgentIdentity) &&
		!isOpenAIPersonalAccessTokenAuthMode(incomingAuthMode) {
		purgeOpenAICrossProtocolCredentials(merged)
	} else if isOpenAIPersonalAccessTokenAuthMode(incomingAuthMode) {
		for _, key := range []string{"agent_runtime_id", "agent_private_key", "task_id"} {
			delete(merged, key)
		}
	} else if strings.EqualFold(incomingAuthMode, OpenAIAuthModeAgentIdentity) {
		for _, key := range []string{"openai_auth_mode", "token_type"} {
			delete(merged, key)
		}
	}
	if incomingReplacesAuth {
		PurgeOpenAIOAuthStaleSubjectCredentials(merged, existing, incoming)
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
	for _, key := range []string{
		"openai_auth_mode",
		"token_type",
		"agent_runtime_id",
		"agent_private_key",
		"task_id",
		"chatgpt_account_is_fedramp",
	} {
		delete(credentials, key)
	}
}

// openAIOAuthStaleSubjectCredentialKeys are subject / subscription attributes
// derived from whichever ChatGPT grant was previously active. SIWC never
// produces subscription_expires_at (it skips accounts/check enrichment), and
// neither SIWC nor Codex guarantees that a replacement token will populate
// every optional claim (e.g. organization_id on a personal account, or
// id_token on an RT refresh). When switching protocols or re-binding to a
// different ChatGPT subject, any attribute the new grant did not supply itself
// belongs to the previous grant and must not survive.
var openAIOAuthStaleSubjectCredentialKeys = []string{
	"id_token",
	"chatgpt_account_id",
	"chatgpt_user_id",
	"organization_id",
	"plan_type",
	"subscription_expires_at",
}

func normalizeOpenAIAuthModeValue(credentials map[string]any) string {
	return strings.ToLower(strings.TrimSpace(codexCredentialString(credentials, "auth_mode")))
}

func openAIOAuthIncomingHasValue(incoming map[string]any, key string) bool {
	value, ok := incoming[key]
	if !ok || value == nil {
		return false
	}
	if text, isText := value.(string); isText {
		return strings.TrimSpace(text) != ""
	}
	return true
}

func openAIOAuthSubjectRebound(existing, incoming map[string]any, protocolChanged bool) bool {
	prevAccount := strings.TrimSpace(codexCredentialString(existing, "chatgpt_account_id"))
	nextAccount := strings.TrimSpace(codexCredentialString(incoming, "chatgpt_account_id"))
	if prevAccount != "" && nextAccount != "" && prevAccount != nextAccount {
		return true
	}
	if protocolChanged && prevAccount != "" && nextAccount == "" {
		return true
	}
	prevUser := strings.TrimSpace(codexCredentialString(existing, "chatgpt_user_id"))
	nextUser := strings.TrimSpace(codexCredentialString(incoming, "chatgpt_user_id"))
	return prevUser != "" && nextUser != "" && prevUser != nextUser
}

// PurgeOpenAIOAuthStaleSubjectCredentials drops, from merged, subject and
// subscription fields that belong to the previous grant rather than incoming.
// Call it only when incoming carries a replacement grant (re-auth / import),
// never for token-free config edits.
func PurgeOpenAIOAuthStaleSubjectCredentials(merged, existing, incoming map[string]any) {
	if len(merged) == 0 {
		return
	}
	if !openAIOAuthIncomingHasValue(incoming, "id_token") {
		delete(merged, "id_token")
	}
	if isOpenAISIWCCredentials(merged) && !openAIOAuthIncomingHasValue(incoming, "subscription_expires_at") {
		delete(merged, "subscription_expires_at")
	}
	protocolChanged := normalizeOpenAIAuthModeValue(existing) != normalizeOpenAIAuthModeValue(merged)
	subjectRebound := openAIOAuthSubjectRebound(existing, incoming, protocolChanged)
	if !protocolChanged && !subjectRebound {
		return
	}
	for _, key := range openAIOAuthStaleSubjectCredentialKeys {
		if !openAIOAuthIncomingHasValue(incoming, key) {
			delete(merged, key)
		}
	}
	if subjectRebound && !openAIOAuthIncomingHasValue(incoming, "email") {
		delete(merged, "email")
	}
}

// openAICodexOnlyExtraKeys are extra settings honoured only by the Codex
// (chatgpt.com backend) protocol. privacy_mode is the result of the Codex-only
// training opt-out call, which SIWC accounts skip, so a stale value would show
// a privacy badge that no longer reflects anything.
var openAICodexOnlyExtraKeys = []string{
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
	codexFingerprintSeedExtraKey,
}

// ChatGPT subscription quota snapshots are keyed to one chatgpt_account_id.
var (
	openAIQuotaSnapshotExtraKeyPrefixes = []string{"codex_5h_", "codex_7d_", "codex_primary_", "codex_secondary_"}
	openAIQuotaSnapshotExtraKeys        = []string{
		"codex_usage_updated_at",
		"codex_credits_snapshot",
		"codex_reset_credit_snapshot",
		OpenAIAutoResetCreditStateExtraKey,
	}
)

func isOpenAISIWCCredentials(credentials map[string]any) bool {
	return strings.EqualFold(strings.TrimSpace(codexCredentialString(credentials, "auth_mode")), OpenAIAuthModeSIWC)
}

// OpenAIOAuthSwitchesToSIWC reports whether replacing before with after moves
// an OpenAI OAuth account from another protocol (Codex, PAT, agent) to SIWC.
func OpenAIOAuthSwitchesToSIWC(before, after map[string]any) bool {
	return !isOpenAISIWCCredentials(before) && isOpenAISIWCCredentials(after)
}

// OpenAIOAuthChatGPTAccountChanged reports whether the credentials were
// re-bound away from a known ChatGPT account (to another one, or to a grant
// that no longer names one).
func OpenAIOAuthChatGPTAccountChanged(before, after map[string]any) bool {
	previous := strings.TrimSpace(codexCredentialString(before, "chatgpt_account_id"))
	return previous != "" && previous != strings.TrimSpace(codexCredentialString(after, "chatgpt_account_id"))
}

// PurgeOpenAIOAuthSwitchExtra removes, in place, the extra state made stale by
// replacing an OpenAI OAuth account's before credentials with after:
//   - switching to SIWC drops privacy_mode and every Codex-only switch;
//   - re-binding to another ChatGPT account drops the old account's quota
//     snapshots (they are re-fetched for the new account on the next usage
//     refresh instead of being shown as if they were its own).
//
// It is shared by Re-Auth, the admin JSON import, the Custom Admin Key import
// and UpdateAccount, and returns the removed keys.
func PurgeOpenAIOAuthSwitchExtra(extra, before, after map[string]any) []string {
	if len(extra) == 0 {
		return nil
	}
	var removed []string
	drop := func(key string) {
		if _, ok := extra[key]; ok {
			delete(extra, key)
			removed = append(removed, key)
		}
	}
	if OpenAIOAuthSwitchesToSIWC(before, after) {
		for _, key := range openAICodexOnlyExtraKeys {
			drop(key)
		}
	}
	if OpenAIOAuthChatGPTAccountChanged(before, after) {
		for _, key := range openAIQuotaSnapshotExtraKeys {
			drop(key)
		}
		for key := range extra {
			for _, prefix := range openAIQuotaSnapshotExtraKeyPrefixes {
				if strings.HasPrefix(key, prefix) {
					drop(key)
					break
				}
			}
		}
	}
	return removed
}

// StripOpenAICodexOnlyExtra removes Codex-only keys from an extra patch that
// is about to be merged into a SIWC account (e.g. the Re-Auth extra payload).
func StripOpenAICodexOnlyExtra(extra map[string]any) map[string]any {
	if len(extra) == 0 {
		return extra
	}
	out := make(map[string]any, len(extra))
	for key, value := range extra {
		out[key] = value
	}
	for _, key := range openAICodexOnlyExtraKeys {
		delete(out, key)
	}
	return out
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

func hasURIScheme(raw string) bool {
	colon := strings.IndexByte(raw, ':')
	if colon <= 0 {
		return false
	}
	for i := 0; i < colon; i++ {
		ch := raw[i]
		isAlpha := (ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z')
		isDigit := ch >= '0' && ch <= '9'
		if i == 0 {
			if !isAlpha {
				return false
			}
			continue
		}
		if !isAlpha && !isDigit && ch != '+' && ch != '-' && ch != '.' {
			return false
		}
	}
	return true
}

func (s *OpenAIOAuthService) parseSIWCCallback(input *OpenAIExchangeCodeInput, session *openai.OAuthSession) (string, string, error) {
	code := strings.TrimSpace(input.Code)
	state := strings.TrimSpace(input.State)
	clientID := strings.TrimSpace(input.ClientID)
	if input.RedirectURI != "" && input.RedirectURI != session.RedirectURI {
		return "", "", infraerrors.BadRequest("OPENAI_SIWC_CALLBACK_INVALID", "SIWC redirect_uri does not match the authorization session")
	}
	if strings.Contains(code, "://") || hasURIScheme(code) {
		callback, err := url.Parse(code)
		expected, expectedErr := url.Parse(session.RedirectURI)
		if err != nil || expectedErr != nil || callback.User != nil || callback.Opaque != "" || callback.Host == "" || callback.Fragment != "" ||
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
	// The repository client already validates at the HTTP boundary; this check
	// is intentionally repeated because OpenAISIWCOAuthClient is an interface
	// and the service owns the grant invariants (direct scope, id_token) no
	// matter which implementation produced the token.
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
	return s.RefreshSIWCTokenWithClientID(ctx, account.GetCredential("refresh_token"), proxyURL, account.GetCredential("client_id"), account.GetCredential("device_id"))
}

// RefreshSIWCTokenWithClientID refreshes a SIWC grant against the SIWC token
// endpoint with its issued client_id. It backs both stored-account refresh and
// the standalone POST /admin/openai/refresh-token endpoint (auth_mode=siwc).
func (s *OpenAIOAuthService) RefreshSIWCTokenWithClientID(ctx context.Context, refreshToken, proxyURL, clientID, deviceID string) (*OpenAITokenInfo, error) {
	clientID = strings.TrimSpace(clientID)
	refreshToken = strings.TrimSpace(refreshToken)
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
	// Deliberately repeated after the repository check: see exchangeSIWCCode.
	if err := openai.ValidateSIWCTokenResponse(token, false); err != nil {
		return nil, infraerrors.New(http.StatusBadGateway, "OPENAI_SIWC_GRANT_INVALID", err.Error())
	}
	return siwcTokenInfo(token, clientID, strings.TrimSpace(deviceID)), nil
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
