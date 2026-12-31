// Package acr is the Registry driver for Azure Container Registry.
//
// Mapping of the generic concepts:
//
//	RegistrySpec.Repo  -> a scope map covering the repository <repo> and every
//	                      repository under <repo>/; images are pushed as
//	                      <login server>/<repo>[/<image>]. ACR creates a
//	                      repository on the first push.
//	credential         -> a token bound to that scope map, limited to
//	                      pull and push
//
// Ownership: a scope map counts as Plinth-managed when its description says so.
// Others are refused unless adopt_existing is set.
package acr

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/getplinth/plinth/internal/naming"
	"github.com/getplinth/plinth/internal/provider"
)

func init() {
	provider.Register(provider.KindRegistry, "acr", func(cfg map[string]string) (provider.Provider, error) {
		return FromConfig(cfg)
	})
}

// Driver implements provider.Registry for one Azure Container Registry.
type Driver struct {
	c     *client
	adopt bool
}

var _ provider.Registry = (*Driver)(nil)

const managedBy = "Managed by Plinth"

var (
	guidRe     = regexp.MustCompile(`^[0-9a-fA-F]{8}(-[0-9a-fA-F]{4}){3}-[0-9a-fA-F]{12}$`)
	groupRe    = regexp.MustCompile(`^[\p{L}\p{N}_().-]{1,90}$`)
	registryRe = regexp.MustCompile(`^[a-zA-Z0-9]{5,50}$`)
	repoRe     = regexp.MustCompile(`^[a-z0-9]+((\.|_|__|-+)[a-z0-9]+)*$`)
)

// FromConfig builds a driver from an integration's decrypted configuration.
//
//	tenant_id        Microsoft Entra tenant ID (required)
//	client_id        app registration (application) ID (required)
//	client_secret    its secret (required)
//	subscription_id  subscription holding the registry (required)
//	resource_group   (required)
//	registry_name    registry name, without ".azurecr.io" (required)
//	adopt_existing   "true" takes over scope maps and tokens Plinth did not create
func FromConfig(cfg map[string]string) (*Driver, error) {
	for _, f := range []struct {
		key string
		re  *regexp.Regexp
	}{
		{"tenant_id", guidRe}, {"client_id", guidRe}, {"client_secret", nil},
		{"subscription_id", guidRe}, {"resource_group", groupRe}, {"registry_name", registryRe},
	} {
		switch v := cfg[f.key]; {
		case v == "":
			return nil, fmt.Errorf("acr: config %q is required", f.key)
		case f.re != nil && !f.re.MatchString(v):
			return nil, fmt.Errorf("acr: invalid %s %q", f.key, v)
		}
	}
	d := &Driver{c: &client{
		login:      &url.URL{Scheme: "https", Host: "login.microsoftonline.com"},
		management: &url.URL{Scheme: "https", Host: "management.azure.com"},
		tenant:     cfg["tenant_id"], id: cfg["client_id"], secret: cfg["client_secret"],
		registry: "/subscriptions/" + cfg["subscription_id"] + "/resourceGroups/" + cfg["resource_group"] +
			"/providers/Microsoft.ContainerRegistry/registries/" + cfg["registry_name"],
		hc: newHTTPClient(), poll: 2 * time.Second,
	}}
	d.adopt, _ = strconv.ParseBool(cfg["adopt_existing"])
	return d, nil
}

func (*Driver) Kind() provider.Kind { return provider.KindRegistry }
func (*Driver) Type() string        { return "acr" }

// Validate checks the sign-in and that the registry can be read.
func (d *Driver) Validate(ctx context.Context) error {
	_, err := d.loginServer(ctx)
	return err
}

func (d *Driver) loginServer(ctx context.Context) (string, error) {
	var r struct {
		Properties struct {
			LoginServer string `json:"loginServer"`
		} `json:"properties"`
	}
	if _, err := d.c.request(ctx, http.MethodGet, d.c.url(""), nil, &r); err != nil {
		return "", fmt.Errorf("acr: read registry: %w", err)
	}
	if r.Properties.LoginServer == "" {
		return "", errors.New("acr: the registry reports no login server")
	}
	return r.Properties.LoginServer, nil
}

// Azure limits scope map and token names to 50 letters, digits and hyphens.
const maxName = 50

var notNameChar = regexp.MustCompile(`[^a-zA-Z0-9-]`)

// azureName applies suffix to repo. A name Azure would reject is shortened and
// given a code derived from the full name, so two projects cannot collide.
func azureName(repo string, suffix func(string) string) string {
	clean := notNameChar.ReplaceAllString(repo, "-")
	if clean == repo && len(suffix(repo)) <= maxName {
		return suffix(repo)
	}
	sum := sha256.Sum256([]byte(repo))
	code := "-" + hex.EncodeToString(sum[:4])
	keep := min(len(clean), maxName-len(suffix(""))-len(code))
	return suffix(clean[:keep] + code)
}

