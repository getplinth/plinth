//go:build integration

package api_test

// The whole application on a real PostgreSQL (disposable Docker container):
// store + API + OIDC authentication + background worker, with fake drivers
// standing in for the external systems. The drivers themselves are covered by
// their own integration tests and by `make e2e`.

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math/rand"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/getplinth/plinth/internal/api"
	"github.com/getplinth/plinth/internal/auth"
	"github.com/getplinth/plinth/internal/auth/authtest"
	"github.com/getplinth/plinth/internal/crypto"
	"github.com/getplinth/plinth/internal/orchestrator"
	"github.com/getplinth/plinth/internal/provider"
	"github.com/getplinth/plinth/internal/store"
	"github.com/getplinth/plinth/internal/worker"
)

// ---- fake drivers --------------------------------------------------------------------------

const (
	regSecret = "REG-SECRET-do-not-leak"
	dbSecret  = "DB-SECRET-do-not-leak"
)

type fakeWorld struct {
	mu         sync.Mutex
	calls      map[string]int
	failNS     map[string]bool     // namespace -> EnsureNamespace fails
	namespaces map[string][]string // cluster -> namespaces
	issued     map[string]int
	hold       map[string]func(context.Context) error // namespace -> runs inside EnsureNamespace
	taken      map[string]bool                        // "kind/name" -> it exists and Plinth did not make it
	down       map[string]bool                        // "kind/name" -> the system cannot be asked about it
}

func (w *fakeWorld) check(_ map[string]string, key string) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.down[key] {
		return fmt.Errorf("dial tcp 10.0.0.1: connection refused")
	}
	if w.taken[key] {
		return provider.Refuse("%s exists but is not managed by Plinth", key)
	}
	return nil
}

var world = &fakeWorld{calls: map[string]int{}, failNS: map[string]bool{}, namespaces: map[string][]string{}, issued: map[string]int{}, hold: map[string]func(context.Context) error{}, taken: map[string]bool{}, down: map[string]bool{}}

func (w *fakeWorld) count(key string) int { w.mu.Lock(); defer w.mu.Unlock(); return w.calls[key] }
func (w *fakeWorld) bump(key string)      { w.mu.Lock(); defer w.mu.Unlock(); w.calls[key]++ }

type base struct {
	kind provider.Kind
	cfg  map[string]string
}

func (b base) Kind() provider.Kind { return b.kind }
func (b base) Type() string        { return "fake" }
func (b base) Validate(context.Context) error {
	if b.cfg["fail_validate"] == "true" {
		return fmt.Errorf("fake system unreachable")
	}
	return nil
}

type fGit struct{ base }

func (g fGit) EnsureGroup(_ context.Context, s provider.GroupSpec) (provider.Outputs, error) {
	world.bump("group/" + s.Name)
	return provider.Outputs{"name": s.Name}, nil
}
func (g fGit) EnsureRepository(_ context.Context, s provider.RepoSpec) (provider.Outputs, error) {
	world.bump("repo/" + s.Group.Name + "/" + s.Name)
	return provider.Outputs{"full_name": s.Group.Name + "/" + s.Name}, nil
}
func (g fGit) CheckRepository(_ context.Context, s provider.RepoSpec) error {
	return world.check(g.cfg, "repo/"+s.Group.Name+"/"+s.Name)
}
func (g fGit) SetVariable(context.Context, provider.RepoSpec, provider.VariableSpec) error {
	return nil
}
func (g fGit) DeleteRepository(context.Context, provider.RepoSpec) error { return nil }

type fReg struct{ base }

func (r fReg) EnsureRepository(_ context.Context, s provider.RegistrySpec) (provider.Outputs, error) {
	return provider.Outputs{"project": s.Repo}, nil
}
func (r fReg) CheckRepository(_ context.Context, s provider.RegistrySpec) error {
	return world.check(r.cfg, "registry/"+s.Repo)
}
func (r fReg) EnsureCredential(_ context.Context, s provider.RegistrySpec) (provider.Issued, error) {
	world.mu.Lock()
	defer world.mu.Unlock()
	if world.issued["reg/"+s.Repo] > 0 && !s.Rotate {
		return provider.Issued{Outputs: provider.Outputs{"project": s.Repo}}, nil
	}
	world.issued["reg/"+s.Repo]++
	return provider.Issued{Outputs: provider.Outputs{"project": s.Repo},
		Credential: provider.Credential{"server": "reg.fake", "username": "robot", "password": regSecret}}, nil
}
func (r fReg) DeleteRepository(context.Context, provider.RegistrySpec) error { return nil }

type fCluster struct{ base }

func (c fCluster) EnsureNamespace(ctx context.Context, s provider.NamespaceSpec) (provider.Outputs, error) {
	world.mu.Lock()
	hold := world.hold[s.Name]
	world.mu.Unlock()
	if hold != nil {
		if err := hold(ctx); err != nil {
			return nil, err
		}
	}
	world.mu.Lock()
	defer world.mu.Unlock()
	if world.failNS[s.Name] {
		return nil, fmt.Errorf("cluster %s unreachable", c.cfg["name"])
	}
	world.namespaces[c.cfg["name"]] = append(world.namespaces[c.cfg["name"]], s.Name)
	return provider.Outputs{"namespace": s.Name}, nil
}
func (c fCluster) CheckNamespace(_ context.Context, name string) error {
	return world.check(c.cfg, "namespace/"+name)
}
func (c fCluster) EnsureSecret(context.Context, provider.SecretSpec) error { return nil }
func (c fCluster) DeleteNamespace(context.Context, string) error           { return nil }

type fDB struct{ base }

// Type reports the real driver's name so requests asking for "postgresql" match.
func (fDB) Type() string { return "postgres" }

func (d fDB) CheckDatabase(_ context.Context, s provider.DatabaseSpec) error {
	return world.check(d.cfg, "database/"+s.Name)
}
func (d fDB) EnsureDatabase(_ context.Context, s provider.DatabaseSpec) (provider.Issued, error) {
	world.mu.Lock()
	defer world.mu.Unlock()
	if world.issued["db/"+s.Name] > 0 && !s.Rotate {
		return provider.Issued{Outputs: provider.Outputs{"name": s.Name}}, nil
	}
	world.issued["db/"+s.Name]++
	return provider.Issued{Outputs: provider.Outputs{"name": s.Name}, Credential: provider.Credential{
		"host": "db.fake", "port": "5432", "name": s.Name, "user": s.Name, "password": dbSecret}}, nil
}
func (d fDB) DeleteDatabase(context.Context, provider.DatabaseSpec) error { return nil }

func init() {
	reg := func(kind provider.Kind, mk func(base) provider.Provider) {
		provider.Register(kind, "fake", func(cfg map[string]string) (provider.Provider, error) {
			return mk(base{kind: kind, cfg: cfg}), nil
		})
	}
	reg(provider.KindGitSource, func(b base) provider.Provider { return fGit{b} })
	reg(provider.KindRegistry, func(b base) provider.Provider { return fReg{b} })
	reg(provider.KindCluster, func(b base) provider.Provider { return fCluster{b} })
	provider.Register(provider.KindDatabase, "postgres", func(cfg map[string]string) (provider.Provider, error) {
		return fDB{base{kind: provider.KindDatabase, cfg: cfg}}, nil
	})
}

// ---- harness -------------------------------------------------------------------------------

func startPostgres(t *testing.T) string {
	t.Helper()
	if _, err := exec.LookPath("docker"); err != nil {
		t.Skip("docker not available")
	}
	name := fmt.Sprintf("plinth-itest-app-%06d", rand.Intn(1_000_000))
	out, err := exec.Command("docker", "run", "-d", "--rm", "--name", name,
		"-e", "POSTGRES_PASSWORD=itest", "-p", "127.0.0.1::5432", "postgres:17").CombinedOutput()
	if err != nil {
		t.Skipf("cannot start postgres: %v: %s", err, out)
	}
	t.Cleanup(func() { _ = exec.Command("docker", "rm", "-f", name).Run() })
	pout, err := exec.Command("docker", "port", name, "5432/tcp").Output()
	if err != nil {
		t.Fatal(err)
	}
	first := strings.TrimSpace(strings.Split(string(pout), "\n")[0])
	port, _ := strconv.Atoi(first[strings.LastIndex(first, ":")+1:])
	url := fmt.Sprintf("postgres://postgres:itest@127.0.0.1:%d/postgres?sslmode=disable", port)

	deadline := time.Now().Add(90 * time.Second)
	for ok := 0; ok < 2; {
		c, err := pgx.Connect(context.Background(), url)
		if err == nil {
			c.Close(context.Background())
			ok++
			time.Sleep(2 * time.Second)
			continue
		}
		if time.Now().After(deadline) {
			t.Fatalf("postgres not ready: %v", err)
		}
		time.Sleep(time.Second)
	}
	return url
}

type env struct {
	t          *testing.T
	url        string
	st         *store.Store
	srv        *httptest.Server
	limited    *httptest.Server // same app with the default rate limit
	idp        *authtest.Provider
	worker     *worker.Worker
	stopWorker context.CancelFunc
	workerDone chan struct{}
}

func (e *env) token(sub string, groups ...string) string {
	return e.idp.Token(authtest.Claims{Sub: sub, Email: sub + "@example.test", Groups: groups})
}

func (e *env) admin() string { return e.token("admin", "plinth-admins") }
func (e *env) alice() string { return e.token("alice", "devs") }
func (e *env) bob() string   { return e.token("bob", "devs") }

// call performs a request and decodes the JSON response.
func (e *env) call(token, method, path string, body any) (int, any, string) {
	e.t.Helper()
	var rd io.Reader
	switch b := body.(type) {
	case nil:
	case string:
		rd = strings.NewReader(b)
	case []byte:
		rd = bytes.NewReader(b)
	default:
		raw, _ := json.Marshal(b)
		rd = bytes.NewReader(raw)
	}
	req, _ := http.NewRequest(method, e.srv.URL+path, rd)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		e.t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	var v any
	_ = json.Unmarshal(raw, &v)
	return resp.StatusCode, v, string(raw)
}

func (e *env) expect(want int, token, method, path string, body any) (any, string) {
	e.t.Helper()
	code, v, raw := e.call(token, method, path, body)
	if code != want {
		e.t.Fatalf("%s %s: got %d, want %d: %s", method, path, code, want, raw)
	}
	return v, raw
}

