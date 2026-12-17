package api

import (
	"crypto/subtle"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/neurorune/itsaplan/internal/security"
	"github.com/neurorune/itsaplan/internal/store"
)

const (
	scimContentType    = "application/scim+json"
	scimUserSchema     = "urn:ietf:params:scim:schemas:core:2.0:User"
	scimGroupSchema    = "urn:ietf:params:scim:schemas:core:2.0:Group"
	scimListSchema     = "urn:ietf:params:scim:api:messages:2.0:ListResponse"
	scimErrorSchema    = "urn:ietf:params:scim:api:messages:2.0:Error"
	scimPatchSchema    = "urn:ietf:params:scim:api:messages:2.0:PatchOp"
	scimSvcConfig      = "urn:ietf:params:scim:schemas:core:2.0:ServiceProviderConfig"
	scimResourceType   = "urn:ietf:params:scim:schemas:core:2.0:ResourceType"
	scimSchemaSchema   = "urn:ietf:params:scim:schemas:core:2.0:Schema"
	scimTokenListKey   = "scim:tokens"
	scimTokenHashKey   = "scim:token:hash"
	scimLegacyTokenKey = "scim:token"
)

type scimProvider struct {
	WorkspaceID *int
}

type scimBearerToken struct {
	Hash        string    `json:"hash"`
	WorkspaceID *int      `json:"workspaceId,omitempty"`
	CreatedAt   time.Time `json:"createdAt"`
}

func (s *Server) scimBaseURL() string {
	base := strings.TrimRight(s.Cfg.APIURL, "/")
	if base == "" {
		base = strings.TrimRight(s.Cfg.AppURL, "/")
	}
	return base + "/scim/v2"
}

func writeSCIM(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", scimContentType)
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	if v != nil {
		enc := json.NewEncoder(w)
		enc.SetEscapeHTML(false)
		_ = enc.Encode(v)
	}
}

func scimErrorBody(status int, scimType, detail string) map[string]any {
	body := map[string]any{
		"schemas": []string{scimErrorSchema},
		"status":  strconv.Itoa(status),
		"detail":  detail,
	}
	if scimType != "" {
		body["scimType"] = scimType
	}
	return body
}

func (s *Server) scimFail(w http.ResponseWriter, status int, scimType, detail string) error {
	if status == http.StatusUnauthorized {
		w.Header().Set("WWW-Authenticate", `Bearer realm="scim"`)
	}
	writeSCIM(w, status, scimErrorBody(status, scimType, detail))
	return nil
}

func (s *Server) scimTokenEntries(r *http.Request) []scimBearerToken {
	out := []scimBearerToken{}
	if raw, err := s.Store.Setting(r.Context(), scimTokenListKey); err == nil && len(raw) > 0 {
		_ = json.Unmarshal(raw, &out)
	}
	if raw, err := s.Store.Setting(r.Context(), scimTokenHashKey); err == nil && len(raw) > 0 {
		var hash string
		if json.Unmarshal(raw, &hash) == nil && hash != "" {
			found := false
			for _, e := range out {
				if e.WorkspaceID == nil && e.Hash == hash {
					found = true
				}
			}
			if !found {
				out = append(out, scimBearerToken{Hash: hash})
			}
		}
	}
	return out
}

func (s *Server) verifyScimBearer(r *http.Request) *scimProvider {
	auth := strings.TrimSpace(r.Header.Get("Authorization"))
	if len(auth) < 7 || !strings.EqualFold(auth[:6], "Bearer") || auth[6] != ' ' {
		return nil
	}
	token := strings.TrimSpace(auth[7:])
	if token == "" {
		return nil
	}
	hash := security.HashToken(token)
	entries := s.scimTokenEntries(r)
	matched := (*scimBearerToken)(nil)
	for i := range entries {
		if subtle.ConstantTimeCompare([]byte(hash), []byte(entries[i].Hash)) == 1 {
			matched = &entries[i]
		}
	}
	if matched == nil {
		// Accept a legacy plaintext token stored before hashing was introduced.
		if raw, err := s.Store.Setting(r.Context(), scimLegacyTokenKey); err == nil && len(raw) > 0 {
			var legacy string
			if json.Unmarshal(raw, &legacy) == nil && legacy != "" && subtle.ConstantTimeCompare([]byte(token), []byte(legacy)) == 1 {
				matched = &scimBearerToken{}
			}
		}
	}
	if matched == nil {
		return nil
	}
	return &scimProvider{WorkspaceID: matched.WorkspaceID}
}

func (s *Server) scimAuth(w http.ResponseWriter, r *http.Request) (*scimProvider, bool) {
	p := s.verifyScimBearer(r)
	if p == nil {
		_ = s.scimFail(w, http.StatusUnauthorized, "", "Invalid or missing SCIM bearer token")
		return nil, false
	}
	return p, true
}

// StoreScimToken generates a new SCIM bearer token, records only its hash and
// returns the plaintext once. WorkspaceID nil creates an instance-wide token.
func (s *Server) StoreScimToken(r *http.Request, workspaceID *int) (string, error) {
	token := "scim_" + security.Token(24)
	hash := security.HashToken(token)
	entries := []scimBearerToken{}
	if raw, err := s.Store.Setting(r.Context(), scimTokenListKey); err == nil && len(raw) > 0 {
		_ = json.Unmarshal(raw, &entries)
	}
	entries = append(entries, scimBearerToken{Hash: hash, WorkspaceID: workspaceID, CreatedAt: time.Now().UTC()})
	if err := s.Store.SetSetting(r.Context(), scimTokenListKey, entries); err != nil {
		return "", err
	}
	if workspaceID == nil {
		if err := s.Store.SetSetting(r.Context(), scimTokenHashKey, hash); err != nil {
			return "", err
		}
		// Clear the old plaintext copy so the secret is not left at rest.
		_ = s.Store.SetSetting(r.Context(), scimLegacyTokenKey, "")
	}
	return token, nil
}

func (s *Server) readSCIMDoc(r *http.Request) (map[string]any, error) {
	body, err := io.ReadAll(io.LimitReader(r.Body, 4<<20))
	if err != nil {
		return nil, errors.New("could not read request body")
	}
	var doc map[string]any
	if err := json.Unmarshal(body, &doc); err != nil || doc == nil {
		return nil, errors.New("A JSON object body is required")
	}
	return doc, nil
}

func scimAsString(v any, what string) (string, bool) {
	if s, ok := v.(string); ok && strings.TrimSpace(s) != "" {
		return strings.TrimSpace(s), true
	}
	return "", false
}

