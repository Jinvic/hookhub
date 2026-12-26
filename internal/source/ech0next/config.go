package ech0next

import (
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
)

const (
	AuthNone = "none"
	AuthHMAC = "hmac"

	// DefaultMaxSkew is the default replay window when auth_type is hmac (seconds).
	DefaultMaxSkew = 300

	secretPrefix = "whsec_"
)

type Config struct {
	AuthType  string `yaml:"auth_type"`
	SecretKey string `yaml:"secret_key"` // Ech0-Next signing secret: whsec_<base64>
	// MaxSkew is the allowed |now - webhook-timestamp| window in seconds.
	// When auth_type is hmac: 0 means DefaultMaxSkew; negative disables the check.
	// When auth_type is none: ignored.
	MaxSkew int `yaml:"max_skew"`
}

func (c *Config) Validate() error {
	switch c.AuthType {
	case AuthNone:
		return nil
	case AuthHMAC:
		if _, err := decodeSecret(c.SecretKey); err != nil {
			return err
		}
		return nil
	case "":
		return errors.New("auth_type is required")
	default:
		return fmt.Errorf("invalid auth_type: %q (want none or hmac)", c.AuthType)
	}
}

func (c *Config) skewSeconds() int {
	if c.MaxSkew < 0 {
		return -1 // disabled
	}
	if c.MaxSkew == 0 {
		return DefaultMaxSkew
	}
	return c.MaxSkew
}

func decodeSecret(secret string) ([]byte, error) {
	secret = strings.TrimSpace(secret)
	if secret == "" {
		return nil, errors.New("secret_key is required when auth_type is hmac")
	}
	if !strings.HasPrefix(secret, secretPrefix) {
		return nil, errors.New("secret_key must start with whsec_")
	}
	key, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(secret, secretPrefix))
	if err != nil {
		return nil, errors.New("secret_key is not valid base64")
	}
	if len(key) == 0 {
		return nil, errors.New("secret_key is empty")
	}
	return key, nil
}
