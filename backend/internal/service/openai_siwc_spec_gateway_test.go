package service

// SIWC spec §6 regression tests (service + gateway): header normalization,
// standard Images selection, quota headers, compact content negotiation,
// routing-hint exclusion and the /v1/messages full-replay + prompt_cache_key
// contract. See .trellis/spec/backend/openai-siwc.md §3, §6, §7.

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"runtime"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func siwcSpecExpectedUA() string {
	return fmt.Sprintf("Sub2API (%s; %s)", runtime.GOOS, runtime.GOARCH)
}

func siwcSpecGatewayAccount(extra map[string]any) *Account {
	credentials := map[string]any{
		"auth_mode":    OpenAIAuthModeSIWC,
		"access_token": "siwc-token",
		"client_id":    "issued-client",
	}
	for key, value := range extra {
		credentials[key] = value
	}
	return &Account{
		ID: 31, Name: "siwc", Platform: PlatformOpenAI, Type: AccountTypeOAuth,
		Concurrency: 1, Status: StatusActive, Schedulable: true,
		Credentials: credentials,
	}
}

func siwcSpecGinContext(method, path string, body []byte) (*gin.Context, *httptest.ResponseRecorder) {
	gin.SetMode(gin.TestMode)
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(method, path, bytes.NewReader(body))
	return c, recorder
}

// ---------------------------------------------------------------------------
// ApplyOpenAISIWCHeaders
// ---------------------------------------------------------------------------

func TestSIWCSpecApplyHeadersStripsCodexIdentityAndPinsUserAgent(t *testing.T) {
	// spec §3: SIWC request headers remove Codex identity and workspace
	// headers and set User-Agent to "Sub2API (<os>; <arch>)".
	headers := make(http.Header)
	headers.Set("Authorization", "Bearer keep")
	headers.Set("Content-Type", "application/json")
	headers.Set("User-Agent", "codex_cli_rs/0.99.0 (Mac OS 15; arm64)")
	headers.Set("X-Codex-Turn-State", "drop")
	headers.Set("X-Codex-Window-Id", "drop")
	headers.Set("X-Codex-Routing-Hint", "model=gpt-5.4")
	headers["x-codex-beta-features"] = []string{"drop"} // raw lowercase key
	headers.Set("X-OAI-Attestation", "drop")
	headers["x-oai-web-search-eligible"] = []string{"drop"}
	headers.Set("X-OpenAI-Attach-Tracking", "drop")
	headers.Set("Originator", "codex_cli_rs")
	headers["originator"] = []string{"codex_cli_rs"}
	headers.Set("Version", "0.99.0")
	headers.Set("ChatGPT-Account-Id", "workspace-1")
	headers["chatgpt-account-id"] = []string{"workspace-1"}
	headers.Set("X-OpenAI-Fedramp", "true")
	headers.Set("Conversation_id", "conv-1")
	headers.Set("Thread-Id", "thread-1")
	headers.Set("X-OpenAI-Expected-Account-Id", "workspace-1")
	headers.Set("X-OpenAI-Subagent", "review")

	ApplyOpenAISIWCHeaders(headers)

	for key := range headers {
		lower := strings.ToLower(key)
		require.False(t, strings.HasPrefix(lower, "x-codex-"), "x-codex-* must be stripped: %s", key)
		require.False(t, strings.HasPrefix(lower, "x-oai-"), "x-oai-* must be stripped: %s", key)
		require.False(t, strings.HasPrefix(lower, "x-openai-attach-"), "x-openai-attach-* must be stripped: %s", key)
		switch lower {
		case "originator", "version", "chatgpt-account-id", "x-openai-fedramp", "conversation_id", "thread-id", "x-openai-expected-account-id", "x-openai-subagent":
			t.Fatalf("Codex identity/workspace header must be stripped: %s", key)
		}
	}
	require.Equal(t, siwcSpecExpectedUA(), headers.Get("User-Agent"))
	require.Len(t, headers.Values("User-Agent"), 1)
	require.Equal(t, "Bearer keep", headers.Get("Authorization"))
	require.Equal(t, "application/json", headers.Get("Content-Type"))
}

