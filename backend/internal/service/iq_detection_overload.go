package service

import (
	"bytes"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strconv"
	"strings"

	"github.com/tidwall/gjson"
)

// iqProbeError 仅保存上游错误字段，避免把回答、请求回显或元数据写到样本中。
type iqProbeError struct {
	source     string
	httpStatus int
	status     int
	code       string
	errorType  string
	message    string
}

func (e *iqProbeError) Error() string {
	msg := firstNonEmpty(e.message, e.code, e.errorType)
	if e.httpStatus == 0 {
		return msg
	}
	prefix := fmt.Sprintf("%s HTTP %d", e.source, e.httpStatus)
	if msg == "" {
		return prefix
	}
	return prefix + ": " + msg
}

var iqProbeOverloadMessage = regexp.MustCompile(`(?i)\b(overloaded|selected model is at capacity)\b`)

// isIQProbeOverload 只检查探针识别出的上游错误，外层包装、网络错误和超时文本不参与判断。
func isIQProbeOverload(err error) bool {
	var probeErr *iqProbeError
	if !errors.As(err, &probeErr) || probeErr == nil {
		return false
	}
	for _, status := range []int{probeErr.httpStatus, probeErr.status} {
		if status == http.StatusServiceUnavailable || status == 529 {
			return true
		}
	}
	return iqProbeOverloadCode(probeErr.code) || iqProbeOverloadCode(probeErr.errorType) ||
		iqProbeOverloadMessage.MatchString(probeErr.message)
}

// isIQProbeModelUnavailable 判断探针错误是否为“模型在该账号上不可用”：HTTP 404；
// 400/404 且 code/type 为 model_not_found 等；或 Codex ChatGPT 账号的 plan-gated 400。
// 此类账号样本应被丢弃（不计分母、不触发隔离），换下一个候选账号。
func isIQProbeModelUnavailable(err error) bool {
	var probeErr *iqProbeError
	if !errors.As(err, &probeErr) || probeErr == nil {
		return false
	}
	if probeErr.httpStatus == http.StatusNotFound {
		return true
	}
	clientStatus := false
	for _, status := range []int{probeErr.httpStatus, probeErr.status} {
		if status == http.StatusBadRequest || status == http.StatusNotFound {
			clientStatus = true
		}
	}
	if !clientStatus {
		return false
	}
	if iqProbeModelUnavailableCode(probeErr.code) || iqProbeModelUnavailableCode(probeErr.errorType) {
		return true
	}
	if probeErr.httpStatus == http.StatusBadRequest || probeErr.status == http.StatusBadRequest {
		return strings.Contains(normalizeModelNotFoundBody([]byte(probeErr.message)), openAICodexPlanGatedModelPhrase)
	}
	return false
}

func iqProbeModelUnavailableCode(value string) bool {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "model_not_found", "model_not_available", "unsupported_model", "invalid_model":
		return true
	}
	return false
}

func iqProbeOverloadCode(value string) bool {
	switch strings.ToLower(value) {
	case "server_is_overloaded", "slow_down", "overloaded", "overloaded_error":
		return true
	}
	return false
}

func formatIQProbeHTTPError(source string, statusCode int, body []byte) error {
	body = bytes.TrimSpace(body)
	var probeErr *iqProbeError
	switch {
	case gjson.ValidBytes(body):
		root := gjson.ParseBytes(body)
		eventType := openAIJSONString(root.Get("type"))
		if eventType == "" || eventType == "error" || eventType == "response.failed" || strings.HasSuffix(eventType, "_error") {
			probeErr = iqProbeErrorFields(root)
		}
	case bytes.HasPrefix(body, []byte("{")), bytes.HasPrefix(body, []byte("[")):
		// 读取上限可能截断 JSON，不能把截断后的整个响应当作错误消息。
	case bytes.HasPrefix(body, []byte("data:")), bytes.HasPrefix(body, []byte("event:")),
		bytes.HasPrefix(body, []byte(":")), bytes.HasPrefix(body, []byte("id:")), bytes.HasPrefix(body, []byte("retry:")):
		forEachOpenAISSEFrame(string(body), func(eventType string, payload []byte) {
			if probeErr == nil && gjson.ValidBytes(payload) {
				probeErr = iqProbePayloadError(gjson.ParseBytes(payload), eventType, "Upstream stream error")
			}
		})
	default:
		probeErr = &iqProbeError{message: truncateRunes(iqProbeSafeText(string(body)), 200)}
	}
	if probeErr == nil {
		probeErr = &iqProbeError{}
	}
	probeErr.source = source
	probeErr.httpStatus = statusCode
	return probeErr
}

