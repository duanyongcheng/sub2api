package service

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"iter"
	"net/http"
	"strings"
	"sync"
	"unicode"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/pkg/openai"
	"github.com/Wei-Shaw/sub2api/internal/pkg/openai_compat"
	"github.com/Wei-Shaw/sub2api/internal/pkg/tlsfingerprint"
	"github.com/Wei-Shaw/sub2api/internal/util/urlvalidator"
	"github.com/tidwall/gjson"
)

const (
	iqDetectionMaxErrorBodyBytes = 64 << 10
	iqDetectionMaxOutputTokens   = 16384
)

// OpenAIIQDetectionProber 使用与真实网关一致的全平台出站协议发起智商抽检
// （覆盖 OpenAI/Codex、Anthropic、Gemini、Antigravity、Grok 及多协议国产/聚合供应商），
// 不产生 usage_logs 计费记录，也不修改账号调度状态。
type OpenAIIQDetectionProber struct {
	accountRepo              AccountRepository
	openaiTokenProvider      *OpenAITokenProvider
	claudeTokenProvider      *ClaudeTokenProvider
	geminiTokenProvider      *GeminiTokenProvider
	grokTokenProvider        *GrokTokenProvider
	antigravityTokenProvider *AntigravityTokenProvider
	httpUpstream             HTTPUpstream
	cfg                      *config.Config
	settingService           *SettingService
	tlsFPProfileService      *TLSFingerprintProfileService
	pluginManager            *PluginManager
	openaiGatewayService     *OpenAIGatewayService
	agentIdentityWS          agentIdentityWSConnectionInvalidator
	agentIdentityTaskMu      sync.Mutex
}

// MultiPlatformIQDetectionProber 是 OpenAIIQDetectionProber 的多平台语义别名。
type MultiPlatformIQDetectionProber = OpenAIIQDetectionProber

// NewOpenAIIQDetectionProber 构造仅注入 OpenAI 依赖的探针实例（保留历史构造签名以兼容旧测试）。
func NewOpenAIIQDetectionProber(
	accountRepo AccountRepository,
	openaiTokenProvider *OpenAITokenProvider,
	httpUpstream HTTPUpstream,
	cfg *config.Config,
	tlsFPProfileService *TLSFingerprintProfileService,
	pluginManager *PluginManager,
	openaiGatewayService *OpenAIGatewayService,
) *OpenAIIQDetectionProber {
	return NewMultiPlatformIQDetectionProber(
		accountRepo,
		openaiTokenProvider,
		nil,
		nil,
		nil,
		nil,
		httpUpstream,
		cfg,
		nil,
		tlsFPProfileService,
		pluginManager,
		openaiGatewayService,
	)
}

// NewMultiPlatformIQDetectionProber 构造支持全部具体生成式 LLM 平台的智商检测探针。
func NewMultiPlatformIQDetectionProber(
	accountRepo AccountRepository,
	openaiTokenProvider *OpenAITokenProvider,
	claudeTokenProvider *ClaudeTokenProvider,
	geminiTokenProvider *GeminiTokenProvider,
	grokTokenProvider *GrokTokenProvider,
	antigravityTokenProvider *AntigravityTokenProvider,
	httpUpstream HTTPUpstream,
	cfg *config.Config,
	settingService *SettingService,
	tlsFPProfileService *TLSFingerprintProfileService,
	pluginManager *PluginManager,
	openaiGatewayService *OpenAIGatewayService,
) *MultiPlatformIQDetectionProber {
	p := &OpenAIIQDetectionProber{
		accountRepo:              accountRepo,
		openaiTokenProvider:      openaiTokenProvider,
		claudeTokenProvider:      claudeTokenProvider,
		geminiTokenProvider:      geminiTokenProvider,
		grokTokenProvider:        grokTokenProvider,
		antigravityTokenProvider: antigravityTokenProvider,
		httpUpstream:             httpUpstream,
		cfg:                      cfg,
		settingService:           settingService,
		tlsFPProfileService:      tlsFPProfileService,
		pluginManager:            pluginManager,
		openaiGatewayService:     openaiGatewayService,
	}
	if openaiGatewayService != nil {
		p.agentIdentityWS = openaiGatewayService
	}
	return p
}

