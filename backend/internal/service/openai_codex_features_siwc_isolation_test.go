package service

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

const siwcIsolationTestFingerprintSeed = "5b0f3f8e-3c55-4a39-9c1b-2f1a5c6c7d11"

// newSIWCIsolationTestAccount builds an OpenAI OAuth account. When siwc is true
// it carries auth_mode=siwc; extra simulates residue left behind by an in-place
// codex -> siwc re-authorization.
func newSIWCIsolationTestAccount(siwc bool, extra map[string]any) *Account {
	credentials := map[string]any{
		"access_token":       "token",
		"chatgpt_account_id": "chatgpt-acct-1",
		"chatgpt_user_id":    "chatgpt-user-1",
	}
	if siwc {
		credentials["auth_mode"] = OpenAIAuthModeSIWC
	}
	return &Account{
		ID:          9301,
		Name:        "siwc-isolation",
		Platform:    PlatformOpenAI,
		Type:        AccountTypeOAuth,
		Status:      StatusActive,
		Schedulable: true,
		Credentials: credentials,
		Extra:       extra,
	}
}

func TestSupportsCodexOnlyFeatures_ExcludesSIWCOnly(t *testing.T) {
	siwc := newSIWCIsolationTestAccount(true, nil)
	codex := newSIWCIsolationTestAccount(false, nil)
	setupToken := &Account{Platform: PlatformOpenAI, Type: AccountTypeSetupToken}
	apiKey := &Account{Platform: PlatformOpenAI, Type: AccountTypeAPIKey}

	require.True(t, siwc.IsOpenAIOAuthLike(), "IsOpenAIOAuthLike semantics must stay unchanged for scheduling/model filtering")
	require.False(t, siwc.SupportsCodexOnlyFeatures())
	require.True(t, codex.SupportsCodexOnlyFeatures())
	require.True(t, setupToken.SupportsCodexOnlyFeatures())
	require.False(t, apiKey.SupportsCodexOnlyFeatures())
	require.False(t, (*Account)(nil).SupportsCodexOnlyFeatures())
}

// 1. Namespace flattening.
func TestSIWCIsolation_NamespaceFlatteningNeverAppliesToSIWC(t *testing.T) {
	residue := map[string]any{"openai_responses_flatten_namespaces": true}
	siwc := newSIWCIsolationTestAccount(true, residue)

	require.False(t, siwc.IsOpenAIResponsesFlattenNamespacesEnabled(), "residual flatten switch must not apply to SIWC")
	require.False(t, shouldFlattenOpenAIResponsesNamespaces(siwc, OpenAIUpstreamTransportHTTPSSE, false, true), "compact path must not flatten for SIWC")
	require.False(t, shouldFlattenOpenAIResponsesNamespaces(siwc, OpenAIUpstreamTransportHTTPSSE, false, false), "residual flatten switch must not flatten /responses for SIWC")
	require.False(t, shouldFlattenOpenAIResponsesNamespaces(siwc, OpenAIUpstreamTransportResponsesWebsocketV2, true, false))
}

func TestSIWCIsolation_NamespaceFlatteningCodexOAuthUnchanged(t *testing.T) {
	plain := newSIWCIsolationTestAccount(false, nil)
	require.True(t, shouldFlattenOpenAIResponsesNamespaces(plain, OpenAIUpstreamTransportHTTPSSE, false, true), "Codex OAuth compact keeps flattening")
	require.False(t, shouldFlattenOpenAIResponsesNamespaces(plain, OpenAIUpstreamTransportHTTPSSE, false, false))

	enabled := newSIWCIsolationTestAccount(false, map[string]any{"openai_responses_flatten_namespaces": true})
	require.True(t, enabled.IsOpenAIResponsesFlattenNamespacesEnabled())
	require.True(t, shouldFlattenOpenAIResponsesNamespaces(enabled, OpenAIUpstreamTransportHTTPSSE, false, false))
	require.False(t, shouldFlattenOpenAIResponsesNamespaces(enabled, OpenAIUpstreamTransportResponsesWebsocketV2, false, false))
}

