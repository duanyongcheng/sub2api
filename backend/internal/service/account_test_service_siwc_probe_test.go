package service

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/pkg/tlsfingerprint"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

// --- SIWC probe fixtures (shared by *_siwc_probe_test.go) ---

const (
	siwcProbeAccountID  int64 = 7101
	siwcProbeStaleToken       = "siwc-stale-token"
	siwcProbeFreshToken       = "siwc-fresh-token"
)

type siwcProbeRepo struct {
	AccountRepository
	mu                  sync.Mutex
	accounts            map[int64]*Account
	setErrorCalls       int
	setTempUnschedCalls int
	casUpdates          int
}

func newSIWCProbeRepo(accounts ...*Account) *siwcProbeRepo {
	repo := &siwcProbeRepo{accounts: make(map[int64]*Account, len(accounts))}
	for _, account := range accounts {
		repo.accounts[account.ID] = cloneSIWCProbeAccount(account)
	}
	return repo
}

func cloneSIWCProbeAccount(account *Account) *Account {
	clone := *account
	clone.Credentials = make(map[string]any, len(account.Credentials))
	for key, value := range account.Credentials {
		clone.Credentials[key] = value
	}
	return &clone
}

func (r *siwcProbeRepo) GetByID(_ context.Context, id int64) (*Account, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	account, ok := r.accounts[id]
	if !ok {
		return nil, errors.New("account not found")
	}
	return cloneSIWCProbeAccount(account), nil
}

func (r *siwcProbeRepo) SetError(context.Context, int64, string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.setErrorCalls++
	return nil
}

func (r *siwcProbeRepo) SetTempUnschedulable(context.Context, int64, time.Time, string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.setTempUnschedCalls++
	return nil
}

func (r *siwcProbeRepo) UpdateExtra(context.Context, int64, map[string]any) error { return nil }

func (r *siwcProbeRepo) UpdateOpenAIOAuthCredentialsIfUnchanged(_ context.Context, id int64, _ map[string]any, _ *int64, credentials map[string]any) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	account, ok := r.accounts[id]
	if !ok {
		return false, errors.New("account not found")
	}
	account.Credentials = make(map[string]any, len(credentials))
	for key, value := range credentials {
		account.Credentials[key] = value
	}
	r.casUpdates++
	return true, nil
}

func (r *siwcProbeRepo) setErrors() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.setErrorCalls
}

// siwcProbeRefreshExecutor rotates the SIWC access token without network I/O.
type siwcProbeRefreshExecutor struct {
	calls atomic.Int32
}

func (e *siwcProbeRefreshExecutor) CanRefresh(account *Account) bool { return account.IsOpenAIOAuth() }

func (e *siwcProbeRefreshExecutor) NeedsRefresh(account *Account, window time.Duration) bool {
	expiresAt := account.GetCredentialAsTime("expires_at")
	return expiresAt != nil && time.Until(*expiresAt) < window
}

func (e *siwcProbeRefreshExecutor) Refresh(_ context.Context, account *Account) (map[string]any, error) {
	e.calls.Add(1)
	credentials := make(map[string]any, len(account.Credentials)+3)
	for key, value := range account.Credentials {
		credentials[key] = value
	}
	credentials["access_token"] = siwcProbeFreshToken
	credentials["refresh_token"] = "siwc-rotated-refresh-token"
	credentials["expires_at"] = time.Now().Add(time.Hour).UTC().Format(time.RFC3339)
	return credentials, nil
}

func (e *siwcProbeRefreshExecutor) CacheKey(account *Account) string {
	return OpenAITokenCacheKey(account)
}

func newSIWCProbeTokenProvider(repo AccountRepository, executor OAuthRefreshExecutor) *OpenAITokenProvider {
	provider := NewOpenAITokenProvider(repo, nil, nil)
	provider.SetRefreshAPI(NewOAuthRefreshAPI(repo, nil), executor)
	return provider
}

type siwcProbeTokenCache struct {
	mu     sync.Mutex
	tokens map[string]string
}

func newSIWCProbeTokenCache() *siwcProbeTokenCache {
	return &siwcProbeTokenCache{tokens: make(map[string]string)}
}

