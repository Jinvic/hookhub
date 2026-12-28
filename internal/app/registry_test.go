package app

import (
	"encoding/base64"
	"testing"
)

func TestNewSourceDrivers(t *testing.T) {
	secret := "whsec_" + base64.StdEncoding.EncodeToString([]byte("0123456789abcdef0123456789abcdef"))
	cases := []SourceConfig{
		{Name: "vikunja", Driver: "vikunja", Config: pluginConfig(t, map[string]any{"auth_type": "none"})},
		{Name: "ech0", Driver: "ech0", Config: pluginConfig(t, map[string]any{"auth_type": "none"})},
		{Name: "ech0-next", Driver: "ech0-next", Config: pluginConfig(t, map[string]any{"auth_type": "hmac", "secret_key": secret})},
		{Name: "mox", Driver: "mox", Config: pluginConfig(t, map[string]any{"kind": "incoming", "auth_type": "none"})},
	}
	for _, c := range cases {
		t.Run(c.Driver, func(t *testing.T) {
			s, err := newSource(c)
			if err != nil {
				t.Fatal(err)
			}
			if s.Driver() != c.Driver {
				t.Fatalf("driver = %q", s.Driver())
			}
		})
	}
}

func TestNewSourceUnknownDriver(t *testing.T) {
	_, err := newSource(SourceConfig{Name: "x", Driver: "nope"})
	if err == nil {
		t.Fatal("expected error")
	}
}
