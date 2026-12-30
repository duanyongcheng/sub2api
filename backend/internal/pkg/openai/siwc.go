package openai

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/url"
	"slices"
	"strings"
)

// GenerateRandomBase64URL creates an unpadded cryptographically random value.
func GenerateRandomBase64URL() (string, error) {
	b, err := GenerateRandomBytes(32)
	if err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

// GenerateUUID creates a version 4 UUID for the SIWC host binding.
func GenerateUUID() (string, error) {
	b, err := GenerateRandomBytes(16)
	if err != nil {
		return "", err
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16]), nil
}

// BuildSIWCAuthorizationURL builds the dynamic-agent SIWC authorization URL.
func BuildSIWCAuthorizationURL(state, nonce, deviceID, codeChallenge, redirectURI string) string {
	if redirectURI == "" {
		redirectURI = SIWCRedirectURI
	}
	params := map[string]string{
		"client_id":             SIWCDynamicClientID,
		"agent_name_hint":       SIWCAgentNameHint,
		"ext_agent_host_id":     "urn:uuid:" + strings.ToLower(strings.TrimSpace(deviceID)),
		"response_type":         "code",
		"redirect_uri":          redirectURI,
		"resource":              SIWCResource,
		"scope":                 SIWCScope,
		"state":                 state,
		"code_challenge":        codeChallenge,
		"code_challenge_method": "S256",
		"nonce":                 nonce,
	}
	values := make([]string, 0, len(params))
	for key, value := range params {
		values = append(values, url.QueryEscape(key)+"="+url.QueryEscape(value))
	}
	slices.Sort(values)
	return SIWCAuthorizeURL + "?" + strings.Join(values, "&")
}

// ValidateSIWCTokenResponse rejects incomplete direct grants.
func ValidateSIWCTokenResponse(token *TokenResponse, requireIDToken bool) error {
	if token == nil || strings.TrimSpace(token.AccessToken) == "" || strings.TrimSpace(token.RefreshToken) == "" {
		return fmt.Errorf("SIWC response requires access_token and refresh_token")
	}
	if token.ExpiresIn <= 0 {
		return fmt.Errorf("SIWC response requires a positive expires_in")
	}
	if requireIDToken && strings.TrimSpace(token.IDToken) == "" {
		return fmt.Errorf("SIWC response requires an id_token")
	}
	if !slices.Contains(strings.Fields(token.Scope), SIWCDirectTokenScope) {
		return fmt.Errorf("SIWC grant is missing %s", SIWCDirectTokenScope)
	}
	return nil
}

// UnmarshalJSON accepts both OIDC audience encodings used by OpenAI.
func (c *IDTokenClaims) UnmarshalJSON(data []byte) error {
	type claims IDTokenClaims
	var decoded struct {
		*claims
		Audience json.RawMessage `json:"aud"`
	}
	decoded.claims = (*claims)(c)
	if err := json.Unmarshal(data, &decoded); err != nil {
		return err
	}
	if len(decoded.Audience) == 0 || string(decoded.Audience) == "null" {
		c.Aud = nil
		return nil
	}
	var audience string
	if json.Unmarshal(decoded.Audience, &audience) == nil {
		c.Aud = []string{audience}
		return nil
	}
	return json.Unmarshal(decoded.Audience, &c.Aud)
}
