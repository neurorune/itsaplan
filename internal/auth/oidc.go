package auth

import (
	"context"
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// OIDCDiscovery is the subset of an OpenID Connect discovery document needed
// for the authorization-code flow.
type OIDCDiscovery struct {
	Issuer                string `json:"issuer"`
	AuthorizationEndpoint string `json:"authorization_endpoint"`
	TokenEndpoint         string `json:"token_endpoint"`
	JWKSURI               string `json:"jwks_uri"`
	UserinfoEndpoint      string `json:"userinfo_endpoint"`
	EndSessionEndpoint    string `json:"end_session_endpoint"`
}

// OIDCProvider implements the OpenID Connect authorization-code flow with
// PKCE, nonce and ID token signature/claims verification using only stdlib.
type OIDCProvider struct {
	Issuer       string
	ClientID     string
	ClientSecret string
	Scopes       []string
	UsePKCE      bool
	RedirectURI  string
	HTTP         *http.Client

	mu           sync.Mutex
	discovery    *OIDCDiscovery
	discoveredAt time.Time
	keys         map[string]any
	keysAt       time.Time
	now          func() time.Time
}

// NewOIDC builds a provider. Issuer/clientID must be set.
func NewOIDC(issuer, clientID, clientSecret string, scopes []string, usePKCE bool, redirectURI string) *OIDCProvider {
	if len(scopes) == 0 {
		scopes = []string{"openid", "profile", "email"}
	}
	hasOpenID := false
	for _, s := range scopes {
		if s == "openid" {
			hasOpenID = true
		}
	}
	if !hasOpenID {
		scopes = append([]string{"openid"}, scopes...)
	}
	return &OIDCProvider{
		Issuer:       strings.TrimRight(strings.TrimSpace(issuer), "/"),
		ClientID:     clientID,
		ClientSecret: clientSecret,
		Scopes:       scopes,
		UsePKCE:      usePKCE,
		RedirectURI:  redirectURI,
		HTTP:         &http.Client{Timeout: 15 * time.Second},
		now:          time.Now,
	}
}

func (p *OIDCProvider) client() *http.Client {
	if p.HTTP != nil {
		return p.HTTP
	}
	return &http.Client{Timeout: 15 * time.Second}
}

func (p *OIDCProvider) currentTime() time.Time {
	if p.now != nil {
		return p.now()
	}
	return time.Now()
}

// Discover fetches and caches the provider metadata, verifying that the
// document's issuer matches the configured issuer.
func (p *OIDCProvider) Discover(ctx context.Context) (*OIDCDiscovery, error) {
	if p.Issuer == "" || p.ClientID == "" {
		return nil, errors.New("OIDC is not configured")
	}
	p.mu.Lock()
	if p.discovery != nil && p.currentTime().Sub(p.discoveredAt) < time.Hour {
		d := *p.discovery
		p.mu.Unlock()
		return &d, nil
	}
	p.mu.Unlock()
	// OIDC discovery: issuer may include a path, in which case the well-known
	// document is appended to the issuer path (RFC 8414).
	endpoint := strings.TrimRight(p.Issuer, "/") + "/.well-known/openid-configuration"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	res, err := p.client().Do(req)
	if err != nil {
		return nil, fmt.Errorf("OIDC discovery: %w", err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("OIDC discovery: HTTP %d", res.StatusCode)
	}
	var d OIDCDiscovery
	if err := json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&d); err != nil {
		return nil, fmt.Errorf("OIDC discovery: %w", err)
	}
	if strings.TrimRight(d.Issuer, "/") != strings.TrimRight(p.Issuer, "/") {
		return nil, errors.New("OIDC discovery issuer mismatch")
	}
	if d.AuthorizationEndpoint == "" || d.TokenEndpoint == "" || d.JWKSURI == "" {
		return nil, errors.New("OIDC discovery is missing required endpoints")
	}
	p.mu.Lock()
	p.discovery = &d
	p.discoveredAt = p.currentTime()
	p.mu.Unlock()
	return &d, nil
}

// PKCEVerifier returns a new PKCE code verifier (43-128 unreserved chars).
func PKCEVerifier() string {
	return base64.RawURLEncoding.EncodeToString(randomBytes(32))
}

// PKCEChallenge returns the S256 code challenge for verifier.
func PKCEChallenge(verifier string) string {
	sum := sha256.Sum256([]byte(verifier))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

func randomBytes(n int) []byte {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return b
}

// AuthURL builds the authorization redirect URL for state/nonce and optional
// PKCE verifier.
func (p *OIDCProvider) AuthURL(ctx context.Context, state, nonce, verifier string) (string, error) {
	d, err := p.Discover(ctx)
	if err != nil {
		return "", err
	}
	u, err := url.Parse(d.AuthorizationEndpoint)
	if err != nil {
		return "", err
	}
	q := u.Query()
	q.Set("response_type", "code")
	q.Set("client_id", p.ClientID)
	if p.RedirectURI != "" {
		q.Set("redirect_uri", p.RedirectURI)
	}
	q.Set("scope", strings.Join(p.Scopes, " "))
	q.Set("state", state)
	if nonce != "" {
		q.Set("nonce", nonce)
	}
	if p.UsePKCE && verifier != "" {
		q.Set("code_challenge", PKCEChallenge(verifier))
		q.Set("code_challenge_method", "S256")
	}
	u.RawQuery = q.Encode()
	return u.String(), nil
}

// OIDCTokens is the token endpoint response.
type OIDCTokens struct {
	AccessToken  string `json:"access_token"`
	TokenType    string `json:"token_type"`
	RefreshToken string `json:"refresh_token"`
	IDToken      string `json:"id_token"`
	ExpiresIn    int    `json:"expires_in"`
	Scope        string `json:"scope"`
}

// OIDCClaims are the identity claims extracted from a verified ID token.
type OIDCClaims struct {
	Sub               string   `json:"sub"`
	Email             string   `json:"email"`
	EmailVerified     bool     `json:"email_verified"`
	Name              string   `json:"name"`
	PreferredUsername string   `json:"preferred_username"`
	Picture           string   `json:"picture"`
	Nonce             string   `json:"nonce"`
	Issuer            string   `json:"iss"`
	Audience          any      `json:"aud"`
	ExpiresAt         int64    `json:"exp"`
	IssuedAt          int64    `json:"iat"`
	NotBefore         int64    `json:"nbf"`
	RawAudience       []string `json:"-"`
}

// Exchange trades an authorization code for tokens.
func (p *OIDCProvider) Exchange(ctx context.Context, code, verifier string) (*OIDCTokens, error) {
	d, err := p.Discover(ctx)
	if err != nil {
		return nil, err
	}
	form := url.Values{}
	form.Set("grant_type", "authorization_code")
	form.Set("code", code)
	if p.RedirectURI != "" {
		form.Set("redirect_uri", p.RedirectURI)
	}
	form.Set("client_id", p.ClientID)
	if p.ClientSecret != "" {
		form.Set("client_secret", p.ClientSecret)
	}
	if p.UsePKCE && verifier != "" {
		form.Set("code_verifier", verifier)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, d.TokenEndpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	res, err := p.client().Do(req)
	if err != nil {
		return nil, fmt.Errorf("OIDC token exchange: %w", err)
	}
	defer res.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("OIDC token exchange: HTTP %d: %s", res.StatusCode, strings.TrimSpace(string(body)))
	}
	var t OIDCTokens
	if err := json.Unmarshal(body, &t); err != nil {
		return nil, fmt.Errorf("OIDC token exchange: %w", err)
	}
	if t.AccessToken == "" && t.IDToken == "" {
		return nil, errors.New("OIDC token exchange returned no tokens")
	}
	return &t, nil
}

type jwk struct {
	Kty string `json:"kty"`
	Kid string `json:"kid"`
	Use string `json:"use"`
	Alg string `json:"alg"`
	N   string `json:"n"`
	E   string `json:"e"`
	Crv string `json:"crv"`
	X   string `json:"x"`
	Y   string `json:"y"`
}

type jwks struct {
	Keys []jwk `json:"keys"`
}

func (p *OIDCProvider) signingKeys(ctx context.Context, d *OIDCDiscovery) (map[string]any, error) {
	p.mu.Lock()
	if p.keys != nil && p.currentTime().Sub(p.keysAt) < time.Hour {
		keys := p.keys
		p.mu.Unlock()
		return keys, nil
	}
	p.mu.Unlock()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, d.JWKSURI, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	res, err := p.client().Do(req)
	if err != nil {
		return nil, fmt.Errorf("OIDC JWKS: %w", err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("OIDC JWKS: HTTP %d", res.StatusCode)
	}
	var set jwks
	if err := json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&set); err != nil {
		return nil, fmt.Errorf("OIDC JWKS: %w", err)
	}
	out := map[string]any{}
	for _, k := range set.Keys {
		if k.Use != "" && k.Use != "sig" {
			continue
		}
		key, err := parseJWK(k)
		if err != nil {
			continue
		}
		if k.Kid != "" {
			out[k.Kid] = key
		}
		out["alg:"+k.Alg] = key
	}
	if len(out) == 0 {
		return nil, errors.New("OIDC JWKS contained no usable keys")
	}
	p.mu.Lock()
	p.keys = out
	p.keysAt = p.currentTime()
	p.mu.Unlock()
	return out, nil
}

func parseJWK(k jwk) (any, error) {
	switch k.Kty {
	case "RSA":
		nb, err := base64.RawURLEncoding.DecodeString(k.N)
		if err != nil {
			return nil, err
		}
		eb, err := base64.RawURLEncoding.DecodeString(k.E)
		if err != nil {
			return nil, err
		}
		e := 0
		for _, b := range eb {
			e = e<<8 | int(b)
		}
		if e < 3 || len(nb) == 0 {
			return nil, errors.New("invalid RSA JWK")
		}
		return &rsa.PublicKey{N: new(big.Int).SetBytes(nb), E: e}, nil
	case "EC":
		if k.Crv != "P-256" && k.Crv != "P-384" && k.Crv != "P-521" {
			return nil, errors.New("unsupported EC curve")
		}
		xb, err := base64.RawURLEncoding.DecodeString(k.X)
		if err != nil {
			return nil, err
		}
		yb, err := base64.RawURLEncoding.DecodeString(k.Y)
		if err != nil {
			return nil, err
		}
		var curve elliptic.Curve
		switch k.Crv {
		case "P-256":
			curve = elliptic.P256()
		case "P-384":
			curve = elliptic.P384()
		default:
			curve = elliptic.P521()
		}
		x, y := new(big.Int).SetBytes(xb), new(big.Int).SetBytes(yb)
		if !curve.IsOnCurve(x, y) {
			return nil, errors.New("EC point is not on curve")
		}
		return &ecdsa.PublicKey{Curve: curve, X: x, Y: y}, nil
	}
	return nil, errors.New("unsupported JWK type")
}

// ValidateIDToken verifies the JWT signature and standard claims. If
// expectedNonce is non-empty, the token's nonce must match.
func (p *OIDCProvider) ValidateIDToken(ctx context.Context, rawToken, expectedNonce string) (*OIDCClaims, error) {
	d, err := p.Discover(ctx)
	if err != nil {
		return nil, err
	}
	parts := strings.Split(rawToken, ".")
	if len(parts) != 3 {
		return nil, errors.New("OIDC ID token is malformed")
	}
	headerBytes, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return nil, errors.New("OIDC ID token header is malformed")
	}
	payloadBytes, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return nil, errors.New("OIDC ID token payload is malformed")
	}
	sig, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil {
		return nil, errors.New("OIDC ID token signature is malformed")
	}
	var header struct {
		Alg string `json:"alg"`
		Kid string `json:"kid"`
	}
	if err := json.Unmarshal(headerBytes, &header); err != nil {
		return nil, errors.New("OIDC ID token header is invalid")
	}
	if header.Alg != "RS256" && header.Alg != "RS384" && header.Alg != "RS512" &&
		header.Alg != "ES256" && header.Alg != "ES384" && header.Alg != "ES512" {
		return nil, fmt.Errorf("OIDC ID token uses unsupported algorithm %q", header.Alg)
	}
	keys, err := p.signingKeys(ctx, d)
	if err != nil {
		return nil, err
	}
	var key any
	if header.Kid != "" {
		if k, ok := keys[header.Kid]; ok {
			key = k
		}
	}
	if key == nil {
		key = keys["alg:"+header.Alg]
	}
	if key == nil {
		return nil, errors.New("OIDC ID token key not found")
	}
	signingInput := []byte(parts[0] + "." + parts[1])
	var hash crypto.Hash
	switch header.Alg {
	case "RS256", "ES256":
		hash = crypto.SHA256
	case "RS384", "ES384":
		hash = crypto.SHA384
	default:
		hash = crypto.SHA512
	}
	h := hash.New()
	h.Write(signingInput)
	digest := h.Sum(nil)
	switch pub := key.(type) {
	case *rsa.PublicKey:
		if !strings.HasPrefix(header.Alg, "RS") {
			return nil, errors.New("OIDC ID token key/algorithm mismatch")
		}
		if err := rsa.VerifyPKCS1v15(pub, hash, digest, sig); err != nil {
			return nil, errors.New("OIDC ID token signature is invalid")
		}
	case *ecdsa.PublicKey:
		if !strings.HasPrefix(header.Alg, "ES") {
			return nil, errors.New("OIDC ID token key/algorithm mismatch")
		}
		size := (pub.Curve.Params().BitSize + 7) / 8
		if len(sig) != 2*size {
			return nil, errors.New("OIDC ID token signature is invalid")
		}
		r := new(big.Int).SetBytes(sig[:size])
		s := new(big.Int).SetBytes(sig[size:])
		if !ecdsa.Verify(pub, digest, r, s) {
			return nil, errors.New("OIDC ID token signature is invalid")
		}
	default:
		return nil, errors.New("OIDC ID token key type is unsupported")
	}
	var rawClaims struct {
		Sub               string          `json:"sub"`
		Email             string          `json:"email"`
		EmailVerified     json.RawMessage `json:"email_verified"`
		Name              string          `json:"name"`
		PreferredUsername string          `json:"preferred_username"`
		Picture           string          `json:"picture"`
		Nonce             string          `json:"nonce"`
		Issuer            string          `json:"iss"`
		Audience          json.RawMessage `json:"aud"`
		ExpiresAt         int64           `json:"exp"`
		IssuedAt          int64           `json:"iat"`
		NotBefore         int64           `json:"nbf"`
	}
	if err := json.Unmarshal(payloadBytes, &rawClaims); err != nil {
		return nil, errors.New("OIDC ID token payload is invalid")
	}
	now := p.currentTime().Unix()
	if rawClaims.ExpiresAt == 0 || now > rawClaims.ExpiresAt+60 {
		return nil, errors.New("OIDC ID token has expired")
	}
	if rawClaims.NotBefore != 0 && now+60 < rawClaims.NotBefore {
		return nil, errors.New("OIDC ID token is not valid yet")
	}
	if rawClaims.Issuer != strings.TrimRight(p.Issuer, "/") {
		return nil, errors.New("OIDC ID token issuer mismatch")
	}
	aud := parseAudience(rawClaims.Audience)
	okAud := false
	for _, a := range aud {
		if a == p.ClientID {
			okAud = true
		}
	}
	if !okAud {
		return nil, errors.New("OIDC ID token audience mismatch")
	}
	if expectedNonce != "" {
		if subtle.ConstantTimeCompare([]byte(rawClaims.Nonce), []byte(expectedNonce)) != 1 {
			return nil, errors.New("OIDC ID token nonce mismatch")
		}
	}
	if rawClaims.Sub == "" {
		return nil, errors.New("OIDC ID token is missing sub")
	}
	emailVerified := false
	var b bool
	if err := json.Unmarshal(rawClaims.EmailVerified, &b); err == nil {
		emailVerified = b
	} else {
		var s string
		if err := json.Unmarshal(rawClaims.EmailVerified, &s); err == nil && strings.EqualFold(s, "true") {
			emailVerified = true
		}
	}
	return &OIDCClaims{
		Sub: rawClaims.Sub, Email: rawClaims.Email, EmailVerified: emailVerified,
		Name: rawClaims.Name, PreferredUsername: rawClaims.PreferredUsername, Picture: rawClaims.Picture,
		Nonce: rawClaims.Nonce, Issuer: rawClaims.Issuer, Audience: rawClaims.Audience,
		ExpiresAt: rawClaims.ExpiresAt, IssuedAt: rawClaims.IssuedAt, NotBefore: rawClaims.NotBefore,
		RawAudience: aud,
	}, nil
}

func parseAudience(raw json.RawMessage) []string {
	if len(raw) == 0 {
		return nil
	}
	var one string
	if err := json.Unmarshal(raw, &one); err == nil {
		return []string{one}
	}
	var many []string
	if err := json.Unmarshal(raw, &many); err == nil {
		return many
	}
	return nil
}

// UserInfo calls the provider's userinfo endpoint with a bearer token.
func (p *OIDCProvider) UserInfo(ctx context.Context, accessToken string) (map[string]any, error) {
	d, err := p.Discover(ctx)
	if err != nil {
		return nil, err
	}
	if d.UserinfoEndpoint == "" {
		return nil, errors.New("OIDC provider has no userinfo endpoint")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, d.UserinfoEndpoint, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+accessToken)
	req.Header.Set("Accept", "application/json")
	res, err := p.client().Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("OIDC userinfo: HTTP %d", res.StatusCode)
	}
	var out map[string]any
	if err := json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&out); err != nil {
		return nil, err
	}
	return out, nil
}
