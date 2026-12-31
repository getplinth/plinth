package api

import (
	"errors"
	"net/http"
	"regexp"
	"time"

	"github.com/getplinth/plinth/internal/auth"
	"github.com/getplinth/plinth/internal/store"
)

const defaultKeyDays = 90

var keyNameRe = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,39}$`)

func (s *Server) listAPIKeys(w http.ResponseWriter, r *http.Request, _ caller) {
	keys, err := s.d.Store.ListAPIKeys(r.Context())
	if err != nil {
		s.storeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, keys)
}

func (s *Server) createAPIKey(w http.ResponseWriter, r *http.Request, c caller) {
	var b struct {
		Name string `json:"name"`
		// ExpiresOn is the last day the key works (UTC). Empty means 90 days.
		ExpiresOn string `json:"expires_on"`
	}
	if !readJSON(w, r, &b) {
		return
	}
	if !keyNameRe.MatchString(b.Name) {
		writeErr(w, http.StatusBadRequest, "name the key with lowercase letters, numbers and dashes (40 at most)")
		return
	}
	expires := time.Now().UTC().AddDate(0, 0, defaultKeyDays)
	if b.ExpiresOn != "" {
		day, err := time.Parse(time.DateOnly, b.ExpiresOn)
		if err != nil {
			writeErr(w, http.StatusBadRequest, "give the expiry date as YYYY-MM-DD")
			return
		}
		expires = day.Add(24*time.Hour - time.Second)
		if !expires.After(time.Now()) {
			writeErr(w, http.StatusBadRequest, "the expiry date is in the past")
			return
		}
	}
	raw, err := auth.NewAPIKey()
	if err != nil {
		s.storeError(w, err)
		return
	}
	k, err := s.d.Store.CreateAPIKey(r.Context(), c.Email, b.Name, store.HashToken(raw), expires)
	if errors.Is(err, store.ErrConflict) {
		writeErr(w, http.StatusConflict, "a key with this name exists or existed: choose another name")
		return
	}
	if err != nil {
		s.storeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, struct {
		store.APIKey
		Key string `json:"key"`
	}{k, raw})
}

func (s *Server) revokeAPIKey(w http.ResponseWriter, r *http.Request, c caller) {
	if err := s.d.Store.RevokeAPIKey(r.Context(), c.Email, r.PathValue("id")); err != nil {
		s.storeError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
