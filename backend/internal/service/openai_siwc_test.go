package service

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/Wei-Shaw/sub2api/internal/pkg/openai"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestMergeOpenAIOAuthCredentialsPreservesSIWCForConfigOnlyUpdate(t *testing.T) {
	existing := map[string]any{
		"access_token":  "siwc-access",
		"refresh_token": "siwc-refresh",
		"auth_mode":     "siwc",
		"client_id":     "issued-client",
		"scope":         "openid chatgpt.tokens.use.direct",
		"device_id":     "device-id",
	}
	merged := MergeOpenAIOAuthCredentials(existing, map[string]any{
		"model_mapping": map[string]any{"gpt": "gpt"},
	})
	if merged["auth_mode"] != "siwc" || merged["client_id"] != "issued-client" || merged["scope"] == nil || merged["device_id"] != "device-id" {
		t.Fatalf("config-only update changed SIWC metadata: %#v", merged)
	}
}

func TestApplyOpenAISIWCHeaders(t *testing.T) {
	headers := make(http.Header)
	headers.Set("X-Codex-Window-Id", "drop")
	headers.Set("Originator", "drop")
	headers.Set("session-id", "session-1")
	headers.Set("X-Client-Request-Id", "request-1")
	ApplyOpenAISIWCHeaders(headers)
	if headers.Get("X-Codex-Window-Id") != "" || headers.Get("Originator") != "" || headers.Get("session_id") != "session-1" || headers.Get("X-Client-Request-Id") != "session-1" {
		t.Fatalf("unexpected sanitized headers: %v", headers)
	}
	if headers.Get("User-Agent") == "" || headers.Get("User-Agent")[:len(openai.SIWCAgentNameHint)] != openai.SIWCAgentNameHint {
		t.Fatalf("unexpected SIWC user agent: %q", headers.Get("User-Agent"))
	}
}

func TestNormalizeOpenAISIWCBody(t *testing.T) {
	body, err := normalizeOpenAISIWCBody([]byte(`{"model":"gpt","input":[{"type":"configuration_update","reasoning":{"effort":"high"}},{"role":"system","content":"be terse","large_id":9007199254740993},{"type":"message","role":"system","content":[{"type":"input_text","text":"follow rules"}]},{"role":"user","content":"hi"}],"temperature":0.2,"instructions":"  ","background":true}`), false, false)
	if err != nil {
		t.Fatal(err)
	}
	root := gjson.ParseBytes(body)
	if root.Get("temperature").Exists() || root.Get("instructions").Exists() || !root.Get("stream").Bool() || root.Get("store").Bool() || root.Get("reasoning.effort").String() != "high" || len(root.Get("input").Array()) != 3 || !root.Get("background").Bool() {
		t.Fatalf("unexpected normalized body: %s", body)
	}
	require.Equal(t, "developer", root.Get("input.0.role").String())
	require.Equal(t, "9007199254740993", root.Get("input.0.large_id").Raw)
	require.Equal(t, "developer", root.Get("input.1.role").String())
	require.Equal(t, "user", root.Get("input.2.role").String())

	singleObjBody, err := normalizeOpenAISIWCBody([]byte(`{"model":"gpt-6.2-sol","input":{"role":"system","content":"你好，测试一下"}}`), false, false)
	require.NoError(t, err)
	require.Equal(t, "developer", gjson.GetBytes(singleObjBody, "input.role").String())
}

