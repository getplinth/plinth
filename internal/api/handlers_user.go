package api

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/getplinth/plinth/internal/naming"
	"github.com/getplinth/plinth/internal/onboarding"
	"github.com/getplinth/plinth/internal/provider"
	"github.com/getplinth/plinth/internal/quota"
	"github.com/getplinth/plinth/internal/request"
	"github.com/getplinth/plinth/internal/store"
	"github.com/getplinth/plinth/internal/worker"
)

// ---- blueprints ---------------------------------------------------------------------------

// blueprintSummary is what ordinary users see: enough to choose a blueprint.
// It names the products used, never the integrations or their settings.
type blueprintSummary struct {
	Name             string   `json:"name"`
	Description      string   `json:"description,omitempty"`
	GitDriver        string   `json:"git_driver"`
	RegistryDriver   string   `json:"registry_driver"`
	Environments     []string `json:"environments"`
	HasDatabase      bool     `json:"has_database"`
	DatabaseTypes    []string `json:"database_types"`
	HasRegistry      bool     `json:"has_registry"`
	HasTemplate      bool     `json:"has_template"` // not where it is
	RequiresApproval bool     `json:"requires_approval"`
}

func summarize(b store.Blueprint, drivers map[string]string) blueprintSummary {
	dbTypes := dbTypesOf(b, drivers)
	s := blueprintSummary{Name: b.Name, Description: b.Description, GitDriver: drivers[b.GitSource], RegistryDriver: drivers[b.Registry], HasRegistry: b.Registry != "", HasTemplate: b.TemplateRepo != "", Environments: []string{}, DatabaseTypes: dbTypes, RequiresApproval: b.RequiresApproval}
	if s.DatabaseTypes == nil {
		s.DatabaseTypes = []string{}
	}
	for _, e := range b.Environments {
		s.Environments = append(s.Environments, e.Name)
		if e.Database != "" {
			s.HasDatabase = true
		}
	}
	return s
}

func (s *Server) listBlueprints(w http.ResponseWriter, r *http.Request, c caller) {
	list, err := s.d.Store.ListBlueprints(r.Context())
	if err != nil {
		s.storeError(w, err)
		return
	}
	// The request form asks for the summary whoever is signed in.
	if c.isAdmin() && r.URL.Query().Get("view") != "summary" {
		if list == nil {
			list = []store.Blueprint{}
		}
		writeJSON(w, http.StatusOK, list)
		return
	}
	drivers, err := s.integrationDrivers(r)
	if err != nil {
		s.storeError(w, err)
		return
	}
	out := make([]blueprintSummary, 0, len(list))
	for _, b := range list {
		out = append(out, summarize(b, drivers))
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) getBlueprint(w http.ResponseWriter, r *http.Request, c caller) {
	b, err := s.d.Store.GetBlueprint(r.Context(), r.PathValue("name"))
	if err != nil {
		s.storeError(w, err)
		return
	}
	if c.isAdmin() {
		writeJSON(w, http.StatusOK, b)
		return
	}
	drivers, err := s.integrationDrivers(r)
	if err != nil {
		s.storeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, summarize(b, drivers))
}

// integrationDrivers maps integration name to driver name.
func (s *Server) integrationDrivers(r *http.Request) (map[string]string, error) {
	ints, err := s.d.Store.ListIntegrations(r.Context())
	if err != nil {
		return nil, err
	}
	m := map[string]string{}
	for _, in := range ints {
		m[in.Name] = in.Driver
	}
	return m, nil
}

// dbTypesOf lists the distinct database drivers a blueprint offers.
func dbTypesOf(b store.Blueprint, drivers map[string]string) []string {
	seen := map[string]bool{}
	var out []string
	for _, e := range b.Environments {
		if d := drivers[e.Database]; e.Database != "" && d != "" && !seen[d] {
			seen[d] = true
			out = append(out, d)
		}
	}
	return out
}

func (s *Server) listTiers(w http.ResponseWriter, r *http.Request, c caller) {
	tiers, err := s.d.Store.Tiers(r.Context())
	if err != nil {
		s.storeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, tiers)
}

func (s *Server) putTier(w http.ResponseWriter, r *http.Request, c caller) {
	name := r.PathValue("name")
	var t quota.Tier
	if !readJSON(w, r, &t) {
		return
	}
	if !quota.ValidName(name) {
		writeErr(w, http.StatusBadRequest, "the tier name must be lowercase letters, digits and dashes, at most 31 characters")
		return
	}
	if problems := t.Validate(); len(problems) > 0 {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"error": "validation failed", "details": problems})
		return
	}
	created, err := s.d.Store.PutTier(r.Context(), name, t)
	if err != nil {
		s.storeError(w, err)
		return
	}
	action, status := "quota_tier.update", http.StatusOK
	if created {
		action, status = "quota_tier.create", http.StatusCreated
	}
	s.audit(r.Context(), c, action, name, t)
	writeJSON(w, status, t)
}