func TestSIWCSpecApplyHeadersMirrorsSessionToClientRequestID(t *testing.T) {
	// spec §3: preserve session_id as both session_id and X-Client-Request-Id when present.
	for _, name := range []string{"session_id", "Session-Id"} {
		t.Run(name, func(t *testing.T) {
			headers := make(http.Header)
			headers.Set(name, "session-9")
			headers.Set("X-Client-Request-Id", "stale")
			ApplyOpenAISIWCHeaders(headers)
			require.Equal(t, "session-9", headers.Get("session_id"))
			require.Equal(t, "session-9", headers.Get("X-Client-Request-Id"))
			require.Empty(t, headers.Get("Session-Id"), "hyphenated session-id spelling must not be forwarded")
		})
	}
	ApplyOpenAISIWCHeaders(nil) // nil-safe
}

// ---------------------------------------------------------------------------
// buildCodexQuotaHeaders
// ---------------------------------------------------------------------------

func TestSIWCSpecQuotaHeadersUseSub2APIUserAgent(t *testing.T) {
	// spec §6 "quota headers": SIWC quota requests carry User-Agent "Sub2API (<os>; <arch>)".
	siwc := siwcSpecGatewayAccount(nil)
	codex := &Account{ID: 32, Platform: PlatformOpenAI, Type: AccountTypeOAuth, Credentials: map[string]any{"access_token": "codex"}}
	svc := &OpenAIQuotaService{accountRepo: &stubQuotaAccountRepo{accounts: map[int64]*Account{siwc.ID: siwc, codex.ID: codex}}}

	headers, _, err := svc.buildCodexQuotaHeaders(context.Background(), siwc.ID, "siwc-token", "acct", false)
	require.NoError(t, err)
	require.Equal(t, siwcSpecExpectedUA(), headers["user-agent"])
	require.Equal(t, "Bearer siwc-token", headers["authorization"])

	codexHeaders, _, err := svc.buildCodexQuotaHeaders(context.Background(), codex.ID, "codex", "acct", false)
	require.NoError(t, err)
	require.NotEqual(t, siwcSpecExpectedUA(), codexHeaders["user-agent"], "Codex accounts keep their own quota identity")
}

func TestSIWCSpecQuotaHeadersResolveShadowToSIWCParent(t *testing.T) {
	// spec §6 "quota headers": the SIWC identity is selected from the
	// credential account, so a shadow resolving to a SIWC parent also uses it.
	parent := siwcSpecGatewayAccount(nil)
	shadow := &Account{ID: 33, Platform: PlatformOpenAI, Type: AccountTypeOAuth, ParentAccountID: siwcInt64Ptr(parent.ID), QuotaDimension: QuotaDimensionSpark}
	svc := &OpenAIQuotaService{accountRepo: &stubQuotaAccountRepo{accounts: map[int64]*Account{parent.ID: parent, shadow.ID: shadow}}}
	headers, _, err := svc.buildCodexQuotaHeaders(context.Background(), shadow.ID, "siwc-token", "acct", false)
	require.NoError(t, err)
	require.Equal(t, siwcSpecExpectedUA(), headers["user-agent"])
}

// ---------------------------------------------------------------------------
// ForwardImages
// ---------------------------------------------------------------------------

func siwcSpecImagesOKResponse() *http.Response {
	return &http.Response{
		StatusCode: http.StatusOK,
		Header:     http.Header{"Content-Type": []string{"application/json"}},
		Body:       io.NopCloser(strings.NewReader(`{"created":1,"data":[{"b64_json":"aW1hZ2U="}]}`)),
	}
}

func siwcSpecImagesEditsBody(t *testing.T, model string) ([]byte, string) {
	t.Helper()
	var buf bytes.Buffer
	writer := multipart.NewWriter(&buf)
	require.NoError(t, writer.WriteField("model", model))
	require.NoError(t, writer.WriteField("prompt", "make it blue"))
	part, err := writer.CreateFormFile("image", "input.png")
	require.NoError(t, err)
	_, err = part.Write([]byte("png-bytes"))
	require.NoError(t, err)
	require.NoError(t, writer.Close())
	return buf.Bytes(), writer.FormDataContentType()
}

func siwcSpecInboundCodexHeaders(h http.Header) {
	h.Set("Originator", "codex_cli_rs")
	h.Set("X-Codex-Turn-State", "turn")
	h.Set("ChatGPT-Account-Id", "workspace")
	h.Set("User-Agent", "codex_cli_rs/0.99.0")
}