func get(v any, path ...string) any {
	for _, p := range path {
		m, ok := v.(map[string]any)
		if !ok {
			return nil
		}
		v = m[p]
	}
	return v
}

func (e *env) waitStatus(token, id string, want string) map[string]any {
	e.t.Helper()
	deadline := time.Now().Add(30 * time.Second)
	for {
		v, _ := e.expect(200, token, "GET", "/api/v1/requests/"+id, nil)
		m := v.(map[string]any)
		if m["status"] == want {
			return m
		}
		if time.Now().After(deadline) {
			e.t.Fatalf("request %s: status %v, wanted %s (error %v)", id, m["status"], want, m["error"])
		}
		time.Sleep(100 * time.Millisecond)
	}
}

func (e *env) startWorker() {
	ctx, cancel := context.WithCancel(context.Background())
	e.stopWorker = cancel
	e.workerDone = make(chan struct{})
	go func() {
		defer close(e.workerDone)
		e.worker.Run(ctx, 1)
	}()
}

func (e *env) pauseWorker() {
	e.stopWorker()
	<-e.workerDone
}

func newEnv(t *testing.T) *env {
	t.Helper()
	url := startPostgres(t)
	key, _ := crypto.GenerateKey()
	box, _ := crypto.NewBox(key)
	ctx := context.Background()
	st, err := store.Open(ctx, url, box)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	for i := 0; i < 2; i++ { // migrating twice must be harmless
		if err := st.Migrate(ctx); err != nil {
			t.Fatal(err)
		}
	}
	idp := authtest.New("plinth")
	t.Cleanup(idp.Close)
	v, err := auth.New(ctx, auth.Config{Issuer: idp.Issuer(), Audience: "plinth", AdminGroup: "plinth-admins"})
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(api.New(api.Deps{Store: st, Verifier: v, RateBurst: 1000, RatePerMinute: 6000}))
	t.Cleanup(srv.Close)
	limited := httptest.NewServer(api.New(api.Deps{Store: st, Verifier: v})) // default limits
	t.Cleanup(limited.Close)
	e := &env{t: t, url: url, st: st, srv: srv, limited: limited, idp: idp}
	e.worker = &worker.Worker{Store: st, Poll: 50 * time.Millisecond,
		Options: orchestrator.Options{MaxAttempts: 2, Backoff: 10 * time.Millisecond}}
	e.startWorker()
	t.Cleanup(func() { e.stopWorker() })
	return e
}

func (e *env) rawQuery(q string, args ...any) string {
	e.t.Helper()
	c, err := pgx.Connect(context.Background(), e.url)
	if err != nil {
		e.t.Fatal(err)
	}
	defer c.Close(context.Background())
	var out string
	if err := c.QueryRow(context.Background(), q, args...).Scan(&out); err != nil {
		e.t.Fatal(err)
	}
	return out
}

func (e *env) exec(q string, args ...any) {
	e.t.Helper()
	c, err := pgx.Connect(context.Background(), e.url)
	if err != nil {
		e.t.Fatal(err)
	}
	defer c.Close(context.Background())
	if _, err := c.Exec(context.Background(), q, args...); err != nil {
		e.t.Fatal(err)
	}
}

// ---- the tests -------------------------------------------------------------------------------

const shopRequest = `{"service_bundle":"standard","application":"%s","projects":[
  {"name":"%s","quota":"silver","use_db":"true","db_type":"postgresql","host_url":"https://%s.example.com","application_port":"8080"}]}`