func (s *Server) deleteTier(w http.ResponseWriter, r *http.Request, c caller) {
	name := r.PathValue("name")
	if err := s.d.Store.DeleteTier(r.Context(), name); err != nil {
		s.storeError(w, err)
		return
	}
	s.audit(r.Context(), c, "quota_tier.delete", name, nil)
	w.WriteHeader(http.StatusNoContent)
}

const maxDescription = 200

func validBlueprint(b *store.Blueprint) string {
	b.Description = strings.TrimSpace(b.Description)
	if utf8.RuneCountInString(b.Description) > maxDescription || strings.ContainsAny(b.Description, "\r\n") {
		return fmt.Sprintf("the description must be one line of at most %d characters", maxDescription)
	}
	switch {
	case !nameRe.MatchString(b.Name):
		return "name must be lowercase letters, digits and dashes"
	case b.GitSource == "":
		return "git_source is required"
	case len(b.Environments) == 0:
		return "at least one environment is required"
	case len(b.Environments) > 10:
		return "too many environments"
	case len(b.TemplateVars) > 50 || len(b.ExtraBranches) > 20:
		return "too many template_vars or extra_branches"
	}
	// A project has one namespace name, so two environments on one cluster would
	// set up the same namespace and overwrite each other's secrets. Database
	// names include the environment, but environments are kept on separate
	// servers too, so that one cannot reach or exhaust another's.
	seen, onCluster, onDatabase := map[string]bool{}, map[string]string{}, map[string]string{}
	for _, e := range b.Environments {
		if !nameRe.MatchString(e.Name) || e.Cluster == "" {
			return "every environment needs a name (lowercase letters, digits, dashes) and a cluster"
		}
		if seen[e.Name] {
			return "duplicate environment " + e.Name
		}
		seen[e.Name] = true
		if other := onCluster[e.Cluster]; other != "" {
			return fmt.Sprintf("environments %q and %q both use cluster %q: each needs its own cluster", other, e.Name, e.Cluster)
		}
		onCluster[e.Cluster] = e.Name
		if e.Database == "" {
			continue
		}
		if other := onDatabase[e.Database]; other != "" {
			return fmt.Sprintf("environments %q and %q both use database server %q: each needs its own", other, e.Name, e.Database)
		}
		onDatabase[e.Database] = e.Name
	}
	return ""
}

func (s *Server) createBlueprint(w http.ResponseWriter, r *http.Request, c caller) {
	var b store.Blueprint
	if !readJSON(w, r, &b) {
		return
	}
	if msg := validBlueprint(&b); msg != "" {
		writeErr(w, http.StatusBadRequest, msg)
		return
	}
	out, err := s.d.Store.SaveBlueprint(r.Context(), b, true)
	if err != nil {
		s.storeError(w, err)
		return
	}
	s.audit(r.Context(), c, "service_bundle.create", out.Name, nil)
	writeJSON(w, http.StatusCreated, out)
}

func (s *Server) replaceBlueprint(w http.ResponseWriter, r *http.Request, c caller) {
	var b store.Blueprint
	if !readJSON(w, r, &b) {
		return
	}
	b.Name = r.PathValue("name")
	if msg := validBlueprint(&b); msg != "" {
		writeErr(w, http.StatusBadRequest, msg)
		return
	}
	out, err := s.d.Store.SaveBlueprint(r.Context(), b, false)
	if err != nil {
		s.storeError(w, err)
		return
	}
	s.audit(r.Context(), c, "service_bundle.update", out.Name, nil)
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) deleteBlueprint(w http.ResponseWriter, r *http.Request, c caller) {
	name := r.PathValue("name")
	if err := s.d.Store.DeleteBlueprint(r.Context(), name); err != nil {
		s.storeError(w, err)
		return
	}
	s.audit(r.Context(), c, "service_bundle.delete", name, nil)
	w.WriteHeader(http.StatusNoContent)
}