func (c *siwcProbeTokenCache) GetAccessToken(_ context.Context, key string) (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.tokens[key], nil
}

func (c *siwcProbeTokenCache) SetAccessToken(_ context.Context, key, token string, _ time.Duration) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.tokens[key] = token
	return nil
}

func (c *siwcProbeTokenCache) DeleteAccessToken(_ context.Context, key string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.tokens, key)
	return nil
}

func (c *siwcProbeTokenCache) AcquireRefreshLock(context.Context, string, time.Duration) (bool, error) {
	return true, nil
}

func (c *siwcProbeTokenCache) ReleaseRefreshLock(context.Context, string) error { return nil }

func newSIWCProbeAccount(expired bool) *Account {
	expiresAt := time.Now().Add(2 * time.Hour)
	if expired {
		expiresAt = time.Now().Add(-time.Minute)
	}
	return &Account{
		ID:          siwcProbeAccountID,
		Platform:    PlatformOpenAI,
		Type:        AccountTypeOAuth,
		Status:      StatusActive,
		Concurrency: 1,
		Credentials: map[string]any{
			"auth_mode":     OpenAIAuthModeSIWC,
			"client_id":     "siwc-client",
			"access_token":  siwcProbeStaleToken,
			"refresh_token": "siwc-refresh-token",
			"expires_at":    expiresAt.UTC().Format(time.RFC3339),
		},
	}
}

type siwcProbeUpstream struct {
	mu        sync.Mutex
	requests  []*http.Request
	bodies    [][]byte
	responses []*http.Response
}

func (u *siwcProbeUpstream) record(req *http.Request) (*http.Response, error) {
	u.mu.Lock()
	defer u.mu.Unlock()
	var body []byte
	if req.Body != nil {
		body, _ = io.ReadAll(req.Body)
	}
	u.requests = append(u.requests, req)
	u.bodies = append(u.bodies, body)
	if len(u.responses) == 0 {
		return nil, errors.New("no mocked response")
	}
	resp := u.responses[0]
	u.responses = u.responses[1:]
	return resp, nil
}

func (u *siwcProbeUpstream) Do(req *http.Request, _ string, _ int64, _ int) (*http.Response, error) {
	return u.record(req)
}

func (u *siwcProbeUpstream) DoWithTLS(req *http.Request, _ string, _ int64, _ int, _ *tlsfingerprint.Profile) (*http.Response, error) {
	return u.record(req)
}

func (u *siwcProbeUpstream) authorizations() []string {
	u.mu.Lock()
	defer u.mu.Unlock()
	values := make([]string, 0, len(u.requests))
	for _, req := range u.requests {
		values = append(values, req.Header.Get("Authorization"))
	}
	return values
}

func siwcProbeResponse(status int, body string) *http.Response {
	return &http.Response{
		StatusCode: status,
		Header:     http.Header{"Content-Type": []string{"application/json"}},
		Body:       io.NopCloser(strings.NewReader(body)),
	}
}

func siwcProbeSSECompleted() *http.Response {
	resp := siwcProbeResponse(http.StatusOK, "data: {\"type\":\"response.completed\"}\n\n")
	resp.Header.Set("Content-Type", "text/event-stream")
	return resp
}

func newSIWCProbeGinContext() (*gin.Context, *httptest.ResponseRecorder) {
	gin.SetMode(gin.TestMode)
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/admin/accounts/7101/test", nil)
	return c, rec
}

func newSIWCProbeAccountTestService(repo AccountRepository, upstream HTTPUpstream, provider *OpenAITokenProvider) *AccountTestService {
	svc := &AccountTestService{accountRepo: repo, httpUpstream: upstream, cfg: &config.Config{}}
	if provider != nil {
		svc.SetOpenAIGatewayService(&OpenAIGatewayService{openAITokenProvider: provider})
	}
	return svc
}

// --- account test probes ---

