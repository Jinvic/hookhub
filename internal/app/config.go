package app

import (
	"fmt"
	"os"

	"github.com/Jinvic/hookhub/internal/model"
	"github.com/go-viper/mapstructure/v2"
	"go.yaml.in/yaml/v3"
)

type Config struct {
	Server  ServerConfig   `yaml:"server"`
	Sources []SourceConfig `yaml:"sources"`
	Targets []TargetConfig `yaml:"targets"`
	Routes  []model.Route  `yaml:"routes"`
}

type ServerConfig struct {
	Addr     string `yaml:"addr"`
	LogLevel string `yaml:"log_level"` // debug | info | warn | error；默认 info
	MaxBody  string `yaml:"max_body"`  // e.g. 512k / 1m / 2g；空 = 1m（1024 进制）
	// maxBodyBytes is resolved from MaxBody at load time.
	maxBodyBytes int
}

type SourceConfig struct {
	Name   string            `yaml:"name"`
	Driver string            `yaml:"driver"`
	Vars   map[string]string `yaml:"vars"` // template Vars (e.g. base_url); not passed to the driver
	Config map[string]any    `yaml:"config"`
}

type TargetConfig struct {
	Name   string         `yaml:"name"`
	Driver string         `yaml:"driver"`
	Config map[string]any `yaml:"config"`
}

func LoadConfig(path string) (*Config, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read config: %w", err)
	}
	expanded := os.ExpandEnv(string(raw))

	var doc map[string]any
	if err := yaml.Unmarshal([]byte(expanded), &doc); err != nil {
		return nil, fmt.Errorf("parse config: %w", err)
	}
	if doc == nil {
		doc = map[string]any{}
	}

	var cfg Config
	dec, err := mapstructure.NewDecoder(&mapstructure.DecoderConfig{
		TagName:          "yaml",
		Result:           &cfg,
		WeaklyTypedInput: true,
	})
	if err != nil {
		return nil, fmt.Errorf("unmarshal config: %w", err)
	}
	if err := dec.Decode(doc); err != nil {
		return nil, fmt.Errorf("unmarshal config: %w", err)
	}
	if cfg.Server.Addr == "" {
		cfg.Server.Addr = ":8080"
	}
	n, err := parseMaxBody(cfg.Server.MaxBody)
	if err != nil {
		return nil, fmt.Errorf("server.max_body: %w", err)
	}
	cfg.Server.maxBodyBytes = n
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	return &cfg, nil
}

func (c *Config) Validate() error {
	if len(c.Sources) == 0 {
		return fmt.Errorf("sources: at least one is required")
	}
	if len(c.Targets) == 0 {
		return fmt.Errorf("targets: at least one is required")
	}

	sources := make(map[string]struct{}, len(c.Sources))
	for _, s := range c.Sources {
		if s.Name == "" {
			return fmt.Errorf("sources: name is required")
		}
		if s.Driver == "" {
			return fmt.Errorf("sources %q: driver is required", s.Name)
		}
		if _, ok := sources[s.Name]; ok {
			return fmt.Errorf("sources: duplicate name %q", s.Name)
		}
		sources[s.Name] = struct{}{}
	}

	targets := make(map[string]struct{}, len(c.Targets))
	for _, t := range c.Targets {
		if t.Name == "" {
			return fmt.Errorf("targets: name is required")
		}
		if t.Driver == "" {
			return fmt.Errorf("targets %q: driver is required", t.Name)
		}
		if _, ok := targets[t.Name]; ok {
			return fmt.Errorf("targets: duplicate name %q", t.Name)
		}
		targets[t.Name] = struct{}{}
	}

	routes := make(map[string]struct{}, len(c.Routes))
	for _, r := range c.Routes {
		if r.Name == "" {
			return fmt.Errorf("routes: name is required")
		}
		if _, ok := routes[r.Name]; ok {
			return fmt.Errorf("routes: duplicate name %q", r.Name)
		}
		routes[r.Name] = struct{}{}
		if r.Match.Source != "" {
			if _, ok := sources[r.Match.Source]; !ok {
				return fmt.Errorf("routes %q: unknown source %q", r.Name, r.Match.Source)
			}
		}
		if len(r.Actions) == 0 {
			return fmt.Errorf("routes %q: at least one action is required", r.Name)
		}
		seenTargets := make(map[string]struct{}, len(r.Actions))
		for _, a := range r.Actions {
			if a.Target == "" {
				return fmt.Errorf("routes %q: action target is required", r.Name)
			}
			if _, ok := targets[a.Target]; !ok {
				return fmt.Errorf("routes %q: unknown target %q", r.Name, a.Target)
			}
			if _, ok := seenTargets[a.Target]; ok {
				return fmt.Errorf("routes %q: duplicate action target %q", r.Name, a.Target)
			}
			seenTargets[a.Target] = struct{}{}
		}
	}
	return nil
}

// decodePluginConfig maps a loose config object onto a typed plugin config.
func decodePluginConfig[T any](raw map[string]any, dst *T) error {
	if raw == nil {
		raw = map[string]any{}
	}
	dec, err := mapstructure.NewDecoder(&mapstructure.DecoderConfig{
		TagName:          "yaml",
		Result:           dst,
		WeaklyTypedInput: true,
		ErrorUnused:      true,
	})
	if err != nil {
		return err
	}
	return dec.Decode(raw)
}
