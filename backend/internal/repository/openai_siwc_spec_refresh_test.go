package repository

// SIWC spec §6 regression tests (repository layer): token exchange and
// refresh form fields. See .trellis/spec/backend/openai-siwc.md §3, §6.

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/pkg/openai"
	"github.com/stretchr/testify/require"
)

func newSIWCSpecTokenServer(t *testing.T, forms *[]url.Values) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, http.MethodPost, r.Method)
		require.NoError(t, r.ParseForm())
		*forms = append(*forms, r.PostForm)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"access_token":"at","refresh_token":"rt","id_token":"id","expires_in":3600,"scope":"openid chatgpt.tokens.use.direct"}`))
	}))
	t.Cleanup(server.Close)
	return server
}

func TestSIWCSpecRefreshFormOmitsScopeAndSendsResource(t *testing.T) {
	// spec §3: refresh requires the issued client_id and includes
	// resource=https://api.openai.com/v1. SIWC refresh does not re-request a
	// scope (the Codex RefreshScopes must not leak into the SIWC grant).
	var forms []url.Values
	server := newSIWCSpecTokenServer(t, &forms)
	client := &openaiOAuthService{siwcTokenURL: server.URL}

	_, err := client.RefreshSIWCToken(context.Background(), "refresh-1", "", " issued-client ")
	require.NoError(t, err)
	require.Len(t, forms, 1)
	form := forms[0]
	require.Equal(t, "refresh_token", form.Get("grant_type"))
	require.Equal(t, "issued-client", form.Get("client_id"))
	require.Equal(t, "refresh-1", form.Get("refresh_token"))
	require.Equal(t, []string{openai.SIWCResource}, form["resource"])
	require.Equal(t, "https://api.openai.com/v1", form.Get("resource"))
	_, hasScope := form["scope"]
	require.False(t, hasScope, "SIWC refresh form must not carry scope: %v", form)
}

func TestSIWCSpecExchangeFormSendsIssuedClientAndResource(t *testing.T) {
	// spec §3: token exchange uses the issued client_id and resource.
	var forms []url.Values
	server := newSIWCSpecTokenServer(t, &forms)
	client := &openaiOAuthService{siwcTokenURL: server.URL}

	_, err := client.ExchangeSIWCCode(context.Background(), "code-1", "verifier-1", openai.SIWCRedirectURI, "", "issued-client")
	require.NoError(t, err)
	require.Len(t, forms, 1)
	form := forms[0]
	require.Equal(t, "authorization_code", form.Get("grant_type"))
	require.Equal(t, "issued-client", form.Get("client_id"))
	require.Equal(t, "code-1", form.Get("code"))
	require.Equal(t, "verifier-1", form.Get("code_verifier"))
	require.Equal(t, openai.SIWCRedirectURI, form.Get("redirect_uri"))
	require.Equal(t, openai.SIWCResource, form.Get("resource"))
}

func TestSIWCSpecTokenRequestsRejectBootstrapClientBeforeNetwork(t *testing.T) {
	// spec §4: issued client_id absent or dynamic_agent_client →
	// OPENAI_SIWC_CLIENT_ID_REQUIRED, without contacting the token endpoint.
	var forms []url.Values
	server := newSIWCSpecTokenServer(t, &forms)
	client := &openaiOAuthService{siwcTokenURL: server.URL}

	for _, clientID := range []string{"", "  ", openai.SIWCDynamicClientID, "DYNAMIC_AGENT_CLIENT"} {
		_, err := client.RefreshSIWCToken(context.Background(), "rt", "", clientID)
		require.ErrorContains(t, err, "OPENAI_SIWC_CLIENT_ID_REQUIRED", "refresh client_id=%q", clientID)
		_, err = client.ExchangeSIWCCode(context.Background(), "code", "verifier", openai.SIWCRedirectURI, "", clientID)
		require.ErrorContains(t, err, "OPENAI_SIWC_CLIENT_ID_REQUIRED", "exchange client_id=%q", clientID)
	}
	require.Empty(t, forms)
}
