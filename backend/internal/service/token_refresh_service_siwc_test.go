package service

// Regression tests: OpenAI SIWC refresh failures vs. the OpenAI provider breaker.
//
// SIWC accounts each carry their own issued client_id, so an invalid_client /
// unauthorized_client answer for one SIWC account is evidence about that
// account only. These tests drive the real TokenRefreshService cycle with the
// real OpenAITokenRefresher/OpenAIOAuthService/OAuthRefreshAPI; only the OAuth
// HTTP client, the account repository and the token cache invalidator are faked.

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"sync"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/Wei-Shaw/sub2api/internal/pkg/openai"
	"github.com/stretchr/testify/require"
)

// ---- fake OAuth client (codex + SIWC) ----

type siwcRefreshOAuthClient struct {
	mu sync.Mutex
	// siwcErrByClientID: RefreshSIWCToken returns this error for the client_id.
	siwcErrByClientID map[string]error
	// siwcMissingScope: SIWC refresh "succeeds" but the grant lacks the direct-token scope.
	siwcMissingScope map[string]bool
	// codexErrByRefreshToken: RefreshTokenWithClientID returns this error for the refresh token.
	codexErrByRefreshToken map[string]error
	codexCalls             []string // refresh tokens seen by the normal Codex path
	siwcCalls              []string // client_ids seen by the SIWC path
}

func (c *siwcRefreshOAuthClient) ExchangeCode(context.Context, string, string, string, string, string) (*openai.TokenResponse, error) {
	return nil, errors.New("not used")
}

func (c *siwcRefreshOAuthClient) RefreshToken(ctx context.Context, refreshToken, proxyURL string) (*openai.TokenResponse, error) {
	return c.RefreshTokenWithClientID(ctx, refreshToken, proxyURL, "")
}

func (c *siwcRefreshOAuthClient) RefreshTokenWithClientID(_ context.Context, refreshToken, _ string, _ string) (*openai.TokenResponse, error) {
	c.mu.Lock()
	c.codexCalls = append(c.codexCalls, refreshToken)
	err := c.codexErrByRefreshToken[refreshToken]
	c.mu.Unlock()
	if err != nil {
		return nil, err
	}
	return &openai.TokenResponse{AccessToken: "new-at-" + refreshToken, RefreshToken: "new-rt-" + refreshToken, ExpiresIn: 3600}, nil
}

func (c *siwcRefreshOAuthClient) ExchangeSIWCCode(context.Context, string, string, string, string, string) (*openai.TokenResponse, error) {
	return nil, errors.New("not used")
}

func (c *siwcRefreshOAuthClient) RefreshSIWCToken(_ context.Context, refreshToken, _ string, clientID string) (*openai.TokenResponse, error) {
	c.mu.Lock()
	c.siwcCalls = append(c.siwcCalls, clientID)
	err := c.siwcErrByClientID[clientID]
	missingScope := c.siwcMissingScope[clientID]
	c.mu.Unlock()
	if err != nil {
		return nil, err
	}
	scope := openai.SIWCScope
	if missingScope {
		scope = "openid profile email offline_access"
	}
	return &openai.TokenResponse{AccessToken: "new-at-" + refreshToken, RefreshToken: "new-rt-" + refreshToken, ExpiresIn: 3600, Scope: scope}, nil
}

func (c *siwcRefreshOAuthClient) snapshot() (codex, siwc []string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]string(nil), c.codexCalls...), append([]string(nil), c.siwcCalls...)
}

// siwcRefreshInvalidClientErr mirrors exactly what repository.requestSIWCToken
// returns for a non-2xx token response whose OAuth error code is invalid_client.
func siwcRefreshInvalidClientErr() error {
	return infraerrors.Newf(http.StatusBadGateway, "OPENAI_SIWC_TOKEN_FAILED", "SIWC token request failed: status %d, code %s", http.StatusUnauthorized, "invalid_client")
}

// ---- fake account repository ----

type siwcRefreshAccountRepo struct {
	AccountRepository

	mu            sync.Mutex
	accounts      map[int64]*Account
	setErrorByID  map[int64]int
	setTempByID   map[int64]int
	updatedByID   map[int64]int
	setErrorMsgs  map[int64]string
	setTempReason map[int64]string
}

