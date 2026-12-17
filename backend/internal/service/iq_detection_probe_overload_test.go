package service

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestIQDetection_ProbeOverloadHTTP(t *testing.T) {
	tests := []struct {
		name     string
		platform string
		status   int
		body     string
		want     string
		overload bool
	}{
		{"empty 503", PlatformOpenAI, 503, "", "Responses API HTTP 503", true},
		{"plain 529", PlatformAnthropic, 529, "retry later", "Anthropic Messages API HTTP 529: retry later", true},
		{"error code", PlatformGemini, 400, `{"error":{"code":"server_is_overloaded","message":"busy"}}`, "Gemini API HTTP 400: busy", true},
		{"explicit 429", PlatformOpenAI, 429, `{"error":{"code":"slow_down"}}`, "Responses API HTTP 429: slow_down", true},
		{"plain capacity", PlatformOpenAI, 400, "Selected model is at capacity.", "Responses API HTTP 400: Selected model is at capacity.", true},
		{"nested error", PlatformOpenAI, 400, `{"error":{"message":"{\"error\":{\"code\":\"slow_down\",\"message\":\"retry\"}}"}}`, "Responses API HTTP 400: retry", true},
		{"SSE error body", PlatformOpenAI, 502, `data: {"type":"error","code":"slow_down","message":"retry"}`, "Responses API HTTP 502: retry", true},
		{"ordinary 429", PlatformOpenAI, 429, `{"error":{"code":"rate_limit_exceeded","message":"Slow down, retry in 503 seconds"},"echo":"overloaded"}`, "Responses API HTTP 429: Slow down, retry in 503 seconds", false},
		{"nested echo", PlatformOpenAI, 429, `{"error":{"message":"{\"error\":{\"message\":\"quota exceeded\"},\"input\":\"overloaded\"}"}}`, "Responses API HTTP 429: quota exceeded", false},
		{"non-error event", PlatformOpenAI, 429, `data: {"type":"response.created","error":{"code":"slow_down"},"message":"overloaded"}`, "Responses API HTTP 429", false},
		{"echo only", PlatformOpenAI, 502, `{"output_text":"overloaded","metadata":{"code":"slow_down"}}`, "Responses API HTTP 502", false},
		{"truncated echo", PlatformGemini, 502, `{"prompt":"selected model is at capacity"`, "Gemini API HTTP 502", false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			upstream := &iqMockHTTPUpstream{
				handler: func(*http.Request) (*http.Response, error) {
					return iqFakeHTTPResponse(tc.status, "application/json", tc.body), nil
				},
			}
			prober := NewMultiPlatformIQDetectionProber(nil, nil, nil, nil, nil, nil, upstream, nil, nil, nil, nil, nil)
			account := &Account{
				ID:          1,
				Platform:    tc.platform,
				Type:        AccountTypeAPIKey,
				Credentials: map[string]any{"api_key": "test-key"},
				Status:      StatusActive,
				Schedulable: true,
			}
			result, err := prober.ProbeAccount(context.Background(), account, "", "medium", IQDetectionCandyPrompt)
			require.Nil(t, result)
			require.EqualError(t, err, tc.want)
			require.Equal(t, tc.overload, isIQProbeOverload(fmt.Errorf("sample: %w", err)))
			require.Equal(t, StatusActive, account.Status)
			require.True(t, account.Schedulable)
		})
	}
}