func scimAsBool(v any) (bool, bool) {
	switch x := v.(type) {
	case bool:
		return x, true
	case string:
		return strings.EqualFold(strings.TrimSpace(x), "true"), true
	}
	return false, false
}

func scimEmailFromDoc(doc map[string]any) (string, bool) {
	if raw, ok := doc["emails"]; ok && raw != nil {
		entries := []any{raw}
		if list, ok := raw.([]any); ok {
			entries = list
		}
		var first string
		for _, entry := range entries {
			var value string
			var primary bool
			switch e := entry.(type) {
			case string:
				value = e
			case map[string]any:
				value, _ = e["value"].(string)
				primary, _ = e["primary"].(bool)
			}
			value = strings.TrimSpace(value)
			if value == "" {
				continue
			}
			if first == "" {
				first = value
			}
			if primary {
				return value, true
			}
		}
		if first != "" {
			return first, true
		}
		return "", false
	}
	if u, ok := scimAsString(doc["userName"], "userName"); ok && strings.Contains(u, "@") {
		return u, true
	}
	return "", false
}

func scimNameFromDoc(doc map[string]any, fallback string) string {
	if name, ok := doc["name"].(map[string]any); ok {
		if f, ok := scimAsString(name["formatted"], "name"); ok {
			return f
		}
		parts := []string{}
		if g, ok := scimAsString(name["givenName"], "givenName"); ok {
			parts = append(parts, g)
		}
		if f, ok := scimAsString(name["familyName"], "familyName"); ok {
			parts = append(parts, f)
		}
		if len(parts) > 0 {
			return strings.Join(parts, " ")
		}
	}
	if d, ok := scimAsString(doc["displayName"], "displayName"); ok {
		return d
	}
	return fallback
}

func scimSplitName(name string) (string, string) {
	name = strings.TrimSpace(name)
	if i := strings.IndexByte(name, ' '); i >= 0 {
		return name[:i], strings.TrimSpace(name[i+1:])
	}
	return name, ""
}

func (s *Server) scimUserDTO(u store.ScimUserRecord) map[string]any {
	given, family := scimSplitName(u.Name)
	out := map[string]any{
		"schemas":     []string{scimUserSchema},
		"id":          u.ID,
		"userName":    u.Email,
		"name":        map[string]any{"givenName": given, "familyName": family, "formatted": u.Name},
		"displayName": u.Name,
		"emails":      []map[string]any{{"value": u.Email, "primary": true, "type": "work"}},
		"active":      u.Active,
		"meta": map[string]any{
			"resourceType": "User",
			"created":      u.CreatedAt,
			"lastModified": u.UpdatedAt,
			"location":     s.scimBaseURL() + "/Users/" + u.ID,
		},
	}
	if u.ExternalID != nil && *u.ExternalID != "" {
		out["externalId"] = *u.ExternalID
	}
	return out
}

func (s *Server) scimGroupDTO(g store.ScimGroupRow) map[string]any {
	members := make([]map[string]any, 0, len(g.Members))
	for _, m := range g.Members {
		members = append(members, map[string]any{
			"value":   m.UserID,
			"display": m.Name,
			"$ref":    s.scimBaseURL() + "/Users/" + m.UserID,
		})
	}
	out := map[string]any{
		"schemas":     []string{scimGroupSchema},
		"id":          g.ID,
		"displayName": g.DisplayName,
		"members":     members,
		"meta": map[string]any{
			"resourceType": "Group",
			"created":      g.CreatedAt,
			"lastModified": g.UpdatedAt,
			"location":     s.scimBaseURL() + "/Groups/" + g.ID,
		},
	}
	if g.ExternalID != nil && *g.ExternalID != "" {
		out["externalId"] = *g.ExternalID
	}
	return out
}

func scimListResponse(resources []any, total, startIndex int) map[string]any {
	return map[string]any{
		"schemas":      []string{scimListSchema},
		"totalResults": total,
		"startIndex":   startIndex,
		"itemsPerPage": len(resources),
		"Resources":    resources,
	}
}

var scimEqFilter = regexp.MustCompile(`^\s*([\w.]+)\s+eq\s+"((?:[^"\\]|\\.)*)"\s*$`)

func parseScimFilter(raw string, allowed []string) (string, string, int, string) {
	if strings.TrimSpace(raw) == "" {
		return "", "", 0, ""
	}
	m := scimEqFilter.FindStringSubmatch(raw)
	if m == nil {
		return "", "", http.StatusBadRequest, `Only '<attribute> eq "<value>"' filters are supported`
	}
	attr := strings.ToLower(m[1])
	ok := false
	for _, a := range allowed {
		if strings.ToLower(a) == attr {
			ok = true
			break
		}
	}
	if !ok {
		return "", "", http.StatusBadRequest, "Filtering on '" + m[1] + "' is not supported. Supported: " + strings.Join(allowed, ", ")
	}
	value := strings.ReplaceAll(m[2], `\"`, `"`)
	value = strings.ReplaceAll(value, `\\`, `\`)
	return attr, value, 0, ""
}

func scimPage(r *http.Request) (int, int) {
	start := 1
	count := 100
	if v := r.URL.Query().Get("startIndex"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			start = n
		}
	}
	if v := r.URL.Query().Get("count"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n >= 0 {
			count = n
		}
	}
	if count > 200 {
		count = 200
	}
	return start, count
}

func scimMemberIDs(v any) ([]string, bool) {
	if v == nil {
		return []string{}, true
	}
	list, ok := v.([]any)
	if !ok {
		list = []any{v}
	}
	out := []string{}
	for _, entry := range list {
		switch e := entry.(type) {
		case string:
			if strings.TrimSpace(e) != "" {
				out = append(out, strings.TrimSpace(e))
			}
		case map[string]any:
			if id, ok := scimAsString(e["value"], "member id"); ok {
				out = append(out, id)
			}
		}
	}
	return out, true
}

func (s *Server) scimVisibleGroup(r *http.Request, p *scimProvider, id string) (*store.ScimGroupRow, error) {
	g, err := s.Store.ScimGroupByID(r.Context(), id)
	if err != nil {
		return nil, store.ErrNotFound
	}
	if p.WorkspaceID == nil {
		if g.WorkspaceID != nil {
			return nil, store.ErrNotFound
		}
	} else if g.WorkspaceID == nil || *g.WorkspaceID != *p.WorkspaceID {
		return nil, store.ErrNotFound
	}
	return g, nil
}

type scimPatchOp struct {
	Op    string
	Path  string
	Value any
}

func parseScimPatch(doc map[string]any) ([]scimPatchOp, error) {
	schemas, _ := doc["schemas"].([]any)
	okSchema := false
	for _, sc := range schemas {
		if v, ok := sc.(string); ok && v == scimPatchSchema {
			okSchema = true
		}
	}
	if !okSchema {
		return nil, errors.New("Body must carry the " + scimPatchSchema + " schema")
	}
	rawOps, ok := doc["Operations"].([]any)
	if !ok {
		return nil, errors.New("Body must carry an Operations array")
	}
	out := []scimPatchOp{}
	for _, raw := range rawOps {
		entry, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		op := strings.ToLower(strings.TrimSpace(stringValue(entry["op"])))
		if op != "add" && op != "replace" && op != "remove" {
			return nil, errors.New("Unsupported operation '" + stringValue(entry["op"]) + "'")
		}
		path := stringValue(entry["path"])
		value, hasValue := entry["value"]
		if path == "" && op != "remove" && hasValue {
			if obj, ok := value.(map[string]any); ok {
				for k, v := range obj {
					out = append(out, scimPatchOp{Op: op, Path: k, Value: v})
				}
				continue
			}
		}
		if path == "" {
			return nil, errors.New("Operation '" + op + "' needs a path")
		}
		out = append(out, scimPatchOp{Op: op, Path: path, Value: value})
	}
	return out, nil
}

func stringValue(v any) string {
	if s, ok := v.(string); ok {
		return s
	}
	return ""
}

var scimMemberPathFilter = regexp.MustCompile(`(?i)^members\[(.+)]$`)
var scimValueEq = regexp.MustCompile(`(?i)value\s+eq\s+"((?:[^"\\]|\\.)*)"`)