func TestSIWCProbeDefaultTestRefreshesExpiredTokenBeforeRequest(t *testing.T) {
	account := newSIWCProbeAccount(true)
	repo := newSIWCProbeRepo(account)
	executor := &siwcProbeRefreshExecutor{}
	upstream := &siwcProbeUpstream{responses: []*http.Response{siwcProbeSSECompleted()}}
	svc := newSIWCProbeAccountTestService(repo, upstream, newSIWCProbeTokenProvider(repo, executor))
	c, rec := newSIWCProbeGinContext()

	require.NoError(t, svc.testOpenAIAccountConnection(c, account, "gpt-5.4", "", ""))
	require.Equal(t, []string{"Bearer " + siwcProbeFreshToken}, upstream.authorizations())
	require.EqualValues(t, 1, executor.calls.Load())
	require.Contains(t, rec.Body.String(), "test_complete")
}

func TestSIWCProbeDefaultTest401ForceRefreshesAndRetriesOnce(t *testing.T) {
	account := newSIWCProbeAccount(false)
	repo := newSIWCProbeRepo(account)
	executor := &siwcProbeRefreshExecutor{}
	upstream := &siwcProbeUpstream{responses: []*http.Response{
		siwcProbeResponse(http.StatusUnauthorized, `{"error":{"message":"token expired"}}`),
		siwcProbeSSECompleted(),
	}}
	svc := newSIWCProbeAccountTestService(repo, upstream, newSIWCProbeTokenProvider(repo, executor))
	c, rec := newSIWCProbeGinContext()

	require.NoError(t, svc.testOpenAIAccountConnection(c, account, "gpt-5.4", "", ""))
	require.Equal(t, []string{"Bearer " + siwcProbeStaleToken, "Bearer " + siwcProbeFreshToken}, upstream.authorizations())
	require.True(t, bytes.Equal(upstream.bodies[0], upstream.bodies[1]), "retry must replay the same probe body")
	require.EqualValues(t, 1, executor.calls.Load())
	require.Zero(t, repo.setErrors())
	require.Contains(t, rec.Body.String(), "test_complete")
}

func TestSIWCProbeDefaultTest401WithoutRecoveryDoesNotSetError(t *testing.T) {
	account := newSIWCProbeAccount(false)
	repo := newSIWCProbeRepo(account)
	upstream := &siwcProbeUpstream{responses: []*http.Response{
		siwcProbeResponse(http.StatusUnauthorized, `{"error":{"message":"token expired"}}`),
	}}
	svc := newSIWCProbeAccountTestService(repo, upstream, nil)
	c, rec := newSIWCProbeGinContext()

	err := svc.testOpenAIAccountConnection(c, account, "gpt-5.4", "", "")
	require.Error(t, err)
	require.Len(t, upstream.requests, 1)
	require.Zero(t, repo.setErrors(), "SIWC probe 401 must not permanently disable the account")
	require.Contains(t, rec.Body.String(), "API returned 401")
}

func TestSIWCProbeDefaultTest401ForceRefreshesWhenExpiresAtMissing(t *testing.T) {
	account := newSIWCProbeAccount(false)
	delete(account.Credentials, "expires_at")
	repo := newSIWCProbeRepo(account)
	executor := &siwcProbeRefreshExecutor{}
	cache := newSIWCProbeTokenCache()
	provider := NewOpenAITokenProvider(repo, cache, nil)
	provider.SetRefreshAPI(NewOAuthRefreshAPI(repo, cache), executor)
	_ = cache.SetAccessToken(context.Background(), OpenAITokenCacheKey(account), siwcProbeStaleToken, time.Minute)

	upstream := &siwcProbeUpstream{responses: []*http.Response{
		siwcProbeResponse(http.StatusUnauthorized, `{"error":{"message":"token expired"}}`),
		siwcProbeSSECompleted(),
	}}
	svc := newSIWCProbeAccountTestService(repo, upstream, provider)
	c, rec := newSIWCProbeGinContext()

	require.NoError(t, svc.testOpenAIAccountConnection(c, account, "gpt-5.4", "", ""))
	require.Equal(t, []string{"Bearer " + siwcProbeStaleToken, "Bearer " + siwcProbeFreshToken}, upstream.authorizations())
	require.EqualValues(t, 1, executor.calls.Load())
	cached, err := cache.GetAccessToken(context.Background(), OpenAITokenCacheKey(account))
	require.NoError(t, err)
	require.Equal(t, siwcProbeFreshToken, cached)
	require.Zero(t, repo.setErrors())
	require.Contains(t, rec.Body.String(), "test_complete")
}

