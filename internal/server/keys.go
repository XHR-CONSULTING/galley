package server

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/XHR-CONSULTING/galley/internal/access"
)

type createKeyRequest struct {
	Kind        string   `json:"kind"`
	Name        string   `json:"name"`
	Collections []string `json:"collections"`
	ExpiresAt   int64    `json:"expires_at"`
	Clusters    []struct {
		ID      string   `json:"id"`
		Role    string   `json:"role"`
		Actions []string `json:"actions"`
	} `json:"clusters"`
}

type createdKey struct {
	Cluster string   `json:"cluster"`
	ID      int64    `json:"id"`
	Role    string   `json:"role"`
	Actions []string `json:"actions"`
}

// createKey creates one key value on several clusters, with the owner written in
// its description and a prefix no other key uses, so that Galley can later tell
// who signs in with it. Every call to Typesense is made with the signed-in
// user's own key: Typesense decides whether they may create keys.
func (s *Server) createKey(w http.ResponseWriter, r *http.Request) {
	var req createKeyRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid body")
		return
	}
	description, err := access.Description(req.Kind, req.Name)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if len(req.Collections) == 0 {
		req.Collections = []string{"*"}
	}
	if req.ExpiresAt != 0 && req.ExpiresAt <= time.Now().Unix() {
		writeError(w, http.StatusBadRequest, "the expiry date is in the past")
		return
	}
	if len(req.Clusters) == 0 {
		writeError(w, http.StatusBadRequest, "pick at least one cluster")
		return
	}

	u := userFrom(r.Context())
	type target struct {
		c       *cluster
		role    string
		actions []string
	}
	var targets []target
	seen := map[string]bool{}
	for _, t := range req.Clusters {
		c, ok := s.clusters[t.ID]
		if !ok || u.res.grants[t.ID] == nil || seen[t.ID] {
			writeError(w, http.StatusBadRequest, "unknown cluster "+t.ID)
			return
		}
		seen[t.ID] = true
		if c.ReadOnly {
			writeError(w, http.StatusForbidden, c.Name+" is read-only")
			return
		}
		actions := t.Actions
		if t.Role != "" {
			role, ok := access.RoleByID(t.Role)
			if !ok || role.For != req.Kind {
				writeError(w, http.StatusBadRequest, "unknown role "+t.Role)
				return
			}
			actions = role.Actions
		}
		if len(actions) == 0 {
			writeError(w, http.StatusBadRequest, "pick a role or actions for "+c.Name)
			return
		}
		targets = append(targets, target{c, access.RoleOf(req.Kind, actions), actions})
	}

	// The new key's prefix must be free on every cluster the user can see, not
	// only the targets: the key may be added to another cluster later.
	taken := map[string]bool{}
	for id := range u.res.grants {
		var list struct {
			Keys []tsKey `json:"keys"`
		}
		status, err := s.resolver.call(r.Context(), s.clusters[id], u.key, http.MethodGet, "/keys", nil, &list)
		if err != nil || status != http.StatusOK {
			if seen[id] {
				writeError(w, http.StatusForbidden, "your key cannot list the keys of "+s.clusters[id].Name)
				return
			}
			continue
		}
		for _, k := range list.Keys {
			taken[k.ValuePrefix] = true
		}
	}
	for _, c := range s.cfg.Clusters {
		taken[prefix(c.APIKey)] = true
	}
	value, err := access.NewValue(taken)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	var created []createdKey
	for _, t := range targets {
		body := map[string]any{"value": value, "description": description, "actions": t.actions, "collections": req.Collections}
		if req.ExpiresAt != 0 {
			body["expires_at"] = req.ExpiresAt
		}
		var out struct {
			ID int64 `json:"id"`
		}
		start := time.Now()
		status, err := s.resolver.call(r.Context(), t.c, u.key, http.MethodPost, "/keys", body, &out)
		// The activity log keeps what the key may do, never its value.
		logged, _ := json.Marshal(map[string]any{"description": description, "actions": t.actions, "collections": req.Collections, "expires_at": req.ExpiresAt})
		s.record(r, t.c, http.MethodPost, "/keys", "", status, time.Since(start), logged, false)
		if err != nil || status >= 300 {
			s.rollback(r, u.key, created)
			message := "Typesense refused to create the key on " + t.c.Name
			var te *tsError
			if errors.As(err, &te) {
				if te.status == http.StatusUnauthorized {
					message = "your key cannot create keys on " + t.c.Name
				} else if te.message != "" {
					message += ": " + te.message
				}
			}
			writeError(w, http.StatusBadGateway, message)
			return
		}
		created = append(created, createdKey{Cluster: t.c.ID, ID: out.ID, Role: t.role, Actions: t.actions})
	}

	writeJSON(w, http.StatusCreated, map[string]any{"value": value, "description": description, "keys": created})
}

// rollback deletes the keys already created when a later cluster refused, so
// that a half-created key does not linger.
func (s *Server) rollback(r *http.Request, key string, created []createdKey) {
	for _, k := range created {
		c := s.clusters[k.Cluster]
		path := "/keys/" + strconv.FormatInt(k.ID, 10)
		start := time.Now()
		// Not r.Context(): the keys must go even when the browser has gone.
		ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 10*time.Second)
		status, err := s.resolver.call(ctx, c, key, http.MethodDelete, path, nil, nil)
		cancel()
		s.record(r, c, http.MethodDelete, path, "", status, time.Since(start), nil, false)
		if err != nil || status >= 300 {
			s.logger.Error("rollback failed: delete this key by hand", "cluster", c.ID, "key_id", k.ID)
		}
	}
}
