//go:build integration

package api_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/getplinth/plinth/internal/orchestrator"
	"github.com/getplinth/plinth/internal/store"
)

func TestStaleWorker(t *testing.T) {
	e := newEnv(t)
	e.pauseWorker() // the test plays both workers itself
	e.st.SetNotificationChannels(false, true)
	ctx := context.Background()

	mk := func(kind, driver, name string, cfg map[string]string) {
		e.expect(201, e.admin(), "POST", "/api/v1/integrations",
			map[string]any{"kind": kind, "driver": driver, "name": name, "config": cfg})
	}
	mk("gitsource", "fake", "git", map[string]string{"a": "b"})
	mk("registry", "fake", "reg", map[string]string{"a": "b"})
	mk("cluster", "fake", "cl-dev", map[string]string{"name": "dev"})
	e.expect(201, e.admin(), "POST", "/api/v1/blueprints", map[string]any{
		"name": "standard", "git_source": "git", "registry": "reg",
		"environments": []map[string]any{{"name": "dev", "cluster": "cl-dev"}},
	})

	v, _ := e.expect(202, e.alice(), "POST", "/api/v1/requests", `{"blueprint":"standard","tenant":"team-stale","projects":[{"name":"app"}]}`)
	id := get(v, "id").(string)
	claim := func(worker string) {
		t.Helper()
		if rec, err := e.st.ClaimNext(ctx, worker, time.Minute); err != nil || rec.ID != id {
			t.Fatalf("claim by %s: %q %v", worker, rec.ID, err)
		}
	}
	claim("old")
	e.exec(`UPDATE requests SET claimed_at = now() - interval '2 hours' WHERE id = $1`, id)
	claim("new")

	if err := e.st.Save(ctx, id, "old", orchestrator.NewState()); !errors.Is(err, store.ErrLeaseLost) {
		t.Errorf("save by the old worker: want ErrLeaseLost, got %v", err)
	}
	if err := e.st.Finish(ctx, id, "old", errors.New("boom")); !errors.Is(err, store.ErrLeaseLost) {
		t.Errorf("finish by the old worker: want ErrLeaseLost, got %v", err)
	}
	if got := e.rawQuery(`SELECT status || ' ' || coalesce(claimed_by, '-') FROM requests WHERE id = $1`, id); got != "running new" {
		t.Errorf("the new worker's run was touched: %s", got)
	}
	events := func() string {
		return e.rawQuery(`SELECT coalesce(string_agg(event_type, ','), '') FROM notification_outbox`)
	}
	if got := events(); got != "" {
		t.Errorf("the old worker sent notifications: %s", got)
	}

	// The owner still can, and only once.
	if err := e.st.Save(ctx, id, "new", orchestrator.NewState()); err != nil {
		t.Fatalf("save by the owner: %v", err)
	}
	if err := e.st.Finish(ctx, id, "new", nil); err != nil {
		t.Fatalf("finish by the owner: %v", err)
	}
	if err := e.st.Finish(ctx, id, "new", nil); !errors.Is(err, store.ErrLeaseLost) {
		t.Errorf("repeated finish: want ErrLeaseLost, got %v", err)
	}
	if got := events(); got != store.EventSucceeded {
		t.Errorf("notifications: want one %s, got %q", store.EventSucceeded, got)
	}
}