// ---- requests ---------------------------------------------------------------------------------

type submitBody struct {
	Blueprint string `json:"service_bundle"`
	// DeveloperEmail names whom a platform engineer is requesting for.
	DeveloperEmail string `json:"developer_email"`
	request.Request
}

// shapeOf describes a blueprint for validation without contacting any system.
func (s *Server) shapeOf(r *http.Request, b store.Blueprint) (onboarding.Shape, error) {
	tiers, err := s.d.Store.Tiers(r.Context())
	if err != nil {
		return onboarding.Shape{}, err
	}
	ints, err := s.d.Store.ListIntegrations(r.Context())
	if err != nil {
		return onboarding.Shape{}, err
	}
	driver := map[string]string{}
	for _, in := range ints {
		driver[in.Name] = in.Driver
	}
	sh := onboarding.Shape{Tiers: tiers, HasRegistry: b.Registry != ""}
	for _, e := range b.Environments {
		sh.EnvNames = append(sh.EnvNames, e.Name)
		sh.EnvDBDrivers = append(sh.EnvDBDrivers, driver[e.Database]) // "" when no database
	}
	return sh, nil
}

// withPlans fills in the planned steps of requests. Failures leave Plan
// empty: the UI then shows only the steps that have started.
func (s *Server) withPlans(r *http.Request, recs ...store.RequestRecord) []store.RequestRecord {
	shapes := map[string]*onboarding.Shape{}
	for i := range recs {
		name := recs[i].Blueprint
		sh, seen := shapes[name]
		if !seen {
			if bp, err := s.d.Store.GetBlueprint(r.Context(), name); err == nil {
				if v, err := s.shapeOf(r, bp); err == nil {
					sh = &v
				}
			}
			shapes[name] = sh
		}
		if sh != nil {
			recs[i].Plan = onboarding.StepNames(*sh, recs[i].Payload)
		}
	}
	return recs
}

// checkTimeout bounds how long submitting waits for the systems to answer.
const checkTimeout = 20 * time.Second

// namesInSystems asks the systems of the service bundle whether the names of
// the request are free. A zero code means they are; otherwise code and message
// say why not, ready for the caller. The job checks again when it runs.
func (s *Server) namesInSystems(ctx context.Context, blueprint string, tiers quota.Tiers, req request.Request) (code int, message string, err error) {
	rb, err := s.d.Store.ResolveBlueprint(ctx, blueprint)
	if err != nil {
		return 0, "", err
	}
	bp, err := worker.Build(rb, tiers, naming.Normalize(req.Tenant))
	if err != nil {
		s.d.Log.Warn("service bundle cannot be used", "blueprint", blueprint, "err", err)
		return http.StatusServiceUnavailable, "this service bundle is not set up correctly: ask an administrator", nil
	}
	ctx, cancel := context.WithTimeout(ctx, checkTimeout)
	defer cancel()
	err = onboarding.CheckNames(ctx, bp, req)
	var refused provider.RefusedError
	var down onboarding.Unreachable
	switch {
	case err == nil:
		return 0, "", nil
	case errors.As(err, &refused):
		return http.StatusConflict, refused.Error(), nil
	case errors.As(err, &down):
		s.d.Log.Warn("checking names failed", "blueprint", blueprint, "err", down.Err)
		return http.StatusServiceUnavailable, "could not check the names in " + down.What + ": try again later, or ask an administrator", nil
	}
	return 0, "", err
}

// validShape answers the caller itself when the request does not fit the
// service bundle it names.
func (s *Server) validShape(w http.ResponseWriter, r *http.Request, blueprint string, req request.Request) (onboarding.Shape, bool) {
	bp, err := s.d.Store.GetBlueprint(r.Context(), blueprint)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeErr(w, http.StatusUnprocessableEntity, "unknown service bundle")
			return onboarding.Shape{}, false
		}
		s.storeError(w, err)
		return onboarding.Shape{}, false
	}
	sh, err := s.shapeOf(r, bp)
	if err == nil {
		err = onboarding.ValidateRequest(sh, req)
	}
	if err != nil {
		s.storeError(w, err)
		return onboarding.Shape{}, false
	}
	return sh, true
}