func TestSIWCProbeCompactUsesRefreshedTokenAndRetries401(t *testing.T) {
	t.Run("expired token refreshed before request", func(t *testing.T) {
		account := newSIWCProbeAccount(true)
		repo := newSIWCProbeRepo(account)
		upstream := &siwcProbeUpstream{responses: []*http.Response{
			siwcProbeResponse(http.StatusInternalServerError, `{"error":{"message":"boom"}}`),
		}}
		svc := newSIWCProbeAccountTestService(repo, upstream, newSIWCProbeTokenProvider(repo, &siwcProbeRefreshExecutor{}))
		c, _ := newSIWCProbeGinContext()

		require.Error(t, svc.testOpenAIAccountConnection(c, account, "gpt-5.4", "", AccountTestModeCompact))
		require.Equal(t, []string{"Bearer " + siwcProbeFreshToken}, upstream.authorizations())
	})
	t.Run("401 retried with forced refresh and never sets error", func(t *testing.T) {
		account := newSIWCProbeAccount(false)
		repo := newSIWCProbeRepo(account)
		upstream := &siwcProbeUpstream{responses: []*http.Response{
			siwcProbeResponse(http.StatusUnauthorized, `{"error":{"message":"token expired"}}`),
			siwcProbeResponse(http.StatusUnauthorized, `{"error":{"message":"still rejected"}}`),
		}}
		svc := newSIWCProbeAccountTestService(repo, upstream, newSIWCProbeTokenProvider(repo, &siwcProbeRefreshExecutor{}))
		c, _ := newSIWCProbeGinContext()

		require.Error(t, svc.testOpenAIAccountConnection(c, account, "gpt-5.4", "", AccountTestModeCompact))
		require.Equal(t, []string{"Bearer " + siwcProbeStaleToken, "Bearer " + siwcProbeFreshToken}, upstream.authorizations())
		require.Zero(t, repo.setErrors())
	})
}

func TestSIWCProbeImageTestMapsModelOnceAndUsesRefreshedToken(t *testing.T) {
	account := newSIWCProbeAccount(true)
	// A chained mapping exposes double mapping: the first hop selects the image
	// route, a second hop would leave the gpt-image family entirely.
	account.Credentials["model_mapping"] = map[string]any{
		"gpt-image-1":   "gpt-image-1.5",
		"gpt-image-1.5": "gemini-3-pro-image-preview",
	}
	repo := newSIWCProbeRepo(account)
	upstream := &siwcProbeUpstream{responses: []*http.Response{
		siwcProbeResponse(http.StatusOK, `{"data":[{"b64_json":"aGVsbG8="}]}`),
	}}
	svc := newSIWCProbeAccountTestService(repo, upstream, newSIWCProbeTokenProvider(repo, &siwcProbeRefreshExecutor{}))
	c, rec := newSIWCProbeGinContext()

	require.NoError(t, svc.testOpenAIAccountConnection(c, account, "gpt-image-1", "draw", ""))
	require.Len(t, upstream.requests, 1)
	require.Equal(t, "/v1/images/generations", upstream.requests[0].URL.Path)
	require.Equal(t, "gpt-image-1.5", gjson.GetBytes(upstream.bodies[0], "model").String())
	require.Equal(t, "Bearer "+siwcProbeFreshToken, upstream.requests[0].Header.Get("Authorization"))
	require.Contains(t, rec.Body.String(), "test_complete")
}

func TestSIWCProbeImageAPIKeyValidatesTheModelItSends(t *testing.T) {
	account := &Account{
		ID: 7102, Platform: PlatformOpenAI, Type: AccountTypeAPIKey, Status: StatusActive, Concurrency: 1,
		Credentials: map[string]any{
			"api_key": "sk-test",
			"model_mapping": map[string]any{
				"gpt-image-1.5": "gemini-3-pro-image-preview",
			},
		},
	}
	upstream := &siwcProbeUpstream{responses: []*http.Response{
		siwcProbeResponse(http.StatusOK, `{"data":[{"b64_json":"aGVsbG8="}]}`),
	}}
	svc := newSIWCProbeAccountTestService(newSIWCProbeRepo(account), upstream, nil)
	c, _ := newSIWCProbeGinContext()

	// modelID passed here is already mapped by testOpenAIAccountConnection.
	require.NoError(t, svc.testOpenAIImageAPIKey(c, c.Request.Context(), account, "gpt-image-1.5", "draw"))
	require.Len(t, upstream.requests, 1)
	require.Equal(t, "gpt-image-1.5", gjson.GetBytes(upstream.bodies[0], "model").String())
}