func TestApplication(t *testing.T) {
	e := newEnv(t)

	t.Run("health, identity and roles", func(t *testing.T) {
		e.expect(200, "", "GET", "/healthz", nil)
		e.expect(200, "", "GET", "/readyz", nil)
		e.expect(401, "", "GET", "/api/v1/me", nil)
		e.expect(401, "garbage", "GET", "/api/v1/me", nil)
		e.expect(401, e.idp.Token(authtest.Claims{Sub: "x", Audience: "other"}), "GET", "/api/v1/me", nil)
		e.expect(401, e.idp.Token(authtest.Claims{Sub: "x", Expires: -time.Minute}), "GET", "/api/v1/me", nil)

		v, _ := e.expect(200, e.alice(), "GET", "/api/v1/me", nil)
		if get(v, "role") != "user" || get(v, "email") != "alice@example.test" {
			t.Fatalf("alice: %v", v)
		}
		v, _ = e.expect(200, e.admin(), "GET", "/api/v1/me", nil)
		if get(v, "role") != "admin" {
			t.Fatalf("admin: %v", v)
		}
	})

	t.Run("users cannot use admin endpoints", func(t *testing.T) {
		for _, c := range [][2]string{
			{"GET", "/api/v1/integrations"}, {"POST", "/api/v1/integrations"}, {"DELETE", "/api/v1/integrations/x"},
			{"POST", "/api/v1/service-bundles"}, {"DELETE", "/api/v1/service-bundles/x"}, {"GET", "/api/v1/audit"},
			{"POST", "/api/v1/integrations/x/validate"},
		} {
			e.expect(403, e.alice(), c[0], c[1], `{}`)
		}
	})

	t.Run("integrations: validation, encryption at rest, no secret in responses", func(t *testing.T) {
		secret := "super-secret-git-token"
		create := func(kind, name string, cfg map[string]string) (int, string) {
			driver := "fake"
			if kind == "database" {
				driver = "postgres"
			}
			code, _, raw := e.call(e.admin(), "POST", "/api/v1/integrations",
				map[string]any{"kind": kind, "driver": driver, "name": name, "config": cfg})
			return code, raw
		}
		code, raw := create("gitsource", "git-main", map[string]string{"token": secret, "base_url": "https://git.example.com"})
		if code != 201 || strings.Contains(raw, secret) {
			t.Fatalf("create: %d %s", code, raw)
		}
		for _, in := range [][2]string{{"registry", "registry-main"}, {"cluster", "cluster-dev"}, {"cluster", "cluster-prod"}, {"database", "db-dev"}} {
			if code, raw := create(in[0], in[1], map[string]string{"name": strings.TrimPrefix(in[1], "cluster-"), "token": "t-" + in[1]}); code != 201 {
				t.Fatalf("create %s: %d %s", in[1], code, raw)
			}
		}
		e.expect(409, e.admin(), "POST", "/api/v1/integrations", map[string]any{"kind": "gitsource", "driver": "fake", "name": "git-main", "config": map[string]string{"a": "b"}})
		e.expect(422, e.admin(), "POST", "/api/v1/integrations", map[string]any{"kind": "gitsource", "driver": "nonexistent", "name": "x", "config": map[string]string{"a": "b"}})
		e.expect(400, e.admin(), "POST", "/api/v1/integrations", map[string]any{"kind": "toaster", "driver": "fake", "name": "x", "config": map[string]string{"a": "b"}})
		e.expect(400, e.admin(), "POST", "/api/v1/integrations", map[string]any{"kind": "gitsource", "driver": "fake", "name": "Bad Name", "config": map[string]string{"a": "b"}})
		e.expect(400, e.admin(), "POST", "/api/v1/integrations", map[string]any{"kind": "gitsource", "driver": "fake", "name": "empty", "config": map[string]string{}})
		e.expect(400, e.admin(), "POST", "/api/v1/integrations", `{"kind":"gitsource","surprise":1}`)
		e.expect(400, e.admin(), "POST", "/api/v1/integrations", `{"kind":"gitsource"} {"again":1}`)

		// Responses never include configuration values; only key names.
		list, raw := e.expect(200, e.admin(), "GET", "/api/v1/integrations", nil)
		if strings.Contains(raw, secret) || len(list.([]any)) != 5 {
			t.Fatalf("list leaks or is wrong: %s", raw)
		}
		one, raw := e.expect(200, e.admin(), "GET", "/api/v1/integrations/git-main", nil)
		keys := get(one, "config_keys").([]any)
		if strings.Contains(raw, secret) || len(keys) != 2 || keys[0] != "base_url" || keys[1] != "token" {
			t.Fatalf("get: %s", raw)
		}

		// Encrypted in the database, bound to the row.
		stored := e.rawQuery(`SELECT encode(config_enc, 'escape') FROM integrations WHERE name = 'git-main'`)
		if strings.Contains(stored, secret) || strings.Contains(stored, "git.example.com") {
			t.Fatal("integration configuration is stored in clear text")
		}
		e.exec(`UPDATE integrations SET config_enc = (SELECT config_enc FROM integrations WHERE name = 'cluster-dev') WHERE name = 'cluster-prod'`)
		if _, _, err := e.st.IntegrationConfig(context.Background(), "cluster-prod"); err == nil {
			t.Fatal("a ciphertext copied to another row must not decrypt")
		}
		// restore a valid config for the later scenarios
		e.expect(200, e.admin(), "PUT", "/api/v1/integrations/cluster-prod", map[string]any{"config": map[string]string{"name": "prod", "token": "t-prod"}})

		// Validate hits the system and reports only ok / error.
		v, _ := e.expect(200, e.admin(), "POST", "/api/v1/integrations/git-main/validate", nil)
		if get(v, "ok") != true {
			t.Fatalf("validate: %v", v)
		}
		create("registry", "broken", map[string]string{"fail_validate": "true"})
		v, raw = e.expect(200, e.admin(), "POST", "/api/v1/integrations/broken/validate", nil)
		if get(v, "ok") != false || !strings.Contains(raw, "unreachable") {
			t.Fatalf("validate of a broken system: %s", raw)
		}
		e.expect(204, e.admin(), "DELETE", "/api/v1/integrations/broken", nil)
		e.expect(404, e.admin(), "DELETE", "/api/v1/integrations/broken", nil)
	})

	t.Run("blueprints: references are checked, users see a summary", func(t *testing.T) {
		bp := func(m map[string]any) map[string]any {
			base := map[string]any{
				"name": "standard", "git_source": "git-main", "registry": "registry-main", "git_parent": "tenants",
				"template_repo": "platform/app-template", "template_vars": map[string]string{"PROJECT_NAME": "{project}"},
				"extra_branches": []string{"develop"},
				"environments": []map[string]any{
					{"name": "dev", "cluster": "cluster-dev", "database": "db-dev", "access_prefix": "oidc:", "ingress_namespace": "ingress"},
					{"name": "prod", "cluster": "cluster-prod", "access_prefix": "oidc:", "ingress_namespace": "ingress"},
				},
			}
			for k, v := range m {
				base[k] = v
			}
			return base
		}
		e.expect(422, e.admin(), "POST", "/api/v1/service-bundles", bp(map[string]any{"git_source": "no-such-git"}))
		e.expect(422, e.admin(), "POST", "/api/v1/service-bundles", bp(map[string]any{"git_source": "cluster-dev"})) // wrong kind
		e.expect(422, e.admin(), "POST", "/api/v1/service-bundles", bp(map[string]any{"registry": "git-main"}))
		e.expect(400, e.admin(), "POST", "/api/v1/service-bundles", bp(map[string]any{"name": "Bad"}))
		e.expect(400, e.admin(), "POST", "/api/v1/service-bundles", bp(map[string]any{"environments": []map[string]any{}}))
		e.expect(400, e.admin(), "POST", "/api/v1/service-bundles", bp(map[string]any{"environments": []map[string]any{
			{"name": "dev", "cluster": "cluster-dev"}, {"name": "dev", "cluster": "cluster-prod"}}}))
		_, shared := e.expect(400, e.admin(), "POST", "/api/v1/service-bundles", bp(map[string]any{"environments": []map[string]any{
			{"name": "dev", "cluster": "cluster-dev"}, {"name": "prod", "cluster": "cluster-dev"}}}))
		if !strings.Contains(shared, "each needs its own cluster") {
			t.Errorf("shared cluster: %s", shared)
		}
		_, shared = e.expect(400, e.admin(), "POST", "/api/v1/service-bundles", bp(map[string]any{"environments": []map[string]any{
			{"name": "dev", "cluster": "cluster-dev", "database": "db-dev"}, {"name": "prod", "cluster": "cluster-prod", "database": "db-dev"}}}))
		if !strings.Contains(shared, "database server") {
			t.Errorf("shared database: %s", shared)
		}
		for _, bad := range []string{strings.Repeat("é", 201), "two\nlines"} {
			e.expect(400, e.admin(), "POST", "/api/v1/service-bundles", bp(map[string]any{"description": bad}))
		}
		e.expect(201, e.admin(), "POST", "/api/v1/service-bundles", bp(map[string]any{"description": "  Web apps with a database "}))
		e.expect(409, e.admin(), "POST", "/api/v1/service-bundles", bp(nil))

		// Admin sees everything, a user sees only a summary.
		_, raw := e.expect(200, e.admin(), "GET", "/api/v1/service-bundles/standard", nil)
		if !strings.Contains(raw, "git-main") {
			t.Fatalf("admin view: %s", raw)
		}
		v, raw := e.expect(200, e.alice(), "GET", "/api/v1/service-bundles", nil)
		if strings.Contains(raw, "git-main") || strings.Contains(raw, "cluster-dev") || strings.Contains(raw, "app-template") || strings.Contains(raw, "PROJECT_NAME") {
			t.Fatalf("user view exposes infrastructure: %s", raw)
		}
		first := v.([]any)[0]
		if get(first, "name") != "standard" || get(first, "description") != "Web apps with a database" || get(first, "has_database") != true || get(first, "has_template") == nil || get(first, "git_driver") == nil {
			t.Fatalf("summary: %v", first)
		}
		e.expect(200, e.alice(), "GET", "/api/v1/quota-tiers", nil)
		if asAdmin, _ := e.expect(200, e.admin(), "GET", "/api/v1/service-bundles?view=summary", nil); !reflect.DeepEqual(asAdmin, v) {
			t.Fatalf("admin summary differs from a user's: %v", asAdmin)
		}

		// In use: cannot be deleted.
		e.expect(409, e.admin(), "DELETE", "/api/v1/integrations/git-main", nil)
	})

	t.Run("submitting: validation", func(t *testing.T) {
		e.expect(401, "", "POST", "/api/v1/requests", `{}`)
		e.expect(422, e.bob(), "POST", "/api/v1/requests", `{"service_bundle":"nope","application":"t","projects":[{"name":"a"}]}`)
		for name, body := range map[string]string{
			"bad project name":  `{"service_bundle":"standard","application":"t","projects":[{"name":"a_b"}]}`,
			"unknown tier":      `{"service_bundle":"standard","application":"t","projects":[{"name":"a","quota":"platinum"}]}`,
			"mysql not offered": `{"service_bundle":"standard","application":"t","projects":[{"name":"a","use_db":true,"db_type":"mysql"}]}`,
			"no projects":       `{"service_bundle":"standard","application":"t","projects":[]}`,
		} {
			v, raw := e.expect(422, e.bob(), "POST", "/api/v1/requests", body)
			if get(v, "details") == nil {
				t.Errorf("%s: no details: %s", name, raw)
			}
		}
		e.expect(400, e.bob(), "POST", "/api/v1/requests", `{"service_bundle":"standard","application":"t","projects":[],"admin":true}`)
	})

	var firstID string
	t.Run("a request runs in the background and succeeds", func(t *testing.T) {
		v, _ := e.expect(202, e.alice(), "POST", "/api/v1/requests", fmt.Sprintf(shopRequest, "team-a", "shop", "shop"))
		firstID = get(v, "id").(string)
		done := e.waitStatus(e.alice(), firstID, "succeeded")

		steps := get(done, "state", "steps").(map[string]any)
		for _, s := range []string{"git/group", "git/repo/shop", "cluster/shop/dev", "cluster/shop/prod", "registry/credential/shop", "database/shop/dev"} {
			if get(steps[s], "status") != "succeeded" {
				t.Errorf("step %s: %v", s, steps[s])
			}
		}
		if get(done, "state", "outputs", "cluster/shop/prod.namespace") != "team-a-shop" {
			t.Errorf("outputs: %v", get(done, "state", "outputs"))
		}
		if world.count("group/team-a") != 1 || world.count("repo/team-a/shop") != 1 {
			t.Errorf("provider calls: %v", world.calls)
		}

		// Visibility: owner and admin yes, other users no (404, not 403).
		e.expect(200, e.admin(), "GET", "/api/v1/requests/"+firstID, nil)
		e.expect(404, e.bob(), "GET", "/api/v1/requests/"+firstID, nil)
		e.expect(404, e.alice(), "GET", "/api/v1/requests/00000000-0000-0000-0000-000000000000", nil)
		e.expect(404, e.alice(), "GET", "/api/v1/requests/not-a-uuid", nil)
		mine, _ := e.expect(200, e.alice(), "GET", "/api/v1/requests", nil)
		theirs, _ := e.expect(200, e.bob(), "GET", "/api/v1/requests", nil)
		all, _ := e.expect(200, e.admin(), "GET", "/api/v1/requests?all=true", nil)
		if len(mine.([]any)) != 1 || len(theirs.([]any)) != 0 || len(all.([]any)) < 1 {
			t.Errorf("listing: mine=%d theirs=%d all=%d", len(mine.([]any)), len(theirs.([]any)), len(all.([]any)))
		}
	})

	t.Run("provisioned secrets never reach the database, API or audit log", func(t *testing.T) {
		_, raw := e.expect(200, e.alice(), "GET", "/api/v1/requests/"+firstID, nil)
		state := e.rawQuery(`SELECT string_agg(state::text || payload::text || error, ' ') FROM requests`)
		audit := e.rawQuery(`SELECT coalesce(string_agg(detail::text, ' '), '') FROM audit_log`)
		for _, s := range []string{regSecret, dbSecret, "super-secret-git-token"} {
			for where, text := range map[string]string{"api": raw, "requests table": state, "audit log": audit} {
				if strings.Contains(text, s) {
					t.Errorf("%q found in %s", s, where)
				}
			}
		}
	})

	t.Run("anyone may add a project under a team, and sees only their own requests", func(t *testing.T) {
		v, _ := e.expect(202, e.bob(), "POST", "/api/v1/requests", fmt.Sprintf(shopRequest, "team-a", "other", "other"))
		e.waitStatus(e.bob(), get(v, "id").(string), "succeeded")
		_, raw := e.expect(200, e.alice(), "GET", "/api/v1/requests", nil)
		if strings.Contains(raw, get(v, "id").(string)) {
			t.Error("alice sees bob's request")
		}
	})

	t.Run("two tenants cannot end up with the same name", func(t *testing.T) {
		e.expect(202, e.alice(), "POST", "/api/v1/requests", `{"service_bundle":"standard","application":"a-b","projects":[{"name":"c"}]}`)
		v, raw := e.expect(409, e.bob(), "POST", "/api/v1/requests", `{"service_bundle":"standard","application":"a","projects":[{"name":"b-c"}]}`)
		if !strings.Contains(raw, "a-b-c") {
			t.Errorf("conflict message should name the colliding name: %v", v)
		}
		// Bob's tenant must not have been half-created.
		if n := e.rawQuery(`SELECT count(*)::text FROM tenants WHERE name = 'a'`); n != "0" {
			t.Errorf("the rejected request left a tenant behind (%s)", n)
		}
		// Your own project cannot be submitted a second time either.
		e.expect(409, e.alice(), "POST", "/api/v1/requests", `{"service_bundle":"standard","application":"a-b","projects":[{"name":"c"}]}`)
	})

	t.Run("failure is reported, retry resumes without repeating finished steps", func(t *testing.T) {
		world.mu.Lock()
		world.failNS["team-f-app"] = true
		world.mu.Unlock()

		v, _ := e.expect(202, e.alice(), "POST", "/api/v1/requests", `{"service_bundle":"standard","application":"team-f","projects":[{"name":"app"}]}`)
		id := get(v, "id").(string)
		failed := e.waitStatus(e.alice(), id, "failed")
		if !strings.Contains(fmt.Sprint(failed["error"]), "cluster/app/dev") {
			t.Errorf("error should name the failing step: %v", failed["error"])
		}
		steps := get(failed, "state", "steps").(map[string]any)
		if get(steps["git/repo/app"], "status") != "succeeded" || get(steps["cluster/app/dev"], "status") != "failed" {
			t.Errorf("steps: %v", steps)
		}
		repoCalls := world.count("repo/team-f/app")

		e.expect(404, e.bob(), "POST", "/api/v1/requests/"+id+"/retry", nil) // not bob's
		world.mu.Lock()
		world.failNS["team-f-app"] = false
		world.mu.Unlock()
		e.expect(202, e.alice(), "POST", "/api/v1/requests/"+id+"/retry", nil)
		e.waitStatus(e.alice(), id, "succeeded")
		if world.count("repo/team-f/app") != repoCalls {
			t.Errorf("a finished step ran again after the retry")
		}
		e.expect(409, e.alice(), "POST", "/api/v1/requests/"+id+"/retry", nil) // not failed any more
	})

	t.Run("a platform engineer requests on behalf of developers", func(t *testing.T) {
		// Password accounts, past the forced first change of password.
		account := func(name, role string) string {
			v, _ := e.expect(201, e.admin(), "POST", "/api/v1/local-users", map[string]string{"username": name, "role": role, "email": name + "@example.test"})
			temp := get(v, "temporary_password").(string)
			token := e.mustLogin(name, temp).Token
			e.expect(204, token, "POST", "/api/v1/auth/password", map[string]string{"current_password": temp, "new_password": secret(t)})
			return token
		}
		eng := account("erin", "engineer")
		dev := account("dana", "user")

		submit := func(want int, token, tenant, project, developer string) any {
			v, _ := e.expect(want, token, "POST", "/api/v1/requests",
				fmt.Sprintf(`{"service_bundle":"standard","application":%q,"developer_email":%q,"projects":[{"name":%q}]}`, tenant, developer, project))
			return v
		}
		// Only engineers may name someone else.
		submit(403, dev, "obo-none", "app", "erin@example.test")
		submit(403, e.admin(), "obo-none", "app", "dana@example.test")
		if n := e.rawQuery(`SELECT count(*)::text FROM tenants WHERE name = 'obo-none'`); n != "0" {
			t.Error("a refused request created a team")
		}
		submit(400, eng, "obo-none", "app", "not-an-address")

		// The developer sees a request made for them; the case of the address does not matter.
		v := submit(202, eng, "obo-new", "app", "Dana@Example.test")
		id := get(v, "id").(string)
		if get(v, "requested_by") != "erin@example.test" {
			t.Errorf("requested_by: %v", get(v, "requested_by"))
		}
		e.waitStatus(dev, id, "succeeded")
		if got, _ := e.expect(200, dev, "GET", "/api/v1/requests/"+id, nil); get(got, "developer_email") != "dana@example.test" {
			t.Errorf("developer_email: %v", get(got, "developer_email"))
		}

		// Someone with no account yet sees theirs once they have one.
		later := get(submit(202, eng, "obo-later", "one", "finn@example.test"), "id").(string)
		finn := account("finn", "user")
		e.expect(200, finn, "GET", "/api/v1/requests/"+later, nil)
		e.expect(404, dev, "GET", "/api/v1/requests/"+later, nil)

		// An engineer sees and retries everyone's requests, but administers nothing.
		world.mu.Lock()
		world.failNS["team-g-app"] = true
		world.mu.Unlock()
		v, _ = e.expect(202, e.alice(), "POST", "/api/v1/requests", `{"service_bundle":"standard","application":"team-g","projects":[{"name":"app"}]}`)
		theirs := get(v, "id").(string)
		e.waitStatus(e.alice(), theirs, "failed")
		world.mu.Lock()
		world.failNS["team-g-app"] = false
		world.mu.Unlock()
		e.expect(200, eng, "GET", "/api/v1/requests/"+theirs, nil)
		all, raw := e.expect(200, eng, "GET", "/api/v1/requests?all=true", nil)
		if !strings.Contains(raw, theirs) {
			t.Errorf("engineer's list of everything: %v", all)
		}
		// Only engineers and administrators decide.
		for _, action := range []string{"approve", "reject", "release"} {
			e.expect(403, dev, "POST", "/api/v1/requests/"+theirs+"/"+action, `{"note":"because"}`)
		}
		e.expect(403, eng, "GET", "/api/v1/integrations", nil)
		e.expect(403, eng, "GET", "/api/v1/local-users", nil)
		e.expect(202, eng, "POST", "/api/v1/requests/"+theirs+"/retry", nil)

		// An engineer gives up a failed request, which frees its names.
		world.mu.Lock()
		world.failNS["team-h-app"] = true
		world.mu.Unlock()
		v, _ = e.expect(202, e.alice(), "POST", "/api/v1/requests", `{"service_bundle":"standard","application":"team-h","projects":[{"name":"app"}]}`)
		stuck := get(v, "id").(string)
		e.waitStatus(e.alice(), stuck, "failed")
		got, _ := e.expect(200, eng, "POST", "/api/v1/requests/"+stuck+"/release", `{"note":"cleaned up by hand"}`)
		if get(got, "status") != "abandoned" {
			t.Errorf("released by an engineer: %v", get(got, "status"))
		}
		e.waitStatus(eng, theirs, "succeeded")
	})

	t.Run("request rate is limited per user", func(t *testing.T) {
		post := func(srv *httptest.Server, token string) int {
			req, _ := http.NewRequest("POST", srv.URL+"/api/v1/requests", strings.NewReader(`{}`))
			req.Header.Set("Authorization", "Bearer "+token)
			resp, err := http.DefaultClient.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			resp.Body.Close()
			return resp.StatusCode
		}
		carol := e.token("carol", "devs")
		limited := 0
		for i := 0; i < 8; i++ {
			if post(e.limited, carol) == 429 {
				limited++
			}
		}
		if limited < 2 || limited > 4 {
			t.Errorf("with a burst of 5, 8 rapid requests should see 3 refusals, got %d", limited)
		}
		if post(e.limited, e.token("dave", "devs")) == 429 {
			t.Error("one user's requests must not use up another user's allowance")
		}
		if code, _, _ := e.call(carol, "GET", "/api/v1/me", nil); code != 200 {
			t.Errorf("read-only calls are not rate limited, got %d", code)
		}
	})

	t.Run("oversized bodies are refused", func(t *testing.T) {
		big := `{"kind":"gitsource","driver":"fake","name":"big","config":{"a":"` + strings.Repeat("x", 2<<20) + `"}}`
		e.expect(413, e.admin(), "POST", "/api/v1/integrations", big)
	})

	t.Run("the audit log records administration and requests", func(t *testing.T) {
		v, raw := e.expect(200, e.admin(), "GET", "/api/v1/audit?limit=500", nil)
		actions := map[string]bool{}
		for _, ent := range v.([]any) {
			actions[get(ent, "action").(string)] = true
		}
		for _, want := range []string{"integration.create", "integration.update", "integration.validate", "integration.delete",
			"service_bundle.create", "application.create", "request.submit", "request.succeeded", "request.failed", "request.retry"} {
			if !actions[want] {
				t.Errorf("audit log has no %q entry", want)
			}
		}
		if strings.Contains(raw, "super-secret") || strings.Contains(raw, regSecret) {
			t.Error("audit log contains a secret")
		}
	})

	// The remaining scenarios need to control the worker themselves.
	e.pauseWorker()

	t.Run("a request whose worker died is picked up again", func(t *testing.T) {
		ctx := context.Background()
		v, _ := e.expect(202, e.alice(), "POST", "/api/v1/requests", `{"service_bundle":"standard","application":"team-z","projects":[{"name":"zed"}]}`)
		id := get(v, "id").(string)

		// A worker claimed it a while ago, saved nothing, and died.
		e.exec(`UPDATE requests SET status = 'running', claimed_by = 'dead-worker', claimed_at = now() - interval '2 hours' WHERE id = $1`, id)
		// A live lease is respected.
		e.exec(`UPDATE requests SET claimed_at = now() WHERE id = $1`, id)
		if worked, err := e.worker.RunOne(ctx, "w1"); err != nil || worked {
			t.Fatalf("a request with a fresh lease must not be taken: worked=%v err=%v", worked, err)
		}
		e.exec(`UPDATE requests SET claimed_at = now() - interval '2 hours' WHERE id = $1`, id)
		if worked, err := e.worker.RunOne(ctx, "w2"); err != nil || !worked {
			t.Fatalf("an expired lease must be taken over: worked=%v err=%v", worked, err)
		}
		e.waitStatus(e.alice(), id, "succeeded")
	})

	t.Run("only one worker runs a request", func(t *testing.T) {
		ctx := context.Background()
		v, _ := e.expect(202, e.alice(), "POST", "/api/v1/requests", `{"service_bundle":"standard","application":"team-y","projects":[{"name":"why"}]}`)
		id := get(v, "id").(string)

		var wg sync.WaitGroup
		var mu sync.Mutex
		worked := 0
		for i := 0; i < 6; i++ {
			wg.Add(1)
			go func(i int) {
				defer wg.Done()
				ok, err := e.worker.RunOne(ctx, fmt.Sprintf("racer-%d", i))
				if err != nil {
					t.Error(err)
				}
				if ok {
					mu.Lock()
					worked++
					mu.Unlock()
				}
			}(i)
		}
		wg.Wait()
		if worked != 1 {
			t.Fatalf("%d workers processed the same request", worked)
		}
		e.waitStatus(e.alice(), id, "succeeded")
		if world.count("repo/team-y/why") != 1 {
			t.Errorf("provisioning ran %d times", world.count("repo/team-y/why"))
		}
	})

	t.Run("a worker that loses its lease stops without recording an outcome", func(t *testing.T) {
		v, _ := e.expect(202, e.alice(), "POST", "/api/v1/requests", `{"service_bundle":"standard","application":"team-x","projects":[{"name":"ex"}]}`)
		id := get(v, "id").(string)
		rec, err := e.st.ClaimNext(context.Background(), "slow-worker", time.Minute)
		if err != nil || rec.ID != id {
			t.Fatalf("claim: %v %v", rec.ID, err)
		}
		// Another worker finishes it in the meantime.
		e.exec(`UPDATE requests SET status = 'succeeded' WHERE id = $1`, id)
		err = e.st.Save(context.Background(), id, "slow-worker", orchestrator.NewState())
		if err == nil || err != store.ErrLeaseLost {
			t.Fatalf("saving after losing the lease must fail with ErrLeaseLost, got %v", err)
		}
	})
}

