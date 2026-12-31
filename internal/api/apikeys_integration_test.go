//go:build integration

package api_test

import (
	"net/http"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"
)

func TestAPIKeys(t *testing.T) {
	e := newEnv(t)
	admin, alice := e.admin(), e.alice()
	e.expect(201, admin, "POST", "/api/v1/integrations", map[string]any{"kind": "gitsource", "driver": "fake", "name": "git", "config": map[string]string{"a": "b"}})
	e.expect(201, admin, "POST", "/api/v1/integrations", map[string]any{"kind": "cluster", "driver": "fake", "name": "cl", "config": map[string]string{"name": "dev"}})
	for name, approval := range map[string]bool{"open": false, "gated": true} {
		e.expect(201, admin, "POST", "/api/v1/service-bundles", map[string]any{"name": name, "git_source": "git", "requires_approval": approval,
			"environments": []map[string]any{{"name": "dev", "cluster": "cl"}}})
	}

	create := func(name, expires string) (id, key string) {
		v, _ := e.expect(201, admin, "POST", "/api/v1/api-keys", map[string]string{"name": name, "expires_on": expires})
		return get(v, "id").(string), get(v, "key").(string)
	}
	id, key := create("ticketing", "")
	if !strings.HasPrefix(key, "plk_") || len(key) < 40 {
		t.Fatalf("key looks wrong")
	}

	t.Run("only administrators manage keys, and input is checked", func(t *testing.T) {
		e.expect(403, alice, "GET", "/api/v1/api-keys", nil)
		e.expect(403, alice, "POST", "/api/v1/api-keys", map[string]string{"name": "mine"})
		e.expect(409, admin, "POST", "/api/v1/api-keys", map[string]string{"name": "ticketing"})
		e.expect(400, admin, "POST", "/api/v1/api-keys", map[string]string{"name": "Bad@name"})
		e.expect(400, admin, "POST", "/api/v1/api-keys", map[string]string{"name": "late", "expires_on": "2000-01-01"})
		e.expect(400, admin, "POST", "/api/v1/api-keys", map[string]string{"name": "odd", "expires_on": "soon"})
		_, list := e.expect(200, admin, "GET", "/api/v1/api-keys", nil)
		if strings.Contains(list, key) || strings.Contains(list, "plk_") {
			t.Error("the list shows a key")
		}
		v, _ := e.expect(200, admin, "GET", "/api/v1/api-keys", nil)
		first := v.([]any)[0]
		until, err := time.Parse(time.RFC3339, get(first, "expires_at").(string))
		if days := time.Until(until).Hours() / 24; err != nil || days < 89 || days > 91 {
			t.Errorf("default expiry: %v days, %v", days, err)
		}
		if n := e.rawQuery(`SELECT count(*)::text FROM api_keys k, audit_log a WHERE position($1 in k::text) > 0 OR position($1 in a::text) > 0`, key); n != "0" {
			t.Error("the key is stored in the database")
		}
	})

	// Every route that needs sign-in is tried, read from the server itself so
	// that a new one cannot be forgotten.
	t.Run("a key reaches only its own routes", func(t *testing.T) {
		allowed := map[string]bool{
			"GET /api/v1/service-bundles": true, "GET /api/v1/service-bundles/{name}": true, "GET /api/v1/quota-tiers": true,
			"POST /api/v1/requests": true, "POST /api/v1/requests/check": true, "GET /api/v1/requests": true,
			"GET /api/v1/requests/{id}": true, "POST /api/v1/requests/{id}/retry": true,
		}
		public := map[string]bool{"POST /api/v1/auth/login": true}
		src, err := os.ReadFile("server.go")
		if err != nil {
			t.Fatal(err)
		}
		routes := regexp.MustCompile(`mux\.Handle(?:Func)?\("((GET|POST|PUT|DELETE) /api/v1/[^"]*)", s\.`).FindAllStringSubmatch(string(src), -1)
		if len(routes) < 40 {
			t.Fatalf("found only %d routes", len(routes))
		}
		for _, r := range routes {
			route, method := r[1], r[2]
			if public[route] || route == "GET /api/v1/config" {
				continue
			}
			path := strings.NewReplacer("{id}", "00000000-0000-0000-0000-000000000000", "{name}", "open").Replace(strings.TrimPrefix(route, method+" "))
			code, _, raw := e.call(key, method, path, nil)
			refused := code == http.StatusForbidden && strings.Contains(raw, "an API key cannot do this")
			if allowed[route] == refused {
				t.Errorf("%s: got %d %s", route, code, raw)
			}
		}
	})

	t.Run("a key requests for a developer, is recorded by name and cannot approve", func(t *testing.T) {
		e.expect(200, key, "POST", "/api/v1/requests/check", `{"service_bundle":"open","application":"tickets","projects":[{"name":"app"}]}`)
		v, _ := e.expect(202, key, "POST", "/api/v1/requests", `{"service_bundle":"open","application":"tickets","developer_email":"alice@example.test","projects":[{"name":"app"}]}`)
		open := get(v, "id").(string)
		if got := get(v, "requested_by"); got != "API key ticketing" {
			t.Errorf("requested_by: %v", got)
		}
		e.waitStatus(key, open, "succeeded")
		if n := e.rawQuery(`SELECT count(*)::text FROM audit_log WHERE actor = 'API key ticketing' AND action = 'request.submit'`); n != "1" {
			t.Errorf("audit entries under the key's name: %s", n)
		}
		v, _ = e.expect(202, key, "POST", "/api/v1/requests", `{"service_bundle":"gated","application":"tickets","projects":[{"name":"held"}]}`)
		held := get(v, "id").(string)
		e.expect(403, key, "POST", "/api/v1/requests/"+held+"/approve", nil)
		e.expect(200, admin, "POST", "/api/v1/requests/"+held+"/approve", nil)
		e.waitStatus(key, held, "succeeded")
	})

	t.Run("revoked, expired and unknown keys are refused", func(t *testing.T) {
		_, short := create("short", "")
		e.exec(`UPDATE api_keys SET expires_at = now() - interval '1 second' WHERE name = 'short'`)
		e.expect(401, short, "GET", "/api/v1/requests", nil)
		e.expect(401, "plk_nothing", "GET", "/api/v1/requests", nil)
		e.expect(204, admin, "DELETE", "/api/v1/api-keys/"+id, nil)
		e.expect(401, key, "GET", "/api/v1/requests", nil)
		e.expect(404, admin, "DELETE", "/api/v1/api-keys/"+id, nil)
		e.expect(409, admin, "POST", "/api/v1/api-keys", map[string]string{"name": "ticketing"})
	})
}