func requireSIWCSpecUpstreamHeaders(t *testing.T, req *http.Request) {
	t.Helper()
	require.Equal(t, "Bearer siwc-token", req.Header.Get("Authorization"))
	require.Equal(t, siwcSpecExpectedUA(), req.Header.Get("User-Agent"))
	require.Empty(t, req.Header.Get("Originator"))
	require.Empty(t, req.Header.Get("ChatGPT-Account-Id"))
	require.Empty(t, req.Header.Get("X-Codex-Turn-State"))
	require.NotEqual(t, "chatgpt.com", req.Host)
}

func TestSIWCSpecForwardImagesGenerationsUsesStandardEndpoint(t *testing.T) {
	// spec §3/§7: standard OpenAI Images endpoints remain available for SIWC:
	// /v1/images/generations JSON with prompt, routed to api.openai.com with
	// SIWC headers, never a ChatGPT conversational Images route.
	body := []byte(`{"model":"gpt-image-2","prompt":"a lighthouse","size":"1024x1024"}`)
	c, _ := siwcSpecGinContext(http.MethodPost, openAIImagesGenerationsEndpoint, body)
	c.Request.Header.Set("Content-Type", "application/json")
	siwcSpecInboundCodexHeaders(c.Request.Header)
	upstream := &httpUpstreamRecorder{resp: siwcSpecImagesOKResponse()}
	svc := &OpenAIGatewayService{cfg: &config.Config{}, httpUpstream: upstream}
	parsed, err := svc.ParseOpenAIImagesRequest(c, body)
	require.NoError(t, err)

	result, err := svc.ForwardImages(c.Request.Context(), c, siwcSpecGatewayAccount(nil), body, parsed, "")
	require.NoError(t, err)
	require.NotNil(t, result)
	require.Len(t, upstream.requests, 1)
	require.Equal(t, "https://api.openai.com/v1/images/generations", upstream.lastReq.URL.String())
	requireSIWCSpecUpstreamHeaders(t, upstream.lastReq)
	require.Equal(t, "application/json", upstream.lastReq.Header.Get("Content-Type"))
	require.Equal(t, "a lighthouse", gjson.GetBytes(upstream.lastBody, "prompt").String())
	require.Equal(t, "gpt-image-2", gjson.GetBytes(upstream.lastBody, "model").String())
}

func TestSIWCSpecForwardImagesEditsUsesMultipartStandardEndpoint(t *testing.T) {
	// spec §3: /v1/images/edits uses multipart form data and preserves the request content type.
	body, contentType := siwcSpecImagesEditsBody(t, "gpt-image-2")
	c, _ := siwcSpecGinContext(http.MethodPost, openAIImagesEditsEndpoint, body)
	c.Request.Header.Set("Content-Type", contentType)
	siwcSpecInboundCodexHeaders(c.Request.Header)
	upstream := &httpUpstreamRecorder{resp: siwcSpecImagesOKResponse()}
	svc := &OpenAIGatewayService{cfg: &config.Config{}, httpUpstream: upstream}
	parsed, err := svc.ParseOpenAIImagesRequest(c, body)
	require.NoError(t, err)

	_, err = svc.ForwardImages(c.Request.Context(), c, siwcSpecGatewayAccount(nil), body, parsed, "")
	require.NoError(t, err)
	require.Len(t, upstream.requests, 1)
	require.Equal(t, "https://api.openai.com/v1/images/edits", upstream.lastReq.URL.String())
	requireSIWCSpecUpstreamHeaders(t, upstream.lastReq)
	require.True(t, strings.HasPrefix(upstream.lastReq.Header.Get("Content-Type"), "multipart/form-data; boundary="), upstream.lastReq.Header.Get("Content-Type"))

	reader := httptest.NewRequest(http.MethodPost, "/", bytes.NewReader(upstream.lastBody))
	reader.Header.Set("Content-Type", upstream.lastReq.Header.Get("Content-Type"))
	require.NoError(t, reader.ParseMultipartForm(1<<20))
	require.Equal(t, "gpt-image-2", reader.FormValue("model"))
	require.Equal(t, "make it blue", reader.FormValue("prompt"))
	file, _, err := reader.FormFile("image")
	require.NoError(t, err)
	defer func() { _ = file.Close() }()
	data, err := io.ReadAll(file)
	require.NoError(t, err)
	require.Equal(t, "png-bytes", string(data))
}

