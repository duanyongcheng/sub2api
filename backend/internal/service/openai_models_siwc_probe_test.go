package service

import (
	"context"
	"encoding/json"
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

func TestSIWCCodexModelsManifestExcludesAudioAndUnsupportedCapabilities(t *testing.T) {
	siwcAccount := *newSIWCProbeAccount(false)
	siwcAccount.SetUpstreamModelMetadataSnapshot(UpstreamModelMetadataSnapshot{
		Models: map[string]UpstreamModelMetadata{
			"gpt-6.3-astra": {
				ID:              "gpt-6.3-astra",
				InputModalities: []string{"text", "image", "audio"},
				CodexToolCapabilities: map[string]json.RawMessage{
					"supports_search_tool": json.RawMessage("true"),
					"use_responses_lite":   json.RawMessage("true"),
				},
			},
		},
	})
	codexOAuth := Account{ID: 99, Platform: PlatformOpenAI, Type: AccountTypeOAuth}

	for _, tc := range []struct {
		name     string
		accounts []Account
		models   []string
	}{
		{"SIWC account group", []Account{siwcAccount}, []string{"gpt-6.3-astra", "gpt-6.2-sol"}},
		{"mixed Codex OAuth and SIWC group", []Account{codexOAuth, siwcAccount}, []string{"gpt-6.3-astra", "gpt-6.2-sol"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc := &GatewayService{accountRepo: codexModelsVisibilityAccountRepo{byGroup: map[int64][]Account{1: tc.accounts}}}
			body, err := svc.BuildCodexModelsManifestForGroup(context.Background(), &Group{ID: 1, Platform: PlatformOpenAI}, "", tc.models)
			require.NoError(t, err)
			models := decodeCodexManifestModels(t, body)
			require.Len(t, models, 2)
			for _, model := range models {
				require.Equal(t, []any{"text", "image"}, model["input_modalities"], "slug=%v", model["slug"])
				require.Equal(t, false, model["supports_search_tool"], "slug=%v", model["slug"])
				require.Equal(t, false, model["use_responses_lite"], "slug=%v", model["slug"])
				if _, hasEffortUpdates := model["supports_reasoning_effort_updates"]; hasEffortUpdates {
					require.Equal(t, false, model["supports_reasoning_effort_updates"], "slug=%v", model["slug"])
				}
			}
		})
	}

	for _, fixture := range []struct {
		name      string
		source    string
		converted bool
		wantByID  map[string][]any
	}{
		{
			name:      "standard OpenAI model list with audio",
			source:    `{"object":"list","data":[{"id":"gpt-6.3-astra","input_modalities":["text","image","audio"]},{"id":"gpt-6.2-sol","input_modalities":["text","image","audio"]}]}`,
			converted: true,
			wantByID: map[string][]any{
				"gpt-6.3-astra": {"text", "image"},
				"gpt-6.2-sol":   {"text", "image"},
			},
		},
		{
			name:      "native Codex manifest with audio and unsupported SIWC flags",
			source:    `{"models":[{"slug":"gpt-6.3-astra","input_modalities":["text","image","audio"],"supports_search_tool":true,"use_responses_lite":true,"supports_reasoning_effort_updates":true},{"slug":"o3-mini","input_modalities":["text","audio"],"supports_search_tool":true}]}`,
			converted: false,
			wantByID: map[string][]any{
				"gpt-6.3-astra": {"text", "image"},
				"o3-mini":       {"text"},
			},
		},
	} {
		t.Run(fixture.name, func(t *testing.T) {
			account := siwcAccount
			source := []byte(fixture.source)
			body := source
			if fixture.converted {
				body = convertOpenAIModelListToCodexManifestForAccount(source, &account)
			}
			manifest := &OpenAIModelsResponse{
				Body:                         body,
				upstreamSourceBody:           source,
				convertedFromOpenAIModelList: fixture.converted,
			}
			require.NoError(t, (&OpenAIGatewayService{}).CompleteAPIKeyCodexModelsManifestForClient(manifest, &account))
			models := decodeCodexManifestModels(t, manifest.Body)
			require.Len(t, models, 2)
			for _, model := range models {
				slug, ok := model["slug"].(string)
				require.True(t, ok)
				require.Equal(t, fixture.wantByID[slug], model["input_modalities"], "slug=%s", slug)
				require.Equal(t, false, model["supports_search_tool"], "slug=%s", slug)
				require.Equal(t, false, model["use_responses_lite"], "slug=%s", slug)
				if _, exists := model["supports_reasoning_effort_updates"]; exists {
					require.Equal(t, false, model["supports_reasoning_effort_updates"], "slug=%s", slug)
				}
			}
		})
	}
}