func TestIQDetection_ProbeOverloadPayloads(t *testing.T) {
	tests := []struct {
		name     string
		parse    func(io.Reader, string) (*IQDetectionProbeResult, error)
		body     string
		want     string
		overload bool
	}{
		{"failed after text", parseResponsesIQStream, `data: {"type":"response.output_text.delta","delta":"21"}
data: {"type":"response.failed","response":{"error":{"code":"server_is_overloaded","message":"retry later"}}}`, "retry later", true},
		{"failed event name", parseResponsesIQStream, `event: response.failed
data: {"error":{"code":"slow_down"}}`, "slow_down", true},
		{"bare error", parseResponsesIQStream, `data: {"type":"error","code":"SERVER_IS_OVERLOADED","message":"busy"}`, "busy", true},
		{"error event name", parseResponsesIQStream, `event: error
data: {"message":"Selected model is at capacity. Please retry."}`, "Selected model is at capacity. Please retry.", true},
		{"wrapped failure", parseResponsesIQStream, `{"response":{"status":"failed","error":{"code":"server_is_overloaded"}}}`, "server_is_overloaded", true},
		{"status alias", parseResponsesIQStream, `{"error":{"status":"503","message":"unavailable"}}`, "unavailable", true},
		{"rate limited", parseResponsesIQStream, `data: {"type":"response.failed","response":{"output":[{"text":"overloaded"}],"error":{"code":"rate_limit_exceeded","message":"slow down"}}}`, "slow down", false},
		{"fallback", parseResponsesIQStream, `data: {"type":"response.failed","response":{"metadata":{"code":"slow_down"}}}`, "OpenAI Responses failed", false},
		{"chat code only", parseChatCompletionsIQStream, `data: {"error":{"code":"slow_down"}}`, "slow_down", true},
		{"overload after length", parseChatCompletionsIQStream, `data: {"choices":[{"delta":{"content":"partial"},"finish_reason":"length"}]}
data: {"error":{"code":"slow_down"}}`, "slow_down", true},
		{"chat status", parseChatCompletionsIQStream, `{"error":{"status_code":529,"message":"unavailable"}}`, "unavailable", true},
		{"chat timeout", parseChatCompletionsIQStream, `{"error":{"code":"request_timeout","message":"timeout after 529 ms"}}`, "timeout after 529 ms", false},
		{"anthropic type", parseAnthropicIQStream, `data: {"type":"error","error":{"type":"overloaded_error","message":"try again"}}`, "try again", true},
		{"anthropic message", parseAnthropicIQStream, `{"type":"error","error":{"message":"Server OVERLOADED."}}`, "Server OVERLOADED.", true},
		{"gemini wrapped", parseGeminiIQStream, `data: {"response":{"error":{"code":503,"message":"unavailable"}}}`, "unavailable", true},
		{"gemini array", parseGeminiIQStream, `[{"candidates":[]},{"response":{"error":{"code":429,"message":"quota exceeded"}}}]`, "quota exceeded", false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			result, err := tc.parse(strings.NewReader(tc.body), "test-model")
			require.Nil(t, result)
			require.EqualError(t, err, tc.want)
			require.Equal(t, tc.overload, isIQProbeOverload(err))
		})
	}
}

func TestIQDetection_ProbeOverloadIgnoresNonErrors(t *testing.T) {
	require.False(t, isIQProbeOverload(nil))
	require.False(t, isIQProbeOverload(context.DeadlineExceeded))
	require.False(t, isIQProbeOverload(errors.New("HTTP 503: server_is_overloaded")))
	require.False(t, isIQProbeOverload(fmt.Errorf("overloaded: %w", formatIQProbeHTTPError("api", 429, nil))))

	tests := []struct {
		name  string
		parse func(io.Reader, string) (*IQDetectionProbeResult, error)
		body  string
	}{
		{"responses events", parseResponsesIQStream, `event: response.in_progress
data: {"error":{"code":"server_is_overloaded"}}

data: {"type":"response.output_text.delta","delta":"overloaded","message":"overloaded","code":"slow_down"}
data: {"type":"response.completed","response":{"error":{"status":503}}}`},
		{"responses JSON", parseResponsesIQStream, `{"status":"completed","error":null,"output_text":"overloaded"}`},
		{"chat", parseChatCompletionsIQStream, `{"choices":[{"message":{"content":"overloaded"}}]}`},
		{"anthropic", parseAnthropicIQStream, `data: {"type":"content_block_delta","delta":{"type":"text_delta","text":"overloaded"},"error":{"code":"slow_down"}}
data: {"type":"message_stop"}`},
		{"gemini", parseGeminiIQStream, `{"response":{"candidates":[{"content":{"parts":[{"text":"overloaded"}]}}]}}`},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			result, err := tc.parse(strings.NewReader(tc.body), "test-model")
			require.NoError(t, err)
			require.Equal(t, "overloaded", result.AnswerText)
		})
	}
}

