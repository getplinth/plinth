package gitea

import (
	"strings"
	"testing"

	"github.com/getplinth/plinth/internal/provider"
)

func TestFromConfig(t *testing.T) {
	good := map[string]string{"base_url": "https://git.example.com", "token": "tok-abc"}
	if _, err := FromConfig(good); err != nil {
		t.Fatal(err)
	}
	cases := map[string]map[string]string{
		"no token":        {"base_url": "https://git.example.com"},
		"http by default": {"base_url": "http://git.example.com", "token": "t"},
		"creds in url":    {"base_url": "https://u:p@git.example.com", "token": "t"},
		"not a url":       {"base_url": "::::", "token": "t"},
		"bad ca":          {"base_url": "https://git.example.com", "token": "t", "ca_cert": "nope"},
	}
	for name, cfg := range cases {
		if _, err := FromConfig(cfg); err == nil {
			t.Errorf("%s: expected error", name)
		}
	}
	if _, err := FromConfig(map[string]string{"base_url": "http://localhost:3000", "token": "t", "allow_http": "true"}); err != nil {
		t.Errorf("allow_http should permit http: %v", err)
	}
}

func TestVariableNameRules(t *testing.T) {
	d, _ := FromConfig(map[string]string{"base_url": "https://git.example.com", "token": "t"})
	repo := provider.RepoSpec{Group: provider.GroupSpec{Name: "team-a"}, Name: "shop"}
	for _, k := range []string{"lower", "HAS-DASH", "GITEA_X", "GITHUB_TOKEN", "1START", ""} {
		if err := d.SetVariable(nil, repo, provider.VariableSpec{Key: k, Value: "v"}); err == nil {
			t.Errorf("%q should be rejected before any request", k)
		}
	}
	if err := d.SetVariable(nil, repo, provider.VariableSpec{Key: "OK_KEY", Value: ""}); err == nil {
		t.Error("empty value should be rejected")
	}
}

func TestNamesRejectedBeforeAnyRequest(t *testing.T) {
	d, _ := FromConfig(map[string]string{"base_url": "https://git.example.com", "token": "t"})
	for _, n := range []string{"../etc", "a b", "x/y", "", strings.Repeat("a", 41)} {
		if _, err := d.EnsureGroup(nil, provider.GroupSpec{Name: n}); err == nil {
			t.Errorf("org %q should be rejected", n)
		}
	}
	if _, err := d.EnsureRepository(nil, provider.RepoSpec{Group: provider.GroupSpec{Name: "ok"}, Name: "../x"}); err == nil {
		t.Error("repo ../x should be rejected")
	}
	if _, err := d.EnsureRepository(nil, provider.RepoSpec{Group: provider.GroupSpec{Name: "ok"}, Name: "r", TemplateRepo: "file:///x"}); err == nil {
		t.Error("file:// template should be rejected before creating the repo")
	}
}

func TestRegisteredAsGitSourceDriver(t *testing.T) {
	_, err := provider.New(provider.KindGitSource, "gitea", map[string]string{})
	if err == nil || !strings.Contains(err.Error(), "required") {
		t.Fatalf("driver should be registered and validate config, got %v", err)
	}
}
