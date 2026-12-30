package service

import (
	"context"
	"net/http"
	"sync/atomic"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/stretchr/testify/require"
)

type siwcProbeTokenInvalidator struct {
	calls atomic.Int32
}

func (i *siwcProbeTokenInvalidator) InvalidateToken(context.Context, *Account) error {
	i.calls.Add(1)
	return nil
}

func newSIWCProbeGatewayService(repo AccountRepository, upstream HTTPUpstream, provider *OpenAITokenProvider) *OpenAIGatewayService {
	return &OpenAIGatewayService{
		cfg:                 &config.Config{},
		accountRepo:         repo,
		httpUpstream:        upstream,
		openAITokenProvider: provider,
	}
}

const siwcProbeModelsList = `{"object":"list","data":[{"id":"gpt-5.4","object":"model"}]}`

func TestSIWCProbeFetchOpenAIModelsListUsesRefreshedToken(t *testing.T) {
	account := newSIWCProbeAccount(true)
	repo := newSIWCProbeRepo(account)
	upstream := &siwcProbeUpstream{responses: []*http.Response{siwcProbeResponse(http.StatusOK, siwcProbeModelsList)}}
	svc := newSIWCProbeGatewayService(repo, upstream, newSIWCProbeTokenProvider(repo, &siwcProbeRefreshExecutor{}))

	_, err := svc.FetchOpenAIModelsList(context.Background(), account)
	require.NoError(t, err)
	require.Equal(t, []string{"Bearer " + siwcProbeFreshToken}, upstream.authorizations())
}

func TestSIWCProbeFetchCodexModelsManifestUsesRefreshedToken(t *testing.T) {
	account := newSIWCProbeAccount(true)
	repo := newSIWCProbeRepo(account)
	upstream := &siwcProbeUpstream{responses: []*http.Response{siwcProbeResponse(http.StatusOK, siwcProbeModelsList)}}
	svc := newSIWCProbeGatewayService(repo, upstream, newSIWCProbeTokenProvider(repo, &siwcProbeRefreshExecutor{}))

	_, err := svc.FetchCodexModelsManifest(context.Background(), account, "0.150.0", "")
	require.NoError(t, err)
	require.Equal(t, []string{"Bearer " + siwcProbeFreshToken}, upstream.authorizations())
}

func TestSIWCProbeFetchCodexModelsManifest401InvalidatesTokenCache(t *testing.T) {
	account := newSIWCProbeAccount(false)
	repo := newSIWCProbeRepo(account)
	upstream := &siwcProbeUpstream{responses: []*http.Response{
		siwcProbeResponse(http.StatusUnauthorized, `{"error":{"message":"invalid token"}}`),
	}}
	invalidator := &siwcProbeTokenInvalidator{}
	rateLimitService := NewRateLimitService(repo, nil, &config.Config{}, nil, nil)
	rateLimitService.SetTokenCacheInvalidator(invalidator)
	svc := newSIWCProbeGatewayService(repo, upstream, nil)
	svc.rateLimitService = rateLimitService
	rateLimitService.SetAccountRuntimeBlocker(svc)

	_, err := svc.FetchCodexModelsManifest(context.Background(), account, "0.150.0", "")
	require.Error(t, err)
	require.EqualValues(t, 1, invalidator.calls.Load(), "SIWC manifest 401 must invalidate the cached token")
}

func TestSIWCProbeFetchOpenAIModelsList401InvalidatesTokenCache(t *testing.T) {
	account := newSIWCProbeAccount(false)
	repo := newSIWCProbeRepo(account)
	upstream := &siwcProbeUpstream{responses: []*http.Response{
		siwcProbeResponse(http.StatusUnauthorized, `{"error":{"message":"invalid token"}}`),
	}}
	invalidator := &siwcProbeTokenInvalidator{}
	rateLimitService := NewRateLimitService(repo, nil, &config.Config{}, nil, nil)
	rateLimitService.SetTokenCacheInvalidator(invalidator)
	svc := newSIWCProbeGatewayService(repo, upstream, nil)
	svc.rateLimitService = rateLimitService
	rateLimitService.SetAccountRuntimeBlocker(svc)

	_, err := svc.FetchOpenAIModelsList(context.Background(), account)
	require.Error(t, err)
	require.EqualValues(t, 1, invalidator.calls.Load(), "SIWC models list 401 must invalidate the cached token")
}

func TestSIWCProbeCustomBaseURLManifestKeepsVendorModelsAndMergesSyncedMetadata(t *testing.T) {
	account := newSIWCProbeAccount(false)
	account.Credentials["base_url"] = "https://siwc-proxy.example"
	account.SetUpstreamModelMetadataSnapshot(UpstreamModelMetadataSnapshot{Models: map[string]UpstreamModelMetadata{
		"vendor-reasoner": {ID: "vendor-reasoner", DisplayName: "Vendor Reasoner", ContextWindow: 777_000},
	}})
	repo := newSIWCProbeRepo(account)
	upstream := &siwcProbeUpstream{responses: []*http.Response{siwcProbeResponse(http.StatusOK,
		`{"object":"list","data":[{"id":"vendor-reasoner","object":"model"},{"id":"gpt-5.4","object":"model"}]}`)}}
	svc := newSIWCProbeGatewayService(repo, upstream, nil)

	manifest, err := svc.FetchCodexModelsManifest(context.Background(), account, "0.150.0", "")
	require.NoError(t, err)
	require.Equal(t, "https://siwc-proxy.example/v1/models", upstream.requests[0].URL.String())
	require.Contains(t, codexManifestModelSlugs(t, manifest.Body), "vendor-reasoner",
		"a custom SIWC base_url must not be filtered by the official OpenAI catalog")

	require.NoError(t, svc.CompleteAPIKeyCodexModelsManifestForClient(manifest, account))
	var vendor map[string]any
	for _, model := range decodeCodexManifestModels(t, manifest.Body) {
		if model["slug"] == "vendor-reasoner" {
			vendor = model
		}
	}
	require.NotNil(t, vendor)
	require.Equal(t, "Vendor Reasoner", vendor["display_name"])
	require.EqualValues(t, 777_000, vendor["context_window"])
}

func TestSIWCProbeOpenAIStandardModelsBaseURL(t *testing.T) {
	official := newSIWCProbeAccount(false)
	custom := newSIWCProbeAccount(false)
	custom.Credentials["base_url"] = "https://siwc-proxy.example"
	apiKey := &Account{Platform: PlatformOpenAI, Type: AccountTypeAPIKey, Credentials: map[string]any{"api_key": "sk", "base_url": "https://compat.example"}}

	require.True(t, isOfficialOpenAIModelsBaseURL(openAIStandardModelsBaseURL(official)))
	require.True(t, isOfficialOpenAICodexAccount(official))
	require.Equal(t, "https://siwc-proxy.example", openAIStandardModelsBaseURL(custom))
	require.False(t, isOfficialOpenAIModelsBaseURL(openAIStandardModelsBaseURL(custom)))
	require.False(t, isOfficialOpenAICodexAccount(custom))
	require.Equal(t, "https://compat.example", openAIStandardModelsBaseURL(apiKey))
	require.False(t, isOfficialOpenAICodexAccount(apiKey))
}