func TestIQDetection_ProbeOverloadRedaction(t *testing.T) {
	const body = `{"type":"error","error":{"code":"slow_down","message":"retry https://example.test/?key=private-key","details":"private-note"},"metadata":{"input":"private-prompt"}}`
	_, streamErr := parseResponsesIQStream(strings.NewReader("data: "+body), "test-model")
	for _, err := range []error{streamErr, formatIQProbeHTTPError("API", 400, []byte(body))} {
		require.Error(t, err)
		require.True(t, isIQProbeOverload(err))
		require.Contains(t, err.Error(), "retry https://example.test/")
		require.NotContains(t, err.Error(), "private-")
	}
}

func TestIQDetection_ProbeResponsesUnfinished(t *testing.T) {
	const partial = `data: {"type":"response.output_text.delta","delta":"partial answer"}` + "\n"
	for name, body := range map[string]string{
		"partial EOF":       partial,
		"text done only":    `data: {"type":"response.output_text.done","text":"partial answer"}`,
		"incomplete":        partial + `data: {"type":"response.incomplete","response":{"incomplete_details":{"reason":"max_output_tokens"}}}` + "\ndata: [DONE]\n",
		"cancelled":         partial + "event: response.cancelled\ndata: {}\ndata: [DONE]\n",
		"canceled":          partial + `data: {"type":"response.canceled","message":"overloaded"}` + "\ndata: [DONE]\n",
		"done incomplete":   partial + `data: {"type":"response.done","response":{"status":"incomplete"}}`,
		"unary incomplete":  `{"status":"incomplete","output_text":"partial answer"}`,
		"wrapped cancelled": `{"response":{"status":"cancelled","output_text":"partial answer"}}`,
		"truncated JSON":    `{"output_text":"partial answer"`,
		"oversized frame":   partial + "data: {\ndata: " + strings.Repeat("x", iqProbeMaxPendingSSEBytes) + "\n\ndata: [DONE]\n",
	} {
		t.Run(name, func(t *testing.T) {
			result, err := parseResponsesIQStream(strings.NewReader(body), "test-model")
			require.Nil(t, result)
			require.Error(t, err)
			require.False(t, isIQProbeOverload(err))
			require.NotContains(t, err.Error(), "partial answer")
		})
	}
}