// ---- approvals ------------------------------------------------------------------------------

func TestApprovals(t *testing.T) {
	e := newEnv(t)
	admin2 := e.token("admin2", "plinth-admins")

	mk := func(kind, driver, name string, cfg map[string]string) {
		e.expect(201, e.admin(), "POST", "/api/v1/integrations",
			map[string]any{"kind": kind, "driver": driver, "name": name, "config": cfg})
	}
	mk("gitsource", "fake", "git", map[string]string{"a": "b"})
	mk("registry", "fake", "reg", map[string]string{"a": "b"})
	mk("cluster", "fake", "cl-dev", map[string]string{"name": "dev"})
	mk("database", "postgres", "db", map[string]string{"a": "b"})
	blueprint := func(name string, approval bool) {
		e.expect(201, e.admin(), "POST", "/api/v1/service-bundles", map[string]any{
			"name": name, "git_source": "git", "registry": "reg", "requires_approval": approval,
			"environments": []map[string]any{{"name": "dev", "cluster": "cl-dev", "database": "db"}},
		})
	}
	blueprint("open", false)
	blueprint("sensitive", true)

	submit := func(token, bp, tenant, project string) (int, map[string]any) {
		code, v, _ := e.call(token, "POST", "/api/v1/requests",
			fmt.Sprintf(`{"service_bundle":%q,"application":%q,"projects":[{"name":%q}]}`, bp, tenant, project))
		m, _ := v.(map[string]any)
		return code, m
	}
	idOf := func(m map[string]any) string { return m["id"].(string) }
	decide := func(token, id, action, note string) (int, string) {
		var body any
		if note != "" {
			body = map[string]string{"note": note}
		}
		code, _, raw := e.call(token, "POST", "/api/v1/requests/"+id+"/"+action, body)
		return code, raw
	}
	status := func(token, id string) string {
		v, _ := e.expect(200, token, "GET", "/api/v1/requests/"+id, nil)
		return get(v, "status").(string)
	}

	t.Run("users can see which blueprints need approval", func(t *testing.T) {
		v, _ := e.expect(200, e.alice(), "GET", "/api/v1/service-bundles", nil)
		got := map[string]bool{}
		for _, b := range v.([]any) {
			got[get(b, "name").(string)] = get(b, "requires_approval") == true
		}
		if got["open"] || !got["sensitive"] {
			t.Fatalf("requires_approval flags: %v", got)
		}
	})

	t.Run("a blueprint without approval runs straight away", func(t *testing.T) {
		code, m := submit(e.alice(), "open", "team-o", "app")
		if code != 202 || m["status"] == "awaiting_approval" {
			t.Fatalf("%d %v", code, m["status"])
		}
		e.waitStatus(e.alice(), idOf(m), "succeeded")
	})

	var held string
	t.Run("a sensitive request waits and nothing is provisioned", func(t *testing.T) {
		code, m := submit(e.alice(), "sensitive", "team-s", "app")
		if code != 202 || m["status"] != "awaiting_approval" {
			t.Fatalf("%d %v", code, m["status"])
		}
		held = idOf(m)
		time.Sleep(800 * time.Millisecond) // many worker polls
		if status(e.alice(), held) != "awaiting_approval" {
			t.Fatal("the worker must not run an unapproved request")
		}
		if world.count("group/team-s") != 0 || world.count("repo/team-s/app") != 0 {
			t.Fatalf("systems were contacted before approval: %v", world.calls)
		}
		v, _ := e.expect(200, e.alice(), "GET", "/api/v1/requests/"+held, nil)
		if len(get(v, "state", "steps").(map[string]any)) != 0 {
			t.Fatal("no step may have started")
		}
		e.expect(409, e.alice(), "POST", "/api/v1/requests/"+held+"/retry", nil) // not failed
	})

	t.Run("only administrators approve, and never their own request", func(t *testing.T) {
		e.expect(401, "", "POST", "/api/v1/requests/"+held+"/approve", nil)
		if code, _ := decide(e.alice(), held, "approve", ""); code != 403 { // the requester
			t.Errorf("requester approving: %d", code)
		}
		if code, _ := decide(e.bob(), held, "approve", ""); code != 403 {
			t.Errorf("another user approving: %d", code)
		}
		if code, _ := decide(e.bob(), held, "reject", "nope nope"); code != 403 {
			t.Errorf("a user rejecting: %d", code)
		}
		if status(e.alice(), held) != "awaiting_approval" {
			t.Fatal("refused decisions must change nothing")
		}

		// An administrator's own request needs a different administrator.
		code, m := submit(e.admin(), "sensitive", "team-self", "app")
		if code != 202 || m["status"] != "awaiting_approval" {
			t.Fatalf("admin submit: %d %v", code, m["status"])
		}
		self := idOf(m)
		code, raw := decide(e.admin(), self, "approve", "")
		if code != 403 || !strings.Contains(raw, "cannot approve your own") {
			t.Fatalf("self approval: %d %s", code, raw)
		}
		if code, _ := decide(admin2, self, "approve", "second pair of eyes"); code != 200 {
			t.Fatalf("another admin approving: %d", code)
		}
		e.waitStatus(e.admin(), self, "succeeded")
	})

	t.Run("approving releases the request to the queue and records who and why", func(t *testing.T) {
		code, raw := decide(e.admin(), held, "approve", "checked with finance")
		if code != 200 {
			t.Fatalf("approve: %d %s", code, raw)
		}
		done := e.waitStatus(e.alice(), held, "succeeded")
		if done["decided_by"] != "admin@example.test" || done["decision_note"] != "checked with finance" || done["decided_at"] == nil {
			t.Fatalf("decision not recorded: %v %v %v", done["decided_by"], done["decision_note"], done["decided_at"])
		}
		if code, _ := decide(admin2, held, "approve", ""); code != 409 {
			t.Errorf("a decided request cannot be decided again: %d", code)
		}
		if code, _ := decide(e.admin(), held, "reject", "too late now"); code != 409 {
			t.Errorf("reject after approval: %d", code)
		}
	})

	t.Run("two simultaneous approvals: exactly one wins", func(t *testing.T) {
		_, m := submit(e.alice(), "sensitive", "team-race", "app")
		id := idOf(m)
		var wg sync.WaitGroup
		codes := make([]int, 2)
		for i, tok := range []string{e.admin(), admin2} {
			wg.Add(1)
			go func(i int, tok string) {
				defer wg.Done()
				codes[i], _ = decide(tok, id, "approve", "")
			}(i, tok)
		}
		wg.Wait()
		if !(codes[0] == 200 && codes[1] == 409 || codes[0] == 409 && codes[1] == 200) {
			t.Fatalf("expected one 200 and one 409, got %v", codes)
		}
		e.waitStatus(e.alice(), id, "succeeded")
		if world.count("repo/team-race/app") != 1 {
			t.Errorf("provisioned %d times", world.count("repo/team-race/app"))
		}
	})

	t.Run("rejecting needs a reason, ends the request and frees the names", func(t *testing.T) {
		_, m := submit(e.alice(), "sensitive", "sens-x", "p")
		id := idOf(m)

		// While it waits, its names are reserved against other tenants.
		if code, _ := submit(e.bob(), "sensitive", "sens", "x-p"); code != 409 {
			t.Fatalf("the colliding name must be held while the request waits: %d", code)
		}
		if code, _ := decide(e.admin(), id, "reject", ""); code != 400 {
			t.Errorf("reject without a reason: %d", code)
		}
		if code, _ := decide(e.admin(), id, "reject", "no"); code != 400 {
			t.Errorf("reject with a one-word reason: %d", code)
		}
		if code, _ := decide(e.admin(), id, "reject", strings.Repeat("x", 600)); code != 400 {
			t.Errorf("a note over 500 characters: %d", code)
		}
		if status(e.alice(), id) != "awaiting_approval" {
			t.Fatal("invalid decisions must change nothing")
		}

		if code, _ := decide(e.admin(), id, "reject", "Use the shared database instead."); code != 200 {
			t.Fatalf("reject: %d", code)
		}
		v, _ := e.expect(200, e.alice(), "GET", "/api/v1/requests/"+id, nil)
		if get(v, "status") != "rejected" || get(v, "decision_note") != "Use the shared database instead." {
			t.Fatalf("the requester must see the verdict and the reason: %v", v)
		}
		time.Sleep(300 * time.Millisecond)
		if world.count("group/sens-x") != 0 {
			t.Fatal("a rejected request must never run")
		}
		e.expect(409, e.alice(), "POST", "/api/v1/requests/"+id+"/retry", nil)

		// The reservation is gone: the other tenant can have the name now.
		if code, _ := submit(e.bob(), "sensitive", "sens", "x-p"); code != 202 {
			t.Fatalf("the name must be free after a rejection: %d", code)
		}
	})

	t.Run("requesters can withdraw while it waits; nobody else's business", func(t *testing.T) {
		_, m := submit(e.alice(), "sensitive", "team-c", "app")
		id := idOf(m)
		if code, _ := decide(e.bob(), id, "cancel", ""); code != 404 {
			t.Errorf("another user cancelling: %d", code)
		}
		if code, _ := decide(e.alice(), id, "cancel", ""); code != 200 {
			t.Fatalf("withdrawing: %d", code)
		}
		if status(e.alice(), id) != "cancelled" {
			t.Fatal("not cancelled")
		}
		if code, _ := decide(e.alice(), id, "cancel", ""); code != 409 {
			t.Errorf("cancelling twice: %d", code)
		}
		if code, _ := decide(e.admin(), id, "approve", ""); code != 409 {
			t.Errorf("approving a withdrawn request: %d", code)
		}
		// An administrator can also close someone's waiting request.
		_, m2 := submit(e.alice(), "sensitive", "team-c2", "app")
		if code, _ := decide(e.admin(), idOf(m2), "cancel", "duplicate of another request"); code != 200 {
			t.Errorf("admin cancelling: %d", code)
		}
		// A finished request cannot be cancelled.
		if code, _ := decide(e.alice(), firstSucceeded(t, e), "cancel", ""); code != 409 {
			t.Errorf("cancelling a finished request: %d", code)
		}
	})

	t.Run("administrators can list what is waiting", func(t *testing.T) {
		_, m := submit(e.alice(), "sensitive", "team-q", "app")
		v, _ := e.expect(200, e.admin(), "GET", "/api/v1/requests?all=true&status=awaiting_approval", nil)
		found := false
		for _, r := range v.([]any) {
			if get(r, "status") != "awaiting_approval" {
				t.Fatalf("filter let through %v", get(r, "status"))
			}
			found = found || get(r, "id") == idOf(m)
		}
		if !found {
			t.Fatal("the waiting request is missing from the queue")
		}
		e.expect(400, e.admin(), "GET", "/api/v1/requests?status=bogus", nil)
		// Users only ever get their own, whatever they ask for.
		mine, _ := e.expect(200, e.bob(), "GET", "/api/v1/requests?all=true&status=awaiting_approval", nil)
		for _, r := range mine.([]any) {
			if get(r, "requested_by") != "bob@example.test" {
				t.Fatalf("a user saw someone else's request: %v", r)
			}
		}
	})

	t.Run("every decision is in the audit log with its note", func(t *testing.T) {
		v, raw := e.expect(200, e.admin(), "GET", "/api/v1/audit?limit=500", nil)
		seen := map[string]bool{}
		for _, ent := range v.([]any) {
			seen[get(ent, "action").(string)] = true
		}
		for _, want := range []string{"request.approve", "request.reject", "request.cancel"} {
			if !seen[want] {
				t.Errorf("no %s entry", want)
			}
		}
		if !strings.Contains(raw, "checked with finance") || !strings.Contains(raw, "Use the shared database instead.") {
			t.Error("the decision notes are missing from the audit log")
		}
	})

	t.Run("a platform engineer approves and rejects, but not their own", func(t *testing.T) {
		v, _ := e.expect(201, e.admin(), "POST", "/api/v1/local-users", map[string]string{"username": "erin", "role": "engineer", "email": "erin@example.test"})
		temp := get(v, "temporary_password").(string)
		eng := e.mustLogin("erin", temp).Token
		e.expect(204, eng, "POST", "/api/v1/auth/password", map[string]string{"current_password": temp, "new_password": secret(t)})

		_, m := submit(e.alice(), "sensitive", "team-eng", "yes")
		id := idOf(m)
		if code, raw := decide(eng, id, "approve", ""); code != 200 {
			t.Fatalf("approve: %d %s", code, raw)
		}
		e.waitStatus(eng, id, "succeeded")

		_, m = submit(e.alice(), "sensitive", "team-eng", "no")
		if code, raw := decide(eng, idOf(m), "reject", "too big"); code != 200 {
			t.Fatalf("reject: %d %s", code, raw)
		}

		_, m = submit(eng, "sensitive", "team-erin", "own")
		if code, raw := decide(eng, idOf(m), "approve", ""); code != 403 {
			t.Fatalf("own request: %d %s", code, raw)
		}

		// The audit log names the request, not just its id.
		log, _ := e.expect(200, e.admin(), "GET", "/api/v1/audit?limit=500", nil)
		found := false
		for _, entry := range log.([]any) {
			if get(entry, "action") != "request.approve" || get(entry, "target") != id {
				continue
			}
			found = true
			if get(entry, "application") != "team-eng" || fmt.Sprint(get(entry, "projects")) != "[yes]" {
				t.Errorf("audit names: %v %v", get(entry, "application"), get(entry, "projects"))
			}
		}
		if !found {
			t.Error("the approval is not in the audit log")
		}
	})
}