func TestSIWCSpecForwardImagesHonorsValidatedSIWCBaseURL(t *testing.T) {
	// spec §3: SIWC image forwarding validates a custom base_url.
	body := []byte(`{"model":"gpt-image-2","prompt":"p"}`)
	newCtx := func() *gin.Context {
		c, _ := siwcSpecGinContext(http.MethodPost, openAIImagesGenerationsEndpoint, body)
		c.Request.Header.Set("Content-Type", "application/json")
		return c
	}
	account := siwcSpecGatewayAccount(map[string]any{"base_url": "https://siwc-gw.example.com/v1"})

	t.Run("allowed base_url", func(t *testing.T) {
		c := newCtx()
		upstream := &httpUpstreamRecorder{resp: siwcSpecImagesOKResponse()}
		svc := &OpenAIGatewayService{cfg: &config.Config{}, httpUpstream: upstream}
		parsed, err := svc.ParseOpenAIImagesRequest(c, body)
		require.NoError(t, err)
		_, err = svc.ForwardImages(c.Request.Context(), c, account, body, parsed, "")
		require.NoError(t, err)
		require.Equal(t, "https://siwc-gw.example.com/v1/images/generations", upstream.lastReq.URL.String())
		requireSIWCSpecUpstreamHeaders(t, upstream.lastReq)
	})

	t.Run("base_url outside allowlist is rejected before any upstream call", func(t *testing.T) {
		c := newCtx()
		upstream := &httpUpstreamRecorder{resp: siwcSpecImagesOKResponse()}
		svc := &OpenAIGatewayService{cfg: &config.Config{Security: config.SecurityConfig{URLAllowlist: config.URLAllowlistConfig{
			Enabled: true, UpstreamHosts: []string{"api.openai.com"},
		}}}, httpUpstream: upstream}
		parsed, err := svc.ParseOpenAIImagesRequest(c, body)
		require.NoError(t, err)
		_, err = svc.ForwardImages(c.Request.Context(), c, account, body, parsed, "")
		require.Error(t, err)
		require.Empty(t, upstream.requests)
	})
}

func TestSIWCSpecForwardImagesRejectsNonGPTImageModels(t *testing.T) {
	// spec §3: SIWC Images stay on the standard GPT image family; non
	// gpt-image-* requests or mappings are rejected before forwarding.
	tests := []struct {
		name          string
		model         string
		channelMapped string
		mapping       map[string]any
	}{
		{name: "request model is a chat model", model: "gpt-5.4"},
		{name: "request model is dall-e", model: "dall-e-3"},
		{name: "account mapping to non gpt-image", model: "gpt-image-2", mapping: map[string]any{"gpt-image-2": "dall-e-3"}},
		{name: "account mapping to gemini image", model: "gpt-image-2", mapping: map[string]any{"gpt-image-2": "gemini-3-pro-image"}},
		{name: "channel mapping to non gpt-image", model: "gpt-image-2", channelMapped: "gpt-5.4"},
		{name: "channel mapping to gemini image", model: "gpt-image-2", channelMapped: "gemini-3-pro-image"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			extra := map[string]any{}
			if tt.mapping != nil {
				extra["model_mapping"] = tt.mapping
			}
			body := []byte(`{"model":"` + tt.model + `","prompt":"p"}`)
			c, _ := siwcSpecGinContext(http.MethodPost, openAIImagesGenerationsEndpoint, body)
			c.Request.Header.Set("Content-Type", "application/json")
			upstream := &httpUpstreamRecorder{resp: siwcSpecImagesOKResponse()}
			svc := &OpenAIGatewayService{cfg: &config.Config{}, httpUpstream: upstream}
			parsed := &OpenAIImagesRequest{Endpoint: openAIImagesGenerationsEndpoint, ContentType: "application/json", Model: tt.model, Prompt: "p"}
			_, err := svc.ForwardImages(c.Request.Context(), c, siwcSpecGatewayAccount(extra), body, parsed, tt.channelMapped)
			require.Error(t, err)
			require.Empty(t, upstream.requests, "rejected SIWC image request must not reach upstream")
		})
	}
}

