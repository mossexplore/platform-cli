package command

import (
	"context"
	"time"
)

type wikiConsole struct {
	exitCode *uint32
	exited   <-chan struct{}
	close    func(abort bool)
}

func runWikiLogin(ctx context.Context, path string, timeout time.Duration, r *wikiResult, start func(string) (wikiConsole, error)) {
	window, err := start(path)
	if err != nil {
		r.Status = "login_unavailable"
		return
	}
	wait, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	ticker := time.NewTicker(3 * time.Second)
	defer ticker.Stop()
	defer func() { window.close(wait.Err() != nil && r.Status != "ready") }()
	waitWikiLogin(wait, window.exited, ticker.C, r, func(ctx context.Context) { wikiAuth(ctx, path, r) })
	*r.LoginPerformed = r.Status == "ready"
}

// Never inspect the interactive console or infer authentication from its exit code.
func waitWikiLogin(ctx context.Context, exited <-chan struct{}, ticks <-chan time.Time, r *wikiResult, probe func(context.Context)) {
	for {
		final := false
		select {
		case <-ctx.Done():
		case <-exited:
			final = true
		case <-ticks:
		}
		if ctx.Err() == nil {
			probe(ctx)
		}
		if ctx.Err() != nil {
			r.Status = "login_timeout"
			r.Authenticated = nil
			return
		}
		if r.Status == "ready" {
			return
		}
		if final {
			if r.Status == "not_authenticated" {
				r.Status = "login_incomplete"
			}
			return
		}
	}
}