func TestNormalizeOpenAISIWCBodySanitizesUnsupportedInputContent(t *testing.T) {
	rawReq := `{
		"model": "gpt-6.3-astra",
		"input": [
			{
				"type": "message",
				"role": "user",
				"large_id": 9007199254740993,
				"content": [
					{"type": "input_text", "text": "inspect attachments"},
					{"type": "input_image", "image_url": "data:image/png;base64,YQ=="},
					{"type": "input_file", "filename": "a.txt", "file_data": "ZGF0YQ=="},
					{"type": "input_audio", "audio_url": "data:audio/wav;base64,AAAA"},
					{"type": "input_video_reference", "file_id": "file-123"},
					{"type": "computer_screenshot", "image_url": "data:image/png;base64,Yg=="}
				]
			},
			{
				"type": "message",
				"role": "assistant",
				"content": [
					{"type": "output_text", "text": "done"},
					{"type": "refusal", "refusal": "no"},
					{"type": "output_audio", "data": "AAAA"}
				]
			},
			{
				"type": "function_call_output",
				"call_id": "call_shell_1",
				"output": [
					{"type": "input_text", "text": "ffmpeg finished"},
					{"type": "input_audio", "audio_url": "data:audio/mp3;base64,BBBB"}
				]
			},
			{
				"type": "custom_tool_call_output",
				"id": "ctco_1",
				"call_id": "call_repl_1",
				"output": [
					{"type": "input_audio", "audio_url": "data:audio/wav;base64,CCCC"}
				]
			},
			{
				"type": "agent_message",
				"author": "/root/worker",
				"recipient": "/root",
				"content": [{"type": "input_text", "text": "subagent done"}]
			},
			{
				"type": "function_call_output",
				"id": "fco_ctx",
				"namespace": "agent",
				"name": "browser_tabs",
				"output": "Tab 1: https://example.com"
			}
		]
	}`

	normalized, err := normalizeOpenAISIWCBody([]byte(rawReq), false, false)
	require.NoError(t, err)
	require.NotContains(t, string(normalized), `"type":"input_audio"`)
	require.NotContains(t, string(normalized), `"type": "input_audio"`)
	require.NotContains(t, string(normalized), `"input_video_reference"`)
	require.NotContains(t, string(normalized), `"computer_screenshot"`)
	require.NotContains(t, string(normalized), `"output_audio"`)
	require.NotContains(t, string(normalized), `"agent_message"`)

	root := gjson.ParseBytes(normalized)
	require.Equal(t, "9007199254740993", root.Get("input.0.large_id").Raw)
	require.Equal(t, "input_text", root.Get("input.0.content.0.type").String())
	require.Equal(t, "input_image", root.Get("input.0.content.1.type").String())
	require.Equal(t, "input_file", root.Get("input.0.content.2.type").String())
	require.Equal(t, "input_text", root.Get("input.0.content.3.type").String())
	require.Contains(t, root.Get("input.0.content.3.text").String(), "Unsupported input_audio content omitted")
	require.Equal(t, "input_text", root.Get("input.0.content.4.type").String())
	require.Equal(t, "input_text", root.Get("input.0.content.5.type").String())

	require.Equal(t, "output_text", root.Get("input.1.content.0.type").String())
	require.Equal(t, "refusal", root.Get("input.1.content.1.type").String())
	require.Equal(t, "output_text", root.Get("input.1.content.2.type").String())
	require.Contains(t, root.Get("input.1.content.2.text").String(), "Unsupported output_audio content omitted")

	require.Equal(t, "input_text", root.Get("input.2.output.0.type").String())
	require.Equal(t, "ffmpeg finished", root.Get("input.2.output.0.text").String())
	require.Equal(t, "input_text", root.Get("input.2.output.1.type").String())
	require.Contains(t, root.Get("input.2.output.1.text").String(), "Unsupported input_audio content omitted")

	require.Equal(t, "input_text", root.Get("input.3.output.0.type").String())
	require.Contains(t, root.Get("input.3.output.0.text").String(), "Unsupported input_audio content omitted")

	require.Equal(t, "message", root.Get("input.4.type").String())
	require.Equal(t, "user", root.Get("input.4.role").String())
	require.Equal(t, "subagent done", root.Get("input.4.content.0.text").String())

	require.Equal(t, "message", root.Get("input.5.type").String())
	require.Equal(t, "user", root.Get("input.5.role").String())
	require.Equal(t, "<external_browser_tabs>Tab 1: https://example.com</external_browser_tabs>", root.Get("input.5.content.0.text").String())

	// Duplicate content keys must not smuggle unsupported input_audio past gjson first-key reads.
	dupBody, err := normalizeOpenAISIWCBody([]byte(`{"model":"gpt-6.3-astra","input":[{"role":"user","content":"safe","content":[{"type":"input_audio","audio_url":"data:audio/wav;base64,AAAA"}]}]}`), false, false)
	require.NoError(t, err)
	require.NotContains(t, string(dupBody), "data:audio/wav")
	require.Equal(t, "input_text", gjson.GetBytes(dupBody, "input.0.content.0.type").String())

	// Single-object input with unsupported audio content is also sanitized.
	singleAudio, err := normalizeOpenAISIWCBody([]byte(`{"model":"gpt-6.3-astra","input":{"role":"user","content":[{"type":"input_audio","audio_url":"data:audio/wav;base64,AAAA"}]}}`), false, false)
	require.NoError(t, err)
	require.Equal(t, "input_text", gjson.GetBytes(singleAudio, "input.content.0.type").String())
}

