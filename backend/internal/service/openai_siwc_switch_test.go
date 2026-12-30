package service

import (
	"context"
	"net/http"
	"testing"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/Wei-Shaw/sub2api/internal/pkg/openai"
	"github.com/stretchr/testify/require"
)

func siwcSwitchCodexExtra() map[string]any {
	extra := map[string]any{
		"base_rpm":                         10,
		"quota_used":                       1.5,
		"codex_5h_used_percent":            40.0,
		"codex_7d_reset_at":                "2026-12-31T00:00:00Z",
		"codex_primary_reset_at":           "2026-12-31T00:00:00Z",
		"codex_usage_updated_at":           "2026-12-30T00:00:00Z",
		"codex_credits_snapshot":           map[string]any{"balance": 1},
		OpenAIAutoResetCreditStateExtraKey: map[string]any{"status": "available"},
	}
	for _, key := range openAICodexOnlyExtraKeys {
		extra[key] = true
	}
	extra["privacy_mode"] = "training_off"
	extra["codex_fingerprint_mode"] = "off"
	extra[codexFingerprintSeedExtraKey] = "11111111-1111-4111-8111-111111111111"
	return extra
}

func requireNoCodexOnlyExtra(t *testing.T, extra map[string]any) {
	t.Helper()
	for _, key := range openAICodexOnlyExtraKeys {
		require.NotContains(t, extra, key)
	}
	require.Len(t, openAICodexOnlyExtraKeys, 12, "privacy_mode + 10 Codex-only keys + codex_fingerprint_seed")
}

func TestPurgeOpenAIOAuthSwitchExtra(t *testing.T) {
	codex := map[string]any{"access_token": "a", "chatgpt_account_id": "acct-1"}
	siwc := map[string]any{"access_token": "b", "auth_mode": "siwc", "chatgpt_account_id": "acct-1"}

	t.Run("codex to siwc drops Codex-only keys and keeps same-account quota", func(t *testing.T) {
		extra := siwcSwitchCodexExtra()
		removed := PurgeOpenAIOAuthSwitchExtra(extra, codex, siwc)
		require.Len(t, removed, 12)
		requireNoCodexOnlyExtra(t, extra)
		require.Equal(t, 10, extra["base_rpm"])
		require.Contains(t, extra, "codex_5h_used_percent")
		require.Contains(t, extra, "codex_credits_snapshot")
		require.Contains(t, extra, OpenAIAutoResetCreditStateExtraKey)
	})

	t.Run("siwc to siwc and codex to codex keep everything", func(t *testing.T) {
		for _, pair := range [][2]map[string]any{{siwc, siwc}, {codex, codex}, {siwc, codex}} {
			extra := siwcSwitchCodexExtra()
			require.Empty(t, PurgeOpenAIOAuthSwitchExtra(extra, pair[0], pair[1]))
			require.Equal(t, siwcSwitchCodexExtra(), extra)
		}
	})

	t.Run("rebinding to another ChatGPT account drops quota snapshots", func(t *testing.T) {
		extra := siwcSwitchCodexExtra()
		other := map[string]any{"access_token": "b", "auth_mode": "siwc", "chatgpt_account_id": "acct-2"}
		PurgeOpenAIOAuthSwitchExtra(extra, codex, other)
		requireNoCodexOnlyExtra(t, extra)
		for _, key := range []string{"codex_5h_used_percent", "codex_7d_reset_at", "codex_primary_reset_at", "codex_usage_updated_at", "codex_credits_snapshot", OpenAIAutoResetCreditStateExtraKey} {
			require.NotContains(t, extra, key)
		}
		require.Equal(t, 10, extra["base_rpm"])
		require.Equal(t, 1.5, extra["quota_used"])
	})
}

