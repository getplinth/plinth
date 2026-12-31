package store

import (
	"context"
	"fmt"
	"slices"
	"time"
)

// Tenant is a team: a name that projects are grouped under. It has no members.
type Tenant struct {
	Name     string   `json:"name"`
	Projects []string `json:"projects"`
	// Git lists the kinds of Git host its projects were requested on.
	Git       []string  `json:"git"`
	CreatedAt time.Time `json:"created_at"`
}

// involves is the SQL condition for a request (alias r) that concerns one
// person: they made it, or an engineer made it for their e-mail address. The
// address counts only when it was verified, or unverified ones are trusted.
// userArg and trustArg are the numbers of the query's parameters for the
// user's id and that setting.
func involves(userArg, trustArg int) string {
	return fmt.Sprintf(`(r.requested_by = $%d OR (r.developer_email <> '' AND r.developer_email =
		(SELECT lower(me.email) FROM users me WHERE me.id = $%d AND (me.email_verified OR $%d))))`, userArg, userArg, trustArg)
}

// Involves reports whether the user made the request, or it was made for them.
func (s *Store) Involves(ctx context.Context, requestID, userID string) (bool, error) {
	var ok bool
	err := s.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM requests r WHERE r.id = $1 AND `+involves(2, 3)+`)`,
		requestID, userID, s.trustUnverifiedEmail.Load()).Scan(&ok)
	return ok, mapErr(err)
}

// ListTenants lists the teams the user has a request in, or every team when
// all is true (administrators).
func (s *Store) ListTenants(ctx context.Context, userID string, all bool) ([]Tenant, error) {
	return s.tenants(ctx, "", userID, all)
}

// GetTenant returns one team, or ErrNotFound when there is none the user may
// see under that name.
func (s *Store) GetTenant(ctx context.Context, name, userID string, all bool) (Tenant, error) {
	list, err := s.tenants(ctx, name, userID, all)
	if err != nil {
		return Tenant{}, err
	}
	if len(list) == 0 {
		return Tenant{}, ErrNotFound
	}
	return list[0], nil
}

// tenants lists teams with their projects; name "" means any.
func (s *Store) tenants(ctx context.Context, name, userID string, all bool) ([]Tenant, error) {
	q, args := `SELECT t.name, t.created_at FROM tenants t WHERE ($1 = '' OR t.name = $1)`, []any{name}
	if !all {
		q += ` AND EXISTS (SELECT 1 FROM requests r WHERE r.tenant_id = t.id AND ` + involves(2, 3) + `)`
		args = append(args, userID, s.trustUnverifiedEmail.Load())
	}
	rows, err := s.pool.Query(ctx, q+` ORDER BY t.name`, args...)
	if err != nil {
		return nil, err
	}
	var out []Tenant
	for rows.Next() {
		t := Tenant{Projects: []string{}, Git: []string{}}
		if err := rows.Scan(&t.Name, &t.CreatedAt); err != nil {
			rows.Close()
			return nil, err
		}
		out = append(out, t)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	by := map[string]*Tenant{}
	for i := range out {
		by[out[i].Name] = &out[i]
	}
	return out, s.loadProjects(ctx, by)
}

func (s *Store) loadProjects(ctx context.Context, byTenant map[string]*Tenant) error {
	rows, err := s.pool.Query(ctx, `SELECT t.name, p.name, g.driver FROM projects p JOIN tenants t ON t.id = p.tenant_id
		JOIN requests r ON r.id = p.request_id JOIN blueprints b ON b.id = r.blueprint_id
		JOIN integrations g ON g.id = b.gitsource_id ORDER BY p.name`)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var t, p, git string
		if err := rows.Scan(&t, &p, &git); err != nil {
			return err
		}
		if tn := byTenant[t]; tn != nil {
			tn.Projects = append(tn.Projects, p)
			if !slices.Contains(tn.Git, git) {
				tn.Git = append(tn.Git, git)
				slices.Sort(tn.Git)
			}
		}
	}
	return rows.Err()
}