func TestIQDetection_ProbeStreamCompletion(t *testing.T) {
	const (
		chat      = `data: {"choices":[{"delta":{"content":"20"},"finish_reason":null}]}` + "\n"
		anthropic = `data: {"type":"content_block_delta","delta":{"type":"text_delta","text":"20"}}` + "\n"
		gemini    = `data: {"candidates":[{"content":{"parts":[{"text":"20"}]}}]}` + "\n"
		done      = "data: [DONE]\n"
	)
	for _, tc := range []struct {
		name     string
		parse    func(io.Reader, string) (*IQDetectionProbeResult, error)
		body     string
		complete bool
	}{
		{"chat EOF", parseChatCompletionsIQStream, chat, false},
		{"anthropic EOF", parseAnthropicIQStream, anthropic, false},
		{"gemini EOF", parseGeminiIQStream, gemini, false},
		{"gemini usage before text", parseGeminiIQStream, `data: {"usageMetadata":{"promptTokenCount":5,"candidatesTokenCount":1}}` + "\n" + gemini, false},
		{"gemini broken tail after usage", parseGeminiIQStream, `data: {"candidates":[{"content":{"parts":[{"text":"2"}]}}],"usageMetadata":{"promptTokenCount":5,"candidatesTokenCount":1}}

data: {"candidates":[{"content":{"parts":[{"text":"1"`, false},
		{"chat stop", parseChatCompletionsIQStream, chat + `data: {"choices":[{"finish_reason":"stop"}]}`, true},
		{"anthropic end turn", parseAnthropicIQStream, anthropic + `data: {"type":"message_delta","delta":{"stop_reason":"end_turn"}}`, true},
		{"gemini stop", parseGeminiIQStream, gemini + `data: {"candidates":[{"finishReason":"STOP"}]}`, true},
		{"gemini done", parseGeminiIQStream, gemini + done, true},
		{"chat length", parseChatCompletionsIQStream, chat + `data: {"choices":[{"finish_reason":"length"}]}` + "\n" + done, false},
		{"chat filtered", parseChatCompletionsIQStream, chat + `data: {"choices":[{"finish_reason":"content_filter"}]}` + "\n" + done, false},
		{"chat broken before done", parseChatCompletionsIQStream, chat + "data: {\n\n" + done, false},
		{"gemini filtered", parseGeminiIQStream, gemini + `data: {"candidates":[{"finishReason":"SAFETY"}]}` + "\n" + done, false},
		{"anthropic length", parseAnthropicIQStream, anthropic + `data: {"type":"message_delta","delta":{"stop_reason":"max_tokens"}}
data: {"type":"message_stop"}`, false},
		{"gemini length", parseGeminiIQStream, gemini + `data: {"response":{"candidates":[{"finishReason":"MAX_TOKENS"}],"usageMetadata":{"candidatesTokenCount":10}}}` + "\n" + done, false},
		{"chat JSON length", parseChatCompletionsIQStream, `{"choices":[{"message":{"content":"20"},"finish_reason":"length"}]}`, false},
		{"anthropic JSON length", parseAnthropicIQStream, `{"content":[{"text":"20"}],"stop_reason":"max_tokens"}`, false},
		{"gemini JSON length", parseGeminiIQStream, `{"candidates":[{"content":{"parts":[{"text":"20"}]},"finishReason":"MAX_TOKENS"}]}`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			result, err := tc.parse(strings.NewReader(tc.body), "test-model")
			if tc.complete {
				require.NoError(t, err)
				require.Equal(t, "20", result.AnswerText)
				return
			}
			require.Nil(t, result)
			require.Error(t, err)
			require.False(t, isIQProbeOverload(err))
		})
	}
}

func TestIQDetection_ProbeMultilineSSE(t *testing.T) {
	const failed = `event: response.failed
data: {"response":{
data: "error":{"code":"server_is_overloaded",
data: "message":"busy"}}}`
	for name, boundary := range map[string]string{
		"blank": "\n\n", "event": "\nevent: response.completed\ndata: {}",
		"done": "\ndata: [DONE]", "EOF": "",
	} {
		t.Run(name, func(t *testing.T) {
			result, err := parseResponsesIQStream(strings.NewReader(failed+boundary), "test-model")
			require.Nil(t, result)
			require.EqualError(t, err, "busy")
			require.True(t, isIQProbeOverload(err))
		})
	}

	const ordinary = `event: response.output_text.delta
data: {"delta":"overloaded",
data: "message":"selected model is at capacity","code":"slow_down"}

data: {"type":"response.output_text.delta","delta":" 21"}
data: [DONE]`
	result, err := parseResponsesIQStream(strings.NewReader(ordinary), "test-model")
	require.NoError(t, err)
	require.Equal(t, "overloaded 21", result.AnswerText)
}

func TestIQDetection_ProbeResponsesTerminalLineReturnsImmediately(t *testing.T) {
	for _, event := range []string{"response.completed", "response.done"} {
		t.Run(event, func(t *testing.T) {
			reader, writer := io.Pipe()
			defer func() { _ = reader.Close() }()
			defer func() { _ = writer.Close() }()
			done := make(chan struct{})
			var result *IQDetectionProbeResult
			var err error
			go func() {
				defer close(done)
				result, err = parseResponsesIQStream(reader, "test-model")
			}()
			_, writeErr := fmt.Fprintf(writer, "data: {\"type\":\"response.output_text.delta\",\"delta\":\"21\"}\ndata: {\"type\":%q}\n", event)
			require.NoError(t, writeErr)
			select {
			case <-done:
				require.NoError(t, err)
				require.Equal(t, "21", result.AnswerText)
			case <-time.After(2 * time.Second):
				t.Fatalf("%s waited for a blank line or EOF", event)
			}
		})
	}
}