// 2. Codex image_generation bridge and explicit tool policy.
func TestSIWCIsolation_CodexImageGenerationBridgeAlwaysOffForSIWC(t *testing.T) {
	groupID := int64(9302)
	channel := &Channel{ID: 1, Status: StatusActive, FeaturesConfig: map[string]any{
		featureKeyCodexImageGenerationBridge: map[string]any{PlatformOpenAI: true},
	}}
	cases := map[string]*Account{
		"global/channel enabled": newSIWCIsolationTestAccount(true, nil),
		"residual account extra": newSIWCIsolationTestAccount(true, map[string]any{featureKeyCodexImageGenerationBridge: true}),
		"residual nested extra": newSIWCIsolationTestAccount(true, map[string]any{
			PlatformOpenAI: map[string]any{"codex_image_generation_bridge_enabled": true},
		}),
	}
	for name, account := range cases {
		t.Run(name, func(t *testing.T) {
			svc := newOpenAIImageGenerationControlTestService(&httpUpstreamRecorder{})
			svc.cfg.Gateway.CodexImageGenerationBridgeEnabled = true
			svc.channelService = newOpenAIImageGenerationControlChannelService(groupID, channel)
			require.False(t, svc.isCodexImageGenerationBridgeEnabled(context.Background(), account, &APIKey{GroupID: &groupID}))
			require.Nil(t, account.CodexImageGenerationBridgeOverride())
		})
	}

	siwcStrip := newSIWCIsolationTestAccount(true, map[string]any{featureKeyCodexImageGenerationExplicitToolPolicy: "strip"})
	require.Equal(t, codexImageGenerationExplicitToolPolicyAllow, siwcStrip.CodexImageGenerationExplicitToolPolicy(), "residual strip policy must not rewrite SIWC tools")
	siwcNestedStrip := newSIWCIsolationTestAccount(true, map[string]any{
		PlatformOpenAI: map[string]any{featureKeyCodexImageGenerationExplicitToolPolicy: "strip"},
	})
	require.Equal(t, codexImageGenerationExplicitToolPolicyAllow, siwcNestedStrip.CodexImageGenerationExplicitToolPolicy())
}

func TestSIWCIsolation_ForwardSkipsCodexImageBridgeAndExplicitStrip(t *testing.T) {
	gin.SetMode(gin.TestMode)
	newSSEResponse := func() *http.Response {
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     http.Header{"Content-Type": []string{"text/event-stream"}},
			Body: io.NopCloser(strings.NewReader(strings.Join([]string{
				`data: {"type":"response.output_text.delta","delta":"ok"}`,
				"",
				`data: {"type":"response.completed","response":{"id":"resp_siwc_img","model":"gpt-5.4","usage":{"input_tokens":2,"output_tokens":1}}}`,
				"",
				"data: [DONE]",
				"",
			}, "\n"))),
		}
	}

	// Text-only Codex CLI request with bridge enabled globally + in extra: SIWC must not inject image_generation.
	upstreamInject := &httpUpstreamRecorder{resp: newSSEResponse()}
	svcInject := newOpenAIImageGenerationControlTestService(upstreamInject)
	svcInject.cfg.Gateway.CodexImageGenerationBridgeEnabled = true
	cInject, _ := newOpenAIImageGenerationControlTestContext(true, "codex_cli_rs/0.98.0")
	siwcBridge := newSIWCIsolationTestAccount(true, map[string]any{featureKeyCodexImageGenerationBridge: true})
	_, err := svcInject.Forward(context.Background(), cInject, siwcBridge, []byte(`{"model":"gpt-5.4","input":"hello","stream":true}`))
	require.NoError(t, err)
	require.False(t, gjson.GetBytes(upstreamInject.lastBody, `tools.#(type=="image_generation")`).Exists(), "SIWC must not inject Codex hosted image_generation tool")

	// Explicit image_generation tool with residual strip policy: SIWC must preserve client tool.
	upstreamStrip := &httpUpstreamRecorder{resp: newSSEResponse()}
	svcStrip := newOpenAIImageGenerationControlTestService(upstreamStrip)
	cStrip, _ := newOpenAIImageGenerationControlTestContext(true, "codex_cli_rs/0.98.0")
	siwcStrip := newSIWCIsolationTestAccount(true, map[string]any{
		featureKeyCodexImageGenerationExplicitToolPolicy: codexImageGenerationExplicitToolPolicyStrip,
	})
	_, err = svcStrip.Forward(context.Background(), cStrip, siwcStrip, []byte(`{"model":"gpt-5.4","input":"draw","stream":true,"tools":[{"type":"image_generation"}]}`))
	require.NoError(t, err)
	require.True(t, gjson.GetBytes(upstreamStrip.lastBody, `tools.#(type=="image_generation")`).Exists(), "SIWC must not strip explicit image_generation tool via residual Codex policy")
}