func TestOpenAIGatewayForwardAsChatCompletionsSIWCRewritesSystemRoleToDeveloper(t *testing.T) {
	gin.SetMode(gin.TestMode)

	for _, tc := range []struct {
		name               string
		body               string
		want               []string
		wantPromptCacheKey bool
	}{
		{
			name:               "system-only chat completions message",
			body:               `{"model":"gpt-6.2-sol","messages":[{"role":"system","content":"你好，测试一下"}]}`,
			want:               []string{"developer"},
			wantPromptCacheKey: true,
		},
		{
			name:               "system and user chat completions messages",
			body:               `{"model":"gpt-6.2-sol","messages":[{"role":"system","content":"You are helpful."},{"role":"user","content":"你好，测试一下"}]}`,
			want:               []string{"developer", "user"},
			wantPromptCacheKey: true,
		},
		{
			name:               "responses-shaped body on chat completions endpoint",
			body:               `{"model":"gpt-6.2-sol","input":[{"role":"system","content":"你好，测试一下"}]}`,
			want:               []string{"developer"},
			wantPromptCacheKey: false,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			recorder := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(recorder)
			c.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader(tc.body))
			c.Request.Header.Set("Content-Type", "application/json")

			sse := strings.Join([]string{
				`data: {"type":"response.created","response":{"id":"resp-siwc-cc","model":"gpt-6.2-sol","status":"in_progress","output":[]}}`,
				"",
				`data: {"type":"response.output_text.delta","delta":"你好！"}`,
				"",
				`data: {"type":"response.completed","response":{"id":"resp-siwc-cc","object":"response","model":"gpt-6.2-sol","status":"completed","output":[{"type":"message","id":"msg_1","role":"assistant","status":"completed","content":[{"type":"output_text","text":"你好！"}]}],"usage":{"input_tokens":8,"output_tokens":3,"total_tokens":11}}}`,
				"",
				"data: [DONE]",
				"",
			}, "\n")
			upstream := &httpUpstreamRecorder{resp: &http.Response{
				StatusCode: http.StatusOK,
				Header:     http.Header{"Content-Type": []string{"text/event-stream"}},
				Body:       io.NopCloser(strings.NewReader(sse)),
			}}
			svc := &OpenAIGatewayService{cfg: &config.Config{}, httpUpstream: upstream}
			account := &Account{
				ID:          15,
				Platform:    PlatformOpenAI,
				Type:        AccountTypeOAuth,
				Concurrency: 1,
				Credentials: map[string]any{"auth_mode": OpenAIAuthModeSIWC, "access_token": "siwc-token"},
				Status:      StatusActive,
				Schedulable: true,
			}

			result, err := svc.ForwardAsChatCompletions(context.Background(), c, account, []byte(tc.body), "", "")
			require.NoError(t, err)
			require.NotNil(t, result)
			require.Equal(t, "https://api.openai.com/v1/responses", upstream.lastReq.URL.String())

			var gotRoles []string
			gjson.GetBytes(upstream.lastBody, "input").ForEach(func(_, item gjson.Result) bool {
				gotRoles = append(gotRoles, item.Get("role").String())
				return true
			})
			require.Equal(t, tc.want, gotRoles, "upstream body: %s", upstream.lastBody)
			if tc.wantPromptCacheKey {
				require.NotEmpty(t, gjson.GetBytes(upstream.lastBody, "prompt_cache_key").String())
			} else {
				require.Empty(t, gjson.GetBytes(upstream.lastBody, "prompt_cache_key").String())
			}
			require.Equal(t, http.StatusOK, recorder.Code)
			require.Contains(t, recorder.Body.String(), "你好！")
		})
	}
}