func scimMemberFilterIDs(path string) []string {
	if m := scimMemberPathFilter.FindStringSubmatch(strings.TrimSpace(path)); m != nil {
		matches := scimValueEq.FindAllStringSubmatch(m[1], -1)
		out := []string{}
		for _, mm := range matches {
			out = append(out, strings.ReplaceAll(mm[1], `\"`, `"`))
		}
		return out
	}
	if i := strings.Index(strings.ToLower(path), "value eq"); i >= 0 {
		matches := scimValueEq.FindAllStringSubmatch(path[i:], -1)
		out := []string{}
		for _, mm := range matches {
			out = append(out, strings.ReplaceAll(mm[1], `\"`, `"`))
		}
		return out
	}
	return nil
}

// ---------------- discovery ----------------

func (s *Server) scimV2ServiceProviderConfig(w http.ResponseWriter, r *http.Request) error {
	if _, ok := s.scimAuth(w, r); !ok {
		return nil
	}
	writeSCIM(w, http.StatusOK, map[string]any{
		"schemas":          []string{scimSvcConfig},
		"documentationUri": "https://datatracker.ietf.org/doc/html/rfc7644",
		"patch":            map[string]any{"supported": true},
		"bulk":             map[string]any{"supported": false, "maxOperations": 0, "maxPayloadSize": 0},
		"filter":           map[string]any{"supported": true, "maxResults": 200},
		"changePassword":   map[string]any{"supported": false},
		"sort":             map[string]any{"supported": false},
		"etag":             map[string]any{"supported": false},
		"authenticationSchemes": []map[string]any{{
			"type": "oauthbearertoken", "name": "OAuth Bearer Token",
			"description": "Authentication with the workspace SCIM token, generated in the workspace settings.",
			"specUri":     "https://datatracker.ietf.org/doc/html/rfc6750", "primary": true,
		}},
		"meta": map[string]any{"resourceType": "ServiceProviderConfig",
			"location": s.scimBaseURL() + "/ServiceProviderConfig"},
	})
	return nil
}

func (s *Server) scimResourceTypeList() []map[string]any {
	base := s.scimBaseURL()
	return []map[string]any{
		{
			"schemas": []string{scimResourceType}, "id": "User", "name": "User", "endpoint": "/Users",
			"description": "An account on this instance.", "schema": scimUserSchema,
			"schemaExtensions": []any{},
			"meta":             map[string]any{"resourceType": "ResourceType", "location": base + "/ResourceTypes/User"},
		},
		{
			"schemas": []string{scimResourceType}, "id": "Group", "name": "Group", "endpoint": "/Groups",
			"description": "A group of accounts. What it grants is configured in the workspace settings.",
			"schema":      scimGroupSchema, "schemaExtensions": []any{},
			"meta": map[string]any{"resourceType": "ResourceType", "location": base + "/ResourceTypes/Group"},
		},
	}
}

func (s *Server) scimV2ResourceTypes(w http.ResponseWriter, r *http.Request) error {
	if _, ok := s.scimAuth(w, r); !ok {
		return nil
	}
	types := s.scimResourceTypeList()
	writeSCIM(w, http.StatusOK, scimListResponse(toAnySlice(types), len(types), 1))
	return nil
}

func (s *Server) scimV2ResourceType(w http.ResponseWriter, r *http.Request) error {
	if _, ok := s.scimAuth(w, r); !ok {
		return nil
	}
	id := r.PathValue("id")
	for _, rt := range s.scimResourceTypeList() {
		if rt["id"] == id {
			writeSCIM(w, http.StatusOK, rt)
			return nil
		}
	}
	return s.scimFail(w, http.StatusNotFound, "", "Resource type '"+id+"' not found")
}

func toAnySlice[T any](in []T) []any {
	out := make([]any, 0, len(in))
	for _, v := range in {
		out = append(out, v)
	}
	return out
}

func scimAttr(name, typ string, multi, required bool, uniqueness string, sub []any) map[string]any {
	if typ == "" {
		typ = "string"
	}
	if uniqueness == "" {
		uniqueness = "none"
	}
	a := map[string]any{
		"name": name, "type": typ, "multiValued": multi, "required": required,
		"caseExact": false, "mutability": "readWrite", "returned": "default", "uniqueness": uniqueness,
	}
	if sub != nil {
		a["subAttributes"] = sub
	}
	return a
}