func newSIWCRefreshAccountRepo(accounts ...Account) *siwcRefreshAccountRepo {
	r := &siwcRefreshAccountRepo{
		accounts:      map[int64]*Account{},
		setErrorByID:  map[int64]int{},
		setTempByID:   map[int64]int{},
		updatedByID:   map[int64]int{},
		setErrorMsgs:  map[int64]string{},
		setTempReason: map[int64]string{},
	}
	for i := range accounts {
		a := accounts[i]
		r.accounts[a.ID] = snapshotOAuthRefreshAccount(&a)
	}
	return r
}

func (r *siwcRefreshAccountRepo) ListOAuthRefreshCandidatePage(_ context.Context, options OAuthRefreshPageOptions) (*OAuthRefreshCandidatePage, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	ids := make([]int64, 0, len(r.accounts))
	for id := range r.accounts {
		if id > options.AfterID {
			ids = append(ids, id)
		}
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	page := &OAuthRefreshCandidatePage{}
	for _, id := range ids {
		page.Accounts = append(page.Accounts, *snapshotOAuthRefreshAccount(r.accounts[id]))
	}
	if len(page.Accounts) > 0 {
		page.NextAfterID = page.Accounts[len(page.Accounts)-1].ID
	}
	return page, nil
}

func (r *siwcRefreshAccountRepo) GetByID(_ context.Context, id int64) (*Account, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	a := r.accounts[id]
	if a == nil {
		return nil, ErrAccountNotFound
	}
	return snapshotOAuthRefreshAccount(a), nil
}

func (r *siwcRefreshAccountRepo) UpdateCredentials(_ context.Context, id int64, credentials map[string]any) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.updatedByID[id]++
	if a := r.accounts[id]; a != nil {
		a.Credentials = shallowCopyMap(credentials)
	}
	return nil
}

func (r *siwcRefreshAccountRepo) UpdateOpenAIOAuthCredentialsIfUnchanged(_ context.Context, id int64, _ map[string]any, _ *int64, credentials map[string]any) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.updatedByID[id]++
	if a := r.accounts[id]; a != nil {
		a.Credentials = shallowCopyMap(credentials)
	}
	return true, nil
}

func (r *siwcRefreshAccountRepo) SetError(_ context.Context, id int64, msg string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.setErrorByID[id]++
	r.setErrorMsgs[id] = msg
	return nil
}

func (r *siwcRefreshAccountRepo) SetTempUnschedulable(_ context.Context, id int64, _ time.Time, reason string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.setTempByID[id]++
	r.setTempReason[id] = reason
	return nil
}

func (r *siwcRefreshAccountRepo) ClearTempUnschedulable(context.Context, int64) error { return nil }

type siwcRefreshSnapshot struct {
	setError, setTemp, updated map[int64]int
	errMsgs, tempReasons       map[int64]string
}

func (r *siwcRefreshAccountRepo) snapshot() siwcRefreshSnapshot {
	r.mu.Lock()
	defer r.mu.Unlock()
	cp := func(m map[int64]int) map[int64]int {
		out := make(map[int64]int, len(m))
		for k, v := range m {
			out[k] = v
		}
		return out
	}
	cps := func(m map[int64]string) map[int64]string {
		out := make(map[int64]string, len(m))
		for k, v := range m {
			out[k] = v
		}
		return out
	}
	return siwcRefreshSnapshot{cp(r.setErrorByID), cp(r.setTempByID), cp(r.updatedByID), cps(r.setErrorMsgs), cps(r.setTempReason)}
}

// ---- fixtures ----

func siwcRefreshExpiringSoon() string { return time.Now().Add(5 * time.Minute).Format(time.RFC3339) }

func siwcRefreshSIWCAccount(id int64, clientID string) Account {
	return Account{
		ID: id, Platform: PlatformOpenAI, Type: AccountTypeOAuth, Status: StatusActive, Schedulable: true,
		Credentials: map[string]any{
			"auth_mode":     OpenAIAuthModeSIWC,
			"client_id":     clientID,
			"access_token":  "siwc-at",
			"refresh_token": "siwc-rt",
			"expires_at":    siwcRefreshExpiringSoon(),
		},
	}
}

func siwcRefreshCodexAccount(id int64, refreshToken string) Account {
	return Account{
		ID: id, Platform: PlatformOpenAI, Type: AccountTypeOAuth, Status: StatusActive, Schedulable: true,
		Credentials: map[string]any{
			"access_token":  "codex-at",
			"refresh_token": refreshToken,
			"expires_at":    siwcRefreshExpiringSoon(),
		},
	}
}

type siwcRefreshCacheInvalidator struct {
	mu  sync.Mutex
	ids []int64
}