func TestNormalizeOpenAIResponsesCompatibilitySIWCLeavesNonCreateWebSocketFramesUntouched(t *testing.T) {
	account := &Account{Platform: PlatformOpenAI, Type: AccountTypeOAuth, Credentials: map[string]any{"auth_mode": OpenAIAuthModeSIWC}}
	body := []byte(`{"type":"session.update","session":{"tools":[{"type":"function","name":"reserved"}]}}`)
	normalized, changed, err := normalizeOpenAIResponsesCompatibilityBodyWithOptions(body, account, openAIResponsesCompatibilityOptions{WebSocket: true})
	require.NoError(t, err)
	require.False(t, changed)
	require.Equal(t, string(body), string(normalized))
}

func TestBuildOpenAIWSCreatePayloadPreservesJSONNumbersForSIWC(t *testing.T) {
	svc := &OpenAIGatewayService{}
	account := &Account{Platform: PlatformOpenAI, Type: AccountTypeOAuth, Credentials: map[string]any{"auth_mode": OpenAIAuthModeSIWC}}
	payload := svc.buildOpenAIWSCreatePayload(map[string]any{
		"model":    "gpt-5.4",
		"input":    []any{map[string]any{"type": "input_text", "text": "hello"}},
		"metadata": map[string]any{"large_id": json.Number("9007199254740993")},
	}, account)
	require.Equal(t, "response.create", payload["type"])
	raw, err := json.Marshal(payload)
	require.NoError(t, err)
	require.Equal(t, "9007199254740993", gjson.GetBytes(raw, "metadata.large_id").String())
}

type siwcUpdateAccountRepo struct {
	AccountRepository
	account *Account
	shadows []*Account
}

func (r *siwcUpdateAccountRepo) GetByID(context.Context, int64) (*Account, error) {
	return r.account, nil
}

func (r *siwcUpdateAccountRepo) Update(_ context.Context, account *Account) error {
	r.account = account
	return nil
}

func (r *siwcUpdateAccountRepo) ListShadowsByParent(context.Context, int64) ([]*Account, error) {
	return r.shadows, nil
}

func TestAdminServiceUpdateAccountPreservesSIWCOnConfigOnlyEdit(t *testing.T) {
	repo := &siwcUpdateAccountRepo{account: &Account{
		ID:       7,
		Platform: PlatformOpenAI,
		Type:     AccountTypeOAuth,
		Credentials: map[string]any{
			"access_token":  "access",
			"refresh_token": "refresh",
			"auth_mode":     OpenAIAuthModeSIWC,
			"client_id":     "issued-client",
			"scope":         openai.SIWCScope,
			"device_id":     "device-1",
		},
	}}

	updated, err := (&adminServiceImpl{accountRepo: repo}).UpdateAccount(context.Background(), 7, &UpdateAccountInput{
		Credentials: map[string]any{"model_mapping": map[string]any{"gpt-5": "gpt-5-mini"}},
	})
	require.NoError(t, err)
	require.Equal(t, OpenAIAuthModeSIWC, updated.Credentials["auth_mode"])
	require.Equal(t, "issued-client", updated.Credentials["client_id"])
	require.Equal(t, openai.SIWCScope, updated.Credentials["scope"])
	require.Equal(t, "device-1", updated.Credentials["device_id"])
	require.Equal(t, "gpt-5-mini", gjson.GetBytes(marshalSIWCTest(t, updated.Credentials), "model_mapping.gpt-5").String())
}

func TestAdminServiceUpdateAccountDeletesSIWCModelMappingOnFullObjectEdit(t *testing.T) {
	repo := &siwcUpdateAccountRepo{account: &Account{
		ID: 8, Platform: PlatformOpenAI, Type: AccountTypeOAuth,
		Credentials: map[string]any{
			"access_token":  "access",
			"refresh_token": "refresh",
			"auth_mode":     OpenAIAuthModeSIWC,
			"client_id":     "issued-client",
			"scope":         openai.SIWCScope,
			"device_id":     "device-1",
			"model_mapping": map[string]any{"gpt-5": "gpt-5-mini"},
		},
	}}
	updated, err := (&adminServiceImpl{accountRepo: repo}).UpdateAccount(context.Background(), 8, &UpdateAccountInput{
		Credentials: map[string]any{"header_overrides": map[string]any{"x-test": "value"}},
	})
	require.NoError(t, err)
	require.NotContains(t, updated.Credentials, "model_mapping")
	require.Equal(t, OpenAIAuthModeSIWC, updated.Credentials["auth_mode"])
	require.Equal(t, "issued-client", updated.Credentials["client_id"])
}