func TestSIWCProbeUpstreamModelSyncUsesRefreshedToken(t *testing.T) {
	account := newSIWCProbeAccount(true)
	repo := newSIWCProbeRepo(account)
	svc := newSIWCProbeAccountTestService(repo, nil, newSIWCProbeTokenProvider(repo, &siwcProbeRefreshExecutor{}))

	req, err := svc.buildOpenAIUpstreamModelsRequest(context.Background(), account)
	require.NoError(t, err)
	require.Equal(t, "Bearer "+siwcProbeFreshToken, req.Header.Get("Authorization"))
	require.Equal(t, "https://api.openai.com/v1/models", req.URL.String())
}

func TestSIWCProbeImageRejectsGrokImagineMapping(t *testing.T) {
	t.Run("account connection rejects gpt-image mapped to grok-imagine", func(t *testing.T) {
		account := newSIWCProbeAccount(false)
		account.Credentials["model_mapping"] = map[string]any{
			"gpt-image-1.5": "grok-imagine",
		}
		repo := newSIWCProbeRepo(account)
		upstream := &siwcProbeUpstream{}
		svc := newSIWCProbeAccountTestService(repo, upstream, nil)
		c, rec := newSIWCProbeGinContext()

		err := svc.testOpenAIAccountConnection(c, account, "gpt-image-1.5", "draw", "")
		require.Error(t, err)
		require.Empty(t, upstream.requests)
		require.Contains(t, rec.Body.String(), "gpt-image-*")
	})

	t.Run("account connection rejects grok-imagine mapped to gpt-image", func(t *testing.T) {
		account := newSIWCProbeAccount(false)
		account.Credentials["model_mapping"] = map[string]any{
			"grok-imagine": "gpt-image-1.5",
		}
		repo := newSIWCProbeRepo(account)
		upstream := &siwcProbeUpstream{}
		svc := newSIWCProbeAccountTestService(repo, upstream, nil)
		c, rec := newSIWCProbeGinContext()

		err := svc.testOpenAIAccountConnection(c, account, "grok-imagine", "draw", "")
		require.Error(t, err)
		require.Empty(t, upstream.requests)
		require.Contains(t, rec.Body.String(), "gpt-image-*")
	})

	t.Run("direct testOpenAIImageAPIKey rejects grok-imagine on SIWC but preserves APIKey behavior", func(t *testing.T) {
		siwcAccount := newSIWCProbeAccount(false)
		repo := newSIWCProbeRepo(siwcAccount)
		upstream := &siwcProbeUpstream{}
		svc := newSIWCProbeAccountTestService(repo, upstream, nil)
		c, _ := newSIWCProbeGinContext()

		require.Error(t, svc.testOpenAIImageAPIKey(c, c.Request.Context(), siwcAccount, "grok-imagine", "draw"))
		require.Empty(t, upstream.requests)

		apiKeyAccount := &Account{
			ID: 7103, Platform: PlatformOpenAI, Type: AccountTypeAPIKey, Status: StatusActive, Concurrency: 1,
			Credentials: map[string]any{"api_key": "sk-test"},
		}
		apiKeyUpstream := &siwcProbeUpstream{responses: []*http.Response{
			siwcProbeResponse(http.StatusOK, `{"data":[{"b64_json":"aGVsbG8="}]}`),
		}}
		apiKeySvc := newSIWCProbeAccountTestService(newSIWCProbeRepo(apiKeyAccount), apiKeyUpstream, nil)
		c2, _ := newSIWCProbeGinContext()
		require.NoError(t, apiKeySvc.testOpenAIImageAPIKey(c2, c2.Request.Context(), apiKeyAccount, "grok-imagine", "draw"))
		require.Len(t, apiKeyUpstream.requests, 1)
	})
}
