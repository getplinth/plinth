package api

import (
	"net/http"

	"github.com/getplinth/plinth/internal/store"
)

// listTenants lists the teams the caller has a request in. Administrators can
// ask for every team.
func (s *Server) listTenants(w http.ResponseWriter, r *http.Request, c caller) {
	all := c.isAdmin() && r.URL.Query().Get("all") == "true"
	list, err := s.d.Store.ListTenants(r.Context(), c.ID, all)
	if err != nil {
		s.storeError(w, err)
		return
	}
	if list == nil {
		list = []store.Tenant{}
	}
	writeJSON(w, http.StatusOK, list)
}

// getTenant shows a team to those with a request in it and to administrators.
// Everyone else is told it does not exist.
func (s *Server) getTenant(w http.ResponseWriter, r *http.Request, c caller) {
	t, err := s.d.Store.GetTenant(r.Context(), r.PathValue("name"), c.ID, c.isAdmin())
	if err != nil {
		s.storeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, t)
}
