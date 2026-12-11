package service

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/antigravity"
	"github.com/Wei-Shaw/sub2api/internal/pkg/claude"
	"github.com/Wei-Shaw/sub2api/internal/pkg/geminicli"
	"github.com/Wei-Shaw/sub2api/internal/pkg/xai"
	"github.com/google/uuid"
	"github.com/tidwall/gjson"
)

// ============================================================================
// Anthropic (OAuth / API Key / Vertex Service Account / Bedrock)
// ============================================================================

func (p *OpenAIIQDetectionProber) probeAnthropicAccount(
	ctx context.Context,
	account *Account,
	credentialAccount *Account,
	requestedModel string,
	mappedModel string,
	_ string,
	prompt string,
) (*IQDetectionProbeResult, error) {
	if credentialAccount.IsBedrock() {
		return p.probeAnthropicBedrock(ctx, account, credentialAccount, mappedModel, prompt)
	}
	if credentialAccount.Type == AccountTypeServiceAccount {
		return p.probeAnthropicVertex(ctx, account, credentialAccount, requestedModel, mappedModel, prompt)
	}
	if credentialAccount.IsOAuth() {
		return p.probeAnthropicOAuth(ctx, account, credentialAccount, mappedModel, prompt)
	}
	if credentialAccount.Type == AccountTypeAPIKey {
		return p.probeAnthropicAPIKey(ctx, account, credentialAccount, mappedModel, prompt)
	}
	return nil, fmt.Errorf("unsupported anthropic account type %q", credentialAccount.Type)
}

func buildAnthropicIQProbePayload(model, prompt string, includeClaudeCodeEnvelope bool) (map[string]any, error) {
	payload := map[string]any{
		"model": model,
		"messages": []map[string]any{
			{
				"role": "user",
				"content": []map[string]any{
					{
						"type": "text",
						"text": prompt,
					},
				},
			},
		},
		"max_tokens": iqDetectionMaxOutputTokens,
		"stream":     true,
	}
	if includeClaudeCodeEnvelope {
		sessionID, err := generateSessionString()
		if err != nil {
			return nil, fmt.Errorf("generate claude session id: %w", err)
		}
		payload["system"] = []map[string]any{
			{
				"type": "text",
				"text": claudeCodeSystemPrompt,
			},
		}
		payload["metadata"] = map[string]string{
			"user_id": sessionID,
		}
	}
	return payload, nil
}