// 仅从失败事件或错误对象中读取过载信号。中断和取消应结束评分。
func iqProbePayloadError(root gjson.Result, eventType, fallback string) *iqProbeError {
	if eventType == "" || eventType == "response.done" || eventType == "response.completed" {
		status := firstNonEmpty(openAIJSONString(root.Get("response.status")), openAIJSONString(root.Get("status")))
		switch status {
		case "incomplete", "cancelled", "canceled", "failed":
			eventType = "response." + status
		case "completed", "done", "in_progress", "queued":
			return nil
		}
	}
	switch eventType {
	case "response.failed":
		fallback = "OpenAI Responses failed"
	case "response.incomplete":
		return &iqProbeError{message: "OpenAI Responses incomplete"}
	case "response.cancelled", "response.canceled":
		return &iqProbeError{message: "OpenAI Responses cancelled"}
	case "error", "overloaded_error":
	case "":
		if !iqProbeHasError(root.Get("error")) && !iqProbeHasError(root.Get("response.error")) {
			return nil
		}
	default:
		return nil
	}
	probeErr := iqProbeErrorFields(root)
	if probeErr.message == "" && probeErr.code == "" && probeErr.errorType == "" {
		probeErr.message = fallback
	}
	return probeErr
}

func iqProbeHasError(value gjson.Result) bool {
	return value.IsObject() || openAIJSONString(value) != ""
}

func iqProbeSafeText(text string) string {
	return sanitizeErrorMessage(sanitizeUpstreamErrorMessage(strings.ReplaceAll(text, "\x00", "")))
}

func iqProbeCodeText(value gjson.Result) string {
	if value.Type == gjson.Number {
		return value.String()
	}
	return openAIJSONString(value)
}

func iqProbeErrorFields(root gjson.Result) *iqProbeError {
	detail := root.Get("response.error")
	if !iqProbeHasError(detail) {
		detail = root.Get("error")
	}
	code := firstNonEmpty(iqProbeCodeText(detail.Get("code")), iqProbeCodeText(root.Get("code")))
	errorType := openAIJSONString(detail.Get("type"))
	if kind := openAIJSONString(root.Get("type")); errorType == "" && strings.HasSuffix(kind, "_error") {
		errorType = kind
	}
	message := firstNonEmpty(openAIJSONString(detail.Get("message")), openAIJSONString(detail),
		openAIJSONString(root.Get("detail")), openAIJSONString(root.Get("message")))
	// 部分中转把上游 JSON 编码进 message，仅提取内层错误，跳过其余回显。
	if strings.HasPrefix(message, "{") && gjson.Valid(message) {
		inner := gjson.Parse(message).Get("error")
		message = openAIJSONString(inner.Get("message"))
		code = firstNonEmpty(code, iqProbeCodeText(inner.Get("code")))
	}
	status := 0
	for _, path := range openAIStreamErrorStatusPaths {
		if n, err := strconv.Atoi(root.Get(path).String()); err == nil && n >= 400 && n <= 599 {
			status = n
			break
		}
	}
	// Gemini 在 error.code 中返回数值型 HTTP 状态码。
	if status == 0 {
		status, _ = strconv.Atoi(code)
	}
	return &iqProbeError{
		status:    status,
		code:      iqProbeSafeText(code),
		errorType: iqProbeSafeText(errorType),
		message:   iqProbeSafeText(message),
	}
}
