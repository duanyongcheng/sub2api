package service

import (
	"encoding/json"
	"fmt"
	"net/http"
	"runtime"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/pkg/apicompat"
	"github.com/Wei-Shaw/sub2api/internal/pkg/openai"
	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
)

// ApplyOpenAISIWCHeaders removes Codex-only identity headers and applies the
// public direct API client identity used by SIWC.
func ApplyOpenAISIWCHeaders(headers http.Header) {
	if headers == nil {
		return
	}
	sessionID := headers.Get("session_id")
	if sessionID == "" {
		sessionID = headers.Get("session-id")
	}
	for key := range headers {
		lower := strings.ToLower(key)
		if strings.HasPrefix(lower, "x-codex-") || strings.HasPrefix(lower, "x-oai-") || strings.HasPrefix(lower, "x-openai-attach-") {
			delete(headers, key)
		}
	}
	for _, name := range []string{"originator", "version", "chatgpt-account-id", "x-openai-fedramp", "conversation_id", "session-id", "thread-id", "x-openai-expected-account-id", "x-openai-subagent"} {
		deleteOpenAIHeaderEqualFold(headers, name)
	}
	headers.Set("User-Agent", fmt.Sprintf("%s (%s; %s)", openai.SIWCAgentNameHint, runtime.GOOS, runtime.GOARCH))
	if sessionID != "" {
		headers.Set("session_id", sessionID)
		headers.Set("X-Client-Request-Id", sessionID)
	}
}

func normalizeOpenAISIWCBody(body []byte, compact, websocket bool) ([]byte, error) {
	if !gjson.ValidBytes(body) || !gjson.ParseBytes(body).IsObject() {
		return nil, fmt.Errorf("invalid SIWC request body")
	}
	normalized := append([]byte(nil), body...)
	var err error
	for _, key := range []string{"prompt_cache_retention", "prompt_cache_options", "max_completion_tokens", "temperature"} {
		normalized, err = sjson.DeleteBytes(normalized, key)
		if err != nil {
			return nil, err
		}
	}
	if instructions := gjson.GetBytes(normalized, "instructions"); instructions.Type == gjson.String && strings.TrimSpace(instructions.String()) == "" {
		normalized, err = sjson.DeleteBytes(normalized, "instructions")
		if err != nil {
			return nil, err
		}
	}
	input := gjson.GetBytes(normalized, "input")
	if input.IsArray() {
		items := make([]string, 0, len(input.Array()))
		effort := ""
		changed := false
		var itemErr error
		input.ForEach(func(_, item gjson.Result) bool {
			if item.Get("type").String() == "configuration_update" {
				changed = true
				if value := item.Get("reasoning.effort"); value.Type == gjson.String && strings.TrimSpace(value.String()) != "" {
					effort = value.String()
				}
				return true
			}
			rewritten, itemChanged, rewriteErr := rewriteOpenAISIWCInputItem(item)
			if rewriteErr != nil {
				itemErr = rewriteErr
				return false
			}
			if itemChanged {
				changed = true
			}
			items = append(items, rewritten)
			return true
		})
		if itemErr != nil {
			return nil, itemErr
		}
		if changed {
			normalized = replaceOpenAIRawInput(normalized, input, items)
			if effort != "" {
				normalized, err = sjson.SetBytes(normalized, "reasoning.effort", effort)
				if err != nil {
					return nil, err
				}
			}
		}
	} else if input.IsObject() {
		rewritten, itemChanged, rewriteErr := rewriteOpenAISIWCInputItem(input)
		if rewriteErr != nil {
			return nil, rewriteErr
		}
		if itemChanged {
			normalized, err = sjson.SetRawBytes(normalized, "input", []byte(rewritten))
			if err != nil {
				return nil, err
			}
		}
	}
	if compact || websocket {
		normalized, err = sjson.DeleteBytes(normalized, "stream")
	} else {
		normalized, err = sjson.SetBytes(normalized, "stream", true)
	}
	if err != nil {
		return nil, err
	}
	if compact {
		return sjson.DeleteBytes(normalized, "store")
	}
	if websocket {
		normalized, err = sjson.DeleteBytes(normalized, "background")
		if err != nil {
			return nil, err
		}
	}
	return sjson.SetBytes(normalized, "store", false)
}