func checkRepo(name string) error {
	if len(name) > 200 || !repoRe.MatchString(name) {
		return fmt.Errorf("acr: invalid repository name %q", name)
	}
	return nil
}

// actions is exactly pull and push on the repository and everything under it.
func actions(repo string) []string {
	var out []string
	for _, r := range []string{repo, repo + "/*"} {
		out = append(out, "repositories/"+r+"/content/read", "repositories/"+r+"/content/write")
	}
	return out
}

type scopeMap struct {
	ID         string `json:"id"`
	Properties struct {
		Description       string   `json:"description"`
		Actions           []string `json:"actions"`
		ProvisioningState string   `json:"provisioningState"`
	} `json:"properties"`
}

type token struct {
	ID         string `json:"id"`
	Properties struct {
		ScopeMapID  string `json:"scopeMapId"`
		Status      string `json:"status"`
		Credentials struct {
			Passwords []struct {
				Name string `json:"name"`
			} `json:"passwords"`
		} `json:"credentials"`
		ProvisioningState string `json:"provisioningState"`
	} `json:"properties"`
}

func sameActions(a, b []string) bool {
	a, b = slices.Sorted(slices.Values(a)), slices.Sorted(slices.Values(b))
	return slices.Equal(a, b)
}

func (d *Driver) get(ctx context.Context, path string, out any) error {
	_, err := d.c.request(ctx, http.MethodGet, d.c.url(path), nil, out)
	return err
}

// put creates or updates a resource and waits until Azure has finished.
func (d *Driver) put(ctx context.Context, path string, properties map[string]any, out any, state func() string) error {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	if _, err := d.c.request(ctx, http.MethodPut, d.c.url(path), map[string]any{"properties": properties}, nil); err != nil {
		return err
	}
	for {
		if err := d.get(ctx, path, out); err != nil && !isNotFound(err) {
			return err
		}
		switch s := state(); s {
		case "Succeeded":
			return nil
		case "Failed", "Canceled":
			return fmt.Errorf("azure reports %s", s)
		}
		if err := d.c.wait(ctx); err != nil {
			return err
		}
	}
}

// remove deletes a resource and waits until it is gone.
func (d *Driver) remove(ctx context.Context, path string) error {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	if _, err := d.c.request(ctx, http.MethodDelete, d.c.url(path), nil, nil); err != nil {
		if isNotFound(err) {
			return nil
		}
		return err
	}
	for {
		switch err := d.get(ctx, path, nil); {
		case isNotFound(err):
			return nil
		case err != nil:
			return err
		}
		if err := d.c.wait(ctx); err != nil {
			return err
		}
	}
}

func scopeMapPath(repo string) string { return "/scopeMaps/" + azureName(repo, naming.ScopeMap) }
func tokenPath(repo string) string    { return "/tokens/" + azureName(repo, naming.RegistryToken) }

// ensureScopeMap returns the repository's scope map, creating it or putting
// its permissions back as needed. With create false a missing one is an error.
func (d *Driver) ensureScopeMap(ctx context.Context, repo string, create bool) (sm scopeMap, created bool, err error) {
	path := scopeMapPath(repo)
	switch err := d.get(ctx, path, &sm); {
	case isNotFound(err) && create:
		created = true
	case err != nil:
		return sm, false, fmt.Errorf("acr: scope map for %q: %w", repo, err)
	case sm.Properties.Description != managedBy && !d.adopt:
		return sm, false, fmt.Errorf("acr: scope map for %q exists but was not created by Plinth (set adopt_existing to take it over)", repo)
	case sm.Properties.Description == managedBy && sameActions(sm.Properties.Actions, actions(repo)):
		return sm, false, nil
	}
	want := map[string]any{"description": managedBy, "actions": actions(repo)}
	sm = scopeMap{}
	if err := d.put(ctx, path, want, &sm, func() string { return sm.Properties.ProvisioningState }); err != nil {
		return sm, false, fmt.Errorf("acr: save scope map for %q: %w", repo, err)
	}
	return sm, created, nil
}

func outputs(server, repo string, created bool) provider.Outputs {
	return provider.Outputs{
		"project": repo, "server": server, "image_prefix": server + "/" + repo,
		"created": strconv.FormatBool(created),
	}
}

// EnsureRepository creates the repository's scope map if it does not exist.
// Outputs: project, server, image_prefix, created.
func (d *Driver) EnsureRepository(ctx context.Context, spec provider.RegistrySpec) (provider.Outputs, error) {
	if err := checkRepo(spec.Repo); err != nil {
		return nil, err
	}
	server, err := d.loginServer(ctx)
	if err != nil {
		return nil, err
	}
	_, created, err := d.ensureScopeMap(ctx, spec.Repo, true)
	if err != nil {
		return nil, err
	}
	return outputs(server, spec.Repo, created), nil
}

