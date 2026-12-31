package acr

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/getplinth/plinth/internal/naming"
	"github.com/getplinth/plinth/internal/provider"
)

const guid = "00000000-0000-0000-0000-000000000000"

// Made up on each run, and checked not to show up in errors.
var (
	secret   = rand.Text()
	password = rand.Text()
)

// fakeAzure stands in for sign-in and for the parts of the management API the
// driver uses. New resources report "Creating" once and generated passwords are
// answered with "202 Accepted" first, as Azure may do.
type fakeAzure struct {
	mu        sync.Mutex
	url       string
	resources map[string]map[string]any // path under the registry -> properties
	pending   map[string]bool
	generated int
}

func newFake(t *testing.T) (*fakeAzure, *Driver) {
	t.Helper()
	d, err := FromConfig(map[string]string{
		"tenant_id": guid, "client_id": guid, "client_secret": secret,
		"subscription_id": guid, "resource_group": "rg", "registry_name": "myregistry",
	})
	if err != nil {
		t.Fatal(err)
	}
	f := &fakeAzure{resources: map[string]map[string]any{}, pending: map[string]bool{}}
	srv := httptest.NewServer(f.handler(t, d.c.registry))
	t.Cleanup(srv.Close)
	f.url = srv.URL
	u, _ := url.Parse(srv.URL)
	d.c.login, d.c.management, d.c.poll = u, u, time.Millisecond
	return f, d
}

func (f *fakeAzure) handler(t *testing.T, registry string) http.Handler {
	reply := func(w http.ResponseWriter, v any) { _ = json.NewEncoder(w).Encode(v) }
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		if r.URL.Path == "/"+guid+"/oauth2/v2.0/token" {
			if r.PostFormValue("client_secret") != secret {
				w.WriteHeader(http.StatusUnauthorized)
				reply(w, map[string]any{"error": "invalid_client", "error_description": "Bad secret.\r\nTrace ID: x"})
				return
			}
			reply(w, map[string]any{"access_token": "at", "expires_in": 3600})
			return
		}
		if r.Header.Get("Authorization") != "Bearer at" {
			t.Errorf("unauthorized call to %s", r.URL.Path)
		}
		path, ok := strings.CutPrefix(r.URL.Path, registry)
		if !ok {
			http.NotFound(w, r)
			return
		}
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		switch {
		case path == "" && r.Method == http.MethodGet:
			reply(w, map[string]any{"properties": map[string]any{"loginServer": "myregistry.azurecr.io"}})
		case path == "/generateCredentials":
			w.Header().Set("Location", f.url+registry+"/operations/1?token="+url.QueryEscape(body["tokenId"].(string)))
			w.WriteHeader(http.StatusAccepted)
		case path == "/operations/1":
			f.generated++
			key := strings.TrimPrefix(r.URL.Query().Get("token"), registry)
			f.resources[key]["credentials"] = map[string]any{"passwords": []any{map[string]any{"name": "password1"}}}
			reply(w, map[string]any{"passwords": []any{map[string]any{"name": "password1", "value": password}}})
		case r.Method == http.MethodPut:
			props := body["properties"].(map[string]any)
			if old := f.resources[path]; old != nil && props["credentials"] == nil {
				props["credentials"] = old["credentials"]
			}
			f.resources[path], f.pending[path] = props, true
			w.WriteHeader(http.StatusCreated)
		case f.resources[path] == nil:
			w.WriteHeader(http.StatusNotFound)
			reply(w, map[string]any{"error": map[string]any{"message": "not found"}})
		case r.Method == http.MethodDelete:
			delete(f.resources, path)
			w.WriteHeader(http.StatusAccepted)
		default:
			props := f.resources[path]
			props["provisioningState"] = "Succeeded"
			if f.pending[path] {
				props["provisioningState"], f.pending[path] = "Creating", false
			}
			reply(w, map[string]any{"id": registry + path, "properties": props})
		}
	})
}

func (f *fakeAzure) passwords() int { f.mu.Lock(); defer f.mu.Unlock(); return f.generated }