func (s *Server) scimSchemasContent() []map[string]any {
	base := s.scimBaseURL()
	return []map[string]any{
		{
			"id": scimUserSchema, "name": "User", "description": "An account on this instance.",
			"schemas": []string{scimSchemaSchema},
			"attributes": []any{
				scimAttr("userName", "string", false, true, "server", nil),
				scimAttr("name", "complex", false, false, "none", []any{
					scimAttr("formatted", "string", false, false, "none", nil),
					scimAttr("givenName", "string", false, false, "none", nil),
					scimAttr("familyName", "string", false, false, "none", nil),
				}),
				scimAttr("displayName", "string", false, false, "none", nil),
				scimAttr("emails", "complex", true, false, "none", []any{
					scimAttr("value", "string", false, false, "none", nil),
					scimAttr("type", "string", false, false, "none", nil),
					scimAttr("primary", "boolean", false, false, "none", nil),
				}),
				scimAttr("active", "boolean", false, false, "none", nil),
			},
			"meta": map[string]any{"resourceType": "Schema", "location": base + "/Schemas/" + scimUserSchema},
		},
		{
			"id": scimGroupSchema, "name": "Group",
			"description": "A group of accounts. What it grants is configured in the workspace settings.",
			"schemas":     []string{scimSchemaSchema},
			"attributes": []any{
				scimAttr("displayName", "string", false, true, "server", nil),
				scimAttr("members", "complex", true, false, "none", []any{
					scimAttr("value", "string", false, false, "none", nil),
					scimAttr("display", "string", false, false, "none", nil),
				}),
			},
			"meta": map[string]any{"resourceType": "Schema", "location": base + "/Schemas/" + scimGroupSchema},
		},
	}
}

func (s *Server) scimV2Schemas(w http.ResponseWriter, r *http.Request) error {
	if _, ok := s.scimAuth(w, r); !ok {
		return nil
	}
	schemas := s.scimSchemasContent()
	writeSCIM(w, http.StatusOK, scimListResponse(toAnySlice(schemas), len(schemas), 1))
	return nil
}

func (s *Server) scimV2Schema(w http.ResponseWriter, r *http.Request) error {
	if _, ok := s.scimAuth(w, r); !ok {
		return nil
	}
	id := r.PathValue("id")
	for _, sc := range s.scimSchemasContent() {
		if sc["id"] == id {
			writeSCIM(w, http.StatusOK, sc)
			return nil
		}
	}
	return s.scimFail(w, http.StatusNotFound, "", "Schema '"+id+"' not found")
}

// ---------------- users ----------------

func (s *Server) scimV2ListUsers(w http.ResponseWriter, r *http.Request) error {
	p, ok := s.scimAuth(w, r)
	if !ok {
		return nil
	}
	attr, value, status, msg := parseScimFilter(r.URL.Query().Get("filter"), []string{"userName", "externalId", "emails.value"})
	if status != 0 {
		return s.scimFail(w, status, "invalidFilter", msg)
	}
	start, count := scimPage(r)
	users, total, err := s.Store.ListScimUsersFull(r.Context(), p.WorkspaceID, attr, value, start, count)
	if err != nil {
		return s.scimFail(w, http.StatusInternalServerError, "", "Internal error")
	}
	resources := make([]any, 0, len(users))
	for _, u := range users {
		resources = append(resources, s.scimUserDTO(u))
	}
	writeSCIM(w, http.StatusOK, scimListResponse(resources, total, start))
	return nil
}

func (s *Server) syncEmbeddedScimGroups(r *http.Request, p *scimProvider, userID string, doc map[string]any) {
	raw, ok := doc["groups"].([]any)
	if !ok {
		return
	}
	for _, entry := range raw {
		name := ""
		switch g := entry.(type) {
		case string:
			name = strings.TrimSpace(g)
		case map[string]any:
			name, _ = scimAsString(g["display"], "group")
			if name == "" {
				name, _ = scimAsString(g["value"], "group")
			}
		}
		if name == "" {
			continue
		}
		groups, total, err := s.Store.ListScimGroupsFiltered(r.Context(), p.WorkspaceID, "displayname", name, 1, 1)
		if err == nil && total > 0 && len(groups) > 0 {
			g := groups[0]
			found := false
			for _, m := range g.Members {
				if m.UserID == userID {
					found = true
				}
			}
			if !found {
				g.Members = append(g.Members, store.ScimGroupMember{UserID: userID})
				_ = s.Store.UpdateScimGroup(r.Context(), &g)
				s.applyScimGroupMapping(r, &g)
			}
			continue
		}
		ext := name
		g := &store.ScimGroupRow{
			ID: security.NewID(), WorkspaceID: p.WorkspaceID, ExternalID: &ext, DisplayName: name,
			Members: []store.ScimGroupMember{{UserID: userID}},
		}
		_ = s.Store.CreateScimGroup(r.Context(), g)
		s.applyScimGroupMapping(r, g)
	}
}

func (s *Server) scimV2CreateUser(w http.ResponseWriter, r *http.Request) error {
	p, ok := s.scimAuth(w, r)
	if !ok {
		return nil
	}
	doc, err := s.readSCIMDoc(r)
	if err != nil {
		return s.scimFail(w, http.StatusBadRequest, "invalidSyntax", err.Error())
	}
	email, ok := scimEmailFromDoc(doc)
	if !ok || !strings.Contains(email, "@") {
		return s.scimFail(w, http.StatusBadRequest, "invalidValue", "userName or emails is required")
	}
	name := scimNameFromDoc(doc, email)
	active := true
	if v, present := doc["active"]; present {
		if b, ok := scimAsBool(v); ok {
			active = b
		}
	}
	extID, _ := scimAsString(doc["externalId"], "externalId")

	existing, err := s.Store.UserByEmail(r.Context(), email)
	if err == nil && existing != nil {
		if existing.IsAgent {
			return s.scimFail(w, http.StatusConflict, "uniqueness", "A user with userName '"+email+"' already exists")
		}
		if cur, err := s.Store.ScimUserByID(r.Context(), p.WorkspaceID, existing.ID); err == nil && cur != nil {
			if cur.ExternalID != nil && *cur.ExternalID != "" && (extID == "" || *cur.ExternalID != extID) {
				return s.scimFail(w, http.StatusConflict, "uniqueness", "A user with userName '"+email+"' already exists")
			}
		}
		if p.WorkspaceID == nil {
			if pushErr := s.Store.UpdateScimUserAccount(r.Context(), existing.ID, email, name, active, nil); pushErr != nil {
				return s.scimFail(w, http.StatusInternalServerError, "", "Internal error")
			}
		}
		if err := s.Store.UpsertScimUserLink(r.Context(), p.WorkspaceID, existing.ID, extID, active); err != nil {
			return s.scimFail(w, http.StatusBadRequest, "invalidValue", err.Error())
		}
		s.syncEmbeddedScimGroups(r, p, existing.ID, doc)
		rec, _ := s.Store.ScimUserByID(r.Context(), p.WorkspaceID, existing.ID)
		if rec == nil {
			rec = &store.ScimUserRecord{ID: existing.ID, Email: existing.Email, Name: existing.Name, Active: active}
		}
		writeSCIM(w, http.StatusCreated, s.scimUserDTO(*rec))
		return nil
	}

	pw, _ := security.HashPassword(security.Token(16))
	u := &store.User{
		ID: security.NewID(), Name: name, Email: strings.TrimSpace(email),
		EmailVerified: true, Role: "member", Active: true, PasswordHash: &pw,
	}
	if p.WorkspaceID == nil && !active {
		u.Active = false
	}
	if err := s.Store.CreateUser(r.Context(), u); err != nil {
		return s.scimFail(w, http.StatusConflict, "uniqueness", "A user with userName '"+email+"' already exists")
	}
	if extID != "" {
		_ = s.Store.SetUserExternalID(r.Context(), u.ID, extID)
	}
	if err := s.Store.UpsertScimUserLink(r.Context(), p.WorkspaceID, u.ID, extID, active); err != nil {
		return s.scimFail(w, http.StatusBadRequest, "invalidValue", err.Error())
	}
	s.syncEmbeddedScimGroups(r, p, u.ID, doc)
	rec, _ := s.Store.ScimUserByID(r.Context(), p.WorkspaceID, u.ID)
	if rec == nil {
		rec = &store.ScimUserRecord{ID: u.ID, Email: u.Email, Name: u.Name, Active: active, CreatedAt: u.CreatedAt, UpdatedAt: u.UpdatedAt}
	}
	writeSCIM(w, http.StatusCreated, s.scimUserDTO(*rec))
	return nil
}

