package auth

import (
	"encoding/json"
	"strings"

	"github.com/neurorune/itsaplan/internal/config"
)

// OIDCSettings is the effective single-sign-on configuration: environment
// defaults overlaid with the runtime god:oidc-settings row managed in the UI.
// Runtime settings win when present so an admin can enable, relabel or rotate
// credentials without redeploying.
type OIDCSettings struct {
	DiscoveryURL string
	Issuer       string
	ClientID     string
	ClientSecret string
	Label        string
	Scopes       []string
	UsePKCE      bool
	Enabled      bool
}

// NormalizeOIDCIssuer accepts either an issuer URL or a full discovery URL and
// returns the issuer base used for discovery and ID-token issuer checks.
func NormalizeOIDCIssuer(raw string) string {
	v := strings.TrimSpace(raw)
	v = strings.TrimSuffix(v, "/")
	v = strings.TrimSuffix(v, "/.well-known/openid-configuration")
	return strings.TrimSuffix(v, "/")
}

func oidcString(m map[string]any, keys ...string) string {
	for _, k := range keys {
		if v, ok := m[k].(string); ok && strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

func oidcScopes(v any) []string {
	var out []string
	switch t := v.(type) {
	case []any:
		for _, item := range t {
			if s, ok := item.(string); ok && strings.TrimSpace(s) != "" {
				out = append(out, strings.TrimSpace(s))
			}
		}
	case []string:
		for _, s := range t {
			if strings.TrimSpace(s) != "" {
				out = append(out, strings.TrimSpace(s))
			}
		}
	case string:
		for _, s := range strings.FieldsFunc(t, func(r rune) bool { return r == ',' || r == ' ' }) {
			if s = strings.TrimSpace(s); s != "" {
				out = append(out, s)
			}
		}
	}
	return out
}

// LoadOIDCSettings merges cfg with the raw JSON value of god:oidc-settings.
func LoadOIDCSettings(cfg *config.Config, raw []byte) OIDCSettings {
	o := OIDCSettings{
		DiscoveryURL: cfg.OIDCIssuer,
		Issuer:       NormalizeOIDCIssuer(cfg.OIDCIssuer),
		ClientID:     strings.TrimSpace(cfg.OIDCClientID),
		ClientSecret: strings.TrimSpace(cfg.OIDCClientSecret),
		Label:        strings.TrimSpace(cfg.OIDCName),
		Scopes:       append([]string(nil), cfg.OIDCScopes...),
		UsePKCE:      cfg.OIDCUsePKCE,
		Enabled:      NormalizeOIDCIssuer(cfg.OIDCIssuer) != "",
	}
	if len(cfg.OIDCScopes) == 0 {
		o.Scopes = []string{"openid", "profile", "email"}
	}
	explicitEnabled := false
	if len(raw) > 0 {
		var m map[string]any
		if json.Unmarshal(raw, &m) == nil {
			if v := oidcString(m, "discoveryUrl", "discoveryURL", "issuer", "issuerUrl"); v != "" {
				o.DiscoveryURL = v
			}
			if v := oidcString(m, "clientId", "clientID"); v != "" {
				o.ClientID = v
			}
			if v := oidcString(m, "clientSecret"); v != "" {
				o.ClientSecret = v
			}
			if v := oidcString(m, "label", "name", "displayName"); v != "" {
				o.Label = v
			}
			if v, ok := m["scopes"]; ok {
				if scopes := oidcScopes(v); len(scopes) > 0 {
					o.Scopes = scopes
				}
			}
			if v, ok := m["enabled"].(bool); ok {
				o.Enabled = v
				explicitEnabled = true
			}
			if v, ok := m["pkce"].(bool); ok {
				o.UsePKCE = v
			} else if v, ok := m["usePKCE"].(bool); ok {
				o.UsePKCE = v
			}
		}
	}
	o.Issuer = NormalizeOIDCIssuer(o.DiscoveryURL)
	if o.Label == "" {
		o.Label = "Single sign-on"
	}
	if !explicitEnabled {
		o.Enabled = o.Issuer != ""
	}
	return o
}

// Available reports whether the sign-in button can actually complete a flow.
func (o OIDCSettings) Available() bool {
	return o.Enabled && o.Issuer != "" && o.ClientID != ""
}

// Provider builds a provider for one request. redirectURI must be the exact
// callback registered with the identity provider.
func (o OIDCSettings) Provider(redirectURI string) *OIDCProvider {
	return NewOIDC(o.Issuer, o.ClientID, o.ClientSecret, o.Scopes, o.UsePKCE, redirectURI)
}