func (c *siwcRefreshCacheInvalidator) InvalidateToken(_ context.Context, account *Account) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.ids = append(c.ids, account.ID)
	return nil
}

func (c *siwcRefreshCacheInvalidator) snapshot() []int64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]int64(nil), c.ids...)
}

func newSIWCRefreshService(repo *siwcRefreshAccountRepo, client *siwcRefreshOAuthClient, maxRetries int) (*TokenRefreshService, *siwcRefreshCacheInvalidator) {
	refresher := NewOpenAITokenRefresher(NewOpenAIOAuthService(nil, client), repo)
	invalidator := &siwcRefreshCacheInvalidator{}
	return &TokenRefreshService{
		accountRepo:      repo,
		candidatePager:   repo,
		cacheInvalidator: invalidator,
		refreshAPI:       NewOAuthRefreshAPI(repo, nil),
		registrations: []tokenRefreshRegistration{{
			platform:  PlatformOpenAI,
			refresher: refresher,
			executor:  refresher,
		}},
		refreshPolicy: DefaultBackgroundRefreshPolicy(),
		cfg: &config.TokenRefreshConfig{
			RefreshBeforeExpiryHours: 1,
			MaxRetries:               maxRetries,
			CandidatePageSize:        50,
			// Concurrency 1 makes the order deterministic: accounts are
			// attempted in ascending ID order.
			ProviderConcurrency:      1,
			ProviderQPS:              10000,
			ProviderFailureThreshold: 3,
			AttemptTimeoutSeconds:    2,
			CycleTimeoutSeconds:      10,
		},
	}, invalidator
}

func TestIsSharedProviderRefreshErrorExemptsSIWCAccounts(t *testing.T) {
	siwc := siwcRefreshSIWCAccount(1, "issued-client")
	codex := siwcRefreshCodexAccount(2, "codex-rt")
	for _, err := range []error{
		siwcRefreshInvalidClientErr(),
		errors.New("unauthorized_client"),
		errors.New("invalid_scope"),
		errors.New("unknown scope"),
	} {
		require.False(t, isSharedProviderRefreshError(&siwc, err), "SIWC client/scope rejection is account-scoped: %v", err)
		require.True(t, isNonRetryableRefreshError(err), "SIWC client/scope rejection must be handled as account-permanent: %v", err)
		require.True(t, isSharedProviderRefreshError(&codex, err), "shared Codex client rejection keeps provider containment: %v", err)
		require.True(t, isSharedProviderRefreshError(nil, err), "unknown account keeps provider containment: %v", err)
	}
}

func TestIsNonRetryableRefreshErrorSIWCReasons(t *testing.T) {
	for _, tt := range []struct {
		name string
		err  error
		want bool
	}{
		{"credentials missing", infraerrors.BadRequest("OPENAI_SIWC_CREDENTIALS_MISSING", "SIWC requires its issued client_id and refresh_token"), true},
		{"client id required", infraerrors.BadRequest("OPENAI_SIWC_CLIENT_ID_REQUIRED", "SIWC requires the issued client_id"), true},
		{"grant invalid", infraerrors.New(http.StatusBadGateway, "OPENAI_SIWC_GRANT_INVALID", "SIWC grant is missing chatgpt.tokens.use.direct"), true},
		{"wrapped grant invalid", fmt.Errorf("refresh: %w", infraerrors.New(http.StatusBadGateway, "OPENAI_SIWC_GRANT_INVALID", "x")), true},
		{"message-only fallback", errors.New("upstream said OPENAI_SIWC_CREDENTIALS_MISSING"), true},
		{"siwc unavailable stays retryable", infraerrors.New(http.StatusServiceUnavailable, "OPENAI_SIWC_UNAVAILABLE", "SIWC OAuth is unavailable"), false},
		{"siwc transport failure stays retryable", infraerrors.Newf(http.StatusBadGateway, "OPENAI_OAUTH_REQUEST_FAILED", "SIWC token request failed: %v", "dial tcp: timeout"), false},
		{"siwc temporarily_unavailable stays retryable", infraerrors.Newf(http.StatusBadGateway, "OPENAI_SIWC_TOKEN_FAILED", "SIWC token request failed: status %d, code %s", 503, "temporarily_unavailable"), false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			require.Equal(t, tt.want, isNonRetryableRefreshError(tt.err))
		})
	}
}

