//go:build integration

package acr

// Runs the driver against a real Azure Container Registry. It is skipped unless
// these are set:
//
//	PLINTH_TEST_ACR_TENANT_ID, PLINTH_TEST_ACR_CLIENT_ID,
//	PLINTH_TEST_ACR_CLIENT_SECRET, PLINTH_TEST_ACR_SUBSCRIPTION_ID,
//	PLINTH_TEST_ACR_RESOURCE_GROUP, PLINTH_TEST_ACR_REGISTRY
//
// It creates a scope map and a token and removes them afterwards. It pushes no
// image: it only starts uploads, though an empty plinth-itest-… repository may
// remain.

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"testing"
	"time"

	"github.com/getplinth/plinth/internal/provider"
)

// canPush reports whether the credential may start an upload to repo.
func canPush(t *testing.T, cred provider.Credential, repo string) bool {
	t.Helper()
	server := cred["server"]
	q := url.Values{"service": {server}, "scope": {"repository:" + repo + ":pull,push"}}
	req, _ := http.NewRequest(http.MethodGet, "https://"+server+"/oauth2/token?"+q.Encode(), nil)
	req.SetBasicAuth(cred["username"], cred["password"])
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var tok struct {
		AccessToken string `json:"access_token"`
	}
	if resp.StatusCode != http.StatusOK || json.NewDecoder(resp.Body).Decode(&tok) != nil {
		return false
	}
	req, _ = http.NewRequest(http.MethodPost, "https://"+server+"/v2/"+repo+"/blobs/uploads/", nil)
	req.Header.Set("Authorization", "Bearer "+tok.AccessToken)
	up, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	up.Body.Close()
	return up.StatusCode == http.StatusAccepted
}

func TestACRDriver(t *testing.T) {
	cfg := map[string]string{}
	for key, env := range map[string]string{
		"tenant_id": "TENANT_ID", "client_id": "CLIENT_ID", "client_secret": "CLIENT_SECRET",
		"subscription_id": "SUBSCRIPTION_ID", "resource_group": "RESOURCE_GROUP", "registry_name": "REGISTRY",
	} {
		if cfg[key] = os.Getenv("PLINTH_TEST_ACR_" + env); cfg[key] == "" {
			t.Skip("PLINTH_TEST_ACR_* are not set")
		}
	}
	d, err := FromConfig(cfg)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if err := d.Validate(ctx); err != nil {
		t.Fatal(err)
	}
	spec := provider.RegistrySpec{Repo: fmt.Sprintf("plinth-itest-%d", time.Now().Unix())}
	if _, err := d.EnsureRepository(ctx, spec); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := d.DeleteRepository(context.Background(), spec); err != nil {
			t.Error(err)
		}
	})
	is, err := d.EnsureCredential(ctx, spec)
	if err != nil || is.Credential == nil {
		t.Fatalf("credential: %v", err)
	}
	// A new password can take a minute to work.
	deadline := time.Now().Add(2 * time.Minute)
	for !canPush(t, is.Credential, spec.Repo+"/app") {
		if time.Now().After(deadline) {
			t.Fatal("cannot push under the project's repository")
		}
		time.Sleep(10 * time.Second)
	}
	if !canPush(t, is.Credential, spec.Repo) {
		t.Error("cannot push to the project's repository")
	}
	if canPush(t, is.Credential, "plinth-itest-other/app") {
		t.Error("the token can push to another project's repository")
	}
	if again, err := d.EnsureCredential(ctx, spec); err != nil || again.Credential != nil {
		t.Errorf("second run must not issue: %v", err)
	}
}
