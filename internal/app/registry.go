package app

import (
	"fmt"

	"github.com/Jinvic/hookhub/internal/source"
	"github.com/Jinvic/hookhub/internal/source/ech0"
	"github.com/Jinvic/hookhub/internal/source/ech0next"
	"github.com/Jinvic/hookhub/internal/source/mox"
	"github.com/Jinvic/hookhub/internal/source/vikunja"
	"github.com/Jinvic/hookhub/internal/target"
	"github.com/Jinvic/hookhub/internal/target/astrbot"
	"github.com/Jinvic/hookhub/internal/target/gotify"
	"github.com/Jinvic/hookhub/internal/target/httpout"
	"github.com/Jinvic/hookhub/internal/target/ntfy"
	"go.yaml.in/yaml/v3"
)

func buildSources(cfgs []SourceConfig) (map[string]runtimeSource, error) {
	out := make(map[string]runtimeSource, len(cfgs))
	for _, c := range cfgs {
		s, err := newSource(c)
		if err != nil {
			return nil, fmt.Errorf("source %q: %w", c.Name, err)
		}
		if s.Driver() != c.Driver {
			return nil, fmt.Errorf("source %q: driver mismatch: impl %q != config %q", c.Name, s.Driver(), c.Driver)
		}
		vars := c.Vars
		if vars == nil {
			vars = map[string]string{}
		}
		out[c.Name] = runtimeSource{src: s, vars: vars}
	}
	return out, nil
}

func buildTargets(cfgs []TargetConfig) (map[string]target.Target, error) {
	out := make(map[string]target.Target, len(cfgs))
	for _, c := range cfgs {
		t, err := newTarget(c)
		if err != nil {
			return nil, fmt.Errorf("target %q: %w", c.Name, err)
		}
		if t.Driver() != c.Driver {
			return nil, fmt.Errorf("target %q: driver mismatch: impl %q != config %q", c.Name, t.Driver(), c.Driver)
		}
		out[c.Name] = t
	}
	return out, nil
}

func newSource(c SourceConfig) (source.Source, error) {
	switch c.Driver {
	case vikunja.DriverVikunja:
		return assemble(c.Config, (*vikunja.Config).Validate, vikunja.New)
	case ech0.DriverEch0:
		return assemble(c.Config, (*ech0.Config).Validate, ech0.New)
	case ech0next.DriverEch0Next:
		return assemble(c.Config, (*ech0next.Config).Validate, ech0next.New)
	case mox.DriverMox:
		return assemble(c.Config, (*mox.Config).Validate, mox.New)
	default:
		return nil, fmt.Errorf("unknown driver %q", c.Driver)
	}
}

func newTarget(c TargetConfig) (target.Target, error) {
	switch c.Driver {
	case ntfy.DriverNtfy:
		return assemble(c.Config, (*ntfy.Config).Validate, ntfy.New)
	case gotify.DriverGotify:
		return assemble(c.Config, (*gotify.Config).Validate, gotify.New)
	case httpout.DriverHTTP:
		return assemble(c.Config, (*httpout.Config).Validate, httpout.New)
	case astrbot.DriverAstrBot:
		return assemble(c.Config, (*astrbot.Config).Validate, astrbot.New)
	default:
		return nil, fmt.Errorf("unknown driver %q", c.Driver)
	}
}

func assemble[C any, P any](raw yaml.Node, validate func(*C) error, newFn func(*C) P) (P, error) {
	var cfg C
	var zero P
	if err := decodePluginConfig(raw, &cfg); err != nil {
		return zero, err
	}
	if err := validate(&cfg); err != nil {
		return zero, err
	}
	return newFn(&cfg), nil
}