func TestSIWCSpecForwardImagesRejectsGrokImagineMapping(t *testing.T) {
	// spec §3/§6: SIWC Images route to OpenAI's standard /v1/images/* endpoints
	// and must reject non-gpt-image-* requests and mappings (including xAI
	// grok-imagine-* models accepted by isOpenAIImageGenerationModel for Grok accounts).
	for _, tc := range []struct {
		name          string
		model         string
		channelMapped string
		mapping       map[string]any
	}{
		{name: "account maps gpt-image-2 to grok-imagine", model: "gpt-image-2", mapping: map[string]any{"gpt-image-2": "grok-imagine"}},
		{name: "account maps gpt-image-2 to grok-imagine-edit", model: "gpt-image-2", mapping: map[string]any{"gpt-image-2": "grok-imagine-edit"}},
		{name: "account maps gpt-image-2 to grok-imagine-image", model: "gpt-image-2", mapping: map[string]any{"gpt-image-2": "grok-imagine-image"}},
		{name: "channel maps gpt-image-2 to grok-imagine", model: "gpt-image-2", channelMapped: "grok-imagine"},
		{name: "direct grok-imagine request", model: "grok-imagine"},
		{name: "direct grok-imagine request mapped to gpt-image-2", model: "grok-imagine", mapping: map[string]any{"grok-imagine": "gpt-image-2"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			extra := map[string]any{}
			if tc.mapping != nil {
				extra["model_mapping"] = tc.mapping
			}
			body := []byte(`{"model":"` + tc.model + `","prompt":"p"}`)
			c, _ := siwcSpecGinContext(http.MethodPost, openAIImagesGenerationsEndpoint, body)
			c.Request.Header.Set("Content-Type", "application/json")
			upstream := &httpUpstreamRecorder{resp: siwcSpecImagesOKResponse()}
			svc := &OpenAIGatewayService{cfg: &config.Config{}, httpUpstream: upstream}
			account := siwcSpecGatewayAccount(extra)
			parsed := &OpenAIImagesRequest{Endpoint: openAIImagesGenerationsEndpoint, ContentType: "application/json", Model: tc.model, Prompt: "p"}
			_, err := svc.ForwardImages(c.Request.Context(), c, account, body, parsed, tc.channelMapped)
			require.Error(t, err)
			require.Empty(t, upstream.requests, "grok-imagine model on SIWC account must not reach api.openai.com")
		})
	}
}

// ---------------------------------------------------------------------------
// /responses/compact content negotiation
// ---------------------------------------------------------------------------

func TestSIWCSpecCompactBuildersNegotiateJSONAndDropStreamStore(t *testing.T) {
	// spec §3/§6 "compact content negotiation": SIWC compact requests target
	// /v1/responses/compact with Accept: application/json and a body without
	// stream/store.
	body := []byte(`{"model":"gpt-5.4","stream":true,"store":true,"temperature":0.3,"input":[{"role":"user","content":"compact me"}]}`)
	svc := &OpenAIGatewayService{cfg: &config.Config{}}
	for _, passthrough := range []bool{false, true} {
		t.Run(fmt.Sprintf("passthrough=%t", passthrough), func(t *testing.T) {
			c, _ := siwcSpecGinContext(http.MethodPost, "/v1/responses/compact", body)
			c.Request.Header.Set("Accept", "text/event-stream")
			account := siwcSpecGatewayAccount(nil)
			var req *http.Request
			var err error
			if passthrough {
				req, err = svc.buildUpstreamRequestOpenAIPassthrough(context.Background(), c, account, body, "siwc-token")
			} else {
				req, err = svc.buildUpstreamRequest(context.Background(), c, account, body, "siwc-token", true, "", false)
			}
			require.NoError(t, err)
			require.Equal(t, "https://api.openai.com/v1/responses/compact", req.URL.String())
			require.Equal(t, "application/json", req.Header.Get("Accept"))
			require.Len(t, req.Header.Values("Accept"), 1)
			require.Equal(t, "application/json", req.Header.Get("Content-Type"))
			require.Equal(t, siwcSpecExpectedUA(), req.Header.Get("User-Agent"))
			reqBody := readSIWCRequestBody(t, req)
			require.False(t, gjson.GetBytes(reqBody, "stream").Exists(), "compact body must drop stream: %s", reqBody)
			require.False(t, gjson.GetBytes(reqBody, "store").Exists(), "compact body must drop store: %s", reqBody)
			require.False(t, gjson.GetBytes(reqBody, "temperature").Exists())
			require.Equal(t, "compact me", gjson.GetBytes(reqBody, "input.0.content").String())
		})
	}
}

