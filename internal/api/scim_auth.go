package api

import (
	"crypto/subtle"
	"encoding/json"
	"net/http"
	"strings"

	"github.com/neurorune/itsaplan/internal/security"
)

// SCIM provisioning is machine-to-machine: every /scim/v2 request must carry
// the bearer token an instance admin generated. Tokens are stored hashed
// (`scim:tokens` entries or `scim:token:hash`); the older plaintext
// `scim:token` is still accepted so an existing setup keeps working.

type scimTokenEntry struct {
	Hash string `json:"hash"`
}

func (s *Server) requireSCIM(r *http.Request) bool {
	header := strings.TrimSpace(r.Header.Get("Authorization"))
	if len(header) < 7 || !strings.EqualFold(header[:6], "Bearer") || header[6] != ' ' {
		return false
	}
	token := strings.TrimSpace(header[7:])
	if token == "" {
		return false
	}
	hash := security.HashToken(token)
	if raw, err := s.Store.Setting(r.Context(), "scim:tokens"); err == nil && len(raw) > 0 {
		var entries []scimTokenEntry
		if json.Unmarshal(raw, &entries) == nil {
			for _, e := range entries {
				if subtle.ConstantTimeCompare([]byte(hash), []byte(e.Hash)) == 1 {
					return true
				}
			}
		}
	}
	if raw, err := s.Store.Setting(r.Context(), "scim:token:hash"); err == nil && len(raw) > 0 {
		var stored string
		if json.Unmarshal(raw, &stored) == nil && stored != "" && subtle.ConstantTimeCompare([]byte(hash), []byte(stored)) == 1 {
			return true
		}
	}
	if raw, err := s.Store.Setting(r.Context(), "scim:token"); err == nil && len(raw) > 0 {
		var legacy string
		if json.Unmarshal(raw, &legacy) == nil && legacy != "" && subtle.ConstantTimeCompare([]byte(token), []byte(legacy)) == 1 {
			return true
		}
	}
	return false
}

func (s *Server) scimOnly(next handlerFunc) handlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		if !s.requireSCIM(r) {
			w.Header().Set("WWW-Authenticate", `Bearer realm="scim"`)
			return statusErr(http.StatusUnauthorized, "Invalid or missing SCIM bearer token")
		}
		return next(w, r)
	}
}