// One SIWC account with a bad issued client_id must not trip the whole OpenAI
// provider for the cycle, and must itself be marked as error.
func TestTokenRefreshServiceSIWC_InvalidClientIsAccountScoped(t *testing.T) {
	client := &siwcRefreshOAuthClient{siwcErrByClientID: map[string]error{"siwc-client-bad": siwcRefreshInvalidClientErr()}}
	repo := newSIWCRefreshAccountRepo(
		siwcRefreshSIWCAccount(1, "siwc-client-bad"),
		siwcRefreshCodexAccount(2, "codex-rt-2"),
		siwcRefreshCodexAccount(3, "codex-rt-3"),
	)
	svc, invalidator := newSIWCRefreshService(repo, client, 2)

	svc.processRefreshContext(context.Background())

	snap := repo.snapshot()
	codexCalls, siwcCalls := client.snapshot()
	t.Logf("siwc_calls=%v codex_calls=%v setError=%v setTemp=%v updated=%v invalidated=%v", siwcCalls, codexCalls, snap.setError, snap.setTemp, snap.updated, invalidator.snapshot())

	require.Equal(t, []string{"siwc-client-bad"}, siwcCalls, "SIWC invalid_client is not retried")
	require.ElementsMatch(t, []string{"codex-rt-2", "codex-rt-3"}, codexCalls,
		"a per-account SIWC invalid_client must not open the OpenAI provider breaker; Codex accounts must still refresh")
	require.Equal(t, 1, snap.updated[2], "codex account 2 credentials persisted")
	require.Equal(t, 1, snap.updated[3], "codex account 3 credentials persisted")
	require.Equal(t, 1, snap.setError[1],
		"SIWC invalid_client is account-scoped (per-account issued client_id) and must SetError the account")
	require.Contains(t, snap.errMsgs[1], "non-retryable")
	require.Zero(t, snap.setTemp[1])
	require.Contains(t, invalidator.snapshot(), int64(1), "the failed SIWC account token cache must be invalidated")
}

// The bad SIWC account sits in the middle; accounts after it must still refresh.
func TestTokenRefreshServiceSIWC_InvalidClientInMiddleDoesNotSkipLaterAccounts(t *testing.T) {
	client := &siwcRefreshOAuthClient{siwcErrByClientID: map[string]error{"siwc-client-bad": siwcRefreshInvalidClientErr()}}
	repo := newSIWCRefreshAccountRepo(
		siwcRefreshCodexAccount(1, "codex-rt-1"),
		siwcRefreshSIWCAccount(2, "siwc-client-bad"),
		siwcRefreshCodexAccount(3, "codex-rt-3"),
		siwcRefreshCodexAccount(4, "codex-rt-4"),
	)
	svc, _ := newSIWCRefreshService(repo, client, 2)

	svc.processRefreshContext(context.Background())

	snap := repo.snapshot()
	codexCalls, siwcCalls := client.snapshot()
	t.Logf("siwc_calls=%v codex_calls=%v setError=%v setTemp=%v updated=%v", siwcCalls, codexCalls, snap.setError, snap.setTemp, snap.updated)
	require.ElementsMatch(t, []string{"codex-rt-1", "codex-rt-3", "codex-rt-4"}, codexCalls,
		"Codex accounts after the bad SIWC account must still refresh")
	require.Equal(t, 1, snap.setError[2], "bad SIWC account must be SetError")
}

// Control: the shared Codex client_id keeps the original containment
// semantics — one invalid_client opens the provider breaker for the cycle and
// mutates no account.
func TestTokenRefreshServiceSIWC_CodexInvalidClientStillContainsProvider(t *testing.T) {
	client := &siwcRefreshOAuthClient{codexErrByRefreshToken: map[string]error{
		"codex-rt-1": errors.New(`token refresh failed: status 401, body: {"error":"invalid_client"}`),
	}}
	repo := newSIWCRefreshAccountRepo(
		siwcRefreshCodexAccount(1, "codex-rt-1"),
		siwcRefreshCodexAccount(2, "codex-rt-2"),
		siwcRefreshSIWCAccount(3, "siwc-client-ok"),
	)
	svc, _ := newSIWCRefreshService(repo, client, 2)

	err := svc.refreshWithRetry(context.Background(), snapshotOAuthRefreshAccount(repo.accounts[1]), svc.registrations[0].refresher, svc.registrations[0].executor, time.Hour)
	var providerErr *providerConfigurationRefreshError
	require.ErrorAs(t, err, &providerErr, "shared Codex invalid_client must stay a provider configuration error")

	client.mu.Lock()
	client.codexCalls = nil
	client.mu.Unlock()
	svc.processRefreshContext(context.Background())

	snap := repo.snapshot()
	codexCalls, siwcCalls := client.snapshot()
	t.Logf("siwc_calls=%v codex_calls=%v setError=%v setTemp=%v updated=%v", siwcCalls, codexCalls, snap.setError, snap.setTemp, snap.updated)
	require.Equal(t, []string{"codex-rt-1"}, codexCalls, "shared provider failure opens the breaker after the first attempt")
	require.Empty(t, siwcCalls, "later accounts are skipped for the rest of the cycle")
	require.Empty(t, snap.setError, "shared provider failures must not mass-disable accounts")
	require.Empty(t, snap.setTemp, "shared provider failures must not mutate scheduling state")
}