// ProbeAccount 对单个账号按所属平台发起一次无副作用推理题探测。
func (p *OpenAIIQDetectionProber) ProbeAccount(
	ctx context.Context,
	account *Account,
	model string,
	effort string,
	prompt string,
) (*IQDetectionProbeResult, error) {
	if account == nil {
		return nil, errors.New("account is nil")
	}
	if account.IsSyntheticUITest() {
		if prompt == IQDetectionPelicanPrompt || strings.Contains(prompt, "鹈鹕") {
			return &IQDetectionProbeResult{
				Protocol:        "synthetic",
				InputTokens:     96,
				OutputTokens:    2480,
				ReasoningTokens: 1120,
				ResponseModel:   model,
				AnswerText:      syntheticPelicanSVGArtifactHTML,
			}, nil
		}
		return &IQDetectionProbeResult{
			Protocol:        "synthetic",
			InputTokens:     168,
			OutputTokens:    420,
			ReasoningTokens: 312,
			ResponseModel:   model,
			AnswerText:      "根据抽屉原理，最坏情况下可先摸出全部西瓜味 12 颗与同形状苹果/桃子糖果，最少需要取出 21 个糖果。",
		}, nil
	}
	if p.httpUpstream == nil {
		return nil, errors.New("http upstream is not configured")
	}

	platform := strings.ToLower(strings.TrimSpace(account.Platform))
	if platform == "" {
		platform = PlatformOpenAI
	}
	if !IsIQDetectionSupportedPlatform(platform) {
		return nil, fmt.Errorf("unsupported platform %q for iq detection", platform)
	}

	requestedModel := strings.TrimSpace(model)
	if requestedModel == "" {
		requestedModel = DefaultIQDetectionModelForPlatform(platform)
	}
	mappedModel := account.GetMappedModel(requestedModel)

	normalizedEffort := strings.ToLower(strings.TrimSpace(effort))
	if normalizedEffort == "" {
		normalizedEffort = IQDetectionDefaultEffort
	}

	credentialAccount := account
	if account.IsCredentialShadow() {
		resolved, err := resolveCredentialAccount(ctx, p.accountRepo, account)
		if err != nil {
			return nil, fmt.Errorf("resolve credential account: %w", err)
		}
		credentialAccount = resolved
	}

	switch platform {
	case PlatformOpenAI:
		if credentialAccount.IsOAuth() {
			if credentialAccount.IsOpenAISIWC() {
				return p.probeOpenAISIWC(ctx, account, credentialAccount, mappedModel, normalizedEffort, prompt)
			}
			return p.probeCodexOAuth(ctx, account, credentialAccount, mappedModel, normalizedEffort, prompt, false)
		}
		if credentialAccount.Type == AccountTypeAPIKey {
			return p.probeOpenAIAPIKey(ctx, account, credentialAccount, mappedModel, normalizedEffort, prompt)
		}
		return nil, fmt.Errorf("unsupported account type %q", credentialAccount.Type)
	case PlatformAnthropic:
		return p.probeAnthropicAccount(ctx, account, credentialAccount, requestedModel, mappedModel, normalizedEffort, prompt)
	case PlatformGemini:
		return p.probeGeminiAccount(ctx, account, credentialAccount, requestedModel, mappedModel, normalizedEffort, prompt)
	case PlatformAntigravity:
		return p.probeAntigravityAccount(ctx, account, credentialAccount, requestedModel, mappedModel, normalizedEffort, prompt)
	case PlatformGrok:
		return p.probeGrokAccount(ctx, account, credentialAccount, mappedModel, normalizedEffort, prompt)
	default:
		if credentialAccount.providerProfile() != nil || account.providerProfile() != nil {
			return p.probeMultiProtocolAPIKeyAccount(ctx, account, credentialAccount, mappedModel, normalizedEffort, prompt)
		}
		return nil, fmt.Errorf("unsupported platform %q for iq detection", platform)
	}
}