func rewriteOpenAISIWCInputItem(item gjson.Result) (string, bool, error) {
	if !item.IsObject() {
		return item.Raw, false, nil
	}
	var (
		itemType       string
		typeCount      int
		role           string
		roleCount      int
		contentVal     gjson.Result
		contentCount   int
		anyBadContent  bool
		outputVal      gjson.Result
		outputCount    int
		anyBadOutput   bool
		namespaceVal   string
		namespaceCount int
		nameVal        string
		nameCount      int
		callIDVal      gjson.Result
		callIDCount    int
	)
	item.ForEach(func(key, value gjson.Result) bool {
		switch key.Str {
		case "type":
			typeCount++
			if value.Type == gjson.String {
				itemType = strings.TrimSpace(value.String())
			} else {
				itemType = value.Raw
			}
		case "role":
			roleCount++
			if value.Type == gjson.String {
				role = strings.TrimSpace(value.String())
			} else {
				role = ""
			}
		case "content":
			contentCount++
			contentVal = value
			if siwcFieldHasUnsupportedContent(value, true) {
				anyBadContent = true
			}
		case "output":
			outputCount++
			outputVal = value
			if siwcFieldHasUnsupportedContent(value, false) {
				anyBadOutput = true
			}
		case "namespace":
			namespaceCount++
			if value.Type == gjson.String {
				namespaceVal = value.String()
			}
		case "name":
			nameCount++
			if value.Type == gjson.String {
				nameVal = value.String()
			}
		case "call_id":
			callIDCount++
			callIDVal = value
		}
		return true
	})

	if strings.EqualFold(itemType, "agent_message") {
		text := ""
		if contentCount > 0 {
			text = apicompat.AgentMessageText(json.RawMessage(contentVal.Raw))
		}
		if strings.TrimSpace(text) == "" {
			text = "[agent_message]"
		}
		encoded, err := encodeOpenAISIWCUserTextMessage(text)
		if err != nil {
			return "", false, err
		}
		return encoded, true, nil
	}

	if typeCount == 1 && itemType == "function_call_output" &&
		namespaceCount == 1 && namespaceVal == "agent" &&
		nameCount == 1 && outputCount == 1 && outputVal.Type == gjson.String &&
		(callIDCount == 0 || (callIDCount == 1 && callIDVal.Type == gjson.String && strings.TrimSpace(callIDVal.String()) == "")) &&
		(strings.TrimSpace(outputVal.String()) != "" || nameVal == "untrusted_content") {
		tag := siwcSafeContextTagName(nameVal)
		encoded, err := encodeOpenAISIWCUserTextMessage("<external_" + tag + ">" + outputVal.String() + "</external_" + tag + ">")
		if err != nil {
			return "", false, err
		}
		return encoded, true, nil
	}

	raw := item.Raw
	changed := false
	isMessage := (itemType == "" && roleCount > 0) || strings.EqualFold(itemType, "message")
	effectiveRole := role
	if isMessage && roleCount > 0 && strings.EqualFold(role, "system") {
		if roleCount > 1 {
			for i := 0; i < roleCount; i++ {
				var err error
				raw, err = sjson.Delete(raw, "role")
				if err != nil {
					return "", false, err
				}
			}
		}
		var err error
		raw, err = sjson.Set(raw, "role", "developer")
		if err != nil {
			return "", false, err
		}
		effectiveRole = "developer"
		changed = true
	}

	if isMessage && contentCount > 0 {
		targetTextType := "input_text"
		if strings.EqualFold(effectiveRole, "assistant") {
			targetTextType = "output_text"
		}
		rewrittenContent, contentChanged, err := sanitizeOpenAISIWCContentField(contentVal, true, targetTextType)
		if err != nil {
			return "", false, err
		}
		if contentChanged || (contentCount > 1 && anyBadContent) {
			if !contentChanged {
				rewrittenContent = contentVal.Raw
			}
			raw, err = replaceOpenAISIWCObjectFieldRaw(raw, "content", contentCount, rewrittenContent)
			if err != nil {
				return "", false, err
			}
			changed = true
		}
	}

	if strings.EqualFold(itemType, "function_call_output") || strings.EqualFold(itemType, "custom_tool_call_output") {
		if outputCount > 0 {
			rewrittenOutput, outputChanged, err := sanitizeOpenAISIWCContentField(outputVal, false, "input_text")
			if err != nil {
				return "", false, err
			}
			if outputChanged || (outputCount > 1 && anyBadOutput) {
				if !outputChanged {
					rewrittenOutput = outputVal.Raw
				}
				raw, err = replaceOpenAISIWCObjectFieldRaw(raw, "output", outputCount, rewrittenOutput)
				if err != nil {
					return "", false, err
				}
				changed = true
			}
		}
		if contentCount > 0 {
			rewrittenContent, contentChanged, err := sanitizeOpenAISIWCContentField(contentVal, false, "input_text")
			if err != nil {
				return "", false, err
			}
			if contentChanged || (contentCount > 1 && anyBadContent) {
				if !contentChanged {
					rewrittenContent = contentVal.Raw
				}
				raw, err = replaceOpenAISIWCObjectFieldRaw(raw, "content", contentCount, rewrittenContent)
				if err != nil {
					return "", false, err
				}
				changed = true
			}
		}
	}

	return raw, changed, nil
}

func replaceOpenAISIWCObjectFieldRaw(raw, field string, count int, replacementRaw string) (string, error) {
	if count > 1 {
		for i := 0; i < count; i++ {
			var err error
			raw, err = sjson.Delete(raw, field)
			if err != nil {
				return "", err
			}
		}
	}
	return sjson.SetRaw(raw, field, replacementRaw)
}

