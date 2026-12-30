//go:build integration

package api_test

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	_ "github.com/getplinth/plinth/internal/provider/kubernetes"
	"github.com/getplinth/plinth/internal/worker"
)

func saToken(issued, expires time.Time) string {
	payload := fmt.Sprintf(`{"sub":"system:serviceaccount:plinth-system:plinth","iat":%d,"exp":%d}`, issued.Unix(), expires.Unix())
	return "header." + base64.RawURLEncoding.EncodeToString([]byte(payload)) + ".signature"
}

func TestClusterTokenRenewalIsSavedAndAudited(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	now := time.Now()
	fresh := saToken(now, now.Add(24*time.Hour))
	cluster := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/namespaces/plinth-system/serviceaccounts/plinth/token" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"apiVersion": "authentication.k8s.io/v1", "kind": "TokenRequest",
			"status": map[string]any{"token": fresh, "expirationTimestamp": now.Add(24 * time.Hour).UTC().Format(time.RFC3339)}})
	}))
	defer cluster.Close()
	ca := string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: cluster.Certificate().Raw}))
	old := saToken(now.Add(-13*time.Hour), now.Add(11*time.Hour))
	stale, err := e.st.CreateIntegration(ctx, "cluster", "kubernetes", "renewing",
		map[string]string{"server": cluster.URL, "ca_cert": ca, "token": old})
	if err != nil {
		t.Fatal(err)
	}

	r := &worker.Renewer{Store: e.st}
	r.RunOnce(ctx)
	r.RunOnce(ctx) // the new token is fresh: nothing more to do

	_, cfg, err := e.st.IntegrationConfig(ctx, "renewing")
	if err != nil || cfg["token"] != fresh || cfg["server"] != cluster.URL {
		t.Fatalf("token not saved: %v", err)
	}
	entries, err := e.st.ListAudit(ctx, 100)
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, a := range entries {
		if a.Action == "integration.token_renewed" && a.Target == "renewing" {
			n++
		}
	}
	if n != 1 {
		t.Errorf("%d audit entries, want 1", n)
	}

	// Settings changed since they were read are not overwritten.
	saved, err := e.st.ReplaceIntegrationConfigIfUnchanged(ctx, stale, map[string]string{"token": "late"})
	if err != nil || saved {
		t.Errorf("stale write: saved=%v err=%v", saved, err)
	}
}