func (p *OpenAIIQDetectionProber) probeAnthropicOAuth(
	ctx context.Context,
	account *Account,
	credentialAccount *Account,
	mappedModel string,
	prompt string,
) (*IQDetectionProbeResult, error) {
	authToken := p.resolveClaudeOAuthAccessToken(ctx, credentialAccount)
	if authToken == "" {
		return nil, errors.New("no Anthropic OAuth access token available")
	}

	payload, err := buildAnthropicIQProbePayload(mappedModel, prompt, true)
	if err != nil {
		return nil, err
	}
	payloadBytes, err := json.Marshal(payload)
	if err != nil {
		return nil, fmt.Errorf("marshal anthropic oauth payload: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, testClaudeAPIURL, bytes.NewReader(payloadBytes))
	if err != nil {
		return nil, fmt.Errorf("create anthropic oauth request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "text/event-stream")
	req.Header.Set("anthropic-version", "2023-06-01")
	for k, v := range claude.DefaultHeaders() {
		req.Header.Set(k, v)
	}
	req.Header.Set("anthropic-beta", claude.DefaultBetaHeader)
	req.Header.Set("Authorization", "Bearer "+authToken)
	credentialAccount.ApplyHeaderOverrides(req.Context(), req.Header)

	resp, err := p.doUpstream(req, resolveAccountProxyURL(account), account, false)
	if err != nil {
		return nil, fmt.Errorf("anthropic oauth upstream failed: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, iqDetectionMaxErrorBodyBytes))
		return nil, formatIQProbeHTTPError("Anthropic OAuth", resp.StatusCode, body)
	}

	res, err := parseAnthropicIQStream(resp.Body, mappedModel)
	if err != nil {
		return nil, err
	}
	res.Protocol = "anthropic_oauth"
	return res, nil
}

func (p *OpenAIIQDetectionProber) probeAnthropicAPIKey(
	ctx context.Context,
	account *Account,
	credentialAccount *Account,
	mappedModel string,
	prompt string,
) (*IQDetectionProbeResult, error) {
	authToken := strings.TrimSpace(credentialAccount.GetCredential("api_key"))
	if authToken == "" {
		return nil, errors.New("no Anthropic API key available")
	}

	baseURL := strings.TrimSpace(credentialAccount.GetBaseURL())
	if baseURL == "" {
		baseURL = "https://api.anthropic.com"
	}
	normalizedBaseURL, err := p.validateUpstreamBaseURL(baseURL)
	if err != nil {
		return nil, fmt.Errorf("invalid Anthropic base URL: %w", err)
	}
	apiURL := buildAnthropicMessagesURL(normalizedBaseURL)

	payload, err := buildAnthropicIQProbePayload(mappedModel, prompt, false)
	if err != nil {
		return nil, err
	}
	payloadBytes, err := json.Marshal(payload)
	if err != nil {
		return nil, fmt.Errorf("marshal anthropic payload: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, apiURL, bytes.NewReader(payloadBytes))
	if err != nil {
		return nil, fmt.Errorf("create anthropic request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "text/event-stream")
	req.Header.Set("anthropic-version", "2023-06-01")
	for k, v := range claude.DefaultHeaders() {
		req.Header.Set(k, v)
	}
	req.Header.Set("anthropic-beta", claude.APIKeyBetaHeader)
	setAnthropicAPIKeyAuthHeader(req.Header, credentialAccount, authToken, baseURL)
	credentialAccount.ApplyHeaderOverrides(req.Context(), req.Header)

	resp, err := p.doUpstream(req, resolveAccountProxyURL(account), account, false)
	if err != nil {
		return nil, fmt.Errorf("anthropic upstream failed: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, iqDetectionMaxErrorBodyBytes))
		return nil, formatIQProbeHTTPError("Anthropic Messages API", resp.StatusCode, body)
	}

	res, err := parseAnthropicIQStream(resp.Body, mappedModel)
	if err != nil {
		return nil, err
	}
	res.Protocol = "anthropic_messages"
	return res, nil
}

func (p *OpenAIIQDetectionProber) probeAnthropicVertex(
	ctx context.Context,
	account *Account,
	credentialAccount *Account,
	requestedModel string,
	mappedModel string,
	prompt string,
) (*IQDetectionProbeResult, error) {
	if p.claudeTokenProvider == nil {
		return nil, errors.New("claude token provider not configured for Vertex service account")
	}

	var vertexModel string
	if mapped, matched := credentialAccount.ResolveMappedModel(requestedModel); matched {
		vertexModel = mapped
	} else {
		vertexModel = normalizeVertexAnthropicModelID(claude.NormalizeModelID(mappedModel))
	}

	payload, err := buildAnthropicIQProbePayload(vertexModel, prompt, false)
	if err != nil {
		return nil, err
	}
	payloadBytes, err := json.Marshal(payload)
	if err != nil {
		return nil, fmt.Errorf("marshal vertex anthropic payload: %w", err)
	}
	vertexBody, err := buildVertexAnthropicRequestBody(payloadBytes)
	if err != nil {
		return nil, fmt.Errorf("build vertex anthropic request body: %w", err)
	}

	accessToken, err := p.claudeTokenProvider.GetAccessToken(ctx, credentialAccount)
	if err != nil {
		return nil, fmt.Errorf("get vertex service account access token: %w", err)
	}

	fullURL, err := buildVertexAnthropicURL(
		credentialAccount.VertexProjectID(),
		credentialAccount.VertexLocation(vertexModel),
		vertexModel,
		true,
	)
	if err != nil {
		return nil, fmt.Errorf("build vertex anthropic URL: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, fullURL, bytes.NewReader(vertexBody))
	if err != nil {
		return nil, fmt.Errorf("create vertex anthropic request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "text/event-stream")
	req.Header.Set("Authorization", "Bearer "+accessToken)
	credentialAccount.ApplyHeaderOverrides(req.Context(), req.Header)

	resp, err := p.doUpstream(req, resolveAccountProxyURL(account), account, false)
	if err != nil {
		return nil, fmt.Errorf("vertex anthropic upstream failed: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, iqDetectionMaxErrorBodyBytes))
		return nil, formatIQProbeHTTPError("Vertex Anthropic API", resp.StatusCode, body)
	}

	res, err := parseAnthropicIQStream(resp.Body, vertexModel)
	if err != nil {
		return nil, err
	}
	res.Protocol = "anthropic_vertex"
	return res, nil
}

func (p *OpenAIIQDetectionProber) probeAnthropicBedrock(
	ctx context.Context,
	account *Account,
	credentialAccount *Account,
	mappedModel string,
	prompt string,
) (*IQDetectionProbeResult, error) {
	region := bedrockRuntimeRegion(credentialAccount)
	resolvedModelID, ok := ResolveBedrockModelID(credentialAccount, mappedModel)
	if !ok {
		return nil, fmt.Errorf("unsupported Bedrock model %q", mappedModel)
	}

	bedrockPayload := map[string]any{
		"anthropic_version": "bedrock-2023-05-31",
		"messages": []map[string]any{
			{
				"role": "user",
				"content": []map[string]any{
					{
						"type": "text",
						"text": prompt,
					},
				},
			},
		},
		"max_tokens": iqDetectionMaxOutputTokens,
	}
	bedrockBody, err := json.Marshal(bedrockPayload)
	if err != nil {
		return nil, fmt.Errorf("marshal bedrock payload: %w", err)
	}

	apiURL := BuildBedrockURL(region, resolvedModelID, false)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, apiURL, bytes.NewReader(bedrockBody))
	if err != nil {
		return nil, fmt.Errorf("create bedrock request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	if credentialAccount.IsBedrockAPIKey() {
		apiKey := strings.TrimSpace(credentialAccount.GetCredential("api_key"))
		if apiKey == "" {
			return nil, errors.New("no Bedrock API key available")
		}
		req.Header.Set("Authorization", "Bearer "+apiKey)
	} else {
		signer, err := NewBedrockSignerFromAccount(credentialAccount)
		if err != nil {
			return nil, fmt.Errorf("create bedrock signer: %w", err)
		}
		if err := signer.SignRequest(ctx, req, bedrockBody); err != nil {
			return nil, fmt.Errorf("sign bedrock request: %w", err)
		}
	}

	resp, err := p.httpUpstream.DoWithTLS(req, resolveAccountProxyURL(account), account.ID, account.Concurrency, nil)
	if err != nil {
		return nil, fmt.Errorf("bedrock upstream failed: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, iqDetectionMaxErrorBodyBytes))
		return nil, formatIQProbeHTTPError("Bedrock API", resp.StatusCode, body)
	}

	rawBody, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return nil, fmt.Errorf("read bedrock response: %w", err)
	}
	res, err := parseUnaryAnthropicJSON(bytes.TrimSpace(rawBody), resolvedModelID)
	if err != nil {
		return nil, err
	}
	res.Protocol = "anthropic_bedrock"
	return res, nil
}

func (p *OpenAIIQDetectionProber) resolveClaudeOAuthAccessToken(ctx context.Context, credentialAccount *Account) string {
	if p.claudeTokenProvider != nil && strings.TrimSpace(credentialAccount.GetCredential("refresh_token")) != "" {
		if token, err := p.claudeTokenProvider.GetAccessToken(ctx, credentialAccount); err == nil && strings.TrimSpace(token) != "" {
			return strings.TrimSpace(token)
		}
	}
	return strings.TrimSpace(credentialAccount.GetCredential("access_token"))
}

// parseAnthropicIQStream 流式解析 Anthropic Messages SSE（收到 message_stop 立即返回，兼容单包 JSON 回退）。
func parseAnthropicIQStream(body io.Reader, fallbackModel string) (*IQDetectionProbeResult, error) {
	br := bufio.NewReaderSize(body, 64*1024)
	firstByte, err := peekFirstNonSpaceByte(br, "Anthropic Messages API")
	if err != nil {
		if strings.HasPrefix(err.Error(), "empty response") {
			return nil, err
		}
		return nil, fmt.Errorf("read anthropic stream: %w", err)
	}

	if firstByte == '{' {
		rawBytes, readErr := io.ReadAll(br)
		if readErr != nil {
			return nil, fmt.Errorf("read anthropic stream: %w", readErr)
		}
		return parseUnaryAnthropicJSON(bytes.TrimSpace(rawBytes), fallbackModel)
	}

	scanner := bufio.NewScanner(br)
	scanner.Buffer(make([]byte, 0, 64*1024), 8*1024*1024)

	var (
		deltas        []string
		responseModel string
		inputTokens   int
		outputTokens  int
		seenEvent     bool
		seenStop      bool
	)

	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || !sseDataPrefix.MatchString(line) {
			continue
		}
		jsonStr := sseDataPrefix.ReplaceAllString(line, "")
		if jsonStr == "[DONE]" {
			seenStop = true
			break
		}
		if !gjson.Valid(jsonStr) {
			continue
		}
		seenEvent = true

		eventType := gjson.Get(jsonStr, "type").String()
		switch eventType {
		case "message_start":
			if m := strings.TrimSpace(gjson.Get(jsonStr, "message.model").String()); m != "" {
				responseModel = m
			}
			usage := gjson.Get(jsonStr, "message.usage")
			if usage.Exists() {
				inTok := int(usage.Get("input_tokens").Int()) +
					int(usage.Get("cache_creation_input_tokens").Int()) +
					int(usage.Get("cache_read_input_tokens").Int())
				if inTok > 0 {
					inputTokens = inTok
				}
				if outTok := int(usage.Get("output_tokens").Int()); outTok > 0 {
					outputTokens = outTok
				}
			}
		case "content_block_start":
			cb := gjson.Get(jsonStr, "content_block")
			if cb.Get("type").String() == "text" {
				if txt := cb.Get("text").String(); txt != "" {
					deltas = append(deltas, txt)
				}
			}
		case "content_block_delta":
			delta := gjson.Get(jsonStr, "delta")
			deltaType := delta.Get("type").String()
			if deltaType == "text_delta" || (deltaType == "" && delta.Get("text").Exists()) {
				if txt := delta.Get("text").String(); txt != "" {
					deltas = append(deltas, txt)
				}
			}
		case "message_delta":
			usage := gjson.Get(jsonStr, "usage")
			if usage.Exists() {
				if inTok := int(usage.Get("input_tokens").Int()); inTok > 0 {
					inputTokens = inTok
				}
				if outTok := int(usage.Get("output_tokens").Int()); outTok > 0 {
					outputTokens = outTok
				}
			}
		case "message_stop":
			seenStop = true
		case "error":
			errMsg := strings.TrimSpace(gjson.Get(jsonStr, "error.message").String())
			if errMsg == "" {
				errMsg = strings.TrimSpace(gjson.Get(jsonStr, "message").String())
			}
			if errMsg == "" {
				errMsg = "Anthropic Messages stream error"
			}
			return nil, errors.New(errMsg)
		}
		if seenStop {
			break
		}
	}

	if !seenStop {
		if err := scanner.Err(); err != nil {
			return nil, fmt.Errorf("read anthropic stream: %w", err)
		}
	}
	answer := strings.Join(deltas, "")
	if !seenEvent && strings.TrimSpace(answer) == "" {
		return nil, errors.New("invalid Anthropic Messages stream: no events received")
	}
	if responseModel == "" {
		responseModel = fallbackModel
	}
	return &IQDetectionProbeResult{
		InputTokens:   inputTokens,
		OutputTokens:  outputTokens,
		ResponseModel: responseModel,
		AnswerText:    answer,
	}, nil
}

func parseUnaryAnthropicJSON(raw []byte, fallbackModel string) (*IQDetectionProbeResult, error) {
	if errMsg := strings.TrimSpace(gjson.GetBytes(raw, "error.message").String()); errMsg != "" {
		return nil, errors.New(errMsg)
	}
	responseModel := strings.TrimSpace(gjson.GetBytes(raw, "model").String())
	if responseModel == "" {
		responseModel = fallbackModel
	}
	usage := gjson.GetBytes(raw, "usage")
	inputTokens := int(usage.Get("input_tokens").Int()) +
		int(usage.Get("cache_creation_input_tokens").Int()) +
		int(usage.Get("cache_read_input_tokens").Int())
	outputTokens := int(usage.Get("output_tokens").Int())

	var parts []string
	content := gjson.GetBytes(raw, "content")
	if content.IsArray() {
		for _, block := range content.Array() {
			bType := block.Get("type").String()
			if bType == "text" || bType == "" {
				if txt := block.Get("text").String(); txt != "" {
					parts = append(parts, txt)
				}
			}
		}
	}
	return &IQDetectionProbeResult{
		InputTokens:   inputTokens,
		OutputTokens:  outputTokens,
		ResponseModel: responseModel,
		AnswerText:    strings.Join(parts, ""),
	}, nil
}

// ============================================================================
// Gemini (API Key / OAuth AI Studio & Code Assist / Vertex Service Account)
// ============================================================================

func (p *OpenAIIQDetectionProber) probeGeminiAccount(
	ctx context.Context,
	account *Account,
	credentialAccount *Account,
	_ string,
	mappedModel string,
	_ string,
	prompt string,
) (*IQDetectionProbeResult, error) {
	switch credentialAccount.Type {
	case AccountTypeAPIKey:
		return p.probeGeminiAPIKey(ctx, account, credentialAccount, mappedModel, prompt)
	case AccountTypeOAuth:
		return p.probeGeminiOAuth(ctx, account, credentialAccount, mappedModel, prompt)
	case AccountTypeServiceAccount:
		return p.probeGeminiServiceAccount(ctx, account, credentialAccount, mappedModel, prompt)
	default:
		return nil, fmt.Errorf("unsupported gemini account type %q", credentialAccount.Type)
	}
}

func buildGeminiIQProbePayload(prompt string) ([]byte, error) {
	payload := map[string]any{
		"contents": []map[string]any{
			{
				"role": "user",
				"parts": []map[string]any{
					{"text": prompt},
				},
			},
		},
		"systemInstruction": map[string]any{
			"parts": []map[string]any{
				{"text": "You are a helpful AI assistant."},
			},
		},
		"generationConfig": map[string]any{
			"maxOutputTokens": iqDetectionMaxOutputTokens,
		},
	}
	return json.Marshal(payload)
}

func (p *OpenAIIQDetectionProber) probeGeminiAPIKey(
	ctx context.Context,
	account *Account,
	credentialAccount *Account,
	mappedModel string,
	prompt string,
) (*IQDetectionProbeResult, error) {
	apiKey := strings.TrimSpace(credentialAccount.GetCredential("api_key"))
	if apiKey == "" {
		return nil, errors.New("no Gemini API key available")
	}
	baseURL := strings.TrimSpace(credentialAccount.GetCredential("base_url"))
	if baseURL == "" {
		baseURL = geminicli.AIStudioBaseURL
	}
	normalizedBaseURL, err := p.validateUpstreamBaseURL(baseURL)
	if err != nil {
		return nil, fmt.Errorf("invalid Gemini base URL: %w", err)
	}
	fullURL, err := buildGeminiAIStudioModelActionURL(normalizedBaseURL, mappedModel, "streamGenerateContent", true)
	if err != nil {
		return nil, fmt.Errorf("build Gemini URL: %w", err)
	}
	payloadBytes, err := buildGeminiIQProbePayload(prompt)
	if err != nil {
		return nil, fmt.Errorf("marshal gemini payload: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, fullURL, bytes.NewReader(payloadBytes))
	if err != nil {
		return nil, fmt.Errorf("create gemini request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "text/event-stream")
	req.Header.Set("x-goog-api-key", apiKey)
	credentialAccount.ApplyHeaderOverrides(req.Context(), req.Header)

	resp, err := p.doUpstream(req, resolveAccountProxyURL(account), account, false)
	if err != nil {
		return nil, fmt.Errorf("gemini api key upstream failed: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, iqDetectionMaxErrorBodyBytes))
		return nil, formatIQProbeHTTPError("Gemini API", resp.StatusCode, body)
	}
	res, err := parseGeminiIQStream(resp.Body, mappedModel)
	if err != nil {
		return nil, err
	}
	res.Protocol = "gemini_api_key"
	return res, nil
}

func (p *OpenAIIQDetectionProber) probeGeminiOAuth(
	ctx context.Context,
	account *Account,
	credentialAccount *Account,
	mappedModel string,
	prompt string,
) (*IQDetectionProbeResult, error) {
	accessToken := p.resolveGeminiOAuthAccessToken(ctx, credentialAccount)
	if accessToken == "" {
		return nil, errors.New("no Gemini OAuth access token available")
	}

	payloadBytes, err := buildGeminiIQProbePayload(prompt)
	if err != nil {
		return nil, fmt.Errorf("marshal gemini payload: %w", err)
	}

	projectID := strings.TrimSpace(credentialAccount.GetCredential("project_id"))
	var (
		req      *http.Request
		protocol string
	)
	if projectID == "" {
		baseURL := strings.TrimSpace(credentialAccount.GetCredential("base_url"))
		if baseURL == "" {
			baseURL = geminicli.AIStudioBaseURL
		}
		normalizedBaseURL, valErr := p.validateUpstreamBaseURL(baseURL)
		if valErr != nil {
			return nil, fmt.Errorf("invalid Gemini OAuth base URL: %w", valErr)
		}
		fullURL, urlErr := buildGeminiAIStudioModelActionURL(normalizedBaseURL, mappedModel, "streamGenerateContent", true)
		if urlErr != nil {
			return nil, fmt.Errorf("build Gemini OAuth URL: %w", urlErr)
		}
		req, err = http.NewRequestWithContext(ctx, http.MethodPost, fullURL, bytes.NewReader(payloadBytes))
		if err != nil {
			return nil, fmt.Errorf("create gemini oauth request: %w", err)
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "text/event-stream")
		req.Header.Set("Authorization", "Bearer "+accessToken)
		protocol = "gemini_oauth"
	} else {
		var inner map[string]any
		if err := json.Unmarshal(payloadBytes, &inner); err != nil {
			return nil, fmt.Errorf("unmarshal gemini inner payload: %w", err)
		}
		wrappedBytes, err := json.Marshal(map[string]any{
			"model":   mappedModel,
			"project": projectID,
			"request": inner,
		})
		if err != nil {
			return nil, fmt.Errorf("marshal code assist payload: %w", err)
		}
		normalizedBaseURL, valErr := p.validateUpstreamBaseURL(geminicli.GeminiCliBaseURL)
		if valErr != nil {
			return nil, fmt.Errorf("invalid Gemini Code Assist base URL: %w", valErr)
		}
		fullURL := fmt.Sprintf("%s/v1internal:streamGenerateContent?alt=sse", strings.TrimRight(normalizedBaseURL, "/"))
		req, err = http.NewRequestWithContext(ctx, http.MethodPost, fullURL, bytes.NewReader(wrappedBytes))
		if err != nil {
			return nil, fmt.Errorf("create gemini code assist request: %w", err)
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "text/event-stream")
		req.Header.Set("Authorization", "Bearer "+accessToken)
		req.Header.Set("User-Agent", geminicli.GeminiCLIUserAgent)
		protocol = "gemini_code_assist"
	}
	credentialAccount.ApplyHeaderOverrides(req.Context(), req.Header)

	resp, err := p.doUpstream(req, resolveAccountProxyURL(account), account, false)
	if err != nil {
		return nil, fmt.Errorf("gemini oauth upstream failed: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, iqDetectionMaxErrorBodyBytes))
		return nil, formatIQProbeHTTPError("Gemini OAuth", resp.StatusCode, body)
	}
	res, err := parseGeminiIQStream(resp.Body, mappedModel)
	if err != nil {
		return nil, err
	}
	res.Protocol = protocol
	return res, nil
}

func (p *OpenAIIQDetectionProber) probeGeminiServiceAccount(
	ctx context.Context,
	account *Account,
	credentialAccount *Account,
	mappedModel string,
	prompt string,
) (*IQDetectionProbeResult, error) {
	fullURL, err := buildVertexGeminiAccountURL(credentialAccount, mappedModel, "streamGenerateContent", true, "")
	if err != nil {
		return nil, fmt.Errorf("build vertex gemini URL: %w", err)
	}
	payloadBytes, err := buildGeminiIQProbePayload(prompt)
	if err != nil {
		return nil, fmt.Errorf("marshal vertex gemini payload: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, fullURL, bytes.NewReader(payloadBytes))
	if err != nil {
		return nil, fmt.Errorf("create vertex gemini request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "text/event-stream")
	if err := setVertexGeminiAuth(ctx, req, credentialAccount, p.geminiTokenProvider); err != nil {
		return nil, fmt.Errorf("authenticate vertex gemini request: %w", err)
	}
	credentialAccount.ApplyHeaderOverrides(req.Context(), req.Header)

	resp, err := p.doUpstream(req, resolveAccountProxyURL(account), account, false)
	if err != nil {
		return nil, fmt.Errorf("vertex gemini upstream failed: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, iqDetectionMaxErrorBodyBytes))
		return nil, formatIQProbeHTTPError("Vertex Gemini API", resp.StatusCode, body)
	}
	res, err := parseGeminiIQStream(resp.Body, mappedModel)
	if err != nil {
		return nil, err
	}
	res.Protocol = "gemini_vertex"
	return res, nil
}

func (p *OpenAIIQDetectionProber) resolveGeminiOAuthAccessToken(ctx context.Context, credentialAccount *Account) string {
	if p.geminiTokenProvider != nil && strings.TrimSpace(credentialAccount.GetCredential("refresh_token")) != "" {
		if token, err := p.geminiTokenProvider.GetAccessToken(ctx, credentialAccount); err == nil && strings.TrimSpace(token) != "" {
			return strings.TrimSpace(token)
		}
	}
	return strings.TrimSpace(credentialAccount.GetCredential("access_token"))
}

// parseGeminiIQStream 解析 Gemini / Code Assist / Antigravity CRS SSE 流（兼容单包 JSON 回退）。
// 显式跳过 thought=true 的思考文本块，仅拼接最终正文到 AnswerText，并提取 thoughtsTokenCount。
func parseGeminiIQStream(body io.Reader, fallbackModel string) (*IQDetectionProbeResult, error) {
	br := bufio.NewReaderSize(body, 64*1024)
	firstByte, err := peekFirstNonSpaceByte(br, "Gemini API")
	if err != nil {
		if strings.HasPrefix(err.Error(), "empty response") {
			return nil, err
		}
		return nil, fmt.Errorf("read gemini stream: %w", err)
	}

	if firstByte == '{' || firstByte == '[' {
		rawBytes, readErr := io.ReadAll(br)
		if readErr != nil {
			return nil, fmt.Errorf("read gemini stream: %w", readErr)
		}
		return parseUnaryGeminiJSON(bytes.TrimSpace(rawBytes), fallbackModel)
	}

	scanner := bufio.NewScanner(br)
	scanner.Buffer(make([]byte, 0, 64*1024), 8*1024*1024)

	var (
		parts           []string
		responseModel   string
		inputTokens     int
		outputTokens    int
		reasoningTokens int
		seenChunk       bool
	)

	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || !sseDataPrefix.MatchString(line) {
			continue
		}
		jsonStr := sseDataPrefix.ReplaceAllString(line, "")
		if jsonStr == "[DONE]" {
			break
		}
		if !gjson.Valid(jsonStr) {
			continue
		}
		seenChunk = true

		root := gjson.Parse(jsonStr)
		if errMsg := strings.TrimSpace(root.Get("error.message").String()); errMsg != "" {
			return nil, errors.New(errMsg)
		}
		if wrapped := root.Get("response"); wrapped.Exists() && wrapped.IsObject() {
			root = wrapped
			if errMsg := strings.TrimSpace(root.Get("error.message").String()); errMsg != "" {
				return nil, errors.New(errMsg)
			}
		}

		extractGeminiChunk(root, &parts, &responseModel, &inputTokens, &outputTokens, &reasoningTokens)
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("read gemini stream: %w", err)
	}
	if !seenChunk {
		return nil, errors.New("invalid Gemini stream: no JSON chunks received")
	}
	if responseModel == "" {
		responseModel = fallbackModel
	}
	return &IQDetectionProbeResult{
		InputTokens:     inputTokens,
		OutputTokens:    outputTokens,
		ReasoningTokens: reasoningTokens,
		ResponseModel:   responseModel,
		AnswerText:      strings.Join(parts, ""),
	}, nil
}

func parseUnaryGeminiJSON(raw []byte, fallbackModel string) (*IQDetectionProbeResult, error) {
	root := gjson.ParseBytes(raw)
	if errMsg := strings.TrimSpace(root.Get("error.message").String()); errMsg != "" {
		return nil, errors.New(errMsg)
	}
	var (
		parts           []string
		responseModel   string
		inputTokens     int
		outputTokens    int
		reasoningTokens int
	)
	if root.IsArray() {
		for _, elem := range root.Array() {
			target := elem
			if wrapped := elem.Get("response"); wrapped.Exists() && wrapped.IsObject() {
				target = wrapped
			}
			if errMsg := strings.TrimSpace(target.Get("error.message").String()); errMsg != "" {
				return nil, errors.New(errMsg)
			}
			extractGeminiChunk(target, &parts, &responseModel, &inputTokens, &outputTokens, &reasoningTokens)
		}
	} else {
		target := root
		if wrapped := root.Get("response"); wrapped.Exists() && wrapped.IsObject() {
			target = wrapped
		}
		if errMsg := strings.TrimSpace(target.Get("error.message").String()); errMsg != "" {
			return nil, errors.New(errMsg)
		}
		extractGeminiChunk(target, &parts, &responseModel, &inputTokens, &outputTokens, &reasoningTokens)
	}
	if responseModel == "" {
		responseModel = fallbackModel
	}
	return &IQDetectionProbeResult{
		InputTokens:     inputTokens,
		OutputTokens:    outputTokens,
		ReasoningTokens: reasoningTokens,
		ResponseModel:   responseModel,
		AnswerText:      strings.Join(parts, ""),
	}, nil
}

func extractGeminiChunk(
	root gjson.Result,
	parts *[]string,
	responseModel *string,
	inputTokens *int,
	outputTokens *int,
	reasoningTokens *int,
) {
	if m := strings.TrimSpace(root.Get("modelVersion").String()); m != "" {
		*responseModel = m
	}
	if usage := root.Get("usageMetadata"); usage.Exists() && usage.IsObject() {
		if inTok := int(usage.Get("promptTokenCount").Int()); inTok > 0 {
			*inputTokens = inTok
		}
		if outTok := int(usage.Get("candidatesTokenCount").Int()); outTok > 0 {
			*outputTokens = outTok
		}
		if reasonTok := int(usage.Get("thoughtsTokenCount").Int()); reasonTok > 0 {
			*reasoningTokens = reasonTok
		}
	}
	candidates := root.Get("candidates")
	if !candidates.IsArray() {
		return
	}
	for _, cand := range candidates.Array() {
		partList := cand.Get("content.parts")
		if !partList.IsArray() {
			continue
		}
		for _, part := range partList.Array() {
			if part.Get("thought").Bool() {
				continue
			}
			if txt := part.Get("text").String(); txt != "" {
				*parts = append(*parts, txt)
			}
		}
		break
	}
}

// ============================================================================
// Antigravity (API Key / Upstream / OAuth CRS v1internal)
// ============================================================================

func (p *OpenAIIQDetectionProber) probeAntigravityAccount(
	ctx context.Context,
	account *Account,
	credentialAccount *Account,
	requestedModel string,
	mappedModel string,
	effort string,
	prompt string,
) (*IQDetectionProbeResult, error) {
	switch credentialAccount.Type {
	case AccountTypeAPIKey:
		if strings.HasPrefix(strings.ToLower(strings.TrimSpace(mappedModel)), "gemini-") {
			return p.probeGeminiAPIKey(ctx, account, credentialAccount, mappedModel, prompt)
		}
		return p.probeAnthropicAPIKey(ctx, account, credentialAccount, mappedModel, prompt)
	case AccountTypeUpstream:
		return p.probeAntigravityUpstream(ctx, account, credentialAccount, mappedModel, prompt)
	case AccountTypeOAuth:
		return p.probeAntigravityCRS(ctx, account, credentialAccount, requestedModel, effort, prompt)
	default:
		return nil, fmt.Errorf("unsupported antigravity account type %q", credentialAccount.Type)
	}
}

func (p *OpenAIIQDetectionProber) probeAntigravityUpstream(
	ctx context.Context,
	account *Account,
	credentialAccount *Account,
	mappedModel string,
	prompt string,
) (*IQDetectionProbeResult, error) {
	baseURL := strings.TrimSpace(credentialAccount.GetCredential("base_url"))
	apiKey := strings.TrimSpace(credentialAccount.GetCredential("api_key"))
	if baseURL == "" || apiKey == "" {
		return nil, errors.New("antigravity upstream account missing base_url or api_key")
	}
	normalizedBaseURL, err := p.validateUpstreamBaseURL(baseURL)
	if err != nil {
		return nil, fmt.Errorf("invalid antigravity upstream base URL: %w", err)
	}
	upstreamURL := strings.TrimRight(normalizedBaseURL, "/") + "/v1/messages"

	payload, err := buildAnthropicIQProbePayload(mappedModel, prompt, false)
	if err != nil {
		return nil, err
	}
	payloadBytes, err := json.Marshal(payload)
	if err != nil {
		return nil, fmt.Errorf("marshal antigravity upstream payload: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, upstreamURL, bytes.NewReader(payloadBytes))
	if err != nil {
		return nil, fmt.Errorf("create antigravity upstream request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "text/event-stream")
	req.Header.Set("anthropic-version", "2023-06-01")
	req.Header.Set("Authorization", "Bearer "+apiKey)
	req.Header.Set("x-api-key", apiKey)
	credentialAccount.ApplyHeaderOverrides(req.Context(), req.Header)

	resp, err := p.doUpstream(req, resolveAccountProxyURL(account), account, false)
	if err != nil {
		return nil, fmt.Errorf("antigravity upstream failed: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, iqDetectionMaxErrorBodyBytes))
		return nil, formatIQProbeHTTPError("Antigravity Upstream", resp.StatusCode, body)
	}
	res, err := parseAnthropicIQStream(resp.Body, mappedModel)
	if err != nil {
		return nil, err
	}
	res.Protocol = "antigravity_upstream"
	return res, nil
}

func (p *OpenAIIQDetectionProber) probeAntigravityCRS(
	ctx context.Context,
	account *Account,
	credentialAccount *Account,
	requestedModel string,
	effort string,
	prompt string,
) (*IQDetectionProbeResult, error) {
	accessToken := p.resolveAntigravityOAuthAccessToken(ctx, credentialAccount)
	if accessToken == "" {
		return nil, errors.New("no Antigravity OAuth access token available")
	}

	projectID, err := resolveAntigravityProjectID(credentialAccount)
	if err != nil {
		return nil, fmt.Errorf("resolve antigravity project_id: %w", err)
	}
	baseURL := resolveAntigravityForwardBaseURL(credentialAccount)
	if baseURL == "" {
		return nil, errors.New("no antigravity forward base url configured")
	}

	var upstreamModel string
	if resolved, ok := resolveGeminiThinkingVariantForLevel(credentialAccount, requestedModel, effort); ok {
		upstreamModel = resolved
	} else {
		upstreamModel = mapAntigravityModel(credentialAccount, requestedModel)
	}
	if upstreamModel == "" {
		return nil, fmt.Errorf("model %q is not supported by antigravity account", requestedModel)
	}

	var requestBody []byte
	if shouldUseAntigravityGeminiTestRequest(requestedModel, upstreamModel) {
		inner := map[string]any{
			"contents": []map[string]any{
				{
					"role": "user",
					"parts": []map[string]any{
						{"text": prompt},
					},
				},
			},
			"systemInstruction": map[string]any{
				"parts": []map[string]any{
					{"text": antigravity.GetDefaultIdentityPatch()},
				},
			},
			"generationConfig": map[string]any{
				"maxOutputTokens": iqDetectionMaxOutputTokens,
			},
			"toolConfig": map[string]any{
				"functionCallingConfig": map[string]any{
					"mode": "VALIDATED",
				},
			},
		}
		requestBody, err = json.Marshal(map[string]any{
			"project":     projectID,
			"requestId":   "agent-" + uuid.New().String(),
			"userAgent":   "antigravity",
			"requestType": "agent",
			"model":       upstreamModel,
			"request":     inner,
		})
	} else {
		contentBytes, marshalErr := json.Marshal(prompt)
		if marshalErr != nil {
			return nil, fmt.Errorf("marshal antigravity prompt: %w", marshalErr)
		}
		claudeReq := &antigravity.ClaudeRequest{
			Model: upstreamModel,
			Messages: []antigravity.ClaudeMessage{
				{
					Role:    "user",
					Content: json.RawMessage(contentBytes),
				},
			},
			MaxTokens: iqDetectionMaxOutputTokens,
			Stream:    true,
		}
		requestBody, err = antigravity.TransformClaudeToGemini(claudeReq, projectID, upstreamModel)
	}
	if err != nil {
		return nil, fmt.Errorf("build antigravity CRS payload: %w", err)
	}

	req, err := antigravity.NewAPIRequestWithURL(ctx, baseURL, "streamGenerateContent", accessToken, requestBody)
	if err != nil {
		return nil, fmt.Errorf("create antigravity CRS request: %w", err)
	}
	credentialAccount.ApplyHeaderOverrides(req.Context(), req.Header)

	resp, err := p.doUpstream(req, resolveAccountProxyURL(account), account, false)
	if err != nil {
		return nil, fmt.Errorf("antigravity CRS upstream failed: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, iqDetectionMaxErrorBodyBytes))
		return nil, formatIQProbeHTTPError("Antigravity CRS", resp.StatusCode, body)
	}

	res, err := parseGeminiIQStream(resp.Body, upstreamModel)
	if err != nil {
		return nil, err
	}
	res.Protocol = "antigravity_crs"
	return res, nil
}

func (p *OpenAIIQDetectionProber) resolveAntigravityOAuthAccessToken(ctx context.Context, credentialAccount *Account) string {
	// 优先直接复用尚未临期（>2m）的存储 access_token，避免健康账号在诊断探针路径触发 token 刷新及副作用。
	stored := strings.TrimSpace(credentialAccount.GetCredential("access_token"))
	expiresAt := credentialAccount.GetCredentialAsTime("expires_at")
	if stored != "" && expiresAt != nil && time.Until(*expiresAt) > 2*time.Minute {
		return stored
	}
	if p.antigravityTokenProvider != nil && strings.TrimSpace(credentialAccount.GetCredential("refresh_token")) != "" {
		if token, err := p.antigravityTokenProvider.GetAccessToken(ctx, credentialAccount); err == nil && strings.TrimSpace(token) != "" {
			return strings.TrimSpace(token)
		}
	}
	return stored
}

// ============================================================================
// Grok (OAuth / API Key via Responses API)
// ============================================================================

func (p *OpenAIIQDetectionProber) probeGrokAccount(
	ctx context.Context,
	account *Account,
	credentialAccount *Account,
	mappedModel string,
	effort string,
	prompt string,
) (*IQDetectionProbeResult, error) {
	var authToken string
	switch credentialAccount.Type {
	case AccountTypeOAuth:
		if p.grokTokenProvider != nil && strings.TrimSpace(credentialAccount.GetCredential("refresh_token")) != "" {
			if token, err := p.grokTokenProvider.GetAccessTokenForManualTest(ctx, credentialAccount); err == nil && strings.TrimSpace(token) != "" {
				authToken = strings.TrimSpace(token)
			}
		}
		if authToken == "" {
			authToken = strings.TrimSpace(credentialAccount.GetCredential("access_token"))
		}
		if authToken == "" {
			return nil, errors.New("no Grok OAuth access token available")
		}
	case AccountTypeAPIKey:
		authToken = strings.TrimSpace(credentialAccount.GetCredential("api_key"))
		if authToken == "" {
			return nil, errors.New("no Grok API key available")
		}
	default:
		return nil, fmt.Errorf("unsupported grok account type %q", credentialAccount.Type)
	}

	apiURL, err := buildGrokResponsesURL(credentialAccount, p.cfg, p.settingService)
	if err != nil {
		return nil, fmt.Errorf("invalid Grok base URL: %w", err)
	}

	upstreamModel := xai.ResolveGrokTextResponsesModelID(mappedModel, grokDefaultResponsesModel)
	payload := map[string]any{
		"model": upstreamModel,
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
	payloadBytes, err := json.Marshal(payload)
	if err != nil {
		return nil, fmt.Errorf("marshal grok payload: %w", err)
	}
	payloadBytes, err = sanitizeGrokResponsesModelCapabilities(payloadBytes, upstreamModel)
	if err != nil {
		return nil, fmt.Errorf("sanitize grok payload: %w", err)
	}
	payloadBytes, err = normalizeGrokResponsesReasoningEffort(payloadBytes, upstreamModel)
	if err != nil {
		return nil, fmt.Errorf("normalize grok reasoning effort: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, apiURL, bytes.NewReader(payloadBytes))
	if err != nil {
		return nil, fmt.Errorf("create grok request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	req.Header.Set("Authorization", "Bearer "+authToken)
	if credentialAccount.IsGrokOAuth() && isGrokCLIProxyTarget(apiURL) {
		applyGrokCLIHeaders(req.Header)
	}
	credentialAccount.ApplyHeaderOverrides(req.Context(), req.Header)

	resp, err := p.doUpstream(req, resolveAccountProxyURL(account), account, false)
	if err != nil {
		return nil, fmt.Errorf("grok responses upstream failed: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, iqDetectionMaxErrorBodyBytes))
		return nil, formatIQProbeHTTPError("Grok Responses API", resp.StatusCode, body)
	}

	res, err := parseResponsesIQStream(resp.Body, upstreamModel)
	if err != nil {
		return nil, err
	}
	res.Protocol = "grok_responses"
	return res, nil
}

// ============================================================================
// Multi-Protocol API Key Providers:
// Kimi, Zhipu GLM, DeepSeek, MiniMax, OpenCode, Command Code, Cline
// ============================================================================

func (p *OpenAIIQDetectionProber) probeMultiProtocolAPIKeyAccount(
	ctx context.Context,
	account *Account,
	credentialAccount *Account,
	mappedModel string,
	effort string,
	prompt string,
) (*IQDetectionProbeResult, error) {
	if credentialAccount.IsOpenCodeGo() && IsOpenCodeUnsupportedModel(mappedModel) {
		return nil, fmt.Errorf("model %q is not supported on OpenCode standard gateway", mappedModel)
	}

	authToken := strings.TrimSpace(credentialAccount.GetOpenAIProtocolAPIKey())
	if authToken == "" {
		return nil, fmt.Errorf("no %s API key available", credentialAccount.Platform)
	}

	protocol := p.resolveMultiProtocolIQTarget(ctx, credentialAccount, mappedModel)
	switch protocol {
	case APIProtocolAnthropic:
		return p.probeMultiProtocolAnthropic(ctx, account, credentialAccount, authToken, mappedModel, prompt)
	case APIProtocolResponses:
		return p.probeMultiProtocolResponses(ctx, account, credentialAccount, authToken, mappedModel, effort, prompt)
	default:
		return p.probeMultiProtocolChatCompletions(ctx, account, credentialAccount, authToken, mappedModel, prompt)
	}
}

func (p *OpenAIIQDetectionProber) resolveMultiProtocolIQTarget(
	ctx context.Context,
	credentialAccount *Account,
	mappedModel string,
) string {
	if credentialAccount.routesByModel() {
		if p.openaiGatewayService != nil {
			return p.openaiGatewayService.resolveUpstreamProtocolFor(ctx, credentialAccount, "", mappedModel)
		}
		return credentialAccount.resolveModelRoutedProtocol(mappedModel)
	}
	proto := credentialAccount.GetAPIProtocol()
	switch proto {
	case APIProtocolAnthropic, APIProtocolResponses, APIProtocolChatCompletions:
		return proto
	default:
		// adaptive 单一厂商（Kimi/Zhipu/DeepSeek/MiniMax/Cline）统一优先走原生 Chat Completions。
		return APIProtocolChatCompletions
	}
}

func (p *OpenAIIQDetectionProber) probeMultiProtocolChatCompletions(
	ctx context.Context,
	account *Account,
	credentialAccount *Account,
	authToken string,
	mappedModel string,
	prompt string,
) (*IQDetectionProbeResult, error) {
	baseURL := strings.TrimSpace(credentialAccount.GetOpenAIBaseURL())
	if baseURL == "" {
		return nil, fmt.Errorf("no %s base URL configured", credentialAccount.Platform)
	}
	normalizedBaseURL, err := p.validateUpstreamBaseURL(baseURL)
	if err != nil {
		return nil, fmt.Errorf("invalid base URL: %w", err)
	}
	apiURL := buildOpenAIChatCompletionsURL(normalizedBaseURL)

	// 国产及多模型聚合供应商在 Chat Completions 上部分拒绝未知的 reasoning_effort 参数，
	// 探测时省略该字段以避免 400 误报，让目标推理模型按自身默认思考能力完整作答。
	payload := map[string]any{
		"model": mappedModel,
		"messages": []map[string]any{
			{
				"role":    "user",
				"content": prompt,
			},
		},
		"stream": true,
		"stream_options": map[string]any{
			"include_usage": true,
		},
	}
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
	applyOpenCodeUpstreamUserAgent(credentialAccount, apiURL, req.Header)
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

func (p *OpenAIIQDetectionProber) probeMultiProtocolResponses(
	ctx context.Context,
	account *Account,
	credentialAccount *Account,
	authToken string,
	mappedModel string,
	effort string,
	prompt string,
) (*IQDetectionProbeResult, error) {
	baseURL := strings.TrimSpace(credentialAccount.GetCNProtocolBaseURL(APIProtocolResponses))
	if baseURL == "" {
		baseURL = strings.TrimSpace(credentialAccount.GetOpenAIBaseURL())
	}
	if baseURL == "" {
		return nil, fmt.Errorf("no %s responses base URL configured", credentialAccount.Platform)
	}
	normalizedBaseURL, err := p.validateUpstreamBaseURL(baseURL)
	if err != nil {
		return nil, fmt.Errorf("invalid responses base URL: %w", err)
	}
	apiURL := buildOpenAIResponsesURLForPlatform(credentialAccount.Platform, normalizedBaseURL)

	payload := map[string]any{
		"model": mappedModel,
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
		"stream": true,
	}
	if effort != "" && !IsCNProvider(credentialAccount.Platform) && !IsOllamaCloud(credentialAccount.Platform) {
		payload["reasoning"] = map[string]any{"effort": effort}
	}
	payloadBytes, err := json.Marshal(payload)
	if err != nil {
		return nil, fmt.Errorf("marshal responses payload: %w", err)
	}
	payloadBytes, err = normalizeDeepSeekResponsesRequestBody(credentialAccount, payloadBytes)
	if err != nil {
		return nil, fmt.Errorf("normalize responses payload: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, apiURL, bytes.NewReader(payloadBytes))
	if err != nil {
		return nil, fmt.Errorf("create responses request: %w", err)
	}
	req = req.WithContext(WithHTTPUpstreamProfile(req.Context(), HTTPUpstreamProfileOpenAI))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "text/event-stream")
	req.Header.Set("Authorization", "Bearer "+authToken)
	applyOpenAICodexProbeHeaders(req.Header)
	applyOpenCodeUpstreamUserAgent(credentialAccount, apiURL, req.Header)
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

func (p *OpenAIIQDetectionProber) probeMultiProtocolAnthropic(
	ctx context.Context,
	account *Account,
	credentialAccount *Account,
	authToken string,
	mappedModel string,
	prompt string,
) (*IQDetectionProbeResult, error) {
	rawBaseURL := strings.TrimSpace(credentialAccount.GetAnthropicProtocolBaseURL())
	if rawBaseURL == "" {
		return nil, fmt.Errorf("no %s Anthropic base URL configured", credentialAccount.Platform)
	}
	normalizedBaseURL, err := p.validateUpstreamBaseURL(rawBaseURL)
	if err != nil {
		return nil, fmt.Errorf("invalid Anthropic base URL: %w", err)
	}
	if hint := cnAnthropicBaseURLMisconfigHint(normalizedBaseURL, credentialAccount.routesByModel()); hint != "" {
		return nil, errors.New(hint)
	}
	apiURL := nativeAnthropicMessagesURL(credentialAccount, normalizedBaseURL)

	payload, err := buildAnthropicIQProbePayload(mappedModel, prompt, false)
	if err != nil {
		return nil, err
	}
	payloadBytes, err := json.Marshal(payload)
	if err != nil {
		return nil, fmt.Errorf("marshal provider anthropic payload: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, apiURL, bytes.NewReader(payloadBytes))
	if err != nil {
		return nil, fmt.Errorf("create provider anthropic request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "text/event-stream")
	req.Header.Set("anthropic-version", "2023-06-01")
	for k, v := range claude.DefaultHeaders() {
		req.Header.Set(k, v)
	}
	setAnthropicAPIKeyAuthHeader(req.Header, credentialAccount, authToken, rawBaseURL)
	applyOpenCodeUpstreamUserAgent(credentialAccount, apiURL, req.Header)
	credentialAccount.ApplyHeaderOverrides(req.Context(), req.Header)

	resp, err := p.doUpstream(req, resolveAccountProxyURL(account), account, false)
	if err != nil {
		return nil, fmt.Errorf("provider anthropic upstream failed: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, iqDetectionMaxErrorBodyBytes))
		return nil, formatIQProbeHTTPError("Anthropic Messages API", resp.StatusCode, body)
	}

	res, err := parseAnthropicIQStream(resp.Body, mappedModel)
	if err != nil {
		return nil, err
	}
	res.Protocol = "anthropic_messages"
	return res, nil
}
