package service

// Regression tests: SIWC + WebSocket compatibility normalization injects the
// missing "type":"response.create" and must report changed=true when that is
// the only difference, because callers only adopt the normalized frame when
// changed==true (openai_ws_v2_passthrough_adapter.go first-frame path).

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	coderws "github.com/coder/websocket"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func siwcWebSocketTestAccount() *Account {
	return &Account{
		ID: 9201, Name: "siwc-ws-test", Platform: PlatformOpenAI, Type: AccountTypeOAuth,
		Status: StatusActive, Schedulable: true, Concurrency: 1,
		Credentials: map[string]any{
			"auth_mode":     OpenAIAuthModeSIWC,
			"client_id":     "siwc-issued-client",
			"access_token":  "siwc-access-token",
			"refresh_token": "siwc-refresh-token",
		},
		Extra: map[string]any{"openai_oauth_responses_websockets_v2_mode": OpenAIWSIngressModePassthrough},
	}
}

// Unit level: an already-compliant SIWC frame that only lacks "type".
func TestOpenAISIWCWebSocket_MissingTypeReportsChanged(t *testing.T) {
	account := siwcWebSocketTestAccount()
	// Already SIWC-compliant (store:false, no stream/background/temperature...),
	// so normalizeOpenAISIWCBody is a no-op; only "type" is missing.
	body := []byte(`{"model":"gpt-5.4","input":[],"store":false}`)
	original := append([]byte(nil), body...)

	normalized, changed, err := normalizeOpenAIResponsesCompatibilityBodyWithOptions(body, account, openAIResponsesCompatibilityOptions{WebSocket: true})
	require.NoError(t, err)
	t.Logf("input=%s normalized=%s changed=%v", body, normalized, changed)

	require.Equal(t, string(original), string(body), "the caller's buffer must not be mutated")
	require.Equal(t, "response.create", gjson.GetBytes(normalized, "type").String(), "normalized frame carries the injected type")
	require.True(t, changed,
		"normalized differs from the caller's input (type was injected) so changed must be true; otherwise callers discard it")

	// Idempotency: normalizing the already-normalized frame is a no-op.
	again, changedAgain, err := normalizeOpenAIResponsesCompatibilityBodyWithOptions(normalized, account, openAIResponsesCompatibilityOptions{WebSocket: true})
	require.NoError(t, err)
	require.False(t, changedAgain, "a frame that already carries type=response.create must report changed=false")
	require.Equal(t, string(normalized), string(again))
}

// Same through the exported WebSocket wrapper the passthrough adapter calls,
// mimicking the caller contract at openai_ws_v2_passthrough_adapter.go:767-770.
func TestOpenAISIWCWebSocket_CallerContractKeepsInjectedType(t *testing.T) {
	account := siwcWebSocketTestAccount()
	firstClientMessage := []byte(`{"model":"gpt-5.4","input":[],"store":false}`)

	if normalized, compatibilityChanged, normalizeErr := normalizeOpenAIResponsesWebSocketCompatibilityBodyWithConfig(nil, firstClientMessage, account, false); normalizeErr != nil {
		t.Fatalf("normalize: %v", normalizeErr)
	} else if compatibilityChanged {
		firstClientMessage = normalized
	}
	t.Logf("frame after caller logic=%s", firstClientMessage)
	require.Equal(t, "response.create", gjson.GetBytes(firstClientMessage, "type").String(),
		"after the caller's `if changed { use normalized }` the frame must contain type=response.create")
}

// When normalizeOpenAISIWCBody also has real work to do (stream is removed),
// changed==true and the injected type survives.
func TestOpenAISIWCWebSocket_OtherFieldChangesKeepInjectedType(t *testing.T) {
	account := siwcWebSocketTestAccount()
	body := []byte(`{"model":"gpt-5.4","input":[],"store":false,"stream":true}`)
	normalized, changed, err := normalizeOpenAIResponsesCompatibilityBodyWithOptions(body, account, openAIResponsesCompatibilityOptions{WebSocket: true})
	require.NoError(t, err)
	t.Logf("normalized=%s changed=%v", normalized, changed)
	require.True(t, changed)
	require.Equal(t, "response.create", gjson.GetBytes(normalized, "type").String())
}