func (s *Server) scimV2GetUser(w http.ResponseWriter, r *http.Request) error {
	p, ok := s.scimAuth(w, r)
	if !ok {
		return nil
	}
	id := r.PathValue("id")
	rec, err := s.Store.ScimUserByID(r.Context(), p.WorkspaceID, id)
	if err != nil {
		return s.scimFail(w, http.StatusNotFound, "", "User '"+id+"' not found")
	}
	writeSCIM(w, http.StatusOK, s.scimUserDTO(*rec))
	return nil
}

func (s *Server) scimUpdateUserFields(r *http.Request, p *scimProvider, id, email, name string, active bool, extID *string) (int, string, string) {
	existing, err := s.Store.UserByID(r.Context(), id)
	if err != nil {
		return http.StatusNotFound, "", "User '" + id + "' not found"
	}
	if existing.Role == "admin" || existing.Role == "owner" {
		return http.StatusForbidden, "", "The instance owner cannot be changed by SCIM"
	}
	if _, err := s.Store.ScimUserByID(r.Context(), p.WorkspaceID, id); err != nil {
		return http.StatusNotFound, "", "User '" + id + "' not found"
	}
	if email != "" {
		if clash, err := s.Store.UserByEmail(r.Context(), email); err == nil && clash != nil && clash.ID != id {
			return http.StatusConflict, "uniqueness", "A user with userName '" + email + "' already exists"
		}
	}
	if p.WorkspaceID == nil {
		if err := s.Store.UpdateScimUserAccount(r.Context(), id, email, name, active, extID); err != nil {
			return http.StatusInternalServerError, "", "Internal error"
		}
	} else if email != "" || name != "" {
		// Names and addresses belong to the person for workspace providers; leave them.
	}
	ext := ""
	if extID != nil {
		ext = *extID
	}
	if err := s.Store.UpsertScimUserLink(r.Context(), p.WorkspaceID, id, ext, active); err != nil {
		return http.StatusInternalServerError, "", "Internal error"
	}
	if err := s.Store.UpdateScimUserActive(r.Context(), p.WorkspaceID, id, active); err != nil {
		return http.StatusInternalServerError, "", "Internal error"
	}
	return 0, "", ""
}

func (s *Server) scimV2PutUser(w http.ResponseWriter, r *http.Request) error {
	p, ok := s.scimAuth(w, r)
	if !ok {
		return nil
	}
	id := r.PathValue("id")
	doc, err := s.readSCIMDoc(r)
	if err != nil {
		return s.scimFail(w, http.StatusBadRequest, "invalidSyntax", err.Error())
	}
	email, okEmail := scimEmailFromDoc(doc)
	name := scimNameFromDoc(doc, email)
	active := true
	if v, present := doc["active"]; present {
		if b, ok := scimAsBool(v); ok {
			active = b
		}
	}
	var ext *string
	if v, present := doc["externalId"]; present {
		if str, ok := v.(string); ok && strings.TrimSpace(str) != "" {
			e := strings.TrimSpace(str)
			ext = &e
		}
	}
	if p.WorkspaceID == nil && !okEmail {
		return s.scimFail(w, http.StatusBadRequest, "invalidValue", "userName or emails is required")
	}
	if p.WorkspaceID != nil {
		email = ""
		name = ""
	}
	status, scimType, detail := s.scimUpdateUserFields(r, p, id, email, name, active, ext)
	if status != 0 {
		return s.scimFail(w, status, scimType, detail)
	}
	s.syncEmbeddedScimGroups(r, p, id, doc)
	rec, err := s.Store.ScimUserByID(r.Context(), p.WorkspaceID, id)
	if err != nil {
		return s.scimFail(w, http.StatusNotFound, "", "User '"+id+"' not found")
	}
	writeSCIM(w, http.StatusOK, s.scimUserDTO(*rec))
	return nil
}