// OPENAI_SIWC_CREDENTIALS_MISSING is a permanent configuration fault of that
// one account (no issued client_id): SetError once, no retry, no cooldown.
func TestTokenRefreshServiceSIWC_CredentialsMissingIsNonRetryable(t *testing.T) {
	client := &siwcRefreshOAuthClient{}
	repo := newSIWCRefreshAccountRepo(siwcRefreshSIWCAccount(1, ""))
	svc, _ := newSIWCRefreshService(repo, client, 3)

	svc.processRefreshContext(context.Background())

	snap := repo.snapshot()
	t.Logf("setError=%v setTemp=%v errMsg=%q", snap.setError, snap.setTemp, snap.errMsgs[1])
	require.Equal(t, 1, snap.setError[1], "OPENAI_SIWC_CREDENTIALS_MISSING must be non-retryable and SetError (re-auth required)")
	require.Contains(t, snap.errMsgs[1], "OPENAI_SIWC_CREDENTIALS_MISSING")
	require.Zero(t, snap.setTemp[1], "must not fall through to retry-exhausted temp-unschedulable")
}

// OPENAI_SIWC_GRANT_INVALID (grant lacks chatgpt.tokens.use.direct) never
// heals by retrying.
func TestTokenRefreshServiceSIWC_GrantInvalidIsNonRetryable(t *testing.T) {
	client := &siwcRefreshOAuthClient{siwcMissingScope: map[string]bool{"siwc-client-noscope": true}}
	repo := newSIWCRefreshAccountRepo(siwcRefreshSIWCAccount(1, "siwc-client-noscope"))
	svc, _ := newSIWCRefreshService(repo, client, 3)

	svc.processRefreshContext(context.Background())

	snap := repo.snapshot()
	_, siwcCalls := client.snapshot()
	t.Logf("siwc_calls=%d setError=%v setTemp=%v errMsg=%q", len(siwcCalls), snap.setError, snap.setTemp, snap.errMsgs[1])
	require.Len(t, siwcCalls, 1, "OPENAI_SIWC_GRANT_INVALID must not be retried maxRetries times")
	require.Equal(t, 1, snap.setError[1], "OPENAI_SIWC_GRANT_INVALID must SetError (re-auth required)")
	require.Zero(t, snap.setTemp[1])
}

// Account-scoped SIWC configuration faults must not feed the provider
// consecutive-failure counter: three of them (threshold=3) must not starve
// the Codex accounts that follow.
func TestTokenRefreshServiceSIWC_ConfigErrorsDoNotTripProviderThreshold(t *testing.T) {
	client := &siwcRefreshOAuthClient{}
	repo := newSIWCRefreshAccountRepo(
		siwcRefreshSIWCAccount(1, ""),
		siwcRefreshSIWCAccount(2, ""),
		siwcRefreshSIWCAccount(3, ""),
		siwcRefreshCodexAccount(4, "codex-rt-4"),
		siwcRefreshCodexAccount(5, "codex-rt-5"),
	)
	svc, _ := newSIWCRefreshService(repo, client, 1)

	svc.processRefreshContext(context.Background())

	snap := repo.snapshot()
	codexCalls, _ := client.snapshot()
	t.Logf("codex_calls=%v setError=%v setTemp=%v", codexCalls, snap.setError, snap.setTemp)
	require.ElementsMatch(t, []string{"codex-rt-4", "codex-rt-5"}, codexCalls,
		"account-scoped SIWC credential faults must not count toward the OpenAI provider breaker")
	require.Equal(t, map[int64]int{1: 1, 2: 1, 3: 1}, snap.setError)
}