func TestAdminServiceUpdateAccountRejectsSIWCSparkShadowConflict(t *testing.T) {
	repo := &siwcUpdateAccountRepo{
		account: &Account{
			ID:       7,
			Platform: PlatformOpenAI,
			Type:     AccountTypeOAuth,
			Credentials: map[string]any{
				"access_token":  "access",
				"refresh_token": "refresh",
				"client_id":     openai.ClientID,
			},
		},
		shadows: []*Account{{ID: 8, ParentAccountID: siwcInt64Ptr(7), QuotaDimension: QuotaDimensionSpark}},
	}

	_, err := (&adminServiceImpl{accountRepo: repo}).UpdateAccount(context.Background(), 7, &UpdateAccountInput{
		Credentials: map[string]any{
			"access_token": "siwc-access",
			"auth_mode":    OpenAIAuthModeSIWC,
			"client_id":    "issued-client",
		},
	})
	require.Error(t, err)
	require.Equal(t, http.StatusBadRequest, int(infraerrors.Code(err)))
	require.Equal(t, "OPENAI_SIWC_SPARK_SHADOW_CONFLICT", infraerrors.Reason(err))
}

func TestBuildUpstreamRequestOpenAIPassthroughForSIWC(t *testing.T) {
	gin.SetMode(gin.TestMode)
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", bytes.NewReader(nil))
	c.Request.Header.Set("X-Codex-Trace", "remove")
	c.Request.Header.Set("Originator", "remove")
	c.Request.Header.Set("session_id", "session-1")

	svc := &OpenAIGatewayService{cfg: &config.Config{}}
	account := &Account{
		ID:       9,
		Platform: PlatformOpenAI,
		Type:     AccountTypeOAuth,
		Credentials: map[string]any{
			"auth_mode":    OpenAIAuthModeSIWC,
			"access_token": "access-token",
		},
	}
	body := []byte(`{"model":"gpt-5.4","stream":false,"store":true,"temperature":0.4,"max_completion_tokens":10,"instructions":"   ","input":[{"type":"configuration_update","reasoning":{"effort":"high"}},{"role":"user","content":"hello"}]}`)
	req, err := svc.buildUpstreamRequestOpenAIPassthrough(context.Background(), c, account, body, "access-token")
	require.NoError(t, err)
	require.Equal(t, "https://api.openai.com/v1/responses", req.URL.String())
	require.Equal(t, "application/json", req.Header.Get("Content-Type"))
	require.Equal(t, "text/event-stream", req.Header.Get("Accept"))
	require.NotEqual(t, "session-1", req.Header.Get("X-Client-Request-Id"))
	require.Equal(t, req.Header.Get("session_id"), req.Header.Get("X-Client-Request-Id"))
	require.Empty(t, req.Header.Get("X-Codex-Trace"))
	require.Empty(t, req.Header.Get("Originator"))
	reqBody := readSIWCRequestBody(t, req)
	require.True(t, gjson.GetBytes(reqBody, "stream").Bool())
	require.False(t, gjson.GetBytes(reqBody, "store").Bool())
	require.Equal(t, "high", gjson.GetBytes(reqBody, "reasoning.effort").String())
	require.False(t, gjson.GetBytes(reqBody, `input.#(type=="configuration_update")`).Exists())
}

func TestOpenAIGatewayForwardSIWCNonStreamingCollectsJSON(t *testing.T) {
	gin.SetMode(gin.TestMode)
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", strings.NewReader(`{"model":"gpt-5.4","stream":false,"input":"hello"}`))
	c.Request.Header.Set("Content-Type", "application/json")
	upstream := &httpUpstreamRecorder{resp: &http.Response{
		StatusCode: http.StatusOK,
		Header:     http.Header{"Content-Type": []string{"application/json"}},
		Body:       io.NopCloser(strings.NewReader(`{"id":"resp-siwc","object":"response","model":"gpt-5.4","output":[],"usage":{"input_tokens":1,"output_tokens":1,"total_tokens":2}}`)),
	}}
	svc := &OpenAIGatewayService{cfg: &config.Config{}, httpUpstream: upstream}
	account := &Account{
		ID: 12, Platform: PlatformOpenAI, Type: AccountTypeOAuth, Concurrency: 1,
		Credentials: map[string]any{"auth_mode": OpenAIAuthModeSIWC, "access_token": "siwc-token"},
		Status:      StatusActive, Schedulable: true,
	}

	result, err := svc.Forward(context.Background(), c, account, []byte(`{"model":"gpt-5.4","stream":false,"input":"hello"}`))
	require.NoError(t, err)
	require.NotNil(t, result)
	require.False(t, result.Stream)
	require.Equal(t, "application/json", recorder.Header().Get("Content-Type"))
	require.Contains(t, recorder.Body.String(), `"id":"resp-siwc"`)
	require.NotContains(t, recorder.Body.String(), "data:")
}