func (s *Server) scimV2PatchUser(w http.ResponseWriter, r *http.Request) error {
	p, ok := s.scimAuth(w, r)
	if !ok {
		return nil
	}
	id := r.PathValue("id")
	doc, err := s.readSCIMDoc(r)
	if err != nil {
		return s.scimFail(w, http.StatusBadRequest, "invalidSyntax", err.Error())
	}
	ops, err := parseScimPatch(doc)
	if err != nil {
		return s.scimFail(w, http.StatusBadRequest, "invalidSyntax", err.Error())
	}
	existing, err := s.Store.UserByEmail(r.Context(), "")
	if err != nil || existing == nil {
		// no-op; target loaded below
	}
	rec, err := s.Store.ScimUserByID(r.Context(), p.WorkspaceID, id)
	if err != nil {
		return s.scimFail(w, http.StatusNotFound, "", "User '"+id+"' not found")
	}
	email := rec.Email
	name := rec.Name
	active := rec.Active
	extID := ""
	if rec.ExternalID != nil {
		extID = *rec.ExternalID
	}
	for _, op := range ops {
		path := strings.ToLower(strings.TrimSpace(op.Path))
		if op.Op == "remove" {
			if path != "active" {
				return s.scimFail(w, http.StatusBadRequest, "invalidPath", "Attribute '"+op.Path+"' cannot be removed")
			}
			active = false
			continue
		}
		switch {
		case path == "active":
			b, ok := scimAsBool(op.Value)
			if !ok {
				return s.scimFail(w, http.StatusBadRequest, "invalidValue", "Expected a boolean for active")
			}
			active = b
		case path == "externalid":
			extID, _ = scimAsString(op.Value, "externalId")
		case path == "displayname" || path == "name.formatted":
			if v, ok := scimAsString(op.Value, "displayName"); ok {
				name = v
			}
		case path == "username":
			if v, ok := scimAsString(op.Value, "userName"); ok && strings.Contains(v, "@") {
				email = v
			}
		case strings.HasPrefix(path, "emails"):
			if m, ok := op.Value.([]any); ok && len(m) > 0 {
				if e, ok := scimEmailFromDoc(map[string]any{"emails": m}); ok {
					email = e
				}
			} else if v, ok := op.Value.(string); ok && strings.Contains(v, "@") {
				email = v
			}
		case strings.HasPrefix(path, "name."):
			given, family := scimSplitName(name)
			if v, ok := scimAsString(op.Value, "name"); ok {
				switch path {
				case "name.givenname":
					given = v
				case "name.familyname":
					family = v
				}
				name = strings.TrimSpace(given + " " + family)
			}
		default:
			return s.scimFail(w, http.StatusBadRequest, "invalidPath", "Attribute '"+op.Path+"' is not writable")
		}
	}
	updateEmail, updateName := email, name
	if p.WorkspaceID != nil {
		updateEmail, updateName = "", ""
	}
	ext := extID
	status, scimType, detail := s.scimUpdateUserFields(r, p, id, updateEmail, updateName, active, &ext)
	if status != 0 {
		return s.scimFail(w, status, scimType, detail)
	}
	rec, err = s.Store.ScimUserByID(r.Context(), p.WorkspaceID, id)
	if err != nil {
		return s.scimFail(w, http.StatusNotFound, "", "User '"+id+"' not found")
	}
	writeSCIM(w, http.StatusOK, s.scimUserDTO(*rec))
	return nil
}

func (s *Server) scimV2DeleteUser(w http.ResponseWriter, r *http.Request) error {
	p, ok := s.scimAuth(w, r)
	if !ok {
		return nil
	}
	id := r.PathValue("id")
	u, err := s.Store.UserByID(r.Context(), id)
	if err != nil {
		return s.scimFail(w, http.StatusNotFound, "", "User '"+id+"' not found")
	}
	if u.Role == "admin" || u.Role == "owner" {
		return s.scimFail(w, http.StatusForbidden, "", "The instance owner cannot be deleted by SCIM")
	}
	if _, err := s.Store.ScimUserByID(r.Context(), p.WorkspaceID, id); err != nil {
		return s.scimFail(w, http.StatusNotFound, "", "User '"+id+"' not found")
	}
	if err := s.Store.DeleteScimUser(r.Context(), p.WorkspaceID, id); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return s.scimFail(w, http.StatusNotFound, "", "User '"+id+"' not found")
		}
		return s.scimFail(w, http.StatusConflict, "mutability", "The user could not be deleted")
	}
	w.Header().Set("Content-Type", scimContentType)
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// ---------------- groups ----------------

func (s *Server) validateScimMembers(r *http.Request, p *scimProvider, ids []string) ([]store.ScimGroupMember, bool) {
	seen := map[string]bool{}
	members := []store.ScimGroupMember{}
	for _, id := range ids {
		if seen[id] || strings.TrimSpace(id) == "" {
			continue
		}
		seen[id] = true
		if _, err := s.Store.ScimUserByID(r.Context(), p.WorkspaceID, id); err != nil {
			// For the instance provider an account outside the workspace still exists; check it.
			if p.WorkspaceID != nil {
				if _, err2 := s.Store.UserByID(r.Context(), id); err2 != nil {
					return nil, false
				}
			} else {
				return nil, false
			}
		}
		members = append(members, store.ScimGroupMember{UserID: id})
	}
	return members, true
}

func (s *Server) applyScimGroupMapping(r *http.Request, g *store.ScimGroupRow) {
	mapping, err := s.Store.ScimGroupMapping(r.Context(), g.ID)
	if err != nil || len(mapping) == 0 {
		return
	}
	teamID := 0
	switch v := mapping["teamId"].(type) {
	case float64:
		teamID = int(v)
	case int:
		teamID = v
	case string:
		teamID, _ = strconv.Atoi(v)
	}
	if teamID > 0 {
		if team, err := s.Store.TeamByID(r.Context(), teamID); err == nil {
			if g.WorkspaceID == nil || team.WorkspaceID == *g.WorkspaceID {
				for _, m := range g.Members {
					_ = s.Store.AddTeamMember(r.Context(), teamID, m.UserID, "member")
				}
			}
		}
	}
	if rawProjects, ok := mapping["projectIds"].([]any); ok {
		for _, raw := range rawProjects {
			pid := 0
			switch v := raw.(type) {
			case float64:
				pid = int(v)
			case int:
				pid = v
			case string:
				pid, _ = strconv.Atoi(v)
			}
			if pid <= 0 {
				continue
			}
			for _, m := range g.Members {
				_ = s.Store.UpsertProjectMember(r.Context(), pid, m.UserID, "member")
			}
		}
	}
}

func (s *Server) scimV2ListGroups(w http.ResponseWriter, r *http.Request) error {
	p, ok := s.scimAuth(w, r)
	if !ok {
		return nil
	}
	attr, value, status, msg := parseScimFilter(r.URL.Query().Get("filter"), []string{"displayName", "externalId"})
	if status != 0 {
		return s.scimFail(w, status, "invalidFilter", msg)
	}
	start, count := scimPage(r)
	groups, total, err := s.Store.ListScimGroupsFiltered(r.Context(), p.WorkspaceID, attr, value, start, count)
	if err != nil {
		return s.scimFail(w, http.StatusInternalServerError, "", "Internal error")
	}
	resources := make([]any, 0, len(groups))
	for _, g := range groups {
		resources = append(resources, s.scimGroupDTO(g))
	}
	writeSCIM(w, http.StatusOK, scimListResponse(resources, total, start))
	return nil
}