func TestSIWCSpecForwardCompactSendsJSONRequestUpstream(t *testing.T) {
	// spec §6 "compact content negotiation" end-to-end through Forward.
	body := []byte(`{"model":"gpt-5.4","stream":true,"store":true,"input":[{"role":"user","content":"compact me"}]}`)
	c, recorder := siwcSpecGinContext(http.MethodPost, "/v1/responses/compact", body)
	c.Request.Header.Set("Content-Type", "application/json")
	upstream := &httpUpstreamRecorder{resp: &http.Response{
		StatusCode: http.StatusOK,
		Header:     http.Header{"Content-Type": []string{"application/json"}},
		Body:       io.NopCloser(strings.NewReader(`{"id":"resp-compact","object":"response.compaction","output":[],"usage":{"input_tokens":3,"output_tokens":1,"total_tokens":4}}`)),
	}}
	svc := &OpenAIGatewayService{cfg: &config.Config{}, httpUpstream: upstream}

	_, err := svc.Forward(context.Background(), c, siwcSpecGatewayAccount(nil), body)
	require.NoError(t, err)
	require.NotNil(t, upstream.lastReq)
	require.Equal(t, "https://api.openai.com/v1/responses/compact", upstream.lastReq.URL.String())
	require.Equal(t, "application/json", upstream.lastReq.Header.Get("Accept"))
	require.False(t, gjson.GetBytes(upstream.lastBody, "stream").Exists(), "compact body must drop stream: %s", upstream.lastBody)
	require.False(t, gjson.GetBytes(upstream.lastBody, "store").Exists(), "compact body must drop store: %s", upstream.lastBody)
	require.Contains(t, recorder.Body.String(), "resp-compact")
}

// ---------------------------------------------------------------------------
// X-Codex-Routing-Hint exclusion
// ---------------------------------------------------------------------------

func TestSIWCSpecRoutingHintStrippedAndNeverGenerated(t *testing.T) {
	// spec §3/§6 "routing-hint exclusion": SIWC omits X-Codex-Routing-Hint;
	// any inbound spelling is stripped and no hint is synthesized.
	account := siwcSpecGatewayAccount(nil)
	rawLowerKey := "x-codex-routing-hint"
	newHeaders := func() http.Header {
		h := make(http.Header)
		h.Set("X-Codex-Routing-Hint", "model=forged")
		map[string][]string(h)[rawLowerKey] = []string{"model=forged-lower"}
		h.Set("Authorization", "Bearer keep")
		return h
	}

	h := newHeaders()
	setOpenAICodexRoutingHint(h, account, "gpt-5.4", "priority")
	require.Empty(t, h.Values("X-Codex-Routing-Hint"))
	require.Empty(t, map[string][]string(h)[rawLowerKey])
	require.Equal(t, "Bearer keep", h.Get("Authorization"))

	h = newHeaders()
	setOpenAICodexRoutingHintFromBody(h, account, []byte(`{"model":"gpt-5.4","service_tier":"flex"}`))
	require.Empty(t, h.Values("X-Codex-Routing-Hint"))
	require.Empty(t, map[string][]string(h)[rawLowerKey])

	// Control: a Codex OAuth account still receives the gateway-owned hint.
	codex := &Account{Platform: PlatformOpenAI, Type: AccountTypeOAuth, Credentials: map[string]any{"chatgpt_account_id": "acct"}}
	h = newHeaders()
	setOpenAICodexRoutingHint(h, codex, "gpt-5.4", "priority")
	require.Equal(t, "model=gpt-5.4;tier=priority", h.Get(openAICodexRoutingHintHeader))
}