// nameStatus is what the form shows next to a project name.
type nameStatus struct {
	Status  string `json:"status"` // "available", "taken" or "unknown"
	Message string `json:"message,omitempty"`
}

// checkRequest says whether one project's names are free, without submitting.
func (s *Server) checkRequest(w http.ResponseWriter, r *http.Request, c caller) {
	if !s.checks.allow(c.ID) {
		w.Header().Set("Retry-After", "2")
		writeErr(w, http.StatusTooManyRequests, "too many checks, slow down")
		return
	}
	var b submitBody
	if !readJSON(w, r, &b) {
		return
	}
	if len(b.Request.Projects) != 1 {
		writeErr(w, http.StatusBadRequest, "check one project at a time")
		return
	}
	sh, ok := s.validShape(w, r, b.Blueprint, b.Request)
	if !ok {
		return
	}
	// Plinth's own projects first: the systems report those as free to reuse.
	err := s.d.Store.NamesHeld(r.Context(), naming.Normalize(b.Request.Tenant), b.Request.Projects[0].Normalized())
	var exists store.ErrProjectExists
	var held store.ErrNamespaceTaken
	switch {
	case errors.As(err, &exists), errors.As(err, &held):
		writeJSON(w, http.StatusOK, nameStatus{"taken", err.Error()})
		return
	case err != nil:
		s.storeError(w, err)
		return
	}
	code, message, err := s.namesInSystems(r.Context(), b.Blueprint, sh.Tiers, b.Request)
	switch {
	case err != nil:
		s.storeError(w, err)
	case code == 0:
		writeJSON(w, http.StatusOK, nameStatus{Status: "available"})
	case code == http.StatusConflict:
		writeJSON(w, http.StatusOK, nameStatus{"taken", message})
	default:
		writeJSON(w, http.StatusOK, nameStatus{"unknown", message})
	}
}

func (s *Server) submitRequest(w http.ResponseWriter, r *http.Request, c caller) {
	if !s.limiters.allow(c.ID) {
		w.Header().Set("Retry-After", "6")
		writeErr(w, http.StatusTooManyRequests, "too many requests, slow down")
		return
	}
	var b submitBody
	if !readJSON(w, r, &b) {
		return
	}
	developer := strings.TrimSpace(b.DeveloperEmail)
	if developer != "" {
		if !c.isEngineer() {
			writeErr(w, http.StatusForbidden, "only a platform engineer can request for someone else")
			return
		}
		if len(developer) > 254 || !strings.Contains(developer, "@") {
			writeErr(w, http.StatusBadRequest, "enter the developer's e-mail address")
			return
		}
	}
	sh, ok := s.validShape(w, r, b.Blueprint, b.Request)
	if !ok {
		return
	}
	code, message, err := s.namesInSystems(r.Context(), b.Blueprint, sh.Tiers, b.Request)
	if err != nil {
		s.storeError(w, err)
		return
	}
	if code != 0 {
		writeErr(w, code, message)
		return
	}
	rec, err := s.d.Store.SubmitRequest(r.Context(), store.Submit{
		Blueprint: b.Blueprint, UserID: c.ID, UserEmail: c.Email, Developer: developer, Req: b.Request,
	})
	if err != nil {
		s.storeError(w, err)
		return
	}
	w.Header().Set("Location", "/api/v1/requests/"+rec.ID)
	writeJSON(w, http.StatusAccepted, s.withPlans(r, rec)[0])
}

var validStatus = map[string]bool{
	store.StatusAwaiting: true, store.StatusPending: true, store.StatusRunning: true,
	store.StatusSucceeded: true, store.StatusFailed: true, store.StatusRejected: true, store.StatusCancelled: true, store.StatusAbandoned: true,
}

// decisionBody is the optional note that goes with an approval decision.
type decisionBody struct {
	Note string `json:"note"`
}

const maxNote = 500