// firstSucceeded finds any finished request, for tests that need one.
func firstSucceeded(t *testing.T, e *env) string {
	t.Helper()
	v, _ := e.expect(200, e.admin(), "GET", "/api/v1/requests?all=true&status=succeeded", nil)
	list := v.([]any)
	if len(list) == 0 {
		t.Fatal("no succeeded request to use")
	}
	return get(list[0], "id").(string)
}

// ---- team members ------------------------------------------------------------------------------

func TestRequestAccess(t *testing.T) {
	e := newEnv(t)
	alice, bob, carol := e.alice(), e.bob(), e.token("carol", "devs")
	e.expect(201, e.admin(), "POST", "/api/v1/integrations", map[string]any{"kind": "gitsource", "driver": "fake", "name": "git", "config": map[string]string{"a": "b"}})
	e.expect(201, e.admin(), "POST", "/api/v1/integrations", map[string]any{"kind": "cluster", "driver": "fake", "name": "cl", "config": map[string]string{"name": "dev"}})
	for name, approval := range map[string]bool{"open": false, "sensitive": true} {
		e.expect(201, e.admin(), "POST", "/api/v1/service-bundles", map[string]any{
			"name": name, "git_source": "git", "requires_approval": approval,
			"environments": []map[string]any{{"name": "dev", "cluster": "cl"}},
		})
	}
	submit := func(token, blueprint, team, project string) string {
		v, _ := e.expect(202, token, "POST", "/api/v1/requests", fmt.Sprintf(`{"service_bundle":%q,"application":%q,"projects":[{"name":%q}]}`, blueprint, team, project))
		return get(v, "id").(string)
	}
	teams := func(token string) string {
		_, raw := e.expect(200, token, "GET", "/api/v1/applications", nil)
		return strings.TrimSpace(raw)
	}
	// For a developer: an engineer names them on the request.
	madeFor := func(id, email string) { e.exec(`UPDATE requests SET developer_email = $2 WHERE id = $1`, id, email) }
	fail := func(ns string, on bool) {
		world.mu.Lock()
		world.failNS[ns] = on
		world.mu.Unlock()
	}

	fail("team-t-app", true)
	failed := submit(alice, "open", "team-t", "app")
	e.waitStatus(alice, failed, "failed")
	waiting := submit(alice, "sensitive", "team-t", "api")

	t.Run("another person sees nothing until they have a request there", func(t *testing.T) {
		e.expect(200, carol, "GET", "/api/v1/me", nil)
		if got := teams(carol); got != "[]" {
			t.Errorf("teams: %s", got)
		}
		e.expect(404, carol, "GET", "/api/v1/applications/team-t", nil)
		v, _ := e.expect(200, e.admin(), "GET", "/api/v1/applications/team-t", nil)
		if got := fmt.Sprint(get(v, "git")); got != "[fake]" {
			t.Errorf("kinds of Git host: %s", got)
		}

		own := submit(bob, "open", "team-t", "web")
		e.waitStatus(bob, own, "succeeded")
		e.expect(404, bob, "GET", "/api/v1/requests/"+failed, nil)
		e.expect(404, bob, "POST", "/api/v1/requests/"+failed+"/retry", nil)
		e.expect(404, bob, "POST", "/api/v1/requests/"+waiting+"/cancel", nil)
		_, raw := e.expect(200, bob, "GET", "/api/v1/requests", nil)
		if strings.Contains(raw, failed) || strings.Contains(raw, waiting) {
			t.Errorf("bob's list has alice's requests: %s", raw)
		}
		if got := teams(bob); !strings.Contains(got, `"projects":["api","app","web"]`) {
			t.Errorf("teams: %s", got)
		}
	})

	t.Run("an unverified address does not make a request yours", func(t *testing.T) {
		madeFor(failed, "dev@example.test")
		madeFor(waiting, "dev@example.test")
		unverified := e.idp.Token(authtest.Claims{Sub: "dev-unverified", Email: "dev@example.test", Groups: []string{"devs"}, Unverified: true})
		e.expect(404, unverified, "GET", "/api/v1/requests/"+failed, nil)
		e.expect(404, unverified, "GET", "/api/v1/applications/team-t", nil)
		e.st.SetTrustUnverifiedEmail(true)
		defer e.st.SetTrustUnverifiedEmail(false)
		e.expect(200, unverified, "GET", "/api/v1/requests/"+failed, nil)
	})

	t.Run("the developer it was made for sees, retries and withdraws it", func(t *testing.T) {
		dev := e.idp.Token(authtest.Claims{Sub: "dev-verified", Email: "Dev@Example.test", Groups: []string{"devs"}})
		e.expect(200, dev, "GET", "/api/v1/applications/team-t", nil)
		_, raw := e.expect(200, dev, "GET", "/api/v1/requests", nil)
		if !strings.Contains(raw, failed) || !strings.Contains(raw, waiting) {
			t.Errorf("list: %s", raw)
		}
		e.expect(200, dev, "POST", "/api/v1/requests/"+waiting+"/cancel", nil)
		fail("team-t-app", false)
		e.expect(202, dev, "POST", "/api/v1/requests/"+failed+"/retry", nil)
		e.waitStatus(dev, failed, "succeeded")
	})

	t.Run("there are no members to manage", func(t *testing.T) {
		e.expect(404, e.admin(), "POST", "/api/v1/applications/team-t/members", `{"email":"bob@example.test","role":"member"}`)
	})
}