func (p *OpenAIIQDetectionProber) probeCodexOAuth(
	ctx context.Context,
	account *Account,
	credentialAccount *Account,
	mappedModel string,
	effort string,
	prompt string,
	retriedTaskRecovery bool,
) (*IQDetectionProbeResult, error) {
	authToken := ""
	if !credentialAccount.IsOpenAIAgentIdentity() {
		authToken = p.resolveOAuthAccessToken(ctx, credentialAccount)
		if authToken == "" {
			return nil, errors.New("no OpenAI OAuth access token available")
		}
	}

	upstreamModel := normalizeOpenAIModelForUpstream(credentialAccount, mappedModel)
	payload := buildCodexOAuthIQProbePayload(upstreamModel, effort, prompt)
	payloadBytes, err := json.Marshal(payload)
	if err != nil {
		return nil, fmt.Errorf("marshal codex oauth payload: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, chatgptCodexAPIURL, bytes.NewReader(payloadBytes))
	if err != nil {
		return nil, fmt.Errorf("create codex oauth request: %w", err)
	}
	req = req.WithContext(WithHTTPUpstreamProfile(req.Context(), HTTPUpstreamProfileOpenAI))
	req.Host = "chatgpt.com"
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "text/event-stream")
	req.Header.Set("OpenAI-Beta", "responses=experimental")

	if credentialAccount.IsOpenAIAgentIdentity() {
		authHeaders, authErr := buildAgentIdentityAuthenticationHeaders(
			ctx,
			p.accountRepo,
			p.agentIdentityWS,
			&p.agentIdentityTaskMu,
			credentialAccount,
		)
		if authErr != nil {
			return nil, fmt.Errorf("build agent identity auth: %w", authErr)
		}
		for key, values := range authHeaders {
			for _, value := range values {
				req.Header.Add(key, value)
			}
		}
	} else {
		req.Header.Set("Authorization", "Bearer "+authToken)
	}

	canonical := resolveCodexOutboundIdentity("")
	req.Header.Set("Originator", canonical.originator)
	if customUA := strings.TrimSpace(credentialAccount.GetOpenAIUserAgent()); customUA != "" {
		req.Header.Set("User-Agent", customUA)
	} else {
		req.Header.Set("User-Agent", canonical.userAgent)
	}
	setOpenAIChatGPTAccountHeaders(req.Header, credentialAccount)
	enforceCodexIdentityHeadersWithUA(req.Header, credentialAccount.GetOpenAIUserAgent())
	credentialAccount.ApplyHeaderOverrides(req.Context(), req.Header)

	proxyURL := resolveAccountProxyURL(account)
	resp, err := p.doUpstream(req, proxyURL, account, true)
	if err != nil {
		return nil, fmt.Errorf("codex oauth upstream failed: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, iqDetectionMaxErrorBodyBytes))
		body = redactAgentIdentitySensitiveBodyForAccount(ctx, p.accountRepo, credentialAccount, body)
		if !retriedTaskRecovery && credentialAccount.IsOpenAIAgentIdentity() && isAgentIdentityTaskInvalidHTTPResponse(resp.StatusCode, body) {
			expectedTaskID := credentialAccount.GetCredential("task_id")
			if recErr := ensureAgentIdentityTaskForAccount(ctx, p.accountRepo, p.agentIdentityWS, &p.agentIdentityTaskMu, credentialAccount, expectedTaskID); recErr == nil {
				return p.probeCodexOAuth(ctx, account, credentialAccount, mappedModel, effort, prompt, true)
			}
		}
		return nil, formatIQProbeHTTPError("Codex OAuth", resp.StatusCode, body)
	}

	res, err := parseResponsesIQStream(resp.Body, upstreamModel)
	if err != nil {
		return nil, err
	}
	res.Protocol = "codex_oauth"
	return res, nil
}

func (p *OpenAIIQDetectionProber) probeOpenAIAPIKey(
	ctx context.Context,
	account *Account,
	credentialAccount *Account,
	mappedModel string,
	effort string,
	prompt string,
) (*IQDetectionProbeResult, error) {
	authToken := strings.TrimSpace(credentialAccount.GetOpenAIProtocolAPIKey())
	if authToken == "" {
		return nil, errors.New("no OpenAI API key available")
	}

	baseURL := strings.TrimSpace(credentialAccount.GetOpenAIBaseURL())
	if baseURL == "" {
		baseURL = "https://api.openai.com"
	}
	normalizedBaseURL, err := p.validateUpstreamBaseURL(baseURL)
	if err != nil {
		return nil, fmt.Errorf("invalid base URL: %w", err)
	}

	if openai_compat.ShouldUseResponsesAPI(account.Extra) {
		apiURL := buildOpenAIResponsesURLForPlatform(credentialAccount.Platform, normalizedBaseURL)
		payload := buildAPIKeyResponsesIQProbePayload(mappedModel, effort, prompt)
		payloadBytes, err := json.Marshal(payload)
		if err != nil {
			return nil, fmt.Errorf("marshal responses payload: %w", err)
		}

		req, err := http.NewRequestWithContext(ctx, http.MethodPost, apiURL, bytes.NewReader(payloadBytes))
		if err != nil {
			return nil, fmt.Errorf("create responses request: %w", err)
		}
		req = req.WithContext(WithHTTPUpstreamProfile(req.Context(), HTTPUpstreamProfileOpenAI))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "text/event-stream")
		applyOpenAICodexProbeHeaders(req.Header)
		req.Header.Set("Authorization", "Bearer "+authToken)
		credentialAccount.ApplyHeaderOverrides(req.Context(), req.Header)

		resp, err := p.doUpstream(req, resolveAccountProxyURL(account), account, false)
		if err != nil {
			return nil, fmt.Errorf("responses upstream failed: %w", err)
		}
		defer func() { _ = resp.Body.Close() }()

		if resp.StatusCode != http.StatusOK {
			body, _ := io.ReadAll(io.LimitReader(resp.Body, iqDetectionMaxErrorBodyBytes))
			return nil, formatIQProbeHTTPError("Responses API", resp.StatusCode, body)
		}

		res, err := parseResponsesIQStream(resp.Body, mappedModel)
		if err != nil {
			return nil, err
		}
		res.Protocol = "responses"
		return res, nil
	}

	apiURL := buildOpenAIChatCompletionsURL(normalizedBaseURL)
	payload := buildChatCompletionsIQProbePayload(mappedModel, effort, prompt)
	payloadBytes, err := json.Marshal(payload)
	if err != nil {
		return nil, fmt.Errorf("marshal chat completions payload: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, apiURL, bytes.NewReader(payloadBytes))
	if err != nil {
		return nil, fmt.Errorf("create chat completions request: %w", err)
	}
	req = req.WithContext(WithHTTPUpstreamProfile(req.Context(), HTTPUpstreamProfileOpenAI))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "text/event-stream")
	req.Header.Set("Authorization", "Bearer "+authToken)
	applyOpenCodeUpstreamUserAgent(account, apiURL, req.Header)
	credentialAccount.ApplyHeaderOverrides(req.Context(), req.Header)

	resp, err := p.doUpstream(req, resolveAccountProxyURL(account), account, false)
	if err != nil {
		return nil, fmt.Errorf("chat completions upstream failed: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, iqDetectionMaxErrorBodyBytes))
		return nil, formatIQProbeHTTPError("Chat Completions API", resp.StatusCode, body)
	}

	res, err := parseChatCompletionsIQStream(resp.Body, mappedModel)
	if err != nil {
		return nil, err
	}
	res.Protocol = "chat_completions"
	return res, nil
}

func (p *OpenAIIQDetectionProber) resolveOAuthAccessToken(ctx context.Context, credentialAccount *Account) string {
	// 仅在持有 refresh_token 时走 OpenAITokenProvider（自动刷新即将过期 token），
	// 避免缺失 refresh_token 的账号因诊断探针触发永久下线副作用。
	if p.openaiTokenProvider != nil &&
		!credentialAccount.IsOpenAIPersonalAccessToken() &&
		strings.TrimSpace(credentialAccount.GetOpenAIRefreshToken()) != "" {
		if token, err := p.openaiTokenProvider.GetAccessToken(ctx, credentialAccount); err == nil && strings.TrimSpace(token) != "" {
			return strings.TrimSpace(token)
		}
	}
	return strings.TrimSpace(credentialAccount.GetOpenAIAccessToken())
}

func (p *OpenAIIQDetectionProber) validateUpstreamBaseURL(raw string) (string, error) {
	if p.cfg == nil {
		return urlvalidator.ValidateURLFormat(raw, true)
	}
	if !p.cfg.Security.URLAllowlist.Enabled {
		return urlvalidator.ValidateURLFormat(raw, p.cfg.Security.URLAllowlist.AllowInsecureHTTP)
	}
	return urlvalidator.ValidateHTTPSURL(raw, urlvalidator.ValidationOptions{
		AllowedHosts:     p.cfg.Security.URLAllowlist.UpstreamHosts,
		RequireAllowlist: true,
		AllowPrivate:     p.cfg.Security.URLAllowlist.AllowPrivateHosts,
	})
}

func (p *OpenAIIQDetectionProber) doUpstream(
	req *http.Request,
	proxyURL string,
	account *Account,
	allowPluginOAuth bool,
) (*http.Response, error) {
	if allowPluginOAuth && p.pluginManager != nil {
		resp, handled, err := p.pluginManager.RoundTripOpenAIOAuth(req.Context(), req, proxyURL, account)
		if handled {
			return resp, err
		}
	}
	var tlsProfile *tlsfingerprint.Profile
	if p.tlsFPProfileService != nil {
		tlsProfile = p.tlsFPProfileService.ResolveTLSProfile(account)
	}
	return p.httpUpstream.DoWithTLS(req, proxyURL, account.ID, account.Concurrency, tlsProfile)
}

// buildCodexOAuthIQProbePayload 严格遵守 ChatGPT Codex OAuth /codex/responses 协议约束：
// 必须携带 instructions、store=false、stream=true，严禁携带 temperature/top_p/max_output_tokens。
func buildCodexOAuthIQProbePayload(upstreamModel, effort, prompt string) map[string]any {
	return map[string]any{
		"model":        upstreamModel,
		"instructions": openai.CodexBaseInstructionsForModel(upstreamModel),
		"input": []map[string]any{
			{
				"role": "user",
				"content": []map[string]any{
					{
						"type": "input_text",
						"text": prompt,
					},
				},
			},
		},
		"reasoning": map[string]any{
			"effort":  effort,
			"summary": "auto",
		},
		"include": []string{"reasoning.encrypted_content"},
		"store":   false,
		"stream":  true,
	}
}

func buildAPIKeyResponsesIQProbePayload(model, effort, prompt string) map[string]any {
	return map[string]any{
		"model":        model,
		"instructions": openai.DefaultInstructions,
		"input": []map[string]any{
			{
				"role": "user",
				"content": []map[string]any{
					{
						"type": "input_text",
						"text": prompt,
					},
				},
			},
		},
		"reasoning": map[string]any{
			"effort": effort,
		},
		"stream": true,
	}
}

func buildChatCompletionsIQProbePayload(model, effort, prompt string) map[string]any {
	return map[string]any{
		"model": model,
		"messages": []map[string]any{
			{
				"role":    "user",
				"content": prompt,
			},
		},
		"reasoning_effort": effort,
		"stream":           true,
		"stream_options": map[string]any{
			"include_usage": true,
		},
	}
}

func peekFirstNonSpaceByte(br *bufio.Reader, source string) (byte, error) {
	for {
		b, err := br.ReadByte()
		if err != nil {
			if errors.Is(err, io.EOF) {
				return 0, fmt.Errorf("empty response from %s", source)
			}
			return 0, err
		}
		if !unicode.IsSpace(rune(b)) {
			if unreadErr := br.UnreadByte(); unreadErr != nil {
				return 0, unreadErr
			}
			return b, nil
		}
	}
}

const iqProbeMaxPendingSSEBytes = 1 << 20

// 完整的 data 行立即交给调用方，兼容连续发帧和终止事件后保持连接的上游。
// 跨行 JSON 只在帧边界合并校验一次。
func iqProbeSSEFrames(scanner *bufio.Scanner, fallback string) iter.Seq2[openAICompatSSEFrame, error] {
	return func(yield func(openAICompatSSEFrame, error) bool) {
		var eventType string
		var pending strings.Builder
		emit := func(data string) bool {
			name := effectiveOpenAISSEEventType([]byte(data), eventType)
			eventType = ""
			if failure := iqProbePayloadError(gjson.Parse(data), name, fallback); failure != nil {
				yield(openAICompatSSEFrame{}, failure)
				return false
			}
			return yield(openAICompatSSEFrame{EventType: name, Data: data}, nil)
		}
		flush := func() bool {
			data := pending.String()
			pending.Reset()
			if data == "" {
				return true
			}
			if !gjson.Valid(data) {
				// 丢弃损坏的帧会把之前收到的片段当作完整回答。
				yield(openAICompatSSEFrame{}, errors.New("invalid JSON in IQ probe SSE event"))
				return false
			}
			return emit(data)
		}

		for scanner.Scan() {
			line := strings.TrimSpace(scanner.Text())
			name, isEvent := extractOpenAISSEEventLine(line)
			if line == "" || isEvent {
				if !flush() {
					return
				}
				eventType = name
				continue
			}
			data, ok := extractOpenAISSEDataLine(line)
			if !ok {
				continue
			}
			if data == "[DONE]" {
				if flush() {
					yield(openAICompatSSEFrame{Data: data}, nil)
				}
				return
			}
			if pending.Len() == 0 {
				if gjson.Valid(data) {
					if !emit(data) {
						return
					}
					continue
				}
				if !strings.HasPrefix(data, "{") && !strings.HasPrefix(data, "[") {
					continue
				}
			}
			if pending.Len()+len(data)+1 > iqProbeMaxPendingSSEBytes {
				yield(openAICompatSSEFrame{}, fmt.Errorf("IQ probe SSE event exceeds %d bytes", iqProbeMaxPendingSSEBytes))
				return
			}
			_, _ = pending.WriteString(data)
			_ = pending.WriteByte('\n')
		}
		flush()
	}
}

// parseResponsesIQStream 流式逐行解析 OpenAI / Codex Responses SSE 流（收到 response.completed 立即返回，不阻塞等待连接 EOF；同时兼容单帧 JSON 响应回退）。
func parseResponsesIQStream(body io.Reader, fallbackModel string) (*IQDetectionProbeResult, error) {
	br := bufio.NewReaderSize(body, 64*1024)
	firstByte, err := peekFirstNonSpaceByte(br, "Responses API")
	if err != nil {
		if strings.HasPrefix(err.Error(), "empty response") {
			return nil, err
		}
		return nil, fmt.Errorf("read responses stream: %w", err)
	}

	// 兼容部分中转站忽略 stream=true 直接返回单包 JSON response 对象。
	if firstByte == '{' {
		rawBytes, readErr := io.ReadAll(br)
		if readErr != nil {
			return nil, fmt.Errorf("read responses stream: %w", readErr)
		}
		return parseUnaryResponsesJSON(bytes.TrimSpace(rawBytes), fallbackModel)
	}

	scanner := bufio.NewScanner(br)
	scanner.Buffer(make([]byte, 0, 64*1024), 8*1024*1024)

	var (
		deltas          []string
		fallbackText    string
		responseModel   string
		inputTokens     int
		outputTokens    int
		reasoningTokens int
		seenCompleted   bool
	)

	for frame, err := range iqProbeSSEFrames(scanner, "OpenAI Responses stream error") {
		if err != nil {
			return nil, err
		}
		jsonStr := frame.Data
		if jsonStr == "[DONE]" {
			// 部分兼容上游只发送正文和显式结束标记。
			seenCompleted = len(deltas) > 0 || strings.TrimSpace(fallbackText) != ""
			break
		}

		switch frame.EventType {
		case "response.created", "response.in_progress":
			if m := strings.TrimSpace(gjson.Get(jsonStr, "response.model").String()); m != "" {
				responseModel = m
			}
		case "response.output_text.delta":
			if d := gjson.Get(jsonStr, "delta").String(); d != "" {
				deltas = append(deltas, d)
			}
		case "response.output_text.done":
			if fallbackText == "" {
				fallbackText = gjson.Get(jsonStr, "text").String()
			}
		case "response.completed", "response.done":
			seenCompleted = true
			if m := strings.TrimSpace(gjson.Get(jsonStr, "response.model").String()); m != "" {
				responseModel = m
			}
			inTok, outTok, reasonTok := extractResponsesUsageFromGJSON(gjson.Get(jsonStr, "response.usage"))
			if inTok > 0 {
				inputTokens = inTok
			}
			if outTok > 0 {
				outputTokens = outTok
			}
			if reasonTok > 0 {
				reasoningTokens = reasonTok
			}
			if fallbackText == "" {
				fallbackText = extractResponsesOutputText(gjson.Get(jsonStr, "response.output"))
			}
		}
		if seenCompleted {
			break
		}
	}
	if !seenCompleted {
		if err := scanner.Err(); err != nil {
			return nil, fmt.Errorf("read responses stream: %w", err)
		}
		return nil, errors.New("responses stream ended before completion")
	}

	answer := strings.Join(deltas, "")
	if strings.TrimSpace(answer) == "" {
		answer = fallbackText
	}
	if responseModel == "" {
		responseModel = fallbackModel
	}

	return &IQDetectionProbeResult{
		InputTokens:     inputTokens,
		OutputTokens:    outputTokens,
		ReasoningTokens: reasoningTokens,
		ResponseModel:   responseModel,
		AnswerText:      answer,
	}, nil
}

func parseUnaryResponsesJSON(raw []byte, fallbackModel string) (*IQDetectionProbeResult, error) {
	if !gjson.ValidBytes(raw) {
		return nil, errors.New("invalid Responses JSON")
	}
	root := gjson.ParseBytes(raw)
	if failure := iqProbePayloadError(root, root.Get("type").String(), "OpenAI Responses failed"); failure != nil {
		return nil, failure
	}
	if respObj := root.Get("response"); respObj.Exists() && respObj.IsObject() {
		root = respObj
	}
	switch root.Get("status").String() {
	case "in_progress", "queued":
		return nil, errors.New("OpenAI Responses incomplete")
	}
	responseModel := strings.TrimSpace(root.Get("model").String())
	if responseModel == "" {
		responseModel = fallbackModel
	}
	inTok, outTok, reasonTok := extractResponsesUsageFromGJSON(root.Get("usage"))
	answer := extractResponsesOutputText(root.Get("output"))
	if strings.TrimSpace(answer) == "" {
		answer = root.Get("output_text").String()
	}
	return &IQDetectionProbeResult{
		InputTokens:     inTok,
		OutputTokens:    outTok,
		ReasoningTokens: reasonTok,
		ResponseModel:   responseModel,
		AnswerText:      answer,
	}, nil
}

func extractResponsesUsageFromGJSON(usage gjson.Result) (inputTokens, outputTokens, reasoningTokens int) {
	if !usage.Exists() {
		return 0, 0, 0
	}
	inputTokens = int(usage.Get("input_tokens").Int())
	outputTokens = int(usage.Get("output_tokens").Int())
	reasoningTokens = int(usage.Get("output_tokens_details.reasoning_tokens").Int())
	if reasoningTokens == 0 {
		reasoningTokens = int(usage.Get("reasoning_tokens").Int())
	}
	return inputTokens, outputTokens, reasoningTokens
}

func extractResponsesOutputText(output gjson.Result) string {
	if !output.Exists() || !output.IsArray() {
		return ""
	}
	var parts []string
	for _, item := range output.Array() {
		content := item.Get("content")
		if !content.Exists() || !content.IsArray() {
			continue
		}
		for _, c := range content.Array() {
			cType := c.Get("type").String()
			if cType == "output_text" || cType == "text" || cType == "" {
				if txt := c.Get("text").String(); txt != "" {
					parts = append(parts, txt)
				}
			}
		}
	}
	return strings.Join(parts, "")
}

// 结束原因可能早于用量帧或上游错误。读完再判定，避免 [DONE] 覆盖显式截断。
type iqProbeCompletion struct {
	finished  bool
	truncated bool
}

func (c *iqProbeCompletion) observeReason(reason gjson.Result) {
	value := strings.ToUpper(openAIJSONString(reason))
	switch value {
	case "LENGTH", "MAX_TOKENS", "MAX_OUTPUT_TOKENS", "MODEL_CONTEXT_WINDOW_EXCEEDED",
		"CONTENT_FILTER", "REFUSAL", "PAUSE_TURN", "CANCELLED", "CANCELED", "INCOMPLETE":
		c.truncated = true
	case "STOP", "END_TURN", "STOP_SEQUENCE", "TOOL_CALLS", "FUNCTION_CALL", "TOOL_USE":
		c.finished = true
	default:
		if isGeminiContentFilterFinishReason(value) {
			c.truncated = true
		}
	}
}

func (c iqProbeCompletion) check() error {
	if c.truncated {
		return errors.New("IQ probe output was interrupted or filtered")
	}
	if !c.finished {
		return errors.New("IQ probe stream ended before completion")
	}
	return nil
}

// parseChatCompletionsIQStream 流式逐行解析 /v1/chat/completions SSE 流（收到 [DONE] 立即返回；兼容单包 JSON 响应回退）。
func parseChatCompletionsIQStream(body io.Reader, fallbackModel string) (*IQDetectionProbeResult, error) {
	br := bufio.NewReaderSize(body, 64*1024)
	firstByte, err := peekFirstNonSpaceByte(br, "Chat Completions API")
	if err != nil {
		if strings.HasPrefix(err.Error(), "empty response") {
			return nil, err
		}
		return nil, fmt.Errorf("read chat completions stream: %w", err)
	}

	if firstByte == '{' {
		rawBytes, readErr := io.ReadAll(br)
		if readErr != nil {
			return nil, fmt.Errorf("read chat completions stream: %w", readErr)
		}
		return parseUnaryChatCompletionsJSON(bytes.TrimSpace(rawBytes), fallbackModel)
	}

	scanner := bufio.NewScanner(br)
	scanner.Buffer(make([]byte, 0, 64*1024), 8*1024*1024)

	var (
		deltas          []string
		responseModel   string
		inputTokens     int
		outputTokens    int
		reasoningTokens int
		seenChunk       bool
		completion      iqProbeCompletion
	)

	for frame, err := range iqProbeSSEFrames(scanner, "Chat Completions stream error") {
		if err != nil {
			return nil, err
		}
		jsonStr := frame.Data
		if jsonStr == "[DONE]" {
			completion.finished = true
			break
		}
		seenChunk = true

		if m := strings.TrimSpace(gjson.Get(jsonStr, "model").String()); m != "" {
			responseModel = m
		}

		choices := gjson.Get(jsonStr, "choices")
		if choices.IsArray() {
			for _, ch := range choices.Array() {
				completion.observeReason(ch.Get("finish_reason"))
				if d := ch.Get("delta.content").String(); d != "" {
					deltas = append(deltas, d)
				} else if msg := ch.Get("message.content").String(); msg != "" {
					deltas = append(deltas, msg)
				}
			}
		}

		usage := gjson.Get(jsonStr, "usage")
		if usage.Exists() && usage.IsObject() {
			inTok, outTok, reasonTok := extractChatCompletionsUsageFromGJSON(usage)
			if inTok > 0 {
				inputTokens = inTok
			}
			if outTok > 0 {
				outputTokens = outTok
			}
			if reasonTok > 0 {
				reasoningTokens = reasonTok
			}
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("read chat completions stream: %w", err)
	}
	if !seenChunk {
		return nil, errors.New("invalid Chat Completions stream: no JSON chunks received")
	}
	if err := completion.check(); err != nil {
		return nil, err
	}
	if responseModel == "" {
		responseModel = fallbackModel
	}

	return &IQDetectionProbeResult{
		InputTokens:     inputTokens,
		OutputTokens:    outputTokens,
		ReasoningTokens: reasoningTokens,
		ResponseModel:   responseModel,
		AnswerText:      strings.Join(deltas, ""),
	}, nil
}

func parseUnaryChatCompletionsJSON(raw []byte, fallbackModel string) (*IQDetectionProbeResult, error) {
	if !gjson.ValidBytes(raw) {
		return nil, errors.New("invalid Chat Completions JSON")
	}
	root := gjson.ParseBytes(raw)
	if failure := iqProbePayloadError(root, root.Get("type").String(), "Chat Completions error"); failure != nil {
		return nil, failure
	}
	completion := iqProbeCompletion{finished: true}
	completion.observeReason(root.Get("choices.0.finish_reason"))
	if err := completion.check(); err != nil {
		return nil, err
	}
	responseModel := strings.TrimSpace(root.Get("model").String())
	if responseModel == "" {
		responseModel = fallbackModel
	}
	inTok, outTok, reasonTok := extractChatCompletionsUsageFromGJSON(root.Get("usage"))
	answer := root.Get("choices.0.message.content").String()
	return &IQDetectionProbeResult{
		InputTokens:     inTok,
		OutputTokens:    outTok,
		ReasoningTokens: reasonTok,
		ResponseModel:   responseModel,
		AnswerText:      answer,
	}, nil
}

func extractChatCompletionsUsageFromGJSON(usage gjson.Result) (inputTokens, outputTokens, reasoningTokens int) {
	if !usage.Exists() {
		return 0, 0, 0
	}
	inputTokens = int(usage.Get("prompt_tokens").Int())
	if inputTokens == 0 {
		inputTokens = int(usage.Get("input_tokens").Int())
	}
	outputTokens = int(usage.Get("completion_tokens").Int())
	if outputTokens == 0 {
		outputTokens = int(usage.Get("output_tokens").Int())
	}
	reasoningTokens = int(usage.Get("completion_tokens_details.reasoning_tokens").Int())
	if reasoningTokens == 0 {
		reasoningTokens = int(usage.Get("output_tokens_details.reasoning_tokens").Int())
	}
	if reasoningTokens == 0 {
		reasoningTokens = int(usage.Get("reasoning_tokens").Int())
	}
	return inputTokens, outputTokens, reasoningTokens
}
