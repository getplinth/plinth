// Package gitlab is the GitSource driver for GitLab, both gitlab.com and
// self-managed. A team becomes a group (a subgroup of the blueprint's parent
// group) and each project a repository in it.
package gitlab

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/getplinth/plinth/internal/provider"
	"github.com/getplinth/plinth/internal/provider/gitrepo"
)

const managedTopic = "managed-by-plinth"

func init() {
	provider.Register(provider.KindGitSource, "gitlab", func(cfg map[string]string) (provider.Provider, error) {
		return FromConfig(cfg)
	})
}

// Driver implements provider.GitSource for one GitLab instance.
type Driver struct {
	c     *client
	caPEM string
	adopt bool
}

var _ provider.GitSource = (*Driver)(nil)

// FromConfig builds a driver from an integration's decrypted configuration.
//
//	base_url         instance URL, https (required)
//	token            access token with the "api" scope (required)
//	ca_cert          optional PEM CA bundle for a private CA
//	allow_http       "true" permits an http:// base_url (local testing only)
//	adopt_existing   "true" takes over repositories created before Plinth
func FromConfig(cfg map[string]string) (*Driver, error) {
	if cfg["base_url"] == "" || cfg["token"] == "" {
		return nil, errors.New(`gitlab: config "base_url" and "token" are required`)
	}
	u, err := url.Parse(cfg["base_url"])
	if err != nil || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return nil, fmt.Errorf("gitlab: invalid base_url %q", cfg["base_url"])
	}
	allowHTTP, _ := strconv.ParseBool(cfg["allow_http"])
	if u.Scheme != "https" && !(u.Scheme == "http" && allowHTTP) {
		return nil, errors.New("gitlab: base_url must be https (set allow_http only for local testing)")
	}
	c, err := newClient(u, cfg["token"], cfg["ca_cert"])
	if err != nil {
		return nil, err
	}
	d := &Driver{c: c, caPEM: cfg["ca_cert"]}
	d.adopt, _ = strconv.ParseBool(cfg["adopt_existing"])
	return d, nil
}

func (*Driver) Kind() provider.Kind { return provider.KindGitSource }
func (*Driver) Type() string        { return "gitlab" }

// Validate checks the server is reachable and the token works.
func (d *Driver) Validate(ctx context.Context) error {
	var me struct {
		Username string `json:"username"`
	}
	if err := d.c.do(ctx, "GET", "/user", nil, &me); err != nil {
		return fmt.Errorf("gitlab: token rejected: %w", err)
	}
	return nil
}

