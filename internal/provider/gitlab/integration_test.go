//go:build integration

package gitlab

// Runs the driver against a real GitLab. It is skipped unless these are set:
//
//	PLINTH_TEST_GITLAB_URL    for example https://gitlab.example.com
//	PLINTH_TEST_GITLAB_TOKEN  an access token with the "api" scope
//	PLINTH_TEST_GITLAB_GROUP  an existing group used only for testing
//
// It creates a subgroup and a repository there. The repository is deleted
// afterwards; the empty subgroup is left behind.

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/getplinth/plinth/internal/provider"
)

func TestGitLabDriver(t *testing.T) {
	url, token, parent := os.Getenv("PLINTH_TEST_GITLAB_URL"), os.Getenv("PLINTH_TEST_GITLAB_TOKEN"), os.Getenv("PLINTH_TEST_GITLAB_GROUP")
	if url == "" || token == "" || parent == "" {
		t.Skip("PLINTH_TEST_GITLAB_URL, _TOKEN and _GROUP are not set")
	}
	d, err := FromConfig(map[string]string{"base_url": url, "token": token})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if err := d.Validate(ctx); err != nil {
		t.Fatal(err)
	}
	group := provider.GroupSpec{Name: fmt.Sprintf("plinth-itest-%d", time.Now().Unix()), Parent: parent}
	if _, err := d.EnsureGroup(ctx, group); err != nil {
		t.Fatal(err)
	}
	repo := provider.RepoSpec{Group: group, Name: "app", Private: true}
	out, err := d.EnsureRepository(ctx, repo)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := d.DeleteRepository(context.Background(), repo); err != nil {
			t.Error(err)
		}
	})
	if out["created"] != "true" {
		t.Fatalf("outputs: %v", out)
	}
	for _, v := range []provider.VariableSpec{
		{Key: "DB_PASS_DEV", Value: "first-password-123", Scope: "dev", Masked: true},
		{Key: "DB_PASS_DEV", Value: "second-password-123", Scope: "dev", Masked: true},
		{Key: "DOCKER_AUTH_CONFIG", Value: "eyJhdXRocyI6e319", Masked: true, File: true},
	} {
		if err := d.SetVariable(ctx, repo, v); err != nil {
			t.Fatal(err)
		}
	}
	if out, err = d.EnsureRepository(ctx, repo); err != nil || out["created"] != "false" {
		t.Fatalf("re-run: (%v, %v)", out, err)
	}
}