// End-to-end: real ProxyResponsesWebSocketFromClient in passthrough mode for a
// SIWC OAuth account; the client's first frame has no "type". Inspect the frame
// actually written to the (captured) upstream connection.
func TestOpenAISIWCWebSocket_PassthroughFirstFrameUpstreamHasType(t *testing.T) {
	gin.SetMode(gin.TestMode)

	cfg := &config.Config{}
	cfg.Security.URLAllowlist.Enabled = false
	cfg.Security.URLAllowlist.AllowInsecureHTTP = true
	cfg.Gateway.OpenAIWS.Enabled = true
	cfg.Gateway.OpenAIWS.OAuthEnabled = true
	cfg.Gateway.OpenAIWS.APIKeyEnabled = true
	cfg.Gateway.OpenAIWS.ResponsesWebsocketsV2 = true
	cfg.Gateway.OpenAIWS.ModeRouterV2Enabled = true
	cfg.Gateway.OpenAIWS.IngressModeDefault = OpenAIWSIngressModeCtxPool
	cfg.Gateway.OpenAIWS.DialTimeoutSeconds = 3
	cfg.Gateway.OpenAIWS.ReadTimeoutSeconds = 3
	cfg.Gateway.OpenAIWS.WriteTimeoutSeconds = 3

	upstreamConn := &openAIWSCaptureConn{
		events: [][]byte{
			[]byte(`{"type":"response.completed","response":{"id":"resp_siwc_ws","model":"gpt-5.4","usage":{"input_tokens":1,"output_tokens":1}}}`),
		},
	}
	svc := &OpenAIGatewayService{
		cfg:                       cfg,
		httpUpstream:              &httpUpstreamRecorder{},
		cache:                     &stubGatewayCache{},
		openaiWSResolver:          NewOpenAIWSProtocolResolver(cfg),
		toolCorrector:             NewCodexToolCorrector(),
		openaiWSPassthroughDialer: &openAIWSCaptureDialer{conn: upstreamConn},
	}
	account := siwcWebSocketTestAccount()

	proxyErrCh := make(chan error, 1)
	wsServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := coderws.Accept(w, r, nil)
		if err != nil {
			proxyErrCh <- err
			return
		}
		defer func() { _ = conn.CloseNow() }()
		ginCtx, _ := gin.CreateTestContext(httptest.NewRecorder())
		ginCtx.Request = r.Clone(r.Context())
		readCtx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
		_, firstMessage, readErr := conn.Read(readCtx)
		cancel()
		if readErr != nil {
			proxyErrCh <- readErr
			return
		}
		proxyErrCh <- svc.ProxyResponsesWebSocketFromClient(r.Context(), ginCtx, conn, account, "siwc-access-token", firstMessage, nil)
	}))
	defer wsServer.Close()

	dialCtx, cancelDial := context.WithTimeout(context.Background(), 3*time.Second)
	clientConn, _, err := coderws.Dial(dialCtx, "ws"+strings.TrimPrefix(wsServer.URL, "http"), nil)
	cancelDial()
	require.NoError(t, err)
	defer func() { _ = clientConn.CloseNow() }()

	writeCtx, cancelWrite := context.WithTimeout(context.Background(), 3*time.Second)
	require.NoError(t, clientConn.Write(writeCtx, coderws.MessageText, []byte(`{"model":"gpt-5.4","input":[],"store":false}`)))
	cancelWrite()

	readCtx, cancelRead := context.WithTimeout(context.Background(), 5*time.Second)
	_, msg, readErr := clientConn.Read(readCtx)
	cancelRead()
	t.Logf("client received=%s readErr=%v", msg, readErr)
	_ = clientConn.Close(coderws.StatusNormalClosure, "done")
	select {
	case proxyErr := <-proxyErrCh:
		t.Logf("proxy returned err=%v", proxyErr)
	case <-time.After(5 * time.Second):
	}

	upstreamConn.mu.Lock()
	writes := append([]map[string]any(nil), upstreamConn.writes...)
	upstreamConn.mu.Unlock()
	require.NotEmpty(t, writes, "the first frame must have reached the upstream")
	t.Logf("first upstream frame=%v", writes[0])
	require.Equal(t, "response.create", writes[0]["type"],
		"the first frame forwarded upstream for a SIWC WS passthrough session must carry type=response.create")
}