func (s *Server) scimV2CreateGroup(w http.ResponseWriter, r *http.Request) error {
	p, ok := s.scimAuth(w, r)
	if !ok {
		return nil
	}
	doc, err := s.readSCIMDoc(r)
	if err != nil {
		return s.scimFail(w, http.StatusBadRequest, "invalidSyntax", err.Error())
	}
	displayName, ok := scimAsString(doc["displayName"], "displayName")
	if !ok {
		return s.scimFail(w, http.StatusBadRequest, "invalidValue", "displayName is required")
	}
	exists, err := s.Store.ScimGroupDisplayNameExists(r.Context(), p.WorkspaceID, displayName, "")
	if err == nil && exists {
		return s.scimFail(w, http.StatusConflict, "uniqueness", "A group with displayName '"+displayName+"' already exists")
	}
	ids, _ := scimMemberIDs(doc["members"])
	members, okMembers := s.validateScimMembers(r, p, ids)
	if !okMembers {
		return s.scimFail(w, http.StatusBadRequest, "invalidValue", "One or more group members do not exist")
	}
	var ext *string
	if v, ok := scimAsString(doc["externalId"], "externalId"); ok {
		ext = &v
	}
	g := &store.ScimGroupRow{ID: security.NewID(), WorkspaceID: p.WorkspaceID, ExternalID: ext,
		DisplayName: displayName, Members: members}
	if err := s.Store.CreateScimGroup(r.Context(), g); err != nil {
		return s.scimFail(w, http.StatusConflict, "uniqueness", "A group with displayName '"+displayName+"' already exists")
	}
	s.applyScimGroupMapping(r, g)
	full, err := s.Store.ScimGroupByID(r.Context(), g.ID)
	if err != nil {
		return s.scimFail(w, http.StatusInternalServerError, "", "Internal error")
	}
	writeSCIM(w, http.StatusCreated, s.scimGroupDTO(*full))
	return nil
}

func (s *Server) scimV2GetGroup(w http.ResponseWriter, r *http.Request) error {
	p, ok := s.scimAuth(w, r)
	if !ok {
		return nil
	}
	id := r.PathValue("id")
	g, err := s.scimVisibleGroup(r, p, id)
	if err != nil {
		return s.scimFail(w, http.StatusNotFound, "", "Group '"+id+"' not found")
	}
	writeSCIM(w, http.StatusOK, s.scimGroupDTO(*g))
	return nil
}

func (s *Server) scimGroupFieldsFromDoc(doc map[string]any) (string, *string, []string, bool) {
	displayName, ok := scimAsString(doc["displayName"], "displayName")
	if !ok {
		return "", nil, nil, false
	}
	var ext *string
	if v, present := doc["externalId"]; present {
		if str, ok := v.(string); ok && strings.TrimSpace(str) != "" {
			e := strings.TrimSpace(str)
			ext = &e
		}
	}
	ids := []string{}
	if raw, present := doc["members"]; present {
		ids, _ = scimMemberIDs(raw)
	}
	return displayName, ext, ids, true
}

func (s *Server) scimV2PutGroup(w http.ResponseWriter, r *http.Request) error {
	p, ok := s.scimAuth(w, r)
	if !ok {
		return nil
	}
	id := r.PathValue("id")
	g, err := s.scimVisibleGroup(r, p, id)
	if err != nil {
		return s.scimFail(w, http.StatusNotFound, "", "Group '"+id+"' not found")
	}
	doc, err := s.readSCIMDoc(r)
	if err != nil {
		return s.scimFail(w, http.StatusBadRequest, "invalidSyntax", err.Error())
	}
	displayName, ext, ids, okFields := s.scimGroupFieldsFromDoc(doc)
	if !okFields {
		return s.scimFail(w, http.StatusBadRequest, "invalidValue", "displayName is required")
	}
	exists, err := s.Store.ScimGroupDisplayNameExists(r.Context(), p.WorkspaceID, displayName, id)
	if err == nil && exists {
		return s.scimFail(w, http.StatusConflict, "uniqueness", "A group with displayName '"+displayName+"' already exists")
	}
	members, okMembers := s.validateScimMembers(r, p, ids)
	if !okMembers {
		return s.scimFail(w, http.StatusBadRequest, "invalidValue", "One or more group members do not exist")
	}
	g.DisplayName = displayName
	g.ExternalID = ext
	g.Members = members
	if err := s.Store.UpdateScimGroup(r.Context(), g); err != nil {
		return s.scimFail(w, http.StatusNotFound, "", "Group '"+id+"' not found")
	}
	s.applyScimGroupMapping(r, g)
	full, err := s.Store.ScimGroupByID(r.Context(), id)
	if err != nil {
		return s.scimFail(w, http.StatusNotFound, "", "Group '"+id+"' not found")
	}
	writeSCIM(w, http.StatusOK, s.scimGroupDTO(*full))
	return nil
}

func (s *Server) scimV2PatchGroup(w http.ResponseWriter, r *http.Request) error {
	p, ok := s.scimAuth(w, r)
	if !ok {
		return nil
	}
	id := r.PathValue("id")
	g, err := s.scimVisibleGroup(r, p, id)
	if err != nil {
		return s.scimFail(w, http.StatusNotFound, "", "Group '"+id+"' not found")
	}
	doc, err := s.readSCIMDoc(r)
	if err != nil {
		return s.scimFail(w, http.StatusBadRequest, "invalidSyntax", err.Error())
	}
	ops, err := parseScimPatch(doc)
	if err != nil {
		return s.scimFail(w, http.StatusBadRequest, "invalidSyntax", err.Error())
	}
	memberSet := map[string]bool{}
	for _, m := range g.Members {
		memberSet[m.UserID] = true
	}
	for _, op := range ops {
		path := strings.ToLower(strings.TrimSpace(op.Path))
		if strings.HasPrefix(path, "members") {
			var ids []string
			if strings.Contains(path, "[") {
				ids = scimMemberFilterIDs(op.Path)
			} else if op.Value != nil {
				ids, _ = scimMemberIDs(op.Value)
			}
			if op.Op == "remove" {
				for _, mid := range ids {
					delete(memberSet, mid)
				}
			} else if op.Op == "replace" {
				memberSet = map[string]bool{}
				for _, mid := range ids {
					memberSet[mid] = true
				}
			} else {
				for _, mid := range ids {
					memberSet[mid] = true
				}
			}
			continue
		}
		if op.Op == "remove" {
			return s.scimFail(w, http.StatusBadRequest, "invalidPath", "Attribute '"+op.Path+"' cannot be removed")
		}
		switch path {
		case "displayname":
			v, ok := scimAsString(op.Value, "displayName")
			if !ok {
				return s.scimFail(w, http.StatusBadRequest, "invalidValue", "Expected a displayName string")
			}
			exists, _ := s.Store.ScimGroupDisplayNameExists(r.Context(), p.WorkspaceID, v, id)
			if exists {
				return s.scimFail(w, http.StatusConflict, "uniqueness", "A group with displayName '"+v+"' already exists")
			}
			g.DisplayName = v
		case "externalid":
			if v, ok := scimAsString(op.Value, "externalId"); ok {
				g.ExternalID = &v
			}
		default:
			return s.scimFail(w, http.StatusBadRequest, "invalidPath", "Attribute '"+op.Path+"' is not writable")
		}
	}
	ids := make([]string, 0, len(memberSet))
	for mid := range memberSet {
		ids = append(ids, mid)
	}
	members, okMembers := s.validateScimMembers(r, p, ids)
	if !okMembers {
		return s.scimFail(w, http.StatusBadRequest, "invalidValue", "One or more group members do not exist")
	}
	g.Members = members
	if err := s.Store.UpdateScimGroup(r.Context(), g); err != nil {
		return s.scimFail(w, http.StatusNotFound, "", "Group '"+id+"' not found")
	}
	s.applyScimGroupMapping(r, g)
	full, err := s.Store.ScimGroupByID(r.Context(), id)
	if err != nil {
		return s.scimFail(w, http.StatusNotFound, "", "Group '"+id+"' not found")
	}
	writeSCIM(w, http.StatusOK, s.scimGroupDTO(*full))
	return nil
}