func TestSIWCIsolation_CodexImageGenerationBridgeCodexOAuthUnchanged(t *testing.T) {
	groupID := int64(9303)
	svc := newOpenAIImageGenerationControlTestService(&httpUpstreamRecorder{})
	svc.cfg.Gateway.CodexImageGenerationBridgeEnabled = true
	require.True(t, svc.isCodexImageGenerationBridgeEnabled(context.Background(), newSIWCIsolationTestAccount(false, nil), &APIKey{GroupID: &groupID}))

	svc.cfg.Gateway.CodexImageGenerationBridgeEnabled = false
	svc.channelService = newOpenAIImageGenerationControlChannelService(groupID, &Channel{ID: 1, Status: StatusActive, FeaturesConfig: map[string]any{
		featureKeyCodexImageGenerationBridge: map[string]any{PlatformOpenAI: true},
	}})
	require.True(t, svc.isCodexImageGenerationBridgeEnabled(context.Background(), newSIWCIsolationTestAccount(false, nil), &APIKey{GroupID: &groupID}))

	codexStrip := newSIWCIsolationTestAccount(false, map[string]any{featureKeyCodexImageGenerationExplicitToolPolicy: "strip"})
	require.Equal(t, codexImageGenerationExplicitToolPolicyStrip, codexStrip.CodexImageGenerationExplicitToolPolicy())
}

// 3. WS pool fingerprint bucketing.
func TestSIWCIsolation_WSPoolFingerprintBucketingIgnoresSIWC(t *testing.T) {
	extra := map[string]any{
		codexFingerprintModeExtraKey: string(codexFingerprintFull),
		codexFingerprintSeedExtraKey: siwcIsolationTestFingerprintSeed,
	}
	headers := http.Header{}
	headers.Set("x-codex-installation-id", "install-1")
	headers.Set("session_id", "session-1")
	headers.Set("thread-id", "thread-1")

	siwc := newSIWCIsolationTestAccount(true, extra)
	apiKey := &Account{Platform: PlatformOpenAI, Type: AccountTypeAPIKey, Extra: extra}
	require.Equal(t, codexFingerprintOff, activeCodexFingerprintMode(siwc))
	siwcKey := normalizeOpenAIWSHandshakeCompatibility(siwc, headers)
	require.Empty(t, siwcKey.codexInstallationID)
	require.Empty(t, siwcKey.sessionIDUnderscore)
	require.Empty(t, siwcKey.threadID)
	require.Equal(t, normalizeOpenAIWSHandshakeCompatibility(apiKey, headers), siwcKey, "SIWC buckets like a non-Codex account")

	codex := newSIWCIsolationTestAccount(false, extra)
	require.Equal(t, codexFingerprintFull, activeCodexFingerprintMode(codex))
	codexKey := normalizeOpenAIWSHandshakeCompatibility(codex, headers)
	require.Equal(t, "install-1", codexKey.codexInstallationID)
	require.Equal(t, "session-1", codexKey.sessionIDUnderscore)
	require.Equal(t, "thread-1", codexKey.threadID)
}

// 4. WS client_metadata / prompt_cache_key identity rewrite.
func newSIWCIsolationGinContext(t *testing.T) *gin.Context {
	t.Helper()
	gin.SetMode(gin.TestMode)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodGet, "/v1/responses", nil)
	c.Request.Header.Set("session_id", "client-session")
	c.Set("api_key", &APIKey{ID: 77})
	return c
}

func TestSIWCIsolation_WSIdentityRewriteSkipsSIWCBody(t *testing.T) {
	payload := []byte(`{"type":"response.create","model":"gpt-5.5","prompt_cache_key":"client-session","client_metadata":{"session_id":"client-session","x-codex-installation-id":"install-1"}}`)
	siwc := newSIWCIsolationTestAccount(true, map[string]any{codexFingerprintSeedExtraKey: siwcIsolationTestFingerprintSeed})
	require.NotEmpty(t, codexAccountIdentityNamespace(siwc), "SIWC keeps its namespace for header session_id isolation")

	got, changed, err := applyOpenAIWSCodexAccountIdentityPayload(newSIWCIsolationGinContext(t), siwc, payload)
	require.NoError(t, err)
	require.False(t, changed)
	require.Equal(t, string(payload), string(got), "SIWC WS body must match HTTP Forward: no prompt_cache_key/client_metadata rewrite")
}