func TestSIWCSpecHTTPBuildersOmitRoutingHint(t *testing.T) {
	// spec §6 "routing-hint exclusion" on the HTTP request builders.
	body := []byte(`{"model":"gpt-5.4","service_tier":"priority","input":"hi"}`)
	svc := &OpenAIGatewayService{cfg: &config.Config{}}
	for _, passthrough := range []bool{false, true} {
		t.Run(fmt.Sprintf("passthrough=%t", passthrough), func(t *testing.T) {
			c, _ := siwcSpecGinContext(http.MethodPost, "/v1/responses", body)
			c.Request.Header.Set("X-Codex-Routing-Hint", "model=forged")
			var req *http.Request
			var err error
			if passthrough {
				req, err = svc.buildUpstreamRequestOpenAIPassthrough(context.Background(), c, siwcSpecGatewayAccount(nil), body, "siwc-token")
			} else {
				req, err = svc.buildUpstreamRequest(context.Background(), c, siwcSpecGatewayAccount(nil), body, "siwc-token", true, "", true)
			}
			require.NoError(t, err)
			for key := range req.Header {
				require.NotEqual(t, openAICodexRoutingHintHeader, strings.ToLower(key))
			}
		})
	}
}

func TestSIWCSpecWebSocketHeadersOmitRoutingHint(t *testing.T) {
	// spec §3: Responses WebSocket requests for SIWC omit X-Codex-Routing-Hint.
	c, _ := siwcSpecGinContext(http.MethodGet, "/v1/responses", nil)
	c.Request.Header.Set("X-Codex-Routing-Hint", "model=forged")
	svc := &OpenAIGatewayService{cfg: &config.Config{}}
	headers, _, err := svc.buildOpenAIWSHeaders(context.Background(), c, siwcSpecGatewayAccount(nil), "siwc-token",
		OpenAIWSProtocolDecision{Transport: OpenAIUpstreamTransportResponsesWebsocketV2}, true, "", "", "", "gpt-5.4", "priority")
	require.NoError(t, err)
	for key := range headers {
		require.NotEqual(t, openAICodexRoutingHintHeader, strings.ToLower(key))
	}
}

// ---------------------------------------------------------------------------
// /v1/messages full replay + prompt_cache_key
// ---------------------------------------------------------------------------

func siwcSpecMessagesBody(count int) []byte {
	messages := make([]string, 0, count)
	for i := 0; i < count; i++ {
		role := "user"
		if i%2 == 1 {
			role = "assistant"
		}
		messages = append(messages, fmt.Sprintf(`{"role":"%s","content":"message-%02d"}`, role, i))
	}
	return []byte(`{"model":"claude-sonnet-4-5","max_tokens":16,"messages":[` + strings.Join(messages, ",") + `],"stream":false}`)
}