func TestMergeOpenAIOAuthCredentialsSIWCDropsStaleSubject(t *testing.T) {
	existing := map[string]any{
		"access_token": "codex-access", "refresh_token": "codex-refresh", "id_token": "codex-id", "client_id": openai.ClientID,
		"email": "old@example.com", "chatgpt_account_id": "acct-old", "chatgpt_user_id": "user-old",
		"organization_id": "org-old", "plan_type": "pro", "subscription_expires_at": "2027-01-01T00:00:00Z",
		"chatgpt_account_is_fedramp": true,
		"model_mapping":              map[string]any{"a": "b"},
	}
	// Re-binding to a different ChatGPT account drops every unprovided subject
	// field from the old grant, including email and id_token.
	merged := MergeOpenAIOAuthCredentials(existing, map[string]any{
		"access_token": "siwc-access", "refresh_token": "siwc-refresh", "auth_mode": "siwc",
		"client_id": "issued-client", "scope": openai.SIWCScope, "chatgpt_account_id": "acct-new",
	})
	require.Equal(t, "acct-new", merged["chatgpt_account_id"])
	for _, key := range []string{"id_token", "email", "chatgpt_user_id", "organization_id", "plan_type", "subscription_expires_at", "chatgpt_account_is_fedramp"} {
		require.NotContains(t, merged, key)
	}
	require.Contains(t, merged, "model_mapping")

	// Same ChatGPT account switching codex -> siwc drops stale org / expiry /
	// fedramp / id_token, while keeping display email when the new grant omits it.
	sameSubject := MergeOpenAIOAuthCredentials(existing, map[string]any{
		"access_token": "siwc-access", "refresh_token": "siwc-refresh", "auth_mode": "siwc",
		"client_id": "issued-client", "scope": openai.SIWCScope, "chatgpt_account_id": "acct-old",
	})
	require.Equal(t, "old@example.com", sameSubject["email"])
	for _, key := range []string{"id_token", "organization_id", "plan_type", "subscription_expires_at", "chatgpt_account_is_fedramp"} {
		require.NotContains(t, sameSubject, key)
	}

	// Token-free SIWC config edits never purge subject data.
	configOnly := MergeOpenAIOAuthCredentials(sameSubject, map[string]any{"auth_mode": "siwc", "model_mapping": map[string]any{"c": "d"}})
	require.Equal(t, "acct-old", configOnly["chatgpt_account_id"])
	require.Equal(t, "old@example.com", configOnly["email"])

	// Switching back siwc -> codex drops SIWC metadata and unprovided subject
	// claims (e.g. old organization_id / id_token), and purges fedramp residue.
	siwcExisting := map[string]any{
		"access_token": "siwc-access", "refresh_token": "siwc-refresh", "id_token": "siwc-id",
		"auth_mode": "siwc", "client_id": "issued-client", "scope": openai.SIWCScope, "device_id": "device-1",
		"email": "siwc@example.com", "chatgpt_account_id": "acct-siwc", "organization_id": "org-siwc", "plan_type": "team",
	}
	backToCodex := MergeOpenAIOAuthCredentials(siwcExisting, map[string]any{
		"access_token": "codex-2", "refresh_token": "codex-r2", "chatgpt_account_id": "acct-codex",
		"subscription_expires_at": "2028-01-01T00:00:00Z",
	})
	require.Equal(t, openai.ClientID, backToCodex["client_id"])
	require.Equal(t, "2028-01-01T00:00:00Z", backToCodex["subscription_expires_at"])
	for _, key := range []string{"auth_mode", "scope", "device_id", "id_token", "email", "organization_id", "plan_type"} {
		require.NotContains(t, backToCodex, key)
	}

	// PAT / AgentIdentity -> Codex purges chatgpt_account_is_fedramp, while PAT
	// full-object PUT updates keep their own chatgpt_account_is_fedramp.
	patToCodex := MergeOpenAIOAuthCredentials(existing, map[string]any{
		"access_token": "codex-2", "refresh_token": "codex-r2",
	})
	require.NotContains(t, patToCodex, "chatgpt_account_is_fedramp")
	patUpdated := MergeOpenAIOAuthCredentialsForUpdate(
		map[string]any{"access_token": "pat-token", "auth_mode": OpenAIAuthModePersonalAccessToken, "chatgpt_account_is_fedramp": true},
		map[string]any{"auth_mode": OpenAIAuthModePersonalAccessToken, "chatgpt_account_is_fedramp": true, "model_mapping": map[string]any{"a": "b"}},
	)
	require.Equal(t, true, patUpdated["chatgpt_account_is_fedramp"])
}

