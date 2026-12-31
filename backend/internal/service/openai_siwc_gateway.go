package service

import (
	"fmt"
	"net/http"
	"runtime"
	"strings"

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
			rewritten, roleChanged, rewriteErr := rewriteOpenAISIWCSystemMessageItem(item)
			if rewriteErr != nil {
				itemErr = rewriteErr
				return false
			}
			if roleChanged {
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
		rewritten, roleChanged, rewriteErr := rewriteOpenAISIWCSystemMessageItem(input)
		if rewriteErr != nil {
			return nil, rewriteErr
		}
		if roleChanged {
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

func rewriteOpenAISIWCSystemMessageItem(item gjson.Result) (string, bool, error) {
	if !item.IsObject() {
		return item.Raw, false, nil
	}
	itemType := ""
	role := ""
	roleCount := 0
	item.ForEach(func(key, value gjson.Result) bool {
		switch key.Str {
		case "type":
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
		}
		return true
	})
	if roleCount == 0 || (itemType != "" && itemType != "message") || !strings.EqualFold(role, "system") {
		return item.Raw, false, nil
	}
	raw := item.Raw
	if roleCount > 1 {
		for i := 0; i < roleCount; i++ {
			var err error
			raw, err = sjson.Delete(raw, "role")
			if err != nil {
				return "", false, err
			}
		}
	}
	rewritten, err := sjson.Set(raw, "role", "developer")
	if err != nil {
		return "", false, err
	}
	return rewritten, true, nil
}