func TestSIWCSpecMessagesKeepFullReplayAndStablePromptCacheKey(t *testing.T) {
	// spec §3/§6: the /v1/messages bridge retains full SIWC multi-turn input
	// (no 12-message sliding window), derives a stable prompt_cache_key into
	// the Responses body and mirrors the tenant-isolated session_id to
	// X-Client-Request-Id, without Codex replay or identity transforms.
	total := openAICompatAnthropicReplayMaxTailMessages + 5
	body := siwcSpecMessagesBody(total)
	upstream := &httpUpstreamRecorder{responses: []*http.Response{
		openAICompatSSECompletedResponse("resp_siwc_1", "gpt-5.4"),
		openAICompatSSECompletedResponse("resp_siwc_2", "gpt-5.4"),
	}}
	svc := &OpenAIGatewayService{
		httpUpstream: upstream,
		cfg:          &config.Config{Security: config.SecurityConfig{URLAllowlist: config.URLAllowlistConfig{Enabled: false}}},
	}
	account := siwcSpecGatewayAccount(nil)

	run := func() (*http.Request, []byte) {
		c, _ := siwcSpecGinContext(http.MethodPost, "/v1/messages", body)
		c.Request.Header.Set("Content-Type", "application/json")
		result, err := svc.ForwardAsAnthropic(context.Background(), c, account, body, "", "gpt-5.4")
		require.NoError(t, err)
		require.NotNil(t, result)
		return upstream.lastReq, upstream.lastBody
	}

	firstReq, firstBody := run()
	require.Equal(t, "https://api.openai.com/v1/responses", firstReq.URL.String())
	require.Equal(t, "gpt-5.4", gjson.GetBytes(firstBody, "model").String())

	// Full replay: every original message reaches upstream, oldest first.
	var texts []string
	gjson.GetBytes(firstBody, "input").ForEach(func(_, item gjson.Result) bool {
		if role := item.Get("role").String(); role == "user" || role == "assistant" {
			texts = append(texts, item.Get("content.0.text").String())
		}
		return true
	})
	require.Len(t, texts, total, "SIWC must not apply the %d-message sliding window: %s", openAICompatAnthropicReplayMaxTailMessages, firstBody)
	require.Equal(t, "message-00", texts[0])
	require.Equal(t, fmt.Sprintf("message-%02d", total-1), texts[total-1])

	// prompt_cache_key is injected into the body and stable across turns.
	firstKey := gjson.GetBytes(firstBody, "prompt_cache_key").String()
	require.NotEmpty(t, firstKey, "SIWC /v1/messages must carry prompt_cache_key: %s", firstBody)

	// Session headers: tenant-isolated session_id mirrored to X-Client-Request-Id.
	sessionID := firstReq.Header.Get("session_id")
	require.NotEmpty(t, sessionID)
	require.NotEqual(t, firstKey, sessionID, "session_id must be tenant-isolated, not the raw cache key")
	require.Equal(t, sessionID, firstReq.Header.Get("X-Client-Request-Id"))

	// No Codex identity transforms.
	require.Equal(t, siwcSpecExpectedUA(), firstReq.Header.Get("User-Agent"))
	require.Empty(t, firstReq.Header.Get("Originator"))
	require.Empty(t, firstReq.Header.Get("ChatGPT-Account-Id"))
	require.Empty(t, firstReq.Header.Get("X-Codex-Turn-State"))
	require.False(t, gjson.GetBytes(firstBody, "previous_response_id").Exists())

	secondReq, secondBody := run()
	require.Equal(t, firstKey, gjson.GetBytes(secondBody, "prompt_cache_key").String(), "prompt_cache_key must be stable for the same conversation")
	require.Equal(t, sessionID, secondReq.Header.Get("session_id"))
	require.Equal(t, sessionID, secondReq.Header.Get("X-Client-Request-Id"))
}

func TestSIWCSpecMessagesUsesMetadataSessionForPromptCacheKey(t *testing.T) {
	// spec §3: prompt_cache_key derived from the client session is injected
	// into the Responses body; sessions isolate per API key.
	body := []byte(`{"model":"claude-sonnet-4-5","max_tokens":16,"metadata":{"user_id":"user_abc_account__session_11111111-2222-3333-4444-555555555555"},"messages":[{"role":"user","content":"hi"}],"stream":false}`)
	run := func(apiKeyID int64) (*http.Request, []byte) {
		upstream := &httpUpstreamRecorder{resp: openAICompatSSECompletedResponse("resp_siwc_meta", "gpt-5.4")}
		svc := &OpenAIGatewayService{httpUpstream: upstream, cfg: &config.Config{}}
		c, _ := siwcSpecGinContext(http.MethodPost, "/v1/messages", body)
		c.Request.Header.Set("Content-Type", "application/json")
		c.Set("api_key", &APIKey{ID: apiKeyID})
		_, err := svc.ForwardAsAnthropic(context.Background(), c, siwcSpecGatewayAccount(nil), body, "", "gpt-5.4")
		require.NoError(t, err)
		return upstream.lastReq, upstream.lastBody
	}
	firstReq, firstBody := run(101)
	secondReq, secondBody := run(202)
	require.NotEmpty(t, gjson.GetBytes(firstBody, "prompt_cache_key").String())
	require.Equal(t, gjson.GetBytes(firstBody, "prompt_cache_key").String(), gjson.GetBytes(secondBody, "prompt_cache_key").String())
	require.Equal(t, firstReq.Header.Get("session_id"), firstReq.Header.Get("X-Client-Request-Id"))
	require.Equal(t, secondReq.Header.Get("session_id"), secondReq.Header.Get("X-Client-Request-Id"))
	require.NotEqual(t, firstReq.Header.Get("session_id"), secondReq.Header.Get("session_id"), "session_id must be isolated per API key")
}