// EnsureCredential issues a token limited to the repository. The password
// exists only in the returned Credential (keys: server, username, password) and
// only when newly created or rotated, or when the token had none, was disabled
// or pointed at other permissions.
func (d *Driver) EnsureCredential(ctx context.Context, spec provider.RegistrySpec) (provider.Issued, error) {
	var zero provider.Issued
	if err := checkRepo(spec.Repo); err != nil {
		return zero, err
	}
	server, err := d.loginServer(ctx)
	if err != nil {
		return zero, err
	}
	sm, _, err := d.ensureScopeMap(ctx, spec.Repo, false)
	if err != nil {
		return zero, err
	}
	path, name := tokenPath(spec.Repo), azureName(spec.Repo, naming.RegistryToken)
	issued := provider.Issued{Outputs: outputs(server, spec.Repo, false)}
	issued.Outputs["username"] = name

	var t token
	switch err := d.get(ctx, path, &t); {
	case isNotFound(err):
	case err != nil:
		return zero, fmt.Errorf("acr: token for %q: %w", spec.Repo, err)
	case !strings.EqualFold(t.Properties.ScopeMapID, sm.ID) && !d.adopt:
		return zero, fmt.Errorf("acr: token %q exists with other permissions (set adopt_existing to take it over)", name)
	}
	usable := strings.EqualFold(t.Properties.ScopeMapID, sm.ID) && t.Properties.Status == "enabled"
	hasPassword := false
	for _, p := range t.Properties.Credentials.Passwords {
		hasPassword = hasPassword || p.Name == "password1"
	}
	if usable && hasPassword && !spec.Rotate {
		return issued, nil
	}
	if !usable {
		want := map[string]any{"scopeMapId": sm.ID, "status": "enabled"}
		t = token{}
		if err := d.put(ctx, path, want, &t, func() string { return t.Properties.ProvisioningState }); err != nil {
			return zero, fmt.Errorf("acr: save token for %q: %w", spec.Repo, err)
		}
	}

	var creds struct {
		Passwords []struct {
			Name  string `json:"name"`
			Value string `json:"value"`
		} `json:"passwords"`
	}
	body := map[string]any{"tokenId": t.ID, "name": "password1"}
	if err := d.c.result(ctx, "/generateCredentials", body, &creds); err != nil {
		return zero, fmt.Errorf("acr: create password for %q: %w", spec.Repo, err)
	}
	for _, p := range creds.Passwords {
		if p.Name == "password1" && p.Value != "" {
			issued.Credential = provider.Credential{"server": server, "username": name, "password": p.Value}
			return issued, nil
		}
	}
	return zero, errors.New("acr: token password created without a value")
}

// DeleteRepository removes a Plinth-managed token and scope map. Images already
// pushed are left in the registry.
func (d *Driver) DeleteRepository(ctx context.Context, spec provider.RegistrySpec) error {
	if err := checkRepo(spec.Repo); err != nil {
		return err
	}
	var sm scopeMap
	if err := d.get(ctx, scopeMapPath(spec.Repo), &sm); err != nil {
		if isNotFound(err) {
			return nil
		}
		return fmt.Errorf("acr: scope map for %q: %w", spec.Repo, err)
	}
	if sm.Properties.Description != managedBy {
		return fmt.Errorf("acr: refusing to delete %q: its scope map is not managed by Plinth", spec.Repo)
	}
	var t token
	switch err := d.get(ctx, tokenPath(spec.Repo), &t); {
	case isNotFound(err):
	case err != nil:
		return fmt.Errorf("acr: token for %q: %w", spec.Repo, err)
	case strings.EqualFold(t.Properties.ScopeMapID, sm.ID):
		if err := d.remove(ctx, tokenPath(spec.Repo)); err != nil {
			return fmt.Errorf("acr: delete token for %q: %w", spec.Repo, err)
		}
	}
	if err := d.remove(ctx, scopeMapPath(spec.Repo)); err != nil {
		return fmt.Errorf("acr: delete scope map for %q: %w", spec.Repo, err)
	}
	return nil
}

// CheckRepository reports whether the repository's scope map or token is taken.
func (d *Driver) CheckRepository(ctx context.Context, spec provider.RegistrySpec) error {
	if err := checkRepo(spec.Repo); err != nil {
		return provider.Refuse("%v", err)
	}
	var sm scopeMap
	haveMap := true
	switch err := d.get(ctx, scopeMapPath(spec.Repo), &sm); {
	case isNotFound(err):
		haveMap = false
	case err != nil:
		return fmt.Errorf("acr: scope map for %q: %w", spec.Repo, err)
	case sm.Properties.Description != managedBy && !d.adopt:
		return provider.Refuse("acr: scope map for %q exists but was not created by Plinth", spec.Repo)
	}
	var t token
	switch err := d.get(ctx, tokenPath(spec.Repo), &t); {
	case isNotFound(err):
		return nil
	case err != nil:
		return fmt.Errorf("acr: token for %q: %w", spec.Repo, err)
	}
	if (!haveMap || !strings.EqualFold(t.Properties.ScopeMapID, sm.ID)) && !d.adopt {
		return provider.Refuse("acr: token %q exists with other permissions", azureName(spec.Repo, naming.RegistryToken))
	}
	return nil
}