func newSIWCSwitchCodexAccount() *Account {
	return &Account{
		ID: 41, Platform: PlatformOpenAI, Type: AccountTypeOAuth,
		Credentials: map[string]any{
			"access_token": "codex-access", "refresh_token": "codex-refresh", "id_token": "codex-id", "client_id": openai.ClientID,
			"chatgpt_account_id": "acct-1", "organization_id": "org-old", "subscription_expires_at": "2027-01-01T00:00:00Z",
		},
		Extra: siwcSwitchCodexExtra(),
	}
}

func siwcSwitchIncoming(accountID string) map[string]any {
	return map[string]any{
		"access_token": "siwc-access", "refresh_token": "siwc-refresh", "auth_mode": "siwc",
		"client_id": "issued-client", "scope": openai.SIWCScope, "device_id": "device-1", "chatgpt_account_id": accountID,
	}
}

// Re-Auth passes merged credentials and no extra; UpdateAccount must still
// delete the stored Codex-only keys because the repository persists the full map,
// and must not resurrect stale sensitive id_token from the old grant.
func TestAdminServiceUpdateAccountReAuthToSIWCPurgesCodexExtra(t *testing.T) {
	repo := &siwcUpdateAccountRepo{account: newSIWCSwitchCodexAccount()}
	credentials := MergeOpenAIOAuthCredentials(repo.account.Credentials, siwcSwitchIncoming("acct-1"))

	updated, err := (&adminServiceImpl{accountRepo: repo}).UpdateAccount(context.Background(), 41, &UpdateAccountInput{Type: AccountTypeOAuth, Credentials: credentials})
	require.NoError(t, err)
	require.True(t, updated.IsOpenAISIWC())
	requireNoCodexOnlyExtra(t, repo.account.Extra)
	require.NotContains(t, repo.account.Credentials, "subscription_expires_at")
	require.NotContains(t, repo.account.Credentials, "id_token")
	require.NotContains(t, repo.account.Credentials, "organization_id")
	require.Equal(t, 10, repo.account.Extra["base_rpm"])
	require.Contains(t, repo.account.Extra, "codex_5h_used_percent", "same ChatGPT account keeps its quota snapshot")
}

func TestAdminServiceUpdateAccountReAuthToOtherChatGPTAccountPurgesQuotaSnapshot(t *testing.T) {
	repo := &siwcUpdateAccountRepo{account: newSIWCSwitchCodexAccount()}
	credentials := MergeOpenAIOAuthCredentials(repo.account.Credentials, siwcSwitchIncoming("acct-2"))

	_, err := (&adminServiceImpl{accountRepo: repo}).UpdateAccount(context.Background(), 41, &UpdateAccountInput{Credentials: credentials})
	require.NoError(t, err)
	requireNoCodexOnlyExtra(t, repo.account.Extra)
	require.NotContains(t, repo.account.Credentials, "id_token")
	for _, key := range []string{"codex_5h_used_percent", "codex_7d_reset_at", "codex_usage_updated_at", "codex_credits_snapshot", OpenAIAutoResetCreditStateExtraKey} {
		require.NotContains(t, repo.account.Extra, key)
	}
	require.Equal(t, 10, repo.account.Extra["base_rpm"])
}