// decide handles approve, reject and cancel of a request awaiting approval.
// Approve and reject are registered as administrator-only routes; cancel is
// for the requester or an administrator, and other people's requests are 404.
func (s *Server) decide(action string) handlerFunc {
	return func(w http.ResponseWriter, r *http.Request, c caller) {
		var b decisionBody
		if r.ContentLength != 0 && !readJSON(w, r, &b) {
			return // readJSON has already answered
		}
		note := strings.TrimSpace(b.Note)
		switch {
		case len(note) > maxNote:
			writeErr(w, http.StatusBadRequest, "the note is too long (500 characters at most)")
			return
		case action == store.DecisionReject && len(note) < 3:
			writeErr(w, http.StatusBadRequest, "give a reason for rejecting, so the requester knows what to change")
			return
		case action == store.DecisionRelease && len(note) < 3:
			writeErr(w, http.StatusBadRequest, "say why the request is given up (for example what was cleaned up), so the audit log explains it")
			return
		}
		rec, err := s.d.Store.GetRequest(r.Context(), r.PathValue("id"))
		if err != nil {
			s.storeError(w, err)
			return
		}
		ok, err := s.canAccess(r, c, rec)
		if err != nil {
			s.storeError(w, err)
			return
		}
		if !ok {
			writeErr(w, http.StatusNotFound, "not found")
			return
		}
		out, err := s.d.Store.DecideRequest(r.Context(), rec.ID, store.Decision{
			Action: action, ActorID: c.ID, ActorEmail: c.Email, ActorAdmin: c.isAdmin(), ActorApprover: c.worksAcrossTeams(), Note: note,
		})
		if err != nil {
			s.storeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, s.withPlans(r, out)[0])
	}
}

// canAccess says whether the caller may see and retry a request:
// administrators, platform engineers, whoever requested it and whoever it was
// requested for.
func (s *Server) canAccess(r *http.Request, c caller, rec store.RequestRecord) (bool, error) {
	if c.worksAcrossTeams() {
		return true, nil
	}
	return s.d.Store.Involves(r.Context(), rec.ID, c.ID)
}

func (s *Server) listRequests(w http.ResponseWriter, r *http.Request, c caller) {
	uid := c.ID
	if c.worksAcrossTeams() && r.URL.Query().Get("all") == "true" {
		uid = ""
	}
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	status := r.URL.Query().Get("status")
	if status != "" && !validStatus[status] {
		writeErr(w, http.StatusBadRequest, "unknown status")
		return
	}
	list, err := s.d.Store.ListRequests(r.Context(), uid, status, limit)
	if err != nil {
		s.storeError(w, err)
		return
	}
	if list == nil {
		list = []store.RequestRecord{}
	}
	sort.SliceStable(list, func(i, j int) bool { return list[i].CreatedAt.After(list[j].CreatedAt) })
	writeJSON(w, http.StatusOK, s.withPlans(r, list...))
}

func (s *Server) getRequest(w http.ResponseWriter, r *http.Request, c caller) {
	rec, err := s.d.Store.GetRequest(r.Context(), r.PathValue("id"))
	if err != nil {
		s.storeError(w, err)
		return
	}
	ok, err := s.canAccess(r, c, rec)
	if err != nil {
		s.storeError(w, err)
		return
	}
	if !ok { // do not reveal that other people's requests exist
		writeErr(w, http.StatusNotFound, "not found")
		return
	}
	writeJSON(w, http.StatusOK, s.withPlans(r, rec)[0])
}

func (s *Server) retryRequest(w http.ResponseWriter, r *http.Request, c caller) {
	if !s.limiters.allow(c.ID) {
		w.Header().Set("Retry-After", "6")
		writeErr(w, http.StatusTooManyRequests, "too many requests, slow down")
		return
	}
	rec, err := s.d.Store.GetRequest(r.Context(), r.PathValue("id"))
	if err != nil {
		s.storeError(w, err)
		return
	}
	ok, err := s.canAccess(r, c, rec)
	if err != nil {
		s.storeError(w, err)
		return
	}
	if !ok {
		writeErr(w, http.StatusNotFound, "not found")
		return
	}
	if err := s.d.Store.RetryRequest(r.Context(), rec.ID, c.Email); err != nil {
		s.storeError(w, err)
		return
	}
	rec, err = s.d.Store.GetRequest(r.Context(), rec.ID)
	if err != nil {
		s.storeError(w, err)
		return
	}
	writeJSON(w, http.StatusAccepted, s.withPlans(r, rec)[0])
}
