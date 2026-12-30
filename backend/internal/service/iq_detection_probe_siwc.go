package service

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
)

func (p *OpenAIIQDetectionProber) probeOpenAISIWC(
	ctx context.Context,
	account *Account,
	credentialAccount *Account,
	mappedModel string,
	effort string,
	prompt string,
) (*IQDetectionProbeResult, error) {
	authToken := p.resolveOAuthAccessToken(ctx, credentialAccount)
	if authToken == "" {
		return nil, fmt.Errorf("no OpenAI SIWC access token available")
	}
	baseURL := credentialAccount.GetOpenAISIWCBaseURL()
	apiURL := "https://api.openai.com/v1/responses"
	if baseURL != "" {
		normalizedBaseURL, err := p.validateUpstreamBaseURL(baseURL)
		if err != nil {
			return nil, fmt.Errorf("invalid base URL: %w", err)
		}
		apiURL = buildOpenAIResponsesURLForPlatform(credentialAccount.Platform, normalizedBaseURL)
	}
	upstreamModel := normalizeOpenAIModelForUpstream(credentialAccount, mappedModel)
	payload := buildAPIKeyResponsesIQProbePayload(upstreamModel, effort, prompt)
	payloadBytes, err := json.Marshal(payload)
	if err != nil {
		return nil, fmt.Errorf("marshal SIWC responses payload: %w", err)
	}
	payloadBytes, err = normalizeOpenAISIWCBody(payloadBytes, false, false)
	if err != nil {
		return nil, fmt.Errorf("normalize SIWC responses payload: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, apiURL, bytes.NewReader(payloadBytes))
	if err != nil {
		return nil, fmt.Errorf("create SIWC responses request: %w", err)
	}
	req = req.WithContext(WithHTTPUpstreamProfile(req.Context(), HTTPUpstreamProfileOpenAI))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "text/event-stream")
	req.Header.Set("Authorization", "Bearer "+authToken)
	ApplyOpenAISIWCHeaders(req.Header)
	credentialAccount.ApplyHeaderOverrides(req.Context(), req.Header)
	resp, err := p.doUpstream(req, resolveAccountProxyURL(account), account, false)
	if err != nil {
		return nil, fmt.Errorf("SIWC responses upstream failed: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, iqDetectionMaxErrorBodyBytes))
		return nil, formatIQProbeHTTPError("OpenAI SIWC", resp.StatusCode, body)
	}
	result, err := parseResponsesIQStream(resp.Body, upstreamModel)
	if err != nil {
		return nil, err
	}
	result.Protocol = "openai_siwc"
	return result, nil
}
