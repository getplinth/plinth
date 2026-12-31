package gitlab

// The tests run the driver against a pretend GitLab: enough of the REST API,
// plus real git over http, so copying a template is exercised too.

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/cgi"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/getplinth/plinth/internal/provider"
)

const testToken = "glpat-secret-token"

type variable struct {
	Value, Type string
	Masked, Raw bool
}

type fake struct {
	t       *testing.T
	url     string
	gitRoot string
	groups  map[string]int
	// descriptions of groups, by path.
	descriptions map[string]string
	projects     map[string]*projectInfo
	branches     map[string]bool
	vars         map[string]variable // "key@scope"
	deleted      int
	nextID       int
}

func newFake(t *testing.T) (*fake, *Driver) {
	f := &fake{t: t, gitRoot: t.TempDir(), groups: map[string]int{"tenants": 1}, descriptions: map[string]string{},
		projects: map[string]*projectInfo{}, branches: map[string]bool{}, vars: map[string]variable{}, nextID: 1}
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	f.url = srv.URL
	d, err := FromConfig(map[string]string{"base_url": srv.URL, "token": testToken, "allow_http": "true"})
	if err != nil {
		t.Fatal(err)
	}
	return f, d
}

func (f *fake) git(dir string, args ...string) string {
	f.t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1",
		"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.test", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.test")
	out, err := cmd.CombinedOutput()
	if err != nil {
		f.t.Fatalf("git %v: %v: %s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func (f *fake) bare(path string) string {
	dir := filepath.Join(f.gitRoot, path+".git")
	f.git(f.gitRoot, "init", "--quiet", "--bare", "--initial-branch=main", dir)
	f.git(dir, "config", "http.receivepack", "true")
	return dir
}

func (f *fake) serveGit(w http.ResponseWriter, r *http.Request) {
	want := "Basic " + base64.StdEncoding.EncodeToString([]byte("oauth2:"+testToken))
	if r.Header.Get("Authorization") != want {
		http.Error(w, "no", http.StatusUnauthorized)
		return
	}
	bin, err := exec.LookPath("git")
	if err != nil {
		f.t.Fatal(err)
	}
	(&cgi.Handler{Path: bin, Args: []string{"http-backend"},
		Env: []string{"GIT_PROJECT_ROOT=" + f.gitRoot, "GIT_HTTP_EXPORT_ALL=1", "REMOTE_USER=oauth2"}}).ServeHTTP(w, r)
}

func (f *fake) byID(id string) (string, *projectInfo) {
	for path, p := range f.projects {
		if strconv.Itoa(p.ID) == id {
			return path, p
		}
	}
	return "", nil
}

func (f *fake) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if !strings.HasPrefix(r.URL.Path, "/api/v4/") {
		f.serveGit(w, r)
		return
	}
	if r.Header.Get("PRIVATE-TOKEN") != testToken {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	var body map[string]any
	_ = json.NewDecoder(r.Body).Decode(&body)
	str := func(k string) string { s, _ := body[k].(string); return s }
	send := func(code int, v any) {
		w.WriteHeader(code)
		_ = json.NewEncoder(w).Encode(v)
	}
	notFound := func() { send(404, map[string]string{"message": "404 Not Found"}) }

	// EscapedPath keeps %2F, so a full path stays one segment.
	seg := strings.Split(strings.TrimPrefix(r.URL.EscapedPath(), "/api/v4/"), "/")
	unescape := func(s string) string { return strings.ReplaceAll(s, "%2F", "/") }
	switch {
	case seg[0] == "user":
		send(200, map[string]string{"username": "plinth"})
	case seg[0] == "groups" && r.Method == "GET":
		if id, ok := f.groups[unescape(seg[1])]; ok {
			send(200, groupInfo{ID: id, Description: f.descriptions[unescape(seg[1])]})
			return
		}
		notFound()
	case seg[0] == "groups" && r.Method == "POST":
		path := str("path")
		for p, id := range f.groups {
			if body["parent_id"] == float64(id) {
				path = p + "/" + path
				break
			}
		}
		f.nextID++
		f.groups[path] = f.nextID
		f.descriptions[path] = str("description")
		send(201, groupInfo{ID: f.nextID})
	case seg[0] == "projects" && len(seg) == 1:
		var group string
		for p, id := range f.groups {
			if body["namespace_id"] == float64(id) {
				group = p
			}
		}
		full := group + "/" + str("path")
		f.bare(full)
		f.nextID++
		f.projects[full] = &projectInfo{ID: f.nextID, EmptyRepo: true, FullName: full,
			CloneURL: f.url + "/" + full + ".git", Topics: []string{managedTopic}}
		send(201, f.projects[full])
	case seg[0] == "projects" && len(seg) == 2 && r.Method == "GET":
		p, ok := f.projects[unescape(seg[1])]
		if !ok {
			notFound()
			return
		}
		if dir := filepath.Join(f.gitRoot, unescape(seg[1])+".git"); p.EmptyRepo {
			if f.git(dir, "for-each-ref", "refs/heads") != "" {
				p.EmptyRepo, p.DefaultBranch = false, "main"
			}
		}
		send(200, p)
	case seg[0] == "projects" && len(seg) == 2:
		_, p := f.byID(seg[1])
		if r.Method == "DELETE" {
			f.deleted++
			p.MarkedForDeletion = "2030-01-01"
		}
		if topics, ok := body["topics"].([]any); ok {
			p.Topics = nil
			for _, topic := range topics {
				p.Topics = append(p.Topics, topic.(string))
			}
		}
		send(202, p)
	case seg[2] == "repository" && r.Method == "GET":
		if f.branches[seg[4]] {
			send(200, map[string]string{"name": seg[4]})
			return
		}
		notFound()
	case seg[2] == "repository":
		f.branches[r.URL.Query().Get("branch")] = true
		send(201, map[string]string{})
	case seg[2] == "variables":
		key, scope := str("key"), str("environment_scope")
		if r.Method == "PUT" {
			key, scope = seg[3], r.URL.Query().Get("filter[environment_scope]")
			if _, ok := f.vars[key+"@"+scope]; !ok {
				notFound()
				return
			}
		}
		masked, _ := body["masked"].(bool)
		raw, _ := body["raw"].(bool)
		f.vars[key+"@"+scope] = variable{Value: str("value"), Type: str("variable_type"), Masked: masked, Raw: raw}
		send(200, map[string]string{})
	default:
		f.t.Errorf("unexpected request %s %s", r.Method, r.URL)
		notFound()
	}
}

var team = provider.GroupSpec{Name: "shop", Parent: "tenants"}

func TestFromConfig(t *testing.T) {
	cases := map[string]map[string]string{
		"no token":        {"base_url": "https://gitlab.example.com"},
		"http by default": {"base_url": "http://gitlab.example.com", "token": "t"},
		"creds in url":    {"base_url": "https://u:p@gitlab.example.com", "token": "t"},
		"not a url":       {"base_url": "::::", "token": "t"},
		"bad ca":          {"base_url": "https://gitlab.example.com", "token": "t", "ca_cert": "nope"},
	}
	for name, cfg := range cases {
		if _, err := FromConfig(cfg); err == nil {
			t.Errorf("%s: expected error", name)
		}
	}
	if _, err := provider.New(provider.KindGitSource, "gitlab", map[string]string{}); err == nil || !strings.Contains(err.Error(), "required") {
		t.Fatalf("driver should be registered and validate config, got %v", err)
	}
}

func TestEnsureGroupCreatesASubgroupOnce(t *testing.T) {
	f, d := newFake(t)
	ctx := context.Background()
	for _, want := range []string{"true", "false"} {
		out, err := d.EnsureGroup(ctx, team)
		if err != nil || out["created"] != want {
			t.Fatalf("got (%v, %v), want created=%s", out, err, want)
		}
	}
	if _, ok := f.groups["tenants/shop"]; !ok {
		t.Fatalf("groups: %v", f.groups)
	}
	if _, err := d.EnsureGroup(ctx, provider.GroupSpec{Name: "x", Parent: "missing"}); err == nil || !strings.Contains(err.Error(), "parent group") {
		t.Errorf("missing parent: %v", err)
	}
	if _, err := d.EnsureGroup(ctx, provider.GroupSpec{Name: "../x", Parent: "tenants"}); err == nil {
		t.Error("bad name should be rejected")
	}
}

func TestEnsureGroupRefusesAGroupItDidNotMake(t *testing.T) {
	f, d := newFake(t)
	ctx := context.Background()
	f.groups["tenants/shop"] = 7
	f.descriptions["tenants/shop"] = "Shop team"
	if _, err := d.EnsureGroup(ctx, team); err == nil || !strings.Contains(err.Error(), "not made by Plinth") {
		t.Fatalf("unmarked group: %v", err)
	}
	var taken provider.RefusedError
	if err := d.CheckRepository(ctx, provider.RepoSpec{Group: team, Name: "cart"}); !errors.As(err, &taken) {
		t.Errorf("check of an unmarked group: %v", err)
	}
	f.descriptions["tenants/shop"] = "Shop team, " + managedTopic
	out, err := d.EnsureGroup(ctx, team)
	if err != nil || out["created"] != "false" {
		t.Fatalf("marked group: (%v, %v)", out, err)
	}
}

func TestEnsureRepositoryCopiesTheTemplate(t *testing.T) {
	f, d := newFake(t)
	ctx := context.Background()
	if _, err := d.EnsureGroup(ctx, team); err != nil {
		t.Fatal(err)
	}

	template := f.bare("platform/templates/app")
	work := filepath.Join(t.TempDir(), "work")
	f.git(f.gitRoot, "clone", "--quiet", template, work)
	if err := os.WriteFile(filepath.Join(work, "README.md"), []byte("# PROJECT_NAME\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	f.git(work, "add", "README.md")
	f.git(work, "commit", "--quiet", "-m", "template")
	f.git(work, "push", "--quiet", "origin", "HEAD:main")

	repo := provider.RepoSpec{Group: team, Name: "cart", Private: true, TemplateRepo: "platform/templates/app",
		TemplateVars: map[string]string{"PROJECT_NAME": "cart"}, ExtraBranches: []string{"develop"}}
	out, err := d.EnsureRepository(ctx, repo)
	if err != nil {
		t.Fatal(err)
	}
	if out["created"] != "true" || out["populated"] != "true" || out["default_branch"] != "main" {
		t.Fatalf("outputs: %v", out)
	}
	target := filepath.Join(f.gitRoot, "tenants/shop/cart.git")
	if got := f.git(target, "show", "main:README.md"); got != "# cart" {
		t.Errorf("README = %q", got)
	}
	if !f.branches["develop"] {
		t.Error("extra branch not created")
	}

	out, err = d.EnsureRepository(ctx, repo)
	if err != nil || out["created"] != "false" || out["populated"] != "false" {
		t.Fatalf("re-run: (%v, %v)", out, err)
	}
}

func TestUnmanagedRepositoryIsLeftAlone(t *testing.T) {
	f, d := newFake(t)
	ctx := context.Background()
	f.projects["tenants/shop/cart"] = &projectInfo{ID: 9, FullName: "tenants/shop/cart"}
	repo := provider.RepoSpec{Group: team, Name: "cart"}
	if _, err := d.EnsureRepository(ctx, repo); err == nil {
		t.Error("expected refusal")
	}
	f.groups["tenants/shop"], f.descriptions["tenants/shop"] = 7, managedTopic
	var taken provider.RefusedError
	if err := d.CheckRepository(ctx, repo); !errors.As(err, &taken) {
		t.Errorf("check of an unmanaged repository: %v", err)
	}
	if err := d.CheckRepository(ctx, provider.RepoSpec{Group: team, Name: "free"}); err != nil {
		t.Errorf("check of a free name: %v", err)
	}
	if err := d.SetVariable(ctx, repo, provider.VariableSpec{Key: "HOST", Value: "h"}); err == nil {
		t.Error("variables must not be written")
	}
	if err := d.DeleteRepository(ctx, repo); err == nil || f.deleted != 0 {
		t.Error("must not delete")
	}
}

func TestSetVariable(t *testing.T) {
	f, d := newFake(t)
	ctx := context.Background()
	f.projects["tenants/shop/cart"] = &projectInfo{ID: 9, Topics: []string{managedTopic}}
	repo := provider.RepoSpec{Group: team, Name: "cart"}
	set := func(v provider.VariableSpec) error { return d.SetVariable(ctx, repo, v) }

	for _, v := range []provider.VariableSpec{
		{Key: "DB_PASS_DEV", Value: "first-password", Scope: "dev", Masked: true},
		{Key: "DB_PASS_DEV", Value: "second-password", Scope: "dev", Masked: true},
		{Key: "DOCKER_AUTH_CONFIG", Value: "e30=e30=e30=", Masked: true, File: true},
		{Key: "REGISTRY_USER", Value: "ci", Masked: true},
	} {
		if err := set(v); err != nil {
			t.Fatal(err)
		}
	}
	want := map[string]variable{
		"DB_PASS_DEV@dev":      {Value: "second-password", Type: "env_var", Masked: true, Raw: true},
		"DOCKER_AUTH_CONFIG@*": {Value: "e30=e30=e30=", Type: "file", Masked: true, Raw: true},
		"REGISTRY_USER@*":      {Value: "ci", Type: "env_var", Raw: true}, // too short to mask
	}
	for k, v := range want {
		if f.vars[k] != v {
			t.Errorf("%s = %+v, want %+v", k, f.vars[k], v)
		}
	}
	if err := set(provider.VariableSpec{Key: "DB_PASS_DEV", Value: "short", Masked: true}); err == nil || strings.Contains(err.Error(), "short") {
		t.Errorf("an unmaskable password must be refused without quoting it: %v", err)
	}
	if err := set(provider.VariableSpec{Key: "BAD-KEY", Value: "v"}); err == nil {
		t.Error("bad key should be rejected")
	}
}

func TestDeleteRepositoryIsIdempotent(t *testing.T) {
	f, d := newFake(t)
	ctx := context.Background()
	f.projects["tenants/shop/cart"] = &projectInfo{ID: 9, Topics: []string{managedTopic}}
	repo := provider.RepoSpec{Group: team, Name: "cart"}
	for range 2 {
		if err := d.DeleteRepository(ctx, repo); err != nil {
			t.Fatal(err)
		}
	}
	if f.deleted != 1 {
		t.Errorf("deleted %d times", f.deleted)
	}
}

func TestAdoptExistingKeepsOtherTopics(t *testing.T) {
	f, d := newFake(t)
	d.adopt = true
	f.projects["tenants/shop/cart"] = &projectInfo{ID: 9, Topics: []string{"java"}}
	if _, err := d.EnsureRepository(context.Background(), provider.RepoSpec{Group: team, Name: "cart"}); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(f.projects["tenants/shop/cart"].Topics, ","); got != "java,"+managedTopic {
		t.Errorf("topics = %s", got)
	}
}

func TestTokenIsNotSentAfterARedirect(t *testing.T) {
	other := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		t.Errorf("redirect followed, token header %q", r.Header.Get("PRIVATE-TOKEN"))
	}))
	defer other.Close()
	srv := httptest.NewServer(http.RedirectHandler(other.URL, http.StatusFound))
	defer srv.Close()
	d, err := FromConfig(map[string]string{"base_url": srv.URL, "token": testToken, "allow_http": "true"})
	if err != nil {
		t.Fatal(err)
	}
	if err := d.Validate(context.Background()); err == nil {
		t.Error("expected an error")
	}
}

func TestTokenIsNotPushedToAnotherAddress(t *testing.T) {
	f, d := newFake(t)
	for _, clone := range []string{"https" + strings.TrimPrefix(f.url, "http") + "/x.git", "http://other.example.test/x.git"} {
		f.projects["tenants/shop/cart"] = &projectInfo{ID: 9, EmptyRepo: true, CloneURL: clone, Topics: []string{managedTopic}}
		f.bare("tenants/shop/cart")
		_, err := d.EnsureRepository(context.Background(), provider.RepoSpec{Group: team, Name: "cart", TemplateRepo: "platform/app"})
		if err == nil || !strings.Contains(err.Error(), "does not match base_url") {
			t.Errorf("%s: %v", clone, err)
		}
	}
}