var (
	nameRe = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_-]{0,99}$`)
	varRe  = regexp.MustCompile(`^[A-Za-z0-9_]{1,255}$`)
)

// groupPath is the full path of a team's group, for example "tenants/shop".
func groupPath(g provider.GroupSpec) (string, error) {
	segments := []string{g.Name}
	if parent := strings.Trim(g.Parent, "/"); parent != "" {
		segments = append(strings.Split(parent, "/"), g.Name)
	}
	for _, s := range segments {
		if !nameRe.MatchString(s) {
			return "", fmt.Errorf("gitlab: invalid group name %q", s)
		}
	}
	return strings.Join(segments, "/"), nil
}

func projectPath(repo provider.RepoSpec) (string, error) {
	group, err := groupPath(repo.Group)
	if err != nil {
		return "", err
	}
	if !nameRe.MatchString(repo.Name) {
		return "", fmt.Errorf("gitlab: invalid repository name %q", repo.Name)
	}
	return group + "/" + repo.Name, nil
}

type groupInfo struct {
	ID          int    `json:"id"`
	Description string `json:"description"`
}

func (d *Driver) group(ctx context.Context, full string) (groupInfo, error) {
	var g groupInfo
	err := d.c.do(ctx, "GET", "/groups/"+url.PathEscape(full), nil, &g)
	return g, err
}

// checkOwn refuses a group Plinth did not make, so that nobody can add projects
// to someone else's group by typing its name.
func checkOwn(full string, g groupInfo) error {
	if strings.Contains(g.Description, managedTopic) {
		return nil
	}
	return provider.Refuse("gitlab: group %q already exists and was not made by Plinth (to let Plinth use it, add %s to its description in GitLab, then retry)", full, managedTopic)
}

// EnsureGroup creates the team's group if it is missing, marked as made by
// Plinth. An existing group is used only if it carries that mark. The parent
// group is never created: an administrator makes it once.
func (d *Driver) EnsureGroup(ctx context.Context, spec provider.GroupSpec) (provider.Outputs, error) {
	full, err := groupPath(spec)
	if err != nil {
		return nil, err
	}
	existing, err := d.group(ctx, full)
	switch {
	case err == nil:
		if err := checkOwn(full, existing); err != nil {
			return nil, err
		}
		return provider.Outputs{"name": full, "created": "false"}, nil
	case !isStatus(err, 404):
		return nil, err
	}
	body := map[string]any{"name": spec.Name, "path": spec.Name, "visibility": "private", "description": managedTopic}
	if parent := strings.Trim(spec.Parent, "/"); parent != "" {
		p, err := d.group(ctx, parent)
		if err != nil {
			return nil, fmt.Errorf("gitlab: parent group %q (create it first, and give the token access to it): %w", parent, err)
		}
		body["parent_id"] = p.ID
	}
	if err := d.c.do(ctx, "POST", "/groups", body, nil); err != nil {
		if now, again := d.group(ctx, full); again == nil { // created concurrently
			if err := checkOwn(full, now); err != nil {
				return nil, err
			}
			return provider.Outputs{"name": full, "created": "false"}, nil
		}
		return nil, fmt.Errorf("gitlab: create group %q (gitlab.com needs a parent group): %w", full, err)
	}
	return provider.Outputs{"name": full, "created": "true"}, nil
}

type projectInfo struct {
	ID            int      `json:"id"`
	EmptyRepo     bool     `json:"empty_repo"`
	DefaultBranch string   `json:"default_branch"`
	CloneURL      string   `json:"http_url_to_repo"`
	WebURL        string   `json:"web_url"`
	FullName      string   `json:"path_with_namespace"`
	Topics        []string `json:"topics"`
	// MarkedForDeletion is set while GitLab keeps a deleted project.
	MarkedForDeletion string `json:"marked_for_deletion_on"`
}

func (p projectInfo) managed() bool { return slices.Contains(p.Topics, managedTopic) }

func (d *Driver) project(ctx context.Context, full string) (projectInfo, error) {
	var p projectInfo
	err := d.c.do(ctx, "GET", "/projects/"+url.PathEscape(full), nil, &p)
	return p, err
}

// EnsureRepository creates the repository and, while it is still empty,
// populates it from the template (all branches and tags). An existing repo
// that already has content is never modified. Outputs: created, populated,
// full_name, html_url, clone_url, default_branch.
func (d *Driver) EnsureRepository(ctx context.Context, spec provider.RepoSpec) (provider.Outputs, error) {
	full, err := projectPath(spec)
	if err != nil {
		return nil, err
	}
	if spec.TemplateRepo != "" { // fail on bad input before creating anything
		if _, _, err := d.source().TemplateURL(spec.TemplateRepo); err != nil {
			return nil, fmt.Errorf("gitlab: %w", err)
		}
	}
	for _, b := range spec.ExtraBranches {
		if !nameRe.MatchString(b) {
			return nil, fmt.Errorf("gitlab: invalid branch name %q", b)
		}
	}

	created := false
	info, err := d.project(ctx, full)
	switch {
	case isStatus(err, 404):
		info, err = d.createProject(ctx, spec)
		if err != nil {
			return nil, err
		}
		created = true
	case err != nil:
		return nil, err
	case info.MarkedForDeletion != "":
		return nil, fmt.Errorf("gitlab: %s is waiting to be deleted; restore it or remove it for good in GitLab", full)
	case !info.managed():
		if !d.adopt {
			return nil, fmt.Errorf("gitlab: repository %s exists but is not managed by Plinth (set adopt_existing to take it over)", full)
		}
		topics := append(slices.Clone(info.Topics), managedTopic)
		if err := d.c.do(ctx, "PUT", "/projects/"+strconv.Itoa(info.ID), map[string]any{"topics": topics}, nil); err != nil {
			return nil, fmt.Errorf("gitlab: take over %s: %w", full, err)
		}
	}
	id := "/projects/" + strconv.Itoa(info.ID)

	populated := false
	if info.EmptyRepo && spec.TemplateRepo != "" {
		// The push below carries the token, so only send it where base_url points.
		if u, err := url.Parse(info.CloneURL); err != nil || u.Scheme != d.c.base.Scheme || u.Host != d.c.base.Host {
			return nil, fmt.Errorf("gitlab: clone address %q does not match base_url; set base_url to GitLab's external URL", info.CloneURL)
		}
		head, err := d.source().Populate(ctx, spec.TemplateRepo, info.CloneURL, spec.TemplateVars)
		if err != nil {
			return nil, fmt.Errorf("gitlab: %w", err)
		}
		// GitLab processes a push in the background.
		if info, err = d.waitNotEmpty(ctx, full); err != nil {
			return nil, err
		}
		if head != "" && head != info.DefaultBranch {
			if err := d.c.do(ctx, "PUT", id, map[string]any{"default_branch": head}, nil); err != nil {
				return nil, fmt.Errorf("gitlab: set default branch: %w", err)
			}
			info.DefaultBranch = head
		}
		populated = true
	}

	if !info.EmptyRepo {
		for _, b := range spec.ExtraBranches {
			err := d.c.do(ctx, "GET", id+"/repository/branches/"+url.PathEscape(b), nil, nil)
			if err == nil {
				continue
			}
			if !isStatus(err, 404) {
				return nil, err
			}
			q := url.Values{"branch": {b}, "ref": {info.DefaultBranch}}
			if err := d.c.do(ctx, "POST", id+"/repository/branches?"+q.Encode(), nil, nil); err != nil {
				return nil, fmt.Errorf("gitlab: create branch %q: %w", b, err)
			}
		}
	}

	return provider.Outputs{
		"created": strconv.FormatBool(created), "populated": strconv.FormatBool(populated),
		"full_name": info.FullName, "html_url": info.WebURL, "clone_url": info.CloneURL,
		"default_branch": info.DefaultBranch,
	}, nil
}

func (d *Driver) createProject(ctx context.Context, spec provider.RepoSpec) (projectInfo, error) {
	var info projectInfo
	full, err := groupPath(spec.Group)
	if err != nil {
		return info, err
	}
	group, err := d.group(ctx, full)
	if err != nil {
		return info, fmt.Errorf("gitlab: group %q: %w", full, err)
	}
	visibility := "private"
	if !spec.Private {
		visibility = "public"
	}
	body := map[string]any{
		"name": spec.Name, "path": spec.Name, "namespace_id": group.ID,
		"description": spec.Description, "visibility": visibility,
		"initialize_with_readme": false, "topics": []string{managedTopic},
	}
	if err := d.c.do(ctx, "POST", "/projects", body, &info); err != nil {
		return info, fmt.Errorf("gitlab: create repository %s/%s (a public one needs a public group): %w", full, spec.Name, err)
	}
	return info, nil
}

// waitNotEmpty polls until the repository reports content (up to 30s).
func (d *Driver) waitNotEmpty(ctx context.Context, full string) (projectInfo, error) {
	deadline := time.Now().Add(30 * time.Second)
	for {
		p, err := d.project(ctx, full)
		if err != nil || !p.EmptyRepo {
			return p, err
		}
		if time.Now().After(deadline) {
			return p, errors.New("gitlab: repository still reports empty 30s after the push")
		}
		select {
		case <-ctx.Done():
			return p, ctx.Err()
		case <-time.After(250 * time.Millisecond):
		}
	}
}

// source is what copying a template needs to know about this instance. GitLab
// takes an access token as the password of any user name over http(s).
func (d *Driver) source() gitrepo.Source {
	basic := base64.StdEncoding.EncodeToString([]byte("oauth2:" + d.c.token))
	return gitrepo.Source{
		Base: d.c.base, Token: d.c.token, AuthHeader: "Authorization: Basic " + basic,
		CAPEM: d.caPEM, Nested: true,
	}
}

// requireManaged enforces the ownership rule for operations on an existing repo.
func (d *Driver) requireManaged(ctx context.Context, full, what string) (projectInfo, error) {
	p, err := d.project(ctx, full)
	if err != nil {
		return p, err
	}
	if !p.managed() {
		return p, fmt.Errorf("gitlab: refusing to %s %s: repository is not managed by Plinth", what, full)
	}
	return p, nil
}

// maskable says whether GitLab can hide a value in job logs.
func maskable(value string) bool {
	return len(value) >= 8 && !strings.ContainsFunc(value, unicode.IsSpace)
}

// sensitive says whether a variable must never be stored unmasked.
func sensitive(key string) bool {
	k := strings.ToUpper(key)
	return strings.Contains(k, "PASS") || strings.Contains(k, "TOKEN") || strings.Contains(k, "SECRET") || strings.Contains(k, "AUTH")
}

// SetVariable creates or updates a CI/CD variable of the repository, for one
// environment when Scope is set. Only Plinth-managed repositories are written
// to.
func (d *Driver) SetVariable(ctx context.Context, repo provider.RepoSpec, v provider.VariableSpec) error {
	full, err := projectPath(repo)
	if err != nil {
		return err
	}
	if !varRe.MatchString(v.Key) {
		return fmt.Errorf("gitlab: invalid variable name %q (letters, digits and _)", v.Key)
	}
	if v.Value == "" {
		return fmt.Errorf("gitlab: variable %q has an empty value", v.Key)
	}
	masked := v.Masked && maskable(v.Value)
	if v.Masked && !masked && sensitive(v.Key) {
		return fmt.Errorf("gitlab: variable %q cannot be masked (needs 8 or more characters and no spaces), so it is not stored", v.Key)
	}
	p, err := d.requireManaged(ctx, full, "write variables to")
	if err != nil {
		return err
	}
	scope := v.Scope
	if scope == "" {
		scope = "*"
	}
	kind := "env_var"
	if v.File {
		kind = "file"
	}
	// raw: GitLab must not expand "$" inside the value.
	body := map[string]any{
		"value": v.Value, "masked": masked, "raw": true,
		"variable_type": kind, "environment_scope": scope,
	}
	base := "/projects/" + strconv.Itoa(p.ID) + "/variables"
	filter := url.Values{"filter[environment_scope]": {scope}}
	err = d.c.do(ctx, "PUT", base+"/"+v.Key+"?"+filter.Encode(), body, nil)
	if isStatus(err, 404) {
		body["key"] = v.Key
		err = d.c.do(ctx, "POST", base, body, nil)
	}
	if err != nil {
		// GitLab may quote the value back; never pass that on.
		return fmt.Errorf("gitlab: set variable %q: %s", v.Key, strings.ReplaceAll(err.Error(), v.Value, "***"))
	}
	return nil
}

// DeleteRepository deletes a Plinth-managed repository. Idempotent. GitLab may
// keep a deleted project for some days before removing it.
func (d *Driver) DeleteRepository(ctx context.Context, spec provider.RepoSpec) error {
	full, err := projectPath(spec)
	if err != nil {
		return err
	}
	p, err := d.project(ctx, full)
	if isStatus(err, 404) || (err == nil && p.MarkedForDeletion != "") {
		return nil
	}
	if err != nil {
		return err
	}
	if !p.managed() {
		return fmt.Errorf("gitlab: refusing to delete %s: repository is not managed by Plinth", full)
	}
	if err := d.c.do(ctx, "DELETE", "/projects/"+strconv.Itoa(p.ID), nil, nil); err != nil && !isStatus(err, 404) {
		return fmt.Errorf("gitlab: delete %s: %w", full, err)
	}
	return nil
}

// CheckRepository reports whether the group or the repository is taken.
func (d *Driver) CheckRepository(ctx context.Context, spec provider.RepoSpec) error {
	full, err := projectPath(spec)
	if err != nil {
		return provider.Refuse("%v", err)
	}
	group, err := groupPath(spec.Group)
	if err != nil {
		return provider.Refuse("%v", err)
	}
	g, err := d.group(ctx, group)
	if isStatus(err, 404) {
		return nil // no group, so no repository in it either
	}
	if err != nil {
		return err
	}
	if err := checkOwn(group, g); err != nil {
		return err
	}
	info, err := d.project(ctx, full)
	switch {
	case isStatus(err, 404):
		return nil
	case err != nil:
		return err
	case info.MarkedForDeletion != "":
		return provider.Refuse("gitlab: %s is waiting to be deleted; restore it or remove it for good in GitLab", full)
	case !info.managed() && !d.adopt:
		return provider.Refuse("gitlab: repository %s exists but is not managed by Plinth", full)
	}
	return nil
}
