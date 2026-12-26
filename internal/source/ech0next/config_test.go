package ech0next

import (
	"encoding/base64"
	"testing"
)

func testSecret() string {
	return secretPrefix + base64.StdEncoding.EncodeToString([]byte("0123456789abcdef0123456789abcdef"))
}

func TestConfigValidate(t *testing.T) {
	secret := testSecret()
	tests := []struct {
		name    string
		cfg     Config
		wantErr bool
	}{
		{name: "none ok", cfg: Config{AuthType: AuthNone}, wantErr: false},
		{name: "none ignores secret", cfg: Config{AuthType: AuthNone, SecretKey: "x"}, wantErr: false},
		{name: "hmac ok", cfg: Config{AuthType: AuthHMAC, SecretKey: secret}, wantErr: false},
		{name: "hmac missing secret", cfg: Config{AuthType: AuthHMAC}, wantErr: true},
		{name: "hmac bad prefix", cfg: Config{AuthType: AuthHMAC, SecretKey: "plain"}, wantErr: true},
		{name: "empty auth", cfg: Config{}, wantErr: true},
		{name: "unknown auth", cfg: Config{AuthType: "basic"}, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.cfg.Validate()
			if tt.wantErr && err == nil {
				t.Fatal("expected error")
			}
			if !tt.wantErr && err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestSkewSeconds(t *testing.T) {
	if got := (&Config{}).skewSeconds(); got != DefaultMaxSkew {
		t.Fatalf("default = %d", got)
	}
	if got := (&Config{MaxSkew: 60}).skewSeconds(); got != 60 {
		t.Fatalf("custom = %d", got)
	}
	if got := (&Config{MaxSkew: -1}).skewSeconds(); got != -1 {
		t.Fatalf("disabled = %d", got)
	}
}