func TestCredentialIsIssuedOnceAndRotated(t *testing.T) {
	ctx := context.Background()
	f, d := newFake(t)
	spec := provider.RegistrySpec{Repo: "shop-cart"}
	for i, want := range []string{"true", "false"} {
		out, err := d.EnsureRepository(ctx, spec)
		if err != nil || out["created"] != want || out["image_prefix"] != "myregistry.azurecr.io/shop-cart" {
			t.Fatalf("run %d: %v %v", i, out, err)
		}
	}
	sm := f.resources["/scopeMaps/shop-cart-scope-map"]
	if sm["description"] != managedBy || len(sm["actions"].([]any)) != 4 {
		t.Fatalf("scope map: %v", sm)
	}

	is, err := d.EnsureCredential(ctx, spec)
	if err != nil || is.Credential["password"] != password || is.Credential["username"] != "shop-cart-token" ||
		is.Credential["server"] != "myregistry.azurecr.io" {
		t.Fatalf("first: %v %v", is.Outputs, err)
	}
	if is, err = d.EnsureCredential(ctx, spec); err != nil || is.Credential != nil || f.passwords() != 1 {
		t.Fatalf("second must not issue: %v %d", err, f.passwords())
	}
	spec.Rotate = true
	if is, err = d.EnsureCredential(ctx, spec); err != nil || is.Credential == nil || f.passwords() != 2 {
		t.Fatalf("rotate: %v %d", err, f.passwords())
	}

	// A disabled token is enabled again with a new password.
	spec.Rotate = false
	f.resources["/tokens/shop-cart-token"]["status"] = "disabled"
	if is, err = d.EnsureCredential(ctx, spec); err != nil || is.Credential == nil {
		t.Fatalf("disabled: %v", err)
	}

	if err := d.DeleteRepository(ctx, spec); err != nil || len(f.resources) != 0 {
		t.Fatalf("delete: %v %v", err, f.resources)
	}
	if err := d.DeleteRepository(ctx, spec); err != nil {
		t.Fatalf("delete again: %v", err)
	}
}

func TestOthersScopeMapIsRefused(t *testing.T) {
	ctx := context.Background()
	f, d := newFake(t)
	spec := provider.RegistrySpec{Repo: "shop-cart"}
	f.resources["/scopeMaps/shop-cart-scope-map"] = map[string]any{"actions": []any{"repositories/*/content/read"}}
	if _, err := d.EnsureRepository(ctx, spec); err == nil {
		t.Error("expected refusal")
	}
	if _, err := d.EnsureCredential(ctx, spec); err == nil {
		t.Error("expected refusal")
	}
	if err := d.DeleteRepository(ctx, spec); err == nil {
		t.Error("expected refusal")
	}
	var taken provider.RefusedError
	if err := d.CheckRepository(ctx, spec); !errors.As(err, &taken) {
		t.Errorf("check: %v", err)
	}
	if err := d.CheckRepository(ctx, provider.RegistrySpec{Repo: "shop-free"}); err != nil {
		t.Errorf("check of a free name: %v", err)
	}
	d.adopt = true
	if _, err := d.EnsureRepository(ctx, spec); err != nil {
		t.Fatal(err)
	}
	if got := f.resources["/scopeMaps/shop-cart-scope-map"]; got["description"] != managedBy || len(got["actions"].([]any)) != 4 {
		t.Errorf("not taken over: %v", got)
	}
}

func TestSignInErrorHidesTheSecret(t *testing.T) {
	_, d := newFake(t)
	d.c.secret = "wrong-" + secret
	err := d.Validate(context.Background())
	if err == nil || !strings.Contains(err.Error(), "Bad secret.") || strings.Contains(err.Error(), secret) {
		t.Errorf("error: %v", err)
	}
}

func TestAzureName(t *testing.T) {
	if got := azureName("shop-cart", naming.RegistryToken); got != "shop-cart-token" {
		t.Errorf("short name changed: %s", got)
	}
	long := strings.Repeat("a", 60)
	seen := map[string]bool{}
	for _, repo := range []string{long, long + "b", "shop_cart", "shop.cart", "shop-cart"} {
		got := azureName(repo, naming.ScopeMap)
		if len(got) > maxName || notNameChar.MatchString(got) || !strings.HasSuffix(got, "-scope-map") || seen[got] {
			t.Errorf("%s -> %s", repo, got)
		}
		seen[got] = true
	}
}