func (s *Server) scimV2DeleteGroup(w http.ResponseWriter, r *http.Request) error {
	p, ok := s.scimAuth(w, r)
	if !ok {
		return nil
	}
	id := r.PathValue("id")
	if _, err := s.scimVisibleGroup(r, p, id); err != nil {
		return s.scimFail(w, http.StatusNotFound, "", "Group '"+id+"' not found")
	}
	if err := s.Store.DeleteScimGroup(r.Context(), id); err != nil {
		return s.scimFail(w, http.StatusNotFound, "", "Group '"+id+"' not found")
	}
	w.Header().Set("Content-Type", scimContentType)
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// ScimAdminGroups lists groups for the god/workspace management endpoints.
func (s *Server) ScimAdminGroups(r *http.Request, workspaceID *int) ([]map[string]any, error) {
	groups, _, err := s.Store.ListScimGroupsFiltered(r.Context(), workspaceID, "", "", 1, 200)
	if err != nil {
		return nil, err
	}
	out := make([]map[string]any, 0, len(groups))
	for _, g := range groups {
		out = append(out, s.scimGroupDTO(g))
	}
	return out, nil
}

// ---------------- SCIM administration ----------------

// scimAdminScope resolves the provider scope for an admin SCIM request. The
// /workspaces/{workspaceId}/... routes require a workspace manager; /god/...
// routes require an instance admin.
func (s *Server) scimAdminScope(r *http.Request) (*store.Workspace, *store.User, error) {
	u, err := s.requireUser(r)
	if err != nil {
		return nil, nil, err
	}
	if raw := r.PathValue("workspaceId"); raw != "" {
		id, err := strconv.Atoi(raw)
		if err != nil || id <= 0 {
			return nil, nil, badRequest("Invalid workspaceId")
		}
		ws, err := s.Store.WorkspaceByID(r.Context(), id)
		if err != nil {
			return nil, nil, notFound("Workspace not found")
		}
		if !s.canAdminWorkspace(r, u, ws) {
			return nil, nil, forbidden("Only workspace admins can manage SCIM")
		}
		return ws, u, nil
	}
	if u.Role != "admin" && u.Role != "owner" {
		return nil, nil, forbidden("Instance admin only")
	}
	return nil, u, nil
}

func scimScopeWorkspaceID(ws *store.Workspace) *int {
	if ws == nil {
		return nil
	}
	id := ws.ID
	return &id
}

func (s *Server) scimAdminToken(w http.ResponseWriter, r *http.Request) error {
	ws, _, err := s.scimAdminScope(r)
	if err != nil {
		return err
	}
	token := "scim_" + security.Token(24)
	hash := security.HashToken(token)
	entries := []scimBearerToken{}
	if raw, err := s.Store.Setting(r.Context(), scimTokenListKey); err == nil && len(raw) > 0 {
		_ = json.Unmarshal(raw, &entries)
	}
	entries = append(entries, scimBearerToken{Hash: hash, WorkspaceID: scimScopeWorkspaceID(ws), CreatedAt: time.Now().UTC()})
	if err := s.Store.SetSetting(r.Context(), scimTokenListKey, entries); err != nil {
		return err
	}
	if ws == nil {
		if err := s.Store.SetSetting(r.Context(), scimTokenHashKey, hash); err != nil {
			return err
		}
		// Drop any legacy plaintext token.
		_ = s.Store.SetSetting(r.Context(), scimLegacyTokenKey, "")
	}
	return s.ok(w, map[string]any{"token": token, "workspaceId": scimScopeWorkspaceID(ws)})
}

func (s *Server) scimAdminGroupsHandler(w http.ResponseWriter, r *http.Request) error {
	ws, _, err := s.scimAdminScope(r)
	if err != nil {
		return err
	}
	items, err := s.ScimAdminGroups(r, scimScopeWorkspaceID(ws))
	if err != nil {
		return err
	}
	return s.ok(w, map[string]any{"resources": items, "totalResults": len(items)})
}

func (s *Server) scimAdminProjects(w http.ResponseWriter, r *http.Request) error {
	ws, u, err := s.scimAdminScope(r)
	if err != nil {
		return err
	}
	workspaces := []store.Workspace{}
	if ws != nil {
		workspaces = append(workspaces, *ws)
	} else {
		all, err := s.Store.Workspaces(r.Context(), u.ID, true)
		if err != nil {
			return err
		}
		workspaces = all
	}
	out := []map[string]any{}
	for _, workspace := range workspaces {
		teams, err := s.Store.Teams(r.Context(), workspace.ID, u.ID, true)
		if err != nil {
			continue
		}
		for _, team := range teams {
			projects, err := s.Store.TeamProjects(r.Context(), team.ID)
			if err != nil {
				continue
			}
			for _, p := range projects {
				out = append(out, map[string]any{"id": p.ID, "key": p.Key, "name": p.Name,
					"teamId": team.ID, "teamName": team.Name, "workspaceId": workspace.ID,
					"workspaceSlug": workspace.Slug})
			}
		}
	}
	return s.ok(w, out)
}

func (s *Server) scimAdminMappings(w http.ResponseWriter, r *http.Request) error {
	ws, _, err := s.scimAdminScope(r)
	if err != nil {
		return err
	}
	groupID := r.PathValue("groupId")
	g, err := s.Store.ScimGroupByID(r.Context(), groupID)
	if err != nil {
		return notFound("Group not found")
	}
	if ws != nil && (g.WorkspaceID == nil || *g.WorkspaceID != ws.ID) {
		return notFound("Group not found")
	}
	if ws == nil && g.WorkspaceID != nil {
		return notFound("Group not found")
	}
	var in any
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	if err := s.Store.SetScimGroupMapping(r.Context(), groupID, in); err != nil {
		return err
	}
	s.applyScimGroupMapping(r, g)
	return s.ok(w, in)
}
