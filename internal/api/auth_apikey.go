package api

import (
	"net/http"
	"strings"
	"time"

	"github.com/neurorune/itsaplan/internal/auth"
	"github.com/neurorune/itsaplan/internal/security"
	"github.com/neurorune/itsaplan/internal/store"
)

const (
	apiKeyDefaultExpiresIn = 90 * 24 * 3600
	apiKeyMaxExpiresInDays = 365
)

func (s *Server) registerAuthAPIKeys(mux *http.ServeMux) {
	mux.HandleFunc("POST /auth/api-key/create", s.h(s.authCreateAPIKey))
	mux.HandleFunc("GET /auth/api-key/list", s.h(s.authListAPIKeys))
	mux.HandleFunc("POST /auth/api-key/list", s.h(s.authListAPIKeys))
	mux.HandleFunc("GET /auth/api-key/get", s.h(s.authGetAPIKey))
	mux.HandleFunc("POST /auth/api-key/get", s.h(s.authGetAPIKey))
	mux.HandleFunc("POST /auth/api-key/delete", s.h(s.authDeleteAPIKey))
	mux.HandleFunc("POST /auth/api-key/update", s.h(s.authUpdateAPIKey))
}

// requireSessionUser rejects API-key authenticated callers: a key cannot
// manage the keys of its own account.
func (s *Server) requireSessionUser(w http.ResponseWriter, r *http.Request) (*store.User, bool) {
	u, err := s.requireUser(r)
	if err != nil {
		baError(w, http.StatusUnauthorized, "UNAUTHORIZED", "Sign in to manage API keys")
		return nil, false
	}
	if auth.SessionFrom(r.Context()) == nil &&
		(strings.TrimSpace(r.Header.Get("X-API-Key")) != "" || strings.HasPrefix(r.Header.Get("Authorization"), "Bearer ")) {
		baError(w, http.StatusForbidden, "API_KEY_NOT_ALLOWED", "An API key cannot manage the account. Sign in to do this.")
		return nil, false
	}
	return u, true
}

func apiKeyPayload(k store.APIKey, key string) map[string]any {
	out := map[string]any{
		"id": k.ID, "userId": k.UserID, "name": k.Name, "start": k.Prefix,
		"prefix": k.Prefix, "createdAt": k.CreatedAt, "updatedAt": k.CreatedAt,
		"expiresAt": k.ExpiresAt, "enabled": true,
	}
	if key != "" {
		out["key"] = key
	}
	return out
}

func (s *Server) authCreateAPIKey(w http.ResponseWriter, r *http.Request) error {
	u, ok := s.requireSessionUser(w, r)
	if !ok {
		return nil
	}
	var in struct {
		Name      string   `json:"name"`
		ExpiresIn *float64 `json:"expiresIn"`
	}
	if err := decodeOptionalJSON(r, &in); err != nil {
		baError(w, http.StatusBadRequest, "INVALID_JSON", "Invalid JSON body")
		return nil
	}
	name := strings.TrimSpace(in.Name)
	if name == "" {
		baError(w, http.StatusBadRequest, "INVALID_NAME", "Name the key")
		return nil
	}
	expiresSec := float64(apiKeyDefaultExpiresIn)
	if in.ExpiresIn != nil {
		maxSec := float64(apiKeyMaxExpiresInDays) * 24 * 3600
		if *in.ExpiresIn <= 0 || *in.ExpiresIn > maxSec {
			baError(w, http.StatusBadRequest, "INVALID_EXPIRES_IN", "Key lifetime must be at most 365 days")
			return nil
		}
		expiresSec = *in.ExpiresIn
	}
	expires := time.Now().Add(time.Duration(expiresSec) * time.Second)
	secret := "itp_" + security.Token(48)
	prefix := secret[:8]
	id := security.NewID()
	if err := s.Store.CreateAPIKey(r.Context(), id, u.ID, name, prefix, security.HashToken(secret), &expires); err != nil {
		return err
	}
	k, err := s.Store.APIKeyByID(r.Context(), id, u.ID)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, apiKeyPayload(*k, secret))
	return nil
}