func TestNameCheck(t *testing.T) {
	e := newEnv(t)
	alice := e.alice()
	e.expect(201, e.admin(), "POST", "/api/v1/integrations", map[string]any{"kind": "gitsource", "driver": "fake", "name": "git", "config": map[string]string{"a": "b"}})
	e.expect(201, e.admin(), "POST", "/api/v1/integrations", map[string]any{"kind": "registry", "driver": "fake", "name": "reg", "config": map[string]string{"a": "b"}})
	e.expect(201, e.admin(), "POST", "/api/v1/integrations", map[string]any{"kind": "cluster", "driver": "fake", "name": "cl", "config": map[string]string{"name": "dev"}})
	e.expect(201, e.admin(), "POST", "/api/v1/integrations", map[string]any{"kind": "database", "driver": "postgres", "name": "db", "config": map[string]string{"a": "b"}})
	e.expect(201, e.admin(), "POST", "/api/v1/service-bundles", map[string]any{
		"name": "full", "git_source": "git", "registry": "reg",
		"environments": []map[string]any{{"name": "dev", "cluster": "cl", "database": "db"}}})
	const body = `{"service_bundle":"full","application":"chk","projects":[{"name":"app","use_db":true,"db_type":"postgresql"}]}`
	set := func(m map[string]bool, key string, on bool) {
		world.mu.Lock()
		m[key] = on
		world.mu.Unlock()
	}
	nothingKept := func() {
		t.Helper()
		if n := e.rawQuery(`SELECT count(*)::text FROM tenants WHERE name = 'chk'`); n != "0" {
			t.Errorf("a refused request left a team behind (%s)", n)
		}
	}

	for _, key := range []string{"repo/chk/app", "registry/chk-app", "namespace/chk-app", "database/chk_app_dev"} {
		set(world.taken, key, true)
		_, raw := e.expect(409, alice, "POST", "/api/v1/requests", body)
		if !strings.Contains(raw, key) {
			t.Errorf("%s: the message should name what is taken: %s", key, raw)
		}
		set(world.taken, key, false)

		set(world.down, key, true)
		_, raw = e.expect(503, alice, "POST", "/api/v1/requests", body)
		if !strings.Contains(raw, "could not check") || strings.Contains(raw, "10.0.0.1") {
			t.Errorf("%s: say what could not be checked, without internal details: %s", key, raw)
		}
		set(world.down, key, false)
		nothingKept()
	}

	// The form's check answers the same questions without submitting.
	check := func(body, status, mention string) {
		t.Helper()
		v, raw := e.expect(200, alice, "POST", "/api/v1/requests/check", body)
		if get(v, "status") != status || !strings.Contains(raw, mention) || strings.Contains(raw, "10.0.0.1") {
			t.Errorf("want %s mentioning %q, got %s", status, mention, raw)
		}
	}
	check(body, "available", "")
	set(world.taken, "namespace/chk-app", true)
	check(body, "taken", "namespace/chk-app")
	set(world.taken, "namespace/chk-app", false)
	set(world.down, "repo/chk/app", true)
	check(body, "unknown", "could not check")
	set(world.down, "repo/chk/app", false)
	nothingKept()
	e.expect(400, alice, "POST", "/api/v1/requests/check", `{"service_bundle":"full","application":"chk","projects":[]}`)

	e.expect(202, alice, "POST", "/api/v1/requests", body)
	check(body, "taken", "already exists")
	check(`{"service_bundle":"full","application":"chk-app","projects":[{"name":"x"}]}`, "available", "")
}