func encodeOpenAISIWCUserTextMessage(text string) (string, error) {
	encoded, err := json.Marshal(struct {
		Type    string              `json:"type"`
		Role    string              `json:"role"`
		Content []map[string]string `json:"content"`
	}{
		Type: "message",
		Role: "user",
		Content: []map[string]string{{
			"type": "input_text",
			"text": text,
		}},
	})
	if err != nil {
		return "", err
	}
	return string(encoded), nil
}

func siwcSafeContextTagName(name string) string {
	if len(name) == 0 || len(name) > 128 {
		return "agent_context"
	}
	for i := 0; i < len(name); i++ {
		c := name[i]
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '_' {
			continue
		}
		return "agent_context"
	}
	return name
}

func siwcFieldHasUnsupportedContent(field gjson.Result, allowAssistantParts bool) bool {
	if field.IsArray() {
		found := false
		field.ForEach(func(_, part gjson.Result) bool {
			if !part.IsObject() {
				return true
			}
			partType, typeCount := siwcLastObjectStringField(part, "type")
			if typeCount != 1 || !isSIWCSupportedContentPartType(partType, allowAssistantParts) {
				found = true
				return false
			}
			return true
		})
		return found
	}
	if field.IsObject() {
		partType, _ := siwcLastObjectStringField(field, "type")
		return isSIWCUnsupportedSingleContentObjectType(partType)
	}
	return false
}

func sanitizeOpenAISIWCContentField(field gjson.Result, allowAssistantParts bool, targetTextType string) (string, bool, error) {
	if field.IsArray() {
		if !siwcFieldHasUnsupportedContent(field, allowAssistantParts) {
			return field.Raw, false, nil
		}
		elems := field.Array()
		parts := make([]string, 0, len(elems))
		for _, part := range elems {
			if !part.IsObject() {
				parts = append(parts, part.Raw)
				continue
			}
			partType, typeCount := siwcLastObjectStringField(part, "type")
			if typeCount == 1 && isSIWCSupportedContentPartType(partType, allowAssistantParts) {
				parts = append(parts, part.Raw)
				continue
			}
			lowerType := strings.ToLower(strings.TrimSpace(partType))
			if typeCount == 1 && (lowerType == "text" || (!allowAssistantParts && lowerType == "output_text")) {
				if textVal, textCount := siwcLastObjectStringField(part, "text"); textCount == 1 {
					encoded, err := encodeOpenAISIWCTextPart(targetTextType, textVal)
					if err != nil {
						return "", false, err
					}
					parts = append(parts, encoded)
					continue
				}
			}
			encoded, err := encodeOpenAISIWCTextPart(targetTextType, siwcUnsupportedContentPlaceholder(lowerType))
			if err != nil {
				return "", false, err
			}
			parts = append(parts, encoded)
		}
		return "[" + strings.Join(parts, ",") + "]", true, nil
	}
	if field.IsObject() {
		partType, _ := siwcLastObjectStringField(field, "type")
		lowerType := strings.ToLower(strings.TrimSpace(partType))
		if !isSIWCUnsupportedSingleContentObjectType(lowerType) {
			return field.Raw, false, nil
		}
		encoded, err := encodeOpenAISIWCTextPart(targetTextType, siwcUnsupportedContentPlaceholder(lowerType))
		if err != nil {
			return "", false, err
		}
		return "[" + encoded + "]", true, nil
	}
	return field.Raw, false, nil
}

func siwcLastObjectStringField(obj gjson.Result, targetKey string) (string, int) {
	var (
		last  string
		count int
	)
	obj.ForEach(func(key, value gjson.Result) bool {
		if key.Str == targetKey {
			count++
			if value.Type == gjson.String {
				last = value.String()
			} else {
				last = ""
			}
		}
		return true
	})
	return last, count
}

func isSIWCSupportedContentPartType(partType string, allowAssistantParts bool) bool {
	switch strings.ToLower(strings.TrimSpace(partType)) {
	case "input_text", "input_image", "input_file":
		return true
	case "output_text", "refusal":
		return allowAssistantParts
	default:
		return false
	}
}

func isSIWCUnsupportedSingleContentObjectType(partType string) bool {
	switch strings.ToLower(strings.TrimSpace(partType)) {
	case "input_audio", "audio", "output_audio", "input_video", "input_video_reference", "video", "computer_screenshot":
		return true
	default:
		return false
	}
}

func encodeOpenAISIWCTextPart(partType, text string) (string, error) {
	encoded, err := json.Marshal(struct {
		Type string `json:"type"`
		Text string `json:"text"`
	}{
		Type: partType,
		Text: text,
	})
	if err != nil {
		return "", err
	}
	return string(encoded), nil
}

func siwcUnsupportedContentPlaceholder(partType string) string {
	var b strings.Builder
	for i := 0; i < len(partType) && b.Len() < 48; i++ {
		c := partType[i]
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '_' || c == '-' {
			_ = b.WriteByte(c)
		}
	}
	label := b.String()
	if label == "" {
		label = "media"
	}
	return fmt.Sprintf("[Unsupported %s content omitted for ChatGPT subscription sharing]", label)
}