func (s *Server) authListAPIKeys(w http.ResponseWriter, r *http.Request) error {
	u, ok := s.requireSessionUser(w, r)
	if !ok {
		return nil
	}
	keys, err := s.Store.ListAPIKeys(r.Context(), u.ID)
	if err != nil {
		return err
	}
	list := make([]map[string]any, 0, len(keys))
	for _, k := range keys {
		list = append(list, apiKeyPayload(k, ""))
	}
	pageSize := len(list)
	if pageSize < 10 {
		pageSize = 10
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"apiKeys": list, "total": len(list), "page": 1, "pageSize": pageSize, "totalPages": 1,
	})
	return nil
}

func (s *Server) authGetAPIKey(w http.ResponseWriter, r *http.Request) error {
	u, ok := s.requireSessionUser(w, r)
	if !ok {
		return nil
	}
	id := r.URL.Query().Get("keyId")
	if id == "" {
		id = r.URL.Query().Get("id")
	}
	if id == "" && r.Method == http.MethodPost {
		var in struct {
			KeyID string `json:"keyId"`
			ID    string `json:"id"`
		}
		_ = decodeOptionalJSON(r, &in)
		id = pickAPIKeyString(in.KeyID, in.ID)
	}
	if id == "" {
		baError(w, http.StatusBadRequest, "INVALID_KEY_ID", "keyId is required")
		return nil
	}
	k, err := s.Store.APIKeyByID(r.Context(), id, u.ID)
	if err != nil {
		baError(w, http.StatusNotFound, "API_KEY_NOT_FOUND", "API key not found")
		return nil
	}
	writeJSON(w, http.StatusOK, apiKeyPayload(*k, ""))
	return nil
}

func (s *Server) authDeleteAPIKey(w http.ResponseWriter, r *http.Request) error {
	u, ok := s.requireSessionUser(w, r)
	if !ok {
		return nil
	}
	var in struct {
		KeyID string `json:"keyId"`
		ID    string `json:"id"`
	}
	if err := decodeOptionalJSON(r, &in); err != nil {
		baError(w, http.StatusBadRequest, "INVALID_JSON", "Invalid JSON body")
		return nil
	}
	id := pickAPIKeyString(in.KeyID, in.ID)
	if id == "" {
		baError(w, http.StatusBadRequest, "INVALID_KEY_ID", "keyId is required")
		return nil
	}
	if _, err := s.Store.APIKeyByID(r.Context(), id, u.ID); err != nil {
		baError(w, http.StatusNotFound, "API_KEY_NOT_FOUND", "API key not found")
		return nil
	}
	if err := s.Store.DeleteAPIKey(r.Context(), id, u.ID); err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, map[string]any{"success": true})
	return nil
}

func (s *Server) authUpdateAPIKey(w http.ResponseWriter, r *http.Request) error {
	u, ok := s.requireSessionUser(w, r)
	if !ok {
		return nil
	}
	var raw map[string]any
	if err := decodeOptionalJSON(r, &raw); err != nil {
		baError(w, http.StatusBadRequest, "INVALID_JSON", "Invalid JSON body")
		return nil
	}
	if _, has := raw["expiresIn"]; has {
		baError(w, http.StatusForbidden, "API_KEY_EXPIRY_IMMUTABLE", "The expiry of an API key cannot be changed. Create a new key instead.")
		return nil
	}
	id := pickAPIKeyString(apiKeyString(raw["keyId"]), apiKeyString(raw["id"]))
	if id == "" {
		baError(w, http.StatusBadRequest, "INVALID_KEY_ID", "keyId is required")
		return nil
	}
	if name := strings.TrimSpace(apiKeyString(raw["name"])); name != "" {
		if err := s.Store.UpdateAPIKeyName(r.Context(), id, u.ID, name); err != nil {
			baError(w, http.StatusNotFound, "API_KEY_NOT_FOUND", "API key not found")
			return nil
		}
	}
	k, err := s.Store.APIKeyByID(r.Context(), id, u.ID)
	if err != nil {
		baError(w, http.StatusNotFound, "API_KEY_NOT_FOUND", "API key not found")
		return nil
	}
	writeJSON(w, http.StatusOK, apiKeyPayload(*k, ""))
	return nil
}

// pickAPIKeyString returns the first trimmed non-empty value.
func pickAPIKeyString(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

func apiKeyString(v any) string {
	s, _ := v.(string)
	return s
}