func TestMasterKeyRotation(t *testing.T) {
	url := startPostgres(t)
	ctx := context.Background()
	keyA, _ := crypto.GenerateKey()
	keyB, _ := crypto.GenerateKey()
	keyC, _ := crypto.GenerateKey()

	open := func(primary string, previous ...string) *store.Store {
		t.Helper()
		box, err := crypto.NewRing(primary, previous...)
		if err != nil {
			t.Fatal(err)
		}
		st, err := store.Open(ctx, url, box)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(st.Close)
		return st
	}
	box := func(k string) string { b, _ := crypto.NewBox(k); return b.PrimaryID() }
	idA, idB := box(keyA), box(keyB)

	a := open(keyA)
	if err := a.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	secrets := map[string]string{"git-1": "token-one", "git-2": "token-two", "git-3": "token-three"}
	for name, tok := range secrets {
		if _, err := a.CreateIntegration(ctx, "gitsource", "fake", name, map[string]string{"token": tok}); err != nil {
			t.Fatal(err)
		}
	}
	usage := func(st *store.Store) map[string]int {
		t.Helper()
		u, err := st.KeyUsage(ctx)
		if err != nil {
			t.Fatal(err)
		}
		return u
	}
	readable := func(st *store.Store, names ...string) error {
		for _, n := range names {
			_, cfg, err := st.IntegrationConfig(ctx, n)
			if err != nil {
				return err
			}
			if cfg["token"] != secrets[n] && n != "git-4" {
				return fmt.Errorf("%s: wrong value %q", n, cfg["token"])
			}
		}
		return nil
	}
	if u := usage(a); u[idA] != 3 || len(u) != 1 {
		t.Fatalf("before rotation: %v", u)
	}

	// Step 1: roll out the new key, keeping the old one for reading.
	b := open(keyB, keyA)
	if err := readable(b, "git-1", "git-2", "git-3"); err != nil {
		t.Fatalf("existing credentials must stay readable during rotation: %v", err)
	}
	secrets["git-4"] = "token-four"
	if _, err := b.CreateIntegration(ctx, "gitsource", "fake", "git-4", map[string]string{"token": "token-four"}); err != nil {
		t.Fatal(err)
	}
	if u := usage(b); u[idA] != 3 || u[idB] != 1 {
		t.Fatalf("new records use the new key, old ones stay: %v", u)
	}
	if err := readable(a, "git-1"); err != nil {
		t.Fatalf("instances still on the old key keep working until they are replaced: %v", err)
	}
	if err := readable(a, "git-4"); err == nil || !strings.Contains(err.Error(), "not configured") {
		t.Errorf("a record on the new key is unreadable to the old key, and the error should say why: %v", err)
	}

	t.Run("a dry run changes nothing", func(t *testing.T) {
		rep, err := b.Rekey(ctx, true)
		if err != nil || rep.Total != 4 || rep.Rewrapped != 3 || rep.Current != 1 || len(rep.Failed) != 0 {
			t.Fatalf("%+v %v", rep, err)
		}
		if u := usage(b); u[idA] != 3 {
			t.Errorf("dry run wrote: %v", u)
		}
	})

	t.Run("two rekeys at once move each record exactly once", func(t *testing.T) {
		b2 := open(keyB, keyA)
		var wg sync.WaitGroup
		reps := make([]store.RekeyReport, 2)
		for i, st := range []*store.Store{b, b2} {
			wg.Add(1)
			go func() {
				defer wg.Done()
				rep, err := st.Rekey(ctx, false)
				if err != nil {
					t.Error(err)
				}
				reps[i] = rep
			}()
		}
		wg.Wait()
		if got := reps[0].Rewrapped + reps[1].Rewrapped; got != 3 {
			t.Errorf("moved %d times for 3 records: %+v", got, reps)
		}
		if len(reps[0].Failed)+len(reps[1].Failed) != 0 {
			t.Errorf("failures: %+v", reps)
		}
		if u := usage(b); u[idB] != 4 || len(u) != 1 {
			t.Fatalf("after rekey: %v", u)
		}
	})

	t.Run("afterwards the old key is not needed and rekeying again is a no-op", func(t *testing.T) {
		only := open(keyB)
		if err := readable(only, "git-1", "git-2", "git-3", "git-4"); err != nil {
			t.Fatalf("the new key alone must be enough: %v", err)
		}
		rep, err := only.Rekey(ctx, false)
		if err != nil || rep.Rewrapped != 0 || rep.Current != 4 {
			t.Errorf("%+v %v", rep, err)
		}
		if err := readable(a, "git-1"); err == nil {
			t.Error("the old key alone must no longer open anything")
		}
	})

	t.Run("a missing key is reported, nothing is damaged, the rest still moves", func(t *testing.T) {
		// Put one record back on key A, then run with a key ring that has lost A.
		c := open(keyC, keyB, keyA)
		if _, err := c.Rekey(ctx, false); err != nil { // everything to C
			t.Fatal(err)
		}
		if _, err := a.CreateIntegration(ctx, "gitsource", "fake", "git-5", map[string]string{"token": "token-five"}); err != nil {
			t.Fatal(err)
		}
		secrets["git-5"] = "token-five"
		lost := open(keyC, keyB) // forgot key A
		rep, err := lost.Rekey(ctx, false)
		if err != nil {
			t.Fatal(err)
		}
		if rep.Total != 5 || rep.Current != 4 || len(rep.Failed) != 1 || !strings.Contains(rep.Failed[0], "git-5") || !strings.Contains(rep.Failed[0], "PLINTH_MASTER_KEY_PREVIOUS") {
			t.Fatalf("%+v", rep)
		}
		if u := usage(lost); u[idA] != 1 {
			t.Errorf("the unreadable record must be left as it was: %v", u)
		}
		// With the key back, it moves.
		if rep, err := c.Rekey(ctx, false); err != nil || rep.Rewrapped != 1 || len(rep.Failed) != 0 {
			t.Errorf("%+v %v", rep, err)
		}
		if err := readable(c, "git-1", "git-2", "git-3", "git-4", "git-5"); err != nil {
			t.Error(err)
		}
	})
}

// ---- quota tier management ------------------------------------------------------------------------

func TestQuotaTiers(t *testing.T) {
	e := newEnv(t)
	alice, admin := e.alice(), e.admin()
	e.expect(201, admin, "POST", "/api/v1/integrations", map[string]any{"kind": "gitsource", "driver": "fake", "name": "git", "config": map[string]string{"a": "b"}})
	e.expect(201, admin, "POST", "/api/v1/integrations", map[string]any{"kind": "cluster", "driver": "fake", "name": "cl", "config": map[string]string{"name": "dev"}})
	e.expect(201, admin, "POST", "/api/v1/service-bundles", map[string]any{
		"name": "open", "git_source": "git", "environments": []map[string]any{{"name": "dev", "cluster": "cl"}}})

	tier := func(pods int) map[string]any {
		r := func(cpu, mem string) map[string]string { return map[string]string{"cpu": cpu, "memory": mem} }
		return map[string]any{"pods": pods, "requests": r("4", "4Gi"), "limits": r("6", "6Gi"),
			"limitRange": map[string]any{"min": r("100m", "128Mi"), "max": r("2", "2Gi"), "default": r("500m", "512Mi"), "defaultRequest": r("250m", "256Mi")}}
	}
	submit := func(token, team, quotaTier string) int {
		code, _, _ := e.call(token, "POST", "/api/v1/requests", fmt.Sprintf(`{"service_bundle":"open","application":%q,"projects":[{"name":"app","quota":%q}]}`, team, quotaTier))
		return code
	}
	tiers := func() map[string]any {
		v, _ := e.expect(200, alice, "GET", "/api/v1/quota-tiers", nil)
		return v.(map[string]any)
	}

	if submit(alice, "tier-team", "platinum") != 422 {
		t.Fatal("an unknown tier must be refused before it exists")
	}

	t.Run("only administrators change tiers", func(t *testing.T) {
		e.expect(403, alice, "PUT", "/api/v1/quota-tiers/platinum", tier(20))
		e.expect(403, alice, "DELETE", "/api/v1/quota-tiers/silver", nil)
		e.expect(401, "", "PUT", "/api/v1/quota-tiers/platinum", tier(20))
		if _, ok := tiers()["platinum"]; ok {
			t.Fatal("created by a non-admin")
		}
	})

	t.Run("create, use and change a tier", func(t *testing.T) {
		e.expect(201, admin, "PUT", "/api/v1/quota-tiers/platinum", tier(20))
		if got := get(tiers()["platinum"], "pods"); got != float64(20) {
			t.Fatalf("pods = %v", got)
		}
		if code := submit(alice, "tier-team", "platinum"); code != 202 {
			t.Fatalf("a request for the new tier: %d", code)
		}
		e.expect(200, admin, "PUT", "/api/v1/quota-tiers/platinum", tier(25))
		if got := get(tiers()["platinum"], "pods"); got != float64(25) {
			t.Errorf("after update pods = %v", got)
		}
		// Built-in tiers can be tuned too.
		e.expect(200, admin, "PUT", "/api/v1/quota-tiers/silver", tier(12))
	})

	t.Run("a tier that Kubernetes would refuse is explained, not stored", func(t *testing.T) {
		bad := tier(0)
		bad["requests"] = map[string]string{"cpu": "lots", "memory": "9Gi"} // memory request above the 6Gi limit
		_, raw := e.expect(422, admin, "PUT", "/api/v1/quota-tiers/broken", bad)
		for _, want := range []string{"pods must be between", `requests CPU \"lots\" is not a quantity`, "requests memory must not exceed limits memory"} {
			if !strings.Contains(raw, want) {
				t.Errorf("missing %q in %s", want, raw)
			}
		}
		if _, ok := tiers()["broken"]; ok {
			t.Error("an invalid tier was stored")
		}
		e.expect(400, admin, "PUT", "/api/v1/quota-tiers/Not_Valid", tier(5))
		e.expect(400, admin, "PUT", "/api/v1/quota-tiers/ok", "{not json")
	})

	t.Run("deleting", func(t *testing.T) {
		e.expect(409, admin, "DELETE", "/api/v1/quota-tiers/bronze", nil) // the default for projects that name none
		e.expect(404, admin, "DELETE", "/api/v1/quota-tiers/nope", nil)

		// platinum is named by the request above: while it is unfinished it stays.
		// The statuses are set by hand, so stop the worker first: it may still be
		// running that request, and would overwrite them when it finishes.
		e.pauseWorker()
		e.exec(`UPDATE requests SET status = 'failed' WHERE payload @> '{"application":"tier-team"}'`)
		code, _, raw := e.call(admin, "DELETE", "/api/v1/quota-tiers/platinum", nil)
		if code != 409 || !strings.Contains(raw, "1 unfinished request") {
			t.Errorf("a tier that unfinished requests use: %d %s", code, raw)
		}
		e.exec(`UPDATE requests SET status = 'succeeded' WHERE payload @> '{"application":"tier-team"}'`)
		e.expect(204, admin, "DELETE", "/api/v1/quota-tiers/platinum", nil)
		if _, ok := tiers()["platinum"]; ok {
			t.Error("still listed")
		}
		if submit(alice, "tier-team", "platinum") != 422 {
			t.Error("a deleted tier must be refused again")
		}
	})

	t.Run("changes are audited", func(t *testing.T) {
		_, raw := e.expect(200, admin, "GET", "/api/v1/audit?limit=200", nil)
		for _, want := range []string{"quota_tier.create", "quota_tier.update", "quota_tier.delete"} {
			if !strings.Contains(raw, want) {
				t.Errorf("no %s entry", want)
			}
		}
	})
}

