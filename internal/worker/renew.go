package worker

import (
	"context"
	"log/slog"
	"time"

	"github.com/getplinth/plinth/internal/provider"
	"github.com/getplinth/plinth/internal/store"
)

// Renewer replaces integration credentials that are close to expiry, for the
// drivers that can do so (see provider.Renewer).
type Renewer struct {
	Store *store.Store
	Log   *slog.Logger
	Every time.Duration // default 5m; a ten-minute token needs at most that
}

// Run checks at once and then periodically, until ctx is cancelled.
func (r *Renewer) Run(ctx context.Context) {
	if r.Every == 0 {
		r.Every = 5 * time.Minute
	}
	tick := time.NewTicker(r.Every)
	defer tick.Stop()
	for {
		r.RunOnce(ctx)
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}

func (r *Renewer) log() *slog.Logger {
	if r.Log == nil {
		return slog.Default()
	}
	return r.Log
}

// RunOnce checks every integration. A failure is logged and does not stop the
// others.
func (r *Renewer) RunOnce(ctx context.Context) {
	list, err := r.Store.ListIntegrations(ctx)
	if err != nil {
		if ctx.Err() == nil {
			r.log().Warn("could not list integrations to renew", "err", err)
		}
		return
	}
	for _, in := range list {
		if err := r.renew(ctx, in.Name); err != nil && ctx.Err() == nil {
			r.log().Warn("could not renew credential", "integration", in.Name, "err", err)
		}
	}
}

func (r *Renewer) renew(ctx context.Context, name string) error {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	in, cfg, err := r.Store.IntegrationConfig(ctx, name)
	if err != nil {
		return err
	}
	p, err := provider.New(provider.Kind(in.Kind), in.Driver, cfg)
	if err != nil {
		return err
	}
	renewer, ok := p.(provider.Renewer)
	if !ok {
		return nil
	}
	next, err := renewer.Renew(ctx)
	if err != nil || next == nil {
		return err
	}
	saved, err := r.Store.ReplaceIntegrationConfigIfUnchanged(ctx, in, next)
	if err != nil || !saved { // not saved: changed meanwhile, the newer settings win
		return err
	}
	r.log().Info("credential renewed", "integration", name)
	return r.Store.Audit(ctx, "system", "integration.token_renewed", name, nil)
}