// JSON / Custom Admin Key imports and direct PUT token replacements pass a full
// merged extra map and must not resurrect the previous grant's id_token.
func TestAdminServiceUpdateAccountImportToSIWCPurgesCodexExtra(t *testing.T) {
	repo := &siwcUpdateAccountRepo{account: newSIWCSwitchCodexAccount()}
	_, err := (&adminServiceImpl{accountRepo: repo}).UpdateAccount(context.Background(), 41, &UpdateAccountInput{Credentials: siwcSwitchIncoming("acct-1"), Extra: siwcSwitchCodexExtra()})
	require.NoError(t, err)
	requireNoCodexOnlyExtra(t, repo.account.Extra)
	require.NotContains(t, repo.account.Credentials, "id_token")
	require.NotContains(t, repo.account.Credentials, "organization_id")
	require.NotContains(t, repo.account.Credentials, "subscription_expires_at")
	require.Equal(t, 10, repo.account.Extra["base_rpm"])

	// Same-protocol token rotation without id_token also drops stale id_token.
	sameProto := newSIWCSwitchCodexAccount()
	sameRepo := &siwcUpdateAccountRepo{account: sameProto}
	_, err = (&adminServiceImpl{accountRepo: sameRepo}).UpdateAccount(context.Background(), 41, &UpdateAccountInput{
		Credentials: map[string]any{"access_token": "codex-access-2", "refresh_token": "codex-refresh-2", "chatgpt_account_id": "acct-1"},
	})
	require.NoError(t, err)
	require.NotContains(t, sameRepo.account.Credentials, "id_token")
}

func TestAdminServiceUpdateAccountSIWCConfigEditKeepsExtra(t *testing.T) {
	account := newSIWCSwitchCodexAccount()
	account.Credentials = siwcSwitchIncoming("acct-1")
	account.Credentials["id_token"] = "siwc-id"
	repo := &siwcUpdateAccountRepo{account: account}
	_, err := (&adminServiceImpl{accountRepo: repo}).UpdateAccount(context.Background(), 41, &UpdateAccountInput{
		Credentials: map[string]any{"model_mapping": map[string]any{"a": "b"}},
	})
	require.NoError(t, err)
	require.Equal(t, "siwc-id", repo.account.Credentials["id_token"], "token-free config edit preserves id_token")
	require.Equal(t, "training_off", repo.account.Extra["privacy_mode"], "no protocol switch, nothing purged")
}

type siwcSwitchOAuthClient struct {
	OpenAIOAuthClient
	clientIDs []string
}

func (c *siwcSwitchOAuthClient) ExchangeSIWCCode(context.Context, string, string, string, string, string) (*openai.TokenResponse, error) {
	return nil, infraerrors.New(http.StatusBadGateway, "UNUSED", "unused")
}

func (c *siwcSwitchOAuthClient) RefreshSIWCToken(_ context.Context, refreshToken, _ string, clientID string) (*openai.TokenResponse, error) {
	c.clientIDs = append(c.clientIDs, clientID)
	return &openai.TokenResponse{AccessToken: "at-" + refreshToken, RefreshToken: "rt-" + refreshToken, ExpiresIn: 3600, Scope: openai.SIWCScope}, nil
}

func TestRefreshSIWCTokenWithClientID(t *testing.T) {
	client := &siwcSwitchOAuthClient{}
	svc := NewOpenAIOAuthService(nil, client)
	defer svc.Stop()

	info, err := svc.RefreshSIWCTokenWithClientID(context.Background(), " rt ", "", " issued-client ", "device-1")
	require.NoError(t, err)
	require.Equal(t, []string{"issued-client"}, client.clientIDs)
	require.Equal(t, OpenAIAuthModeSIWC, info.AuthMode)
	require.Equal(t, "issued-client", info.ClientID)
	require.Equal(t, "device-1", info.DeviceID)
	require.Equal(t, "at-rt", info.AccessToken)

	for _, clientID := range []string{"", openai.SIWCDynamicClientID} {
		_, err := svc.RefreshSIWCTokenWithClientID(context.Background(), "rt", "", clientID, "")
		require.Equal(t, "OPENAI_SIWC_CREDENTIALS_MISSING", infraerrors.Reason(err))
	}
	require.Len(t, client.clientIDs, 1)
}
