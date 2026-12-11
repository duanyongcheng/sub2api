package service

import (
	"context"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/tlsfingerprint"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

type iqMockHTTPUpstream struct {
	handler func(req *http.Request) (*http.Response, error)
}

func (m *iqMockHTTPUpstream) Do(req *http.Request, _ string, _ int64, _ int) (*http.Response, error) {
	return m.handler(req)
}

func (m *iqMockHTTPUpstream) DoWithTLS(req *http.Request, _ string, _ int64, _ int, _ *tlsfingerprint.Profile) (*http.Response, error) {
	return m.handler(req)
}

func iqFakeHTTPResponse(status int, contentType, body string) *http.Response {
	return &http.Response{
		StatusCode: status,
		Header:     http.Header{"Content-Type": []string{contentType}},
		Body:       io.NopCloser(strings.NewReader(body)),
	}
}

func TestIQDetection_SupportedPlatformsAndModelResolution(t *testing.T) {
	supported := []string{
		PlatformAnthropic,
		PlatformOpenAI,
		PlatformGemini,
		PlatformAntigravity,
		PlatformGrok,
		PlatformKimi,
		PlatformZhipu,
		PlatformDeepseek,
		PlatformMiniMax,
		PlatformOpenCodeGo,
		PlatformCommandCode,
		PlatformCline,
		PlatformOllamaCloud,
	}
	for _, p := range supported {
		require.True(t, IsIQDetectionSupportedPlatform(p), "platform %s should be supported", p)
		require.NotEmpty(t, DefaultIQDetectionModelForPlatform(p), "platform %s should have a default model", p)
	}
	require.ElementsMatch(t, supported, IQDetectionSupportedPlatforms())

	require.False(t, IsIQDetectionSupportedPlatform(PlatformComposite))
	require.False(t, IsIQDetectionSupportedPlatform(PlatformTypeSafe))
	require.False(t, IsIQDetectionSupportedPlatform("unknown_vendor"))

	cfg := &IQDetectionConfig{
		Model: "gpt-5.6-sol",
		GroupModels: map[int64]string{
			10: "claude-opus-4-6",
			20: "deepseek-v4-pro",
		},
	}
	// Precedence: explicit override > per-group config > legacy global model (OpenAI only) > platform default
	require.Equal(t, "custom-override", ResolveIQDetectionGroupModel(cfg, 10, PlatformAnthropic, "custom-override"))
	require.Equal(t, "claude-opus-4-6", ResolveIQDetectionGroupModel(cfg, 10, PlatformAnthropic, ""))
	require.Equal(t, "deepseek-v4-pro", ResolveIQDetectionGroupModel(cfg, 20, PlatformDeepseek, ""))
	require.Equal(t, "gpt-5.6-sol", ResolveIQDetectionGroupModel(cfg, 30, PlatformOpenAI, ""))
	require.Equal(t, DefaultIQDetectionModelForPlatform(PlatformGemini), ResolveIQDetectionGroupModel(cfg, 40, PlatformGemini, ""))
}

func TestIQDetection_MultiPlatformServicePerGroupModels(t *testing.T) {
	ctx := context.Background()
	repo := newIQDetectionRepoMemoryStub()
	groupRepo := &iqDetectionGroupRepoStub{
		groups: map[int64]*Group{
			10: {ID: 10, Name: "openai-main", Platform: PlatformOpenAI, Status: StatusActive},
			20: {ID: 20, Name: "claude-opus", Platform: PlatformAnthropic, Status: StatusActive},
			30: {ID: 30, Name: "deepseek-r1", Platform: PlatformDeepseek, Status: StatusActive},
			40: {ID: 40, Name: "gemini-pro", Platform: PlatformGemini, Status: StatusActive},
		},
	}
	accountRepo := &iqDetectionAccountRepoStub{
		byGroup: map[int64][]Account{
			10: {{ID: 101, Name: "oa-1", Platform: PlatformOpenAI, Type: AccountTypeOAuth, Status: StatusActive, Schedulable: true}},
			20: {{ID: 201, Name: "cl-1", Platform: PlatformAnthropic, Type: AccountTypeAPIKey, Status: StatusActive, Schedulable: true}},
			30: {{ID: 301, Name: "ds-1", Platform: PlatformDeepseek, Type: AccountTypeAPIKey, Status: StatusActive, Schedulable: true}},
			40: {{ID: 401, Name: "gm-1", Platform: PlatformGemini, Type: AccountTypeAPIKey, Status: StatusActive, Schedulable: true}},
		},
	}

	var probedMu sync.Mutex
	probed := map[int64]struct {
		platform string
		model    string
	}{}
	prober := &iqDetectionProberStub{
		fn: func(_ context.Context, acc *Account, model string, _ string, _ string) (*IQDetectionProbeResult, error) {
			probedMu.Lock()
			probed[acc.ID] = struct {
				platform string
				model    string
			}{platform: acc.Platform, model: model}
			probedMu.Unlock()
			return &IQDetectionProbeResult{
				Protocol:      acc.Platform + "_probe",
				InputTokens:   120,
				OutputTokens:  300,
				ResponseModel: model,
				AnswerText:    "最少需要取出 21 个糖果。",
			}, nil
		},
	}

	svc := NewIQDetectionService(repo, groupRepo, accountRepo, prober)
	saved, err := svc.UpdateConfig(ctx, IQDetectionConfig{
		Version:         1,
		Enabled:         true,
		IntervalMinutes: 720,
		GroupIDs:        []int64{10, 20, 30, 40},
		GroupModels: map[int64]string{
			10: "gpt-5.4",
			20: "claude-opus-4-6",
			30: "deepseek-v4-pro",
			// 40 intentionally omitted -> auto-filled with Gemini platform default
		},
		ReasoningEffort: "medium",
		TestsPerGroup:   1,
	}, 1, 7)
	require.NoError(t, err)
	require.Equal(t, DefaultIQDetectionModelForPlatform(PlatformGemini), saved.GroupModels[40])

	overview, err := svc.GetOverview(ctx)
	require.NoError(t, err)
	require.Len(t, overview.Groups, 4)
	for _, g := range overview.Groups {
		require.Equal(t, 1, g.SchedulableAccountCount, "group %d (%s) should count its platform accounts", g.GroupID, g.Platform)
		require.NotEmpty(t, g.ConfiguredModel)
	}
	require.Equal(t, "claude-opus-4-6", overview.Groups[1].ConfiguredModel)
	require.Equal(t, PlatformAnthropic, overview.Groups[1].Platform)

	res, err := svc.RunNow(ctx, IQDetectionRunNowInput{})
	require.NoError(t, err)
	require.Equal(t, 4, res.ExecutedGroups)
	require.Equal(t, "gpt-5.4", probed[101].model)
	require.Equal(t, "claude-opus-4-6", probed[201].model)
	require.Equal(t, "deepseek-v4-pro", probed[301].model)
	require.Equal(t, DefaultIQDetectionModelForPlatform(PlatformGemini), probed[401].model)

	// Public overview exposes safe configured_model per group without leaking hidden fields.
	repo.cfg.UserVisible = true
	pubOverview, err := svc.GetPublicOverview(ctx, []Group{
		{ID: 20, Name: "Claude Opus", Platform: PlatformAnthropic},
		{ID: 30, Name: "DeepSeek V4", Platform: PlatformDeepseek},
	})
	require.NoError(t, err)
	require.Len(t, pubOverview.Groups, 2)
	require.Equal(t, "claude-opus-4-6", pubOverview.Groups[0].ConfiguredModel)
	require.Equal(t, PlatformAnthropic, pubOverview.Groups[0].Platform)
	require.Equal(t, "deepseek-v4-pro", pubOverview.Groups[1].ConfiguredModel)
	require.Equal(t, PlatformDeepseek, pubOverview.Groups[1].Platform)
	requireIQDetectionNoHiddenFields(t, pubOverview)
}

func TestIQDetection_StreamParsers_AnthropicAndGemini(t *testing.T) {
	anthropicSSE := strings.Join([]string{
		`event: message_start`,
		`data: {"type":"message_start","message":{"model":"claude-opus-4-6-2026","usage":{"input_tokens":140,"cache_read_input_tokens":10,"output_tokens":1}}}`,
		`event: content_block_delta`,
		`data: {"type":"content_block_delta","delta":{"type":"thinking_delta","thinking":"草稿里面先随便写个 999"}}`,
		`event: content_block_delta`,
		`data: {"type":"content_block_delta","delta":{"type":"text_delta","text":"答案是 "}}`,
		`event: content_block_delta`,
		`data: {"type":"content_block_delta","delta":{"type":"text_delta","text":"21。"}}`,
		`event: message_delta`,
		`data: {"type":"message_delta","usage":{"output_tokens":420}}`,
		`event: message_stop`,
		`data: {"type":"message_stop"}`,
	}, "\n")

	parsedClaude, err := parseAnthropicIQStream(strings.NewReader(anthropicSSE), "claude-opus-4-6")
	require.NoError(t, err)
	require.Equal(t, "claude-opus-4-6-2026", parsedClaude.ResponseModel)
	require.Equal(t, 150, parsedClaude.InputTokens)
	require.Equal(t, 420, parsedClaude.OutputTokens)
	require.Equal(t, "答案是 21。", parsedClaude.AnswerText)
	require.NotContains(t, parsedClaude.AnswerText, "999", "thinking_delta must not pollute final answer text")

	// Gemini Code Assist wrapped SSE with thought part that must be excluded from AnswerText
	geminiSSE := strings.Join([]string{
		`data: {"response":{"modelVersion":"gemini-3.5-flash","candidates":[{"content":{"parts":[{"thought":true,"text":"思考中 12345"},{"text":"最少需要 "}]}}]}}`,
		`data: {"response":{"modelVersion":"gemini-3.5-flash","candidates":[{"content":{"parts":[{"text":"21 个糖果。"}]},"finishReason":"STOP"}],"usageMetadata":{"promptTokenCount":130,"candidatesTokenCount":95,"thoughtsTokenCount":610}}}`,
	}, "\n")

	parsedGemini, err := parseGeminiIQStream(strings.NewReader(geminiSSE), "gemini-3.5-flash")
	require.NoError(t, err)
	require.Equal(t, "gemini-3.5-flash", parsedGemini.ResponseModel)
	require.Equal(t, 130, parsedGemini.InputTokens)
	require.Equal(t, 95, parsedGemini.OutputTokens)
	require.Equal(t, 610, parsedGemini.ReasoningTokens)
	require.Equal(t, "最少需要 21 个糖果。", parsedGemini.AnswerText)
	require.NotContains(t, parsedGemini.AnswerText, "12345", "Gemini thought parts must not pollute final answer text")
}

func TestIQDetection_MultiPlatformProber_AllFamiliesAndNonMutating(t *testing.T) {
	ctx := context.Background()

	t.Run("Anthropic APIKey", func(t *testing.T) {
		var gotURL, gotKey string
		var gotMaxTokens int64
		upstream := &iqMockHTTPUpstream{
			handler: func(req *http.Request) (*http.Response, error) {
				gotURL = req.URL.String()
				gotKey = req.Header.Get("x-api-key")
				b, _ := io.ReadAll(req.Body)
				gotMaxTokens = gjson.GetBytes(b, "max_tokens").Int()
				return iqFakeHTTPResponse(http.StatusOK, "application/json", `{"model":"claude-sonnet-4-6","content":[{"type":"text","text":"答案：21"}],"usage":{"input_tokens":100,"output_tokens":50}}`), nil
			},
		}
		prober := NewMultiPlatformIQDetectionProber(nil, nil, nil, nil, nil, nil, upstream, nil, nil, nil, nil, nil)
		acc := &Account{
			ID:          1,
			Platform:    PlatformAnthropic,
			Type:        AccountTypeAPIKey,
			Status:      StatusActive,
			Schedulable: true,
			Credentials: map[string]any{"api_key": "sk-ant-test", "base_url": "https://api.anthropic.com"},
		}
		res, err := prober.ProbeAccount(ctx, acc, "claude-sonnet-4-6", "medium", IQDetectionCandyPrompt)
		require.NoError(t, err)
		require.Equal(t, "https://api.anthropic.com/v1/messages?beta=true", gotURL)
		require.Equal(t, "sk-ant-test", gotKey)
		require.Equal(t, int64(iqDetectionMaxOutputTokens), gotMaxTokens)
		require.Equal(t, "anthropic_messages", res.Protocol)
		require.Equal(t, "答案：21", res.AnswerText)
	})

	t.Run("Gemini APIKey", func(t *testing.T) {
		var gotURL, gotKey string
		upstream := &iqMockHTTPUpstream{
			handler: func(req *http.Request) (*http.Response, error) {
				gotURL = req.URL.String()
				gotKey = req.Header.Get("x-goog-api-key")
				return iqFakeHTTPResponse(http.StatusOK, "text/event-stream",
					"data: {\"modelVersion\":\"gemini-3.5-flash\",\"candidates\":[{\"content\":{\"parts\":[{\"text\":\"21\"}]}}],\"usageMetadata\":{\"promptTokenCount\":90,\"candidatesTokenCount\":20,\"thoughtsTokenCount\":200}}\n"), nil
			},
		}
		prober := NewMultiPlatformIQDetectionProber(nil, nil, nil, nil, nil, nil, upstream, nil, nil, nil, nil, nil)
		acc := &Account{
			ID:          2,
			Platform:    PlatformGemini,
			Type:        AccountTypeAPIKey,
			Status:      StatusActive,
			Schedulable: true,
			Credentials: map[string]any{"api_key": "gm-key-test"},
		}
		res, err := prober.ProbeAccount(ctx, acc, "gemini-3.5-flash", "medium", IQDetectionCandyPrompt)
		require.NoError(t, err)
		require.Contains(t, gotURL, "gemini-3.5-flash:streamGenerateContent")
		require.Equal(t, "gm-key-test", gotKey)
		require.Equal(t, "gemini_api_key", res.Protocol)
		require.Equal(t, 200, res.ReasoningTokens)
		require.Equal(t, "21", res.AnswerText)
	})

	t.Run("Antigravity OAuth CRS", func(t *testing.T) {
		var gotURL, gotAuth string
		upstream := &iqMockHTTPUpstream{
			handler: func(req *http.Request) (*http.Response, error) {
				gotURL = req.URL.String()
				gotAuth = req.Header.Get("Authorization")
				return iqFakeHTTPResponse(http.StatusOK, "text/event-stream",
					"data: {\"response\":{\"modelVersion\":\"claude-sonnet-4-6\",\"candidates\":[{\"content\":{\"parts\":[{\"text\":\"21\"}]}}],\"usageMetadata\":{\"promptTokenCount\":80,\"candidatesTokenCount\":30}}}\n"), nil
			},
		}
		prober := NewMultiPlatformIQDetectionProber(nil, nil, nil, nil, nil, nil, upstream, nil, nil, nil, nil, nil)
		futureExpiry := time.Now().Add(30 * time.Minute).UTC().Format(time.RFC3339)
		acc := &Account{
			ID:          3,
			Platform:    PlatformAntigravity,
			Type:        AccountTypeOAuth,
			Status:      StatusActive,
			Schedulable: true,
			Credentials: map[string]any{
				"access_token": "ag-tok",
				"expires_at":   futureExpiry,
				"project_id":   "proj-123",
			},
		}
		res, err := prober.ProbeAccount(ctx, acc, "claude-sonnet-4-6", "medium", IQDetectionCandyPrompt)
		require.NoError(t, err)
		require.Contains(t, gotURL, "v1internal:streamGenerateContent")
		require.Equal(t, "Bearer ag-tok", gotAuth)
		require.Equal(t, "antigravity_crs", res.Protocol)
		require.Equal(t, "21", res.AnswerText)
	})

	t.Run("Grok APIKey Responses", func(t *testing.T) {
		var gotURL, gotModel string
		upstream := &iqMockHTTPUpstream{
			handler: func(req *http.Request) (*http.Response, error) {
				gotURL = req.URL.String()
				b, _ := io.ReadAll(req.Body)
				gotModel = gjson.GetBytes(b, "model").String()
				return iqFakeHTTPResponse(http.StatusOK, "text/event-stream",
					"data: {\"type\":\"response.output_text.delta\",\"delta\":\"21\"}\ndata: {\"type\":\"response.completed\",\"response\":{\"model\":\"grok-4.5\",\"usage\":{\"input_tokens\":50,\"output_tokens\":20}}}\n"), nil
			},
		}
		prober := NewMultiPlatformIQDetectionProber(nil, nil, nil, nil, nil, nil, upstream, nil, nil, nil, nil, nil)
		acc := &Account{
			ID:          4,
			Platform:    PlatformGrok,
			Type:        AccountTypeAPIKey,
			Status:      StatusActive,
			Schedulable: true,
			Credentials: map[string]any{"api_key": "xai-key"},
		}
		res, err := prober.ProbeAccount(ctx, acc, "grok-4.5", "medium", IQDetectionCandyPrompt)
		require.NoError(t, err)
		require.Contains(t, gotURL, "/responses")
		require.Equal(t, "grok-4.5", gotModel)
		require.Equal(t, "grok_responses", res.Protocol)
		require.Equal(t, "21", res.AnswerText)
	})

	t.Run("CN Providers and Aggregators (DeepSeek / Zhipu / OpenCode / Cline)", func(t *testing.T) {
		cases := []struct {
			platform     string
			model        string
			apiProtocol  string
			wantPath     string
			wantProtocol string
			body         string
		}{
			{
				platform:     PlatformDeepseek,
				model:        "deepseek-reasoner",
				apiProtocol:  APIProtocolAdaptive,
				wantPath:     "/v1/chat/completions",
				wantProtocol: "chat_completions",
				body:         "data: {\"model\":\"deepseek-reasoner\",\"choices\":[{\"delta\":{\"reasoning_content\":\"草稿 999\",\"content\":\"21\"}}],\"usage\":{\"prompt_tokens\":60,\"completion_tokens\":80}}\ndata: [DONE]\n",
			},
			{
				platform:     PlatformZhipu,
				model:        "glm-5",
				apiProtocol:  APIProtocolAnthropic,
				wantPath:     "/api/anthropic/v1/messages",
				wantProtocol: "anthropic_messages",
				body:         `{"model":"glm-5","content":[{"type":"text","text":"21"}],"usage":{"input_tokens":70,"output_tokens":25}}`,
			},
			{
				platform:     PlatformKimi,
				model:        "kimi-k2.5",
				apiProtocol:  APIProtocolChatCompletions,
				wantPath:     "/v1/chat/completions",
				wantProtocol: "chat_completions",
				body:         `{"model":"kimi-k2.5","choices":[{"message":{"content":"答案 21"}}],"usage":{"prompt_tokens":70,"completion_tokens":25}}`,
			},
			{
				platform:     PlatformMiniMax,
				model:        "MiniMax-M2.5",
				apiProtocol:  APIProtocolChatCompletions,
				wantPath:     "/v1/chat/completions",
				wantProtocol: "chat_completions",
				body:         `{"model":"MiniMax-M2.5","choices":[{"message":{"content":"21"}}],"usage":{"prompt_tokens":70,"completion_tokens":25}}`,
			},
			{
				platform:     PlatformOpenCodeGo,
				model:        "glm-5.3",
				wantPath:     "/chat/completions",
				wantProtocol: "chat_completions",
				body:         `{"model":"glm-5.3","choices":[{"message":{"content":"21"}}],"usage":{"prompt_tokens":70,"completion_tokens":25}}`,
			},
			{
				platform:     PlatformCommandCode,
				model:        "deepseek/deepseek-v4-flash",
				wantPath:     "/chat/completions",
				wantProtocol: "chat_completions",
				body:         `{"model":"deepseek/deepseek-v4-flash","choices":[{"message":{"content":"21"}}],"usage":{"prompt_tokens":70,"completion_tokens":25}}`,
			},
			{
				platform:     PlatformCline,
				model:        "deepseek/deepseek-v4-flash",
				wantPath:     "/chat/completions",
				wantProtocol: "chat_completions",
				body:         `{"model":"deepseek/deepseek-v4-flash","choices":[{"message":{"content":"21"}}],"usage":{"prompt_tokens":70,"completion_tokens":25}}`,
			},
			{
				platform:     PlatformOllamaCloud,
				model:        "gpt-oss:120b",
				wantPath:     "https://ollama.com/v1/chat/completions",
				wantProtocol: "chat_completions",
				body:         `{"model":"gpt-oss:120b","choices":[{"message":{"content":"21"}}],"usage":{"prompt_tokens":70,"completion_tokens":25}}`,
			},
		}

		for _, tc := range cases {
			t.Run(tc.platform, func(t *testing.T) {
				var gotURL string
				var hasReasoningEffort bool
				upstream := &iqMockHTTPUpstream{
					handler: func(req *http.Request) (*http.Response, error) {
						gotURL = req.URL.String()
						b, _ := io.ReadAll(req.Body)
						hasReasoningEffort = gjson.GetBytes(b, "reasoning_effort").Exists()
						return iqFakeHTTPResponse(http.StatusOK, "text/event-stream", tc.body), nil
					},
				}
				prober := NewMultiPlatformIQDetectionProber(nil, nil, nil, nil, nil, nil, upstream, nil, nil, nil, nil, nil)
				creds := map[string]any{"api_key": "sk-provider-key"}
				if tc.apiProtocol != "" {
					creds["api_protocol"] = tc.apiProtocol
				}
				acc := &Account{
					ID:          10,
					Platform:    tc.platform,
					Type:        AccountTypeAPIKey,
					Status:      StatusActive,
					Schedulable: true,
					Credentials: creds,
				}
				res, err := prober.ProbeAccount(ctx, acc, tc.model, "high", IQDetectionCandyPrompt)
				require.NoError(t, err)
				require.Contains(t, gotURL, tc.wantPath)
				require.Equal(t, tc.wantProtocol, res.Protocol)
				require.False(t, hasReasoningEffort, "non-OpenAI Chat Completions should not inject reasoning_effort")
				require.True(t, MatchStandaloneNumber(res.AnswerText, "21"))
				require.NotContains(t, res.AnswerText, "999")
			})
		}
	})

	t.Run("Rejects Unsupported Platforms and Never Mutates Account State on 401/403", func(t *testing.T) {
		upstream := &iqMockHTTPUpstream{
			handler: func(_ *http.Request) (*http.Response, error) {
				return iqFakeHTTPResponse(http.StatusUnauthorized, "application/json", `{"error":{"message":"invalid key"}}`), nil
			},
		}
		prober := NewMultiPlatformIQDetectionProber(nil, nil, nil, nil, nil, nil, upstream, nil, nil, nil, nil, nil)

		_, err := prober.ProbeAccount(ctx, &Account{ID: 99, Platform: PlatformTypeSafe, Type: AccountTypeAPIKey}, "jev-latest", "medium", IQDetectionCandyPrompt)
		require.Error(t, err)
		require.Contains(t, err.Error(), "unsupported platform")

		acc := &Account{
			ID:          100,
			Platform:    PlatformAnthropic,
			Type:        AccountTypeAPIKey,
			Status:      StatusActive,
			Schedulable: true,
			Credentials: map[string]any{"api_key": "bad-key"},
		}
		_, err = prober.ProbeAccount(ctx, acc, "claude-sonnet-4-6", "medium", IQDetectionCandyPrompt)
		require.Error(t, err)
		require.Equal(t, StatusActive, acc.Status)
		require.True(t, acc.Schedulable)
		require.Empty(t, acc.ErrorMessage)
	})
}