func TestBuildUpstreamRequestSIWCIsolatesSessionByAPIKeyID(t *testing.T) {
	account := &Account{ID: 13, Platform: PlatformOpenAI, Type: AccountTypeOAuth, Credentials: map[string]any{"auth_mode": OpenAIAuthModeSIWC}}
	svc := &OpenAIGatewayService{cfg: &config.Config{}}
	body := []byte(`{"model":"gpt-5.4","prompt_cache_key":"tenant-session"}`)
	build := func(apiKeyID int64) string {
		recorder := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(recorder)
		c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", strings.NewReader(string(body)))
		c.Request.Header.Set("session_id", "tenant-session")
		c.Set("api_key", &APIKey{ID: apiKeyID})
		req, err := svc.buildUpstreamRequest(context.Background(), c, account, body, "token", false, "tenant-session", false)
		require.NoError(t, err)
		return req.Header.Get("session_id")
	}
	first := build(101)
	second := build(202)
	require.NotEmpty(t, first)
	require.NotEmpty(t, second)
	require.NotEqual(t, first, second)
}

func TestOpenAIIQDetectionProberSIWC(t *testing.T) {
	upstream := &httpUpstreamRecorder{resp: &http.Response{
		StatusCode: http.StatusOK,
		Header:     http.Header{"Content-Type": []string{"text/event-stream"}},
		Body: io.NopCloser(strings.NewReader("data: {\"type\":\"response.output_text.delta\",\"delta\":\"answer\"}\n\n" +
			"data: {\"type\":\"response.completed\",\"response\":{\"id\":\"resp-siwc\",\"model\":\"gpt-5.4\",\"usage\":{\"input_tokens\":3,\"output_tokens\":2}}}\n\n")),
	}}
	prober := NewOpenAIIQDetectionProber(nil, nil, upstream, &config.Config{}, nil, nil, nil)
	account := &Account{
		ID:          11,
		Platform:    PlatformOpenAI,
		Type:        AccountTypeOAuth,
		Concurrency: 1,
		Credentials: map[string]any{"auth_mode": OpenAIAuthModeSIWC, "access_token": "siwc-token"},
	}

	result, err := prober.ProbeAccount(context.Background(), account, "gpt-5.4", "medium", "solve this")
	require.NoError(t, err)
	require.Equal(t, "openai_siwc", result.Protocol)
	require.Equal(t, "answer", result.AnswerText)
	require.Equal(t, "https://api.openai.com/v1/responses", upstream.lastReq.URL.String())
	require.Equal(t, "Bearer siwc-token", upstream.lastReq.Header.Get("Authorization"))
	require.Equal(t, "text/event-stream", upstream.lastReq.Header.Get("Accept"))
	require.Contains(t, upstream.lastReq.Header.Get("User-Agent"), "Sub2API (")
	require.Empty(t, upstream.lastReq.Header.Get("Originator"))
	require.True(t, gjson.GetBytes(upstream.lastBody, "stream").Bool())
	require.False(t, gjson.GetBytes(upstream.lastBody, "store").Bool())
}

func siwcInt64Ptr(value int64) *int64 { return &value }

func marshalSIWCTest(t *testing.T, value any) []byte {
	t.Helper()
	payload, err := json.Marshal(value)
	require.NoError(t, err)
	return payload
}

func readSIWCRequestBody(t *testing.T, req *http.Request) []byte {
	t.Helper()
	body, err := io.ReadAll(req.Body)
	require.NoError(t, err)
	req.Body = io.NopCloser(bytes.NewReader(body))
	return body
}