func TestSIWCIsolation_WSIdentityRewriteCodexOAuthUnchanged(t *testing.T) {
	payload := []byte(`{"type":"response.create","model":"gpt-5.5","prompt_cache_key":"client-session","client_metadata":{"session_id":"client-session","x-codex-installation-id":"install-1"}}`)
	codex := newSIWCIsolationTestAccount(false, nil)

	got, changed, err := applyOpenAIWSCodexAccountIdentityPayload(newSIWCIsolationGinContext(t), codex, payload)
	require.NoError(t, err)
	require.True(t, changed)
	want, wantChanged, err := applyCodexAccountIdentityClientMetadataRaw(payload, codex, 77, "client-session")
	require.NoError(t, err)
	require.True(t, wantChanged)
	require.JSONEq(t, string(want), string(got))
	require.NotEqual(t, "client-session", gjson.GetBytes(got, "prompt_cache_key").String())
	require.NotEqual(t, "client-session", gjson.GetBytes(got, "client_metadata.session_id").String())
}

// 5. Responses Lite tool rewrite.
func TestSIWCIsolation_ResponsesLiteUsesAPIKeyPathForSIWC(t *testing.T) {
	body := []byte(`{"model":"gpt-5.5","tools":[{"type":"function","name":"shell"},{"type":"namespace","name":"collaboration","tools":[{"type":"function","name":"spawn_agent"}]}],"input":[{"type":"message","role":"user","content":"hi"}]}`)
	apiKey := &Account{Platform: PlatformOpenAI, Type: AccountTypeAPIKey}

	siwcOut, _, siwcErr := normalizeOpenAIResponsesLitePayloadForAccount(body, newSIWCIsolationTestAccount(true, nil))
	apiKeyOut, _, apiKeyErr := normalizeOpenAIResponsesLitePayloadForAccount(body, apiKey)
	require.NoError(t, siwcErr)
	require.NoError(t, apiKeyErr)
	require.JSONEq(t, string(apiKeyOut), string(siwcOut))
	require.Equal(t, "namespace", gjson.GetBytes(siwcOut, "tools.1.type").String(), "SIWC must not move namespace tools into additional_tools")

	codexOut, codexChanged, codexErr := normalizeOpenAIResponsesLitePayloadForAccount(body, newSIWCIsolationTestAccount(false, nil))
	require.NoError(t, codexErr)
	require.True(t, codexChanged)
	require.False(t, gjson.GetBytes(codexOut, `tools.#(type=="namespace")`).Exists(), "Codex OAuth still relocates namespace tools")
}

// 6. Codex rate-limit header ingestion.
func TestSIWCIsolation_CodexRateLimitHeaderIngestion(t *testing.T) {
	parentID := int64(1)
	shadow := newSIWCIsolationTestAccount(false, nil)
	shadow.ParentAccountID = &parentID

	require.False(t, newSIWCIsolationTestAccount(true, nil).CanIngestCodexRateLimitHeaders(), "SIWC codex_* windows come only from /wham/usage")
	require.True(t, newSIWCIsolationTestAccount(false, nil).CanIngestCodexRateLimitHeaders())
	require.False(t, shadow.CanIngestCodexRateLimitHeaders(), "spark shadows keep using /wham/usage bengalfox")
	require.False(t, (*Account)(nil).CanIngestCodexRateLimitHeaders())
}

