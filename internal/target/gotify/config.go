package gotify

import (
	"errors"
	"fmt"
	"net/url"
	"strings"
)

type Config struct {
	URL   string `yaml:"url"`   // Gotify server base, e.g. https://push.example.de
	Token string `yaml:"token"` // application token (X-Gotify-Key)
}

func (c *Config) Validate() error {
	if c.URL == "" {
		return errors.New("url is required")
	}
	u, err := url.Parse(c.URL)
	if err != nil {
		return fmt.Errorf("parse url: %w", err)
	}
	switch strings.ToLower(u.Scheme) {
	case "http", "https":
	default:
		return fmt.Errorf("url scheme must be http or https, got %q", u.Scheme)
	}
	if u.Host == "" {
		return errors.New("url host is required")
	}
	if c.Token == "" {
		return errors.New("token is required")
	}
	return nil
}
