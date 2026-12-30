package openai

import (
	"encoding/base64"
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

func TestIDTokenClaimsProfileEmailFallback(t *testing.T) {
	makeJWT := func(payload map[string]any) string {
		raw, err := json.Marshal(payload)
		if err != nil {
			t.Fatal(err)
		}
		header := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"none","typ":"JWT"}`))
		return header + "." + base64.RawURLEncoding.EncodeToString(raw) + ".sig"
	}

	t.Run("falls back to https://api.openai.com/profile email when top-level email is absent", func(t *testing.T) {
		claims, err := DecodeIDToken(makeJWT(map[string]any{
			"https://api.openai.com/profile": map[string]any{
				"email":          "profile@example.com",
				"email_verified": true,
			},
		}))
		if err != nil {
			t.Fatalf("DecodeIDToken() error = %v", err)
		}
		if claims.OpenAIProfile == nil || claims.OpenAIProfile.Email != "profile@example.com" || !claims.OpenAIProfile.EmailVerified {
			t.Fatalf("unexpected OpenAIProfile: %#v", claims.OpenAIProfile)
		}
		if got := claims.GetUserInfo().Email; got != "profile@example.com" {
			t.Fatalf("GetUserInfo().Email = %q, want %q", got, "profile@example.com")
		}
	})

	t.Run("prefers non-empty top-level email over profile email", func(t *testing.T) {
		claims, err := DecodeIDToken(makeJWT(map[string]any{
			"email": "top@example.com",
			"https://api.openai.com/profile": map[string]any{
				"email": "profile@example.com",
			},
		}))
		if err != nil {
			t.Fatalf("DecodeIDToken() error = %v", err)
		}
		if got := claims.GetUserInfo().Email; got != "top@example.com" {
			t.Fatalf("GetUserInfo().Email = %q, want %q", got, "top@example.com")
		}
	})

	t.Run("falls back to profile email when top-level email is whitespace", func(t *testing.T) {
		claims, err := DecodeIDToken(makeJWT(map[string]any{
			"email": "   ",
			"https://api.openai.com/profile": map[string]any{
				"email": "profile@example.com",
			},
		}))
		if err != nil {
			t.Fatalf("DecodeIDToken() error = %v", err)
		}
		if got := claims.GetUserInfo().Email; got != "profile@example.com" {
			t.Fatalf("GetUserInfo().Email = %q, want %q", got, "profile@example.com")
		}
	})
}
