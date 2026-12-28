package app

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"cel.dev/cel-go/cel"

	"github.com/Jinvic/hookhub/internal/model"
	"github.com/Jinvic/hookhub/internal/source"
	"github.com/Jinvic/hookhub/internal/target"
)

type compiledAction struct {
	action   model.Action
	when     cel.Program // nil if action.when empty
	template *model.CompiledTemplate
}

type compiledRoute struct {
	model.Route
	when    cel.Program // nil if match.when empty
	actions []compiledAction
}

type runtimeSource struct {
	src  source.Source
	vars map[string]string
}

type App struct {
	cfg      *Config
	sources  map[string]runtimeSource
	targets  map[string]target.Target
	routes   []compiledRoute
	log      *slog.Logger
	server   *http.Server
	inflight sync.WaitGroup
}

func New(cfg *Config, log *slog.Logger) (*App, error) {
	if log == nil {
		log = slog.Default()
	}
	if cfg.Server.maxBodyBytes == 0 {
		n, err := parseMaxBody(cfg.Server.MaxBody)
		if err != nil {
			return nil, fmt.Errorf("server.max_body: %w", err)
		}
		cfg.Server.maxBodyBytes = n
	}
	sources, err := buildSources(cfg.Sources)
	if err != nil {
		return nil, err
	}
	targets, err := buildTargets(cfg.Targets)
	if err != nil {
		return nil, err
	}
	routes, err := compileRoutes(cfg.Routes)
	if err != nil {
		return nil, err
	}
	return &App{
		cfg:     cfg,
		sources: sources,
		targets: targets,
		routes:  routes,
		log:     log,
	}, nil
}

func compileRoutes(routes []model.Route) ([]compiledRoute, error) {
	out := make([]compiledRoute, 0, len(routes))
	for _, r := range routes {
		matchPrg, err := model.CompileWhen(r.Match.When)
		if err != nil {
			return nil, fmt.Errorf("route %q match.when: %w", r.Name, err)
		}
		actions := make([]compiledAction, len(r.Actions))
		for i, a := range r.Actions {
			prg, err := model.CompileWhen(a.When)
			if err != nil {
				return nil, fmt.Errorf("route %q action[%d] target %q when: %w", r.Name, i, a.Target, err)
			}
			tmpl, err := a.Template.Compile()
			if err != nil {
				return nil, fmt.Errorf("route %q action[%d] target %q template: %w", r.Name, i, a.Target, err)
			}
			actions[i] = compiledAction{action: a, when: prg, template: tmpl}
		}
		out = append(out, compiledRoute{Route: r, when: matchPrg, actions: actions})
	}
	return out, nil
}

func (a *App) Run(ctx context.Context) error {
	a.server = &http.Server{
		Addr:              a.cfg.Server.Addr,
		Handler:           a.handler(),
		ReadHeaderTimeout: 10 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		a.log.Info("listening", "addr", a.cfg.Server.Addr, "routes", a.httpRoutes())
		err := a.server.ListenAndServe()
		if err != nil && err != http.ErrServerClosed {
			errCh <- err
			return
		}
		errCh <- nil
	}()

	select {
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		err := a.server.Shutdown(shutdownCtx)
		a.inflight.Wait()
		if err != nil {
			return fmt.Errorf("shutdown: %w", err)
		}
		return <-errCh
	case err := <-errCh:
		a.inflight.Wait()
		return err
	}
}
