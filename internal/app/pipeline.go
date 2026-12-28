package app

import (
	"context"

	"github.com/Jinvic/hookhub/internal/model"
)

// Process matches routes for e, renders templates, and sends to targets.
// Failures on a single action are logged and do not stop other actions.
func (a *App) Process(ctx context.Context, e *model.Event) {
	vars := map[string]string{}
	if rs, ok := a.sources[e.Source]; ok && rs.vars != nil {
		vars = rs.vars
	}

	matched := 0
	for _, route := range a.routes {
		if !route.Match.Matches(e) {
			continue
		}

		ok, err := model.EvalWhen(route.when, e, vars)
		if err != nil {
			a.log.Warn("match.when eval failed",
				"event_id", e.ID,
				"route", route.Name,
				"err", err,
			)
			continue
		}
		if !ok {
			a.log.Info("match.when skipped",
				"event_id", e.ID,
				"route", route.Name,
			)
			continue
		}
		matched++

		for _, ca := range route.actions {
			ok, err := model.EvalWhen(ca.when, e, vars)
			if err != nil {
				a.log.Warn("action.when eval failed",
					"event_id", e.ID,
					"route", route.Name,
					"target", ca.action.Target,
					"err", err,
				)
				continue
			}
			if !ok {
				a.log.Info("action.when skipped",
					"event_id", e.ID,
					"route", route.Name,
					"target", ca.action.Target,
				)
				continue
			}
			a.dispatchAction(ctx, e, route.Name, ca, vars)
		}
	}

	if matched == 0 {
		a.log.Info("no matching routes",
			"event_id", e.ID,
			"source", e.Source,
			"type", e.Type,
		)
	}
}

func (a *App) dispatchAction(ctx context.Context, e *model.Event, routeName string, ca compiledAction, vars map[string]string) {
	msg, err := ca.template.Render(model.RenderContext{
		Event: e,
		Vars:  vars,
	})
	if err != nil {
		a.log.Error("render failed",
			"event_id", e.ID,
			"route", routeName,
			"target", ca.action.Target,
			"err", err,
		)
		return
	}

	t, ok := a.targets[ca.action.Target]
	if !ok {
		a.log.Error("target not found",
			"event_id", e.ID,
			"route", routeName,
			"target", ca.action.Target,
		)
		return
	}

	if err := t.Send(ctx, &msg); err != nil {
		a.log.Error("send failed",
			"event_id", e.ID,
			"route", routeName,
			"target", ca.action.Target,
			"err", err,
		)
		return
	}

	a.log.Info("sent",
		"event_id", e.ID,
		"route", routeName,
		"target", ca.action.Target,
		"source", e.Source,
		"type", e.Type,
	)
}
