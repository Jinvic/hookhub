package app

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Jinvic/hookhub/internal/model"
	"go.yaml.in/yaml/v3"
)

func pluginConfig(t *testing.T, kv map[string]any) yaml.Node {
	t.Helper()
	b, err := yaml.Marshal(kv)
	if err != nil {
		t.Fatal(err)
	}
	var n yaml.Node
	if err := yaml.Unmarshal(b, &n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestLoadConfigExample(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	content := `
server:
  addr: ":0"
sources:
  - name: vikunja
    driver: vikunja
    config:
      auth_type: none
targets:
  - name: ntfy
    driver: ntfy
    config:
      url: https://ntfy.sh
      topic: test
      auth_type: none
routes:
  - name: r1
    match:
      source: vikunja
      type: "task.reminder.*"
    actions:
      - target: ntfy
        template:
          title: "{{ .Event.Subject }}"
          body: "x"
`
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg, err := LoadConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Sources) != 1 || cfg.Sources[0].Driver != "vikunja" {
		t.Fatalf("sources = %+v", cfg.Sources)
	}

	a, err := New(cfg, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := a.sources["vikunja"]; !ok {
		t.Fatal("missing source instance")
	}
	if _, ok := a.targets["ntfy"]; !ok {
		t.Fatal("missing target instance")
	}

	routes := a.httpRoutes()
	want := []string{"GET /healthz", "GET /readyz", "POST /hook/vikunja", "POST /test/target/ntfy"}
	if len(routes) != len(want) {
		t.Fatalf("routes = %v", routes)
	}
	for i := range want {
		if routes[i] != want[i] {
			t.Fatalf("routes[%d] = %q want %q", i, routes[i], want[i])
		}
	}
}

func TestLoadConfigMaxBody(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	content := `
server:
  addr: ":0"
  max_body: 2m
sources:
  - name: vikunja
    driver: vikunja
    config:
      auth_type: none
targets:
  - name: ntfy
    driver: ntfy
    config:
      url: https://ntfy.sh
      topic: test
      auth_type: none
routes:
  - name: r1
    actions:
      - target: ntfy
`
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err := LoadConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Server.maxBodyBytes != 2<<20 {
		t.Fatalf("maxBodyBytes = %d", cfg.Server.maxBodyBytes)
	}
}

func TestLoadConfigMaxBodyInvalid(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	content := `
server:
  max_body: 1x
sources:
  - name: vikunja
    driver: vikunja
    config:
      auth_type: none
targets:
  - name: ntfy
    driver: ntfy
    config:
      url: https://ntfy.sh
      topic: test
      auth_type: none
`
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadConfig(path); err == nil {
		t.Fatal("expected error")
	}
}

func TestConfigUnknownTarget(t *testing.T) {
	cfg := &Config{
		Sources: []SourceConfig{{Name: "s", Driver: "vikunja"}},
		Targets: []TargetConfig{{Name: "t", Driver: "ntfy"}},
		Routes: []model.Route{{
			Name: "r1",
			Actions: []model.Action{{
				Target: "missing",
			}},
		}},
	}
	if err := cfg.Validate(); err == nil {
		t.Fatal("expected error")
	}
}

func TestConfigUnknownSource(t *testing.T) {
	cfg := &Config{
		Sources: []SourceConfig{{Name: "s", Driver: "vikunja"}},
		Targets: []TargetConfig{{Name: "t", Driver: "ntfy"}},
		Routes: []model.Route{{
			Name:  "r1",
			Match: model.Match{Source: "missing"},
			Actions: []model.Action{{
				Target: "t",
			}},
		}},
	}
	if err := cfg.Validate(); err == nil {
		t.Fatal("expected error")
	}
}

func TestConfigEmptyActions(t *testing.T) {
	cfg := &Config{
		Sources: []SourceConfig{{Name: "s", Driver: "vikunja"}},
		Targets: []TargetConfig{{Name: "t", Driver: "ntfy"}},
		Routes:  []model.Route{{Name: "r1"}},
	}
	if err := cfg.Validate(); err == nil {
		t.Fatal("expected error")
	}
}

func TestLoadConfigPreservesExtraKeyCase(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	content := `
sources:
  - name: vikunja
    driver: vikunja
    config:
      auth_type: none
targets:
  - name: gotify
    driver: gotify
    config:
      url: https://gotify.example
      token: t
routes:
  - name: r1
    match:
      source: vikunja
    actions:
      - target: gotify
        template:
          body: x
          extra:
            bigImageUrl: https://example.com/img.png
            click: https://example.com
`
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err := LoadConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	extra := cfg.Routes[0].Actions[0].Template.Extra
	if extra["bigImageUrl"] != "https://example.com/img.png" {
		t.Fatalf("extra = %#v", extra)
	}
	if extra["click"] != "https://example.com" {
		t.Fatalf("extra = %#v", extra)
	}
}

func TestLoadConfigRejectsUnknownPluginField(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	content := `
sources:
  - name: vikunja
    driver: vikunja
    config:
      auth_type: none
targets:
  - name: ntfy
    driver: ntfy
    config:
      url: https://ntfy.sh
      topic: test
      toppic: oops
      auth_type: none
routes:
  - name: r1
    actions:
      - target: ntfy
`
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err := LoadConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := New(cfg, nil); err == nil {
		t.Fatal("expected unused field error")
	}
}

func TestLoadConfigPluginInt(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	content := `
sources:
  - name: ech0
    driver: ech0
    config:
      auth_type: hmac
      secret_key: s
      max_skew: 60
targets:
  - name: ntfy
    driver: ntfy
    config:
      url: https://ntfy.sh
      topic: test
      auth_type: none
routes:
  - name: r1
    actions:
      - target: ntfy
`
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err := LoadConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := New(cfg, nil); err != nil {
		t.Fatal(err)
	}
}

func TestLoadConfigRejectsQuotedPluginInt(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	content := `
sources:
  - name: ech0
    driver: ech0
    config:
      auth_type: hmac
      secret_key: s
      max_skew: "60"
targets:
  - name: ntfy
    driver: ntfy
    config:
      url: https://ntfy.sh
      topic: test
      auth_type: none
routes:
  - name: r1
    actions:
      - target: ntfy
`
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err := LoadConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := New(cfg, nil); err == nil {
		t.Fatal("expected quoted int error")
	}
}

func TestConfigEmptyRoutes(t *testing.T) {
	cfg := &Config{
		Sources: []SourceConfig{{Name: "s", Driver: "vikunja"}},
		Targets: []TargetConfig{{Name: "t", Driver: "ntfy"}},
	}
	if err := cfg.Validate(); err == nil {
		t.Fatal("expected error")
	}
}

func TestLoadConfigRejectsUnknownTopLevelField(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	content := `
soruces:
  - name: vikunja
    driver: vikunja
sources:
  - name: vikunja
    driver: vikunja
    config:
      auth_type: none
targets:
  - name: ntfy
    driver: ntfy
    config:
      url: https://ntfy.sh
      topic: test
      auth_type: none
routes:
  - name: r1
    actions:
      - target: ntfy
`
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadConfig(path); err == nil {
		t.Fatal("expected unknown field error")
	}
}