func TestSIWCIsolation_HTTPForwardingSkipsCodexRateLimitHeadersAcrossEndpoints(t *testing.T) {
	gin.SetMode(gin.TestMode)

	newRateLimitSSEResp := func() *http.Response {
		headers := make(http.Header)
		headers.Set("Content-Type", "text/event-stream")
		headers.Set("x-codex-primary-used-percent", "42")
		headers.Set("x-codex-primary-window-minutes", "300")
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     headers,
			Body: io.NopCloser(strings.NewReader(strings.Join([]string{
				`data: {"type":"response.created","response":{"id":"resp_rl","model":"gpt-5.4"}}`,
				"",
				`data: {"type":"response.output_text.delta","delta":"hi"}`,
				"",
				`data: {"type":"response.completed","response":{"id":"resp_rl","model":"gpt-5.4","output":[{"type":"message","role":"assistant","content":[{"type":"output_text","text":"hi"}]}],"usage":{"input_tokens":3,"output_tokens":1,"total_tokens":4,"input_tokens_details":{"cached_tokens":0}}}}`,
				"",
				"data: [DONE]",
				"",
			}, "\n"))),
		}
	}

	endpoints := []struct {
		name        string
		passthrough bool
		call        func(svc *OpenAIGatewayService, c *gin.Context, account *Account) error
		path        string
	}{
		{
			name: "responses_forward",
			path: "/v1/responses",
			call: func(svc *OpenAIGatewayService, c *gin.Context, account *Account) error {
				_, err := svc.Forward(context.Background(), c, account, []byte(`{"model":"gpt-5.4","stream":true,"input":"hi"}`))
				return err
			},
		},
		{
			name:        "responses_passthrough",
			passthrough: true,
			path:        "/v1/responses",
			call: func(svc *OpenAIGatewayService, c *gin.Context, account *Account) error {
				_, err := svc.Forward(context.Background(), c, account, []byte(`{"model":"gpt-5.4","stream":true,"input":[{"type":"message","role":"user","content":"hi"}]}`))
				return err
			},
		},
		{
			name: "chat_completions",
			path: "/v1/chat/completions",
			call: func(svc *OpenAIGatewayService, c *gin.Context, account *Account) error {
				_, err := svc.ForwardAsChatCompletions(context.Background(), c, account, []byte(`{"model":"gpt-5.4","stream":true,"messages":[{"role":"user","content":"hi"}]}`), "", "")
				return err
			},
		},
		{
			name: "anthropic_messages",
			path: "/v1/messages",
			call: func(svc *OpenAIGatewayService, c *gin.Context, account *Account) error {
				_, err := svc.ForwardAsAnthropic(context.Background(), c, account, []byte(`{"model":"gpt-5.4","max_tokens":16,"stream":true,"messages":[{"role":"user","content":"hi"}]}`), "", "")
				return err
			},
		},
	}

	for idx, ep := range endpoints {
		idx := idx
		t.Run(ep.name, func(t *testing.T) {
			extra := map[string]any{}
			if ep.passthrough {
				extra["openai_passthrough"] = true
			}

			// Distinct account IDs per subtest avoid the global codexSnapshotThrottle window.
			siwcID := int64(9410 + idx*10 + 1)
			codexID := int64(9410 + idx*10 + 2)

			// SIWC must never persist x-codex-* rate-limit headers from any endpoint.
			siwcRepo := &accountUsageCodexProbeRepo{updateExtraCh: make(chan map[string]any, 2)}
			siwcSvc := &OpenAIGatewayService{
				accountRepo:  siwcRepo,
				cfg:          &config.Config{},
				httpUpstream: &httpUpstreamRecorder{resp: newRateLimitSSEResp()},
			}
			siwc := newSIWCIsolationTestAccount(true, extra)
			siwc.ID = siwcID
			cSIWC, _ := gin.CreateTestContext(httptest.NewRecorder())
			cSIWC.Request = httptest.NewRequest(http.MethodPost, ep.path, bytes.NewReader(nil))
			require.NoError(t, ep.call(siwcSvc, cSIWC, siwc))
			select {
			case got := <-siwcRepo.updateExtraCh:
				t.Fatalf("SIWC unexpectedly persisted codex rate-limit headers on %s: %v", ep.name, got)
			case <-time.After(40 * time.Millisecond):
			}

			// Standard Codex OAuth continues to persist x-codex-* rate-limit headers.
			codexRepo := &accountUsageCodexProbeRepo{updateExtraCh: make(chan map[string]any, 2)}
			codexSvc := &OpenAIGatewayService{
				accountRepo:  codexRepo,
				cfg:          &config.Config{},
				httpUpstream: &httpUpstreamRecorder{resp: newRateLimitSSEResp()},
			}
			codex := newSIWCIsolationTestAccount(false, extra)
			codex.ID = codexID
			cCodex, _ := gin.CreateTestContext(httptest.NewRecorder())
			cCodex.Request = httptest.NewRequest(http.MethodPost, ep.path, bytes.NewReader(nil))
			require.NoError(t, ep.call(codexSvc, cCodex, codex))
			select {
			case got := <-codexRepo.updateExtraCh:
				require.Equal(t, 42.0, got["codex_5h_used_percent"])
			case <-time.After(time.Second):
				t.Fatalf("Codex OAuth did not persist codex rate-limit headers on %s", ep.name)
			}
		})
	}
}
