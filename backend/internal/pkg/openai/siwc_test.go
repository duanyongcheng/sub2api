package openai

import (
	"encoding/json"
	"net/url"
	"testing"
)

func TestBuildSIWCAuthorizationURL(t *testing.T) {
	got, err := GenerateRandomBase64URL()
	if err != nil || got == "" {
		t.Fatalf("GenerateRandomBase64URL() = %q, %v", got, err)
	}
	parsed, err := url.Parse(BuildSIWCAuthorizationURL("state", "nonce", "ABC", "challenge", ""))
	if err != nil {
		t.Fatal(err)
	}
	values := parsed.Query()
	if parsed.String() == "" || values.Get("client_id") != SIWCDynamicClientID || values.Get("resource") != SIWCResource || values.Get("scope") != SIWCScope {
		t.Fatalf("unexpected SIWC URL: %s", parsed.String())
	}
	if values.Get("ext_agent_host_id") != "urn:uuid:abc" || values.Get("redirect_uri") != SIWCRedirectURI {
		t.Fatalf("unexpected host or redirect parameters: %v", values)
	}
}

func TestIDTokenClaimsUnmarshalAudienceStringOrArray(t *testing.T) {
	for _, input := range []string{`{"aud":"issued-client"}`, `{"aud":["issued-client","other"]}`} {
		var claims IDTokenClaims
		if err := json.Unmarshal([]byte(input), &claims); err != nil {
			t.Fatal(err)
		}
		if len(claims.Aud) == 0 || claims.Aud[0] != "issued-client" {
			t.Fatalf("unexpected audience for %s: %#v", input, claims.Aud)
		}
	}
}

func TestValidateSIWCTokenResponse(t *testing.T) {
	token := &TokenResponse{AccessToken: "at", RefreshToken: "rt", IDToken: "id", ExpiresIn: 3600, Scope: SIWCScope}
	if err := ValidateSIWCTokenResponse(token, true); err != nil {
		t.Fatal(err)
	}
	token.Scope = "openid profile"
	if err := ValidateSIWCTokenResponse(token, true); err == nil {
		t.Fatal("expected direct scope validation failure")
	}
}