// ---- releasing the names of a failed request ----------------------------------------------------------

func TestReleaseNames(t *testing.T) {
	e := newEnv(t)
	alice, bob, admin := e.alice(), e.bob(), e.admin()
	e.expect(201, admin, "POST", "/api/v1/integrations", map[string]any{"kind": "gitsource", "driver": "fake", "name": "git", "config": map[string]string{"a": "b"}})
	e.expect(201, admin, "POST", "/api/v1/integrations", map[string]any{"kind": "cluster", "driver": "fake", "name": "cl", "config": map[string]string{"name": "dev"}})
	e.expect(201, admin, "POST", "/api/v1/service-bundles", map[string]any{
		"name": "open", "git_source": "git", "environments": []map[string]any{{"name": "dev", "cluster": "cl"}}})

	failing := func(ns string, fail bool) {
		world.mu.Lock()
		world.failNS[ns] = fail
		world.mu.Unlock()
	}
	submit := func(token, team, project string) string {
		v, _ := e.expect(202, token, "POST", "/api/v1/requests", fmt.Sprintf(`{"service_bundle":"open","application":%q,"projects":[{"name":%q}]}`, team, project))
		return get(v, "id").(string)
	}
	projects := func(team string) []string {
		v, _ := e.expect(200, admin, "GET", "/api/v1/applications/"+team, nil)
		var out []string
		for _, p := range get(v, "projects").([]any) {
			out = append(out, p.(string))
		}
		return out
	}

	// A request that fails for good keeps its names, so nobody else can take them.
	failing("rel-a-b-c", true)
	first := submit(alice, "rel-a-b", "c")
	e.waitStatus(alice, first, "failed")
	e.expect(409, bob, "POST", "/api/v1/requests", `{"service_bundle":"open","application":"rel-a","projects":[{"name":"b-c"}]}`)

	t.Run("only administrators release, only failed requests, and with a reason", func(t *testing.T) {
		e.expect(403, alice, "POST", "/api/v1/requests/"+first+"/release", map[string]string{"note": "cleaned up"})
		e.expect(403, bob, "POST", "/api/v1/requests/"+first+"/release", map[string]string{"note": "cleaned up"})
		_, raw := e.expect(400, admin, "POST", "/api/v1/requests/"+first+"/release", map[string]string{"note": " "})
		if !strings.Contains(raw, "say why") {
			t.Errorf("the message should ask for a reason: %s", raw)
		}
		ok := submit(alice, "rel-ok", "app")
		e.waitStatus(alice, ok, "succeeded")
		e.expect(409, admin, "POST", "/api/v1/requests/"+ok+"/release", map[string]string{"note": "not failed"})
		e.expect(404, admin, "POST", "/api/v1/requests/"+"00000000-0000-0000-0000-000000000000"+"/release", map[string]string{"note": "no such"})
	})

	t.Run("releasing frees the names and says what was left behind", func(t *testing.T) {
		v, _ := e.expect(200, admin, "POST", "/api/v1/requests/"+first+"/release", map[string]string{"note": "deleted the half-made repo by hand"})
		if get(v, "status") != "abandoned" || get(v, "decision_note") != "deleted the half-made repo by hand" || get(v, "decided_by") != "admin@example.test" {
			t.Fatalf("%v", v)
		}
		// A different team can use the names now.
		failing("rel-a-b-c", false)
		e.expect(202, bob, "POST", "/api/v1/requests", `{"service_bundle":"open","application":"rel-a","projects":[{"name":"b-c"}]}`)
		// It cannot be released or retried again.
		e.expect(409, admin, "POST", "/api/v1/requests/"+first+"/release", map[string]string{"note": "again"})
		e.expect(409, alice, "POST", "/api/v1/requests/"+first+"/retry", nil)
		// The audit entry lists the steps that had run, so someone can clean up.
		_, raw := e.expect(200, admin, "GET", "/api/v1/audit?limit=50", nil)
		if !strings.Contains(raw, "request.release") || !strings.Contains(raw, "left_in_place") || !strings.Contains(raw, "git/repo/c") {
			t.Errorf("audit should list what was left in place: %s", raw)
		}
		// And it can be found by status.
		list, _ := e.expect(200, admin, "GET", "/api/v1/requests?all=true&status=abandoned", nil)
		if len(list.([]any)) != 1 {
			t.Errorf("abandoned requests: %v", list)
		}
	})

	t.Run("a name a newer request of the same team still wants is kept", func(t *testing.T) {
		failing("rel-keep-app", true)
		old := submit(alice, "rel-keep", "app")
		e.waitStatus(alice, old, "failed")
		// Older versions let a team submit the same name again, so such pairs can
		// be in the database. The API refuses it now: copy the request instead.
		newer := e.rawQuery(`INSERT INTO requests (blueprint_id, tenant_id, requested_by, payload, status)
			SELECT blueprint_id, tenant_id, requested_by, payload, 'failed' FROM requests WHERE id = '` + old + `' RETURNING id::text`)
		e.expect(200, admin, "POST", "/api/v1/requests/"+old+"/release", map[string]string{"note": "superseded"})
		if got := projects("rel-keep"); len(got) != 1 || got[0] != "app" {
			t.Fatalf("the project the newer request needs must stay: %v", got)
		}
		// Releasing the last one that wants it does free it.
		e.expect(200, admin, "POST", "/api/v1/requests/"+newer+"/release", map[string]string{"note": "gave up"})
		if got := projects("rel-keep"); len(got) != 0 {
			t.Errorf("nobody wants the name any more, so it must be free: %v", got)
		}
		if n := e.rawQuery(`SELECT count(*)::text FROM projects WHERE namespace = 'rel-keep-app'`); n != "0" {
			t.Errorf("the namespace is still reserved: %s", n)
		}
	})

	t.Run("a project that exists cannot be requested again", func(t *testing.T) {
		e.expect(201, admin, "POST", "/api/v1/service-bundles", map[string]any{
			"name": "other", "git_source": "git", "environments": []map[string]any{{"name": "dev", "cluster": "cl"}}})
		done := submit(alice, "rel-twice", "front")
		e.waitStatus(alice, done, "succeeded")
		for _, blueprint := range []string{"open", "other"} {
			_, raw := e.expect(409, alice, "POST", "/api/v1/requests", `{"service_bundle":"`+blueprint+`","application":"rel-twice","projects":[{"name":"api"},{"name":"Front"}]}`)
			if !strings.Contains(raw, "already exists in application") {
				t.Errorf("unexpected message: %s", raw)
			}
		}
		// Nothing of the refused request was kept.
		if got := projects("rel-twice"); len(got) != 1 || got[0] != "front" {
			t.Errorf("projects: %v", got)
		}
		// A failed request holds its name until it is given up.
		failing("rel-twice-api", true)
		broken := submit(alice, "rel-twice", "api")
		e.waitStatus(alice, broken, "failed")
		e.expect(409, alice, "POST", "/api/v1/requests", `{"service_bundle":"open","application":"rel-twice","projects":[{"name":"api"}]}`)
		e.expect(200, admin, "POST", "/api/v1/requests/"+broken+"/release", map[string]string{"note": "start again"})
		failing("rel-twice-api", false)
		submit(alice, "rel-twice", "api")
	})

	t.Run("projects that already existed are never released", func(t *testing.T) {
		old := submit(alice, "rel-pre", "old")
		e.waitStatus(alice, old, "succeeded")
		failing("rel-pre-new", true)
		added := submit(alice, "rel-pre", "new")
		e.waitStatus(alice, added, "failed")
		e.expect(200, admin, "POST", "/api/v1/requests/"+added+"/release", map[string]string{"note": "dropping the new one"})
		if got := projects("rel-pre"); len(got) != 1 || got[0] != "old" {
			t.Errorf("only the name this request added may be freed: %v", got)
		}
	})
}
