//go:build integration

package api_test

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/getplinth/plinth/internal/orchestrator"
	"github.com/getplinth/plinth/internal/store"
	"github.com/getplinth/plinth/internal/worker"
)

func TestStaleWorker(t *testing.T) {
	e := newEnv(t)
	e.pauseWorker() // the test plays both workers itself
	e.st.SetNotificationChannels(false, true)
	ctx := context.Background()

	standardBlueprint(e)

	v, _ := e.expect(202, e.alice(), "POST", "/api/v1/requests", `{"service_bundle":"standard","application":"team-stale","projects":[{"name":"app"}]}`)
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

// standardBlueprint registers fake systems and a blueprint called "standard".
func standardBlueprint(e *env) {
	mk := func(kind, driver, name string, cfg map[string]string) {
		e.expect(201, e.admin(), "POST", "/api/v1/integrations",
			map[string]any{"kind": kind, "driver": driver, "name": name, "config": cfg})
	}
	mk("gitsource", "fake", "git", map[string]string{"a": "b"})
	mk("registry", "fake", "reg", map[string]string{"a": "b"})
	mk("cluster", "fake", "cl-dev", map[string]string{"name": "dev"})
	e.expect(201, e.admin(), "POST", "/api/v1/service-bundles", map[string]any{
		"name": "standard", "git_source": "git", "registry": "reg",
		"environments": []map[string]any{{"name": "dev", "cluster": "cl-dev"}},
	})
}

func TestLeaseHeartbeat(t *testing.T) {
	e := newEnv(t)
	e.pauseWorker() // the test runs its own worker, with a short lease
	standardBlueprint(e)
	ctx := context.Background()
	const lease = 3 * time.Second
	w := &worker.Worker{Store: e.st, Lease: lease,
		Options: orchestrator.Options{MaxAttempts: 1, Backoff: 10 * time.Millisecond}}

	// start runs one request whose namespace step is replaced by hold, and
	// returns once the step has begun.
	start := func(t *testing.T, tenant string, hold func(context.Context) error) (string, <-chan error) {
		t.Helper()
		entered := make(chan struct{})
		var once sync.Once
		world.mu.Lock()
		world.hold[tenant+"-app"] = func(ctx context.Context) error {
			once.Do(func() { close(entered) })
			return hold(ctx)
		}
		world.mu.Unlock()
		v, _ := e.expect(202, e.alice(), "POST", "/api/v1/requests",
			fmt.Sprintf(`{"service_bundle":"standard","application":%q,"projects":[{"name":"app"}]}`, tenant))
		done := make(chan error, 1)
		go func() {
			_, err := w.RunOne(ctx, "holder")
			done <- err
		}()
		select {
		case <-entered:
		case <-time.After(20 * time.Second):
			t.Fatal("the step never started")
		}
		return get(v, "id").(string), done
	}
	wait := func(t *testing.T, done <-chan error) {
		t.Helper()
		select {
		case err := <-done:
			if err != nil {
				t.Fatal(err)
			}
		case <-time.After(20 * time.Second):
			t.Fatal("the worker did not stop")
		}
	}
	state := func(id string) string {
		return e.rawQuery(`SELECT status || ' ' || coalesce(claimed_by, '-') FROM requests WHERE id = $1`, id)
	}

	t.Run("a step longer than the lease keeps the request", func(t *testing.T) {
		release := make(chan struct{})
		id, done := start(t, "team-slow", func(context.Context) error { <-release; return nil })
		time.Sleep(lease + 2*time.Second)
		rec, err := e.st.ClaimNext(ctx, "other", lease)
		close(release)
		if !errors.Is(err, store.ErrNotFound) {
			t.Errorf("a running request was leased again: %q %v", rec.ID, err)
		}
		wait(t, done)
		if got := state(id); got != "succeeded -" {
			t.Errorf("request ended as %q", got)
		}
	})

	t.Run("losing the lease cancels the step in progress", func(t *testing.T) {
		cancelled := make(chan bool, 1)
		id, done := start(t, "team-lost", func(ctx context.Context) error {
			select {
			case <-ctx.Done():
				cancelled <- true
				return ctx.Err()
			case <-time.After(2 * lease):
				cancelled <- false
				return nil
			}
		})
		e.exec(`UPDATE requests SET claimed_by = 'other', claimed_at = now() WHERE id = $1`, id)
		wait(t, done)
		if !<-cancelled {
			t.Error("the step kept running after the lease was lost")
		}
		if got := state(id); got != "running other" {
			t.Errorf("the new owner's run was touched: %s", got)
		}
	})
}
