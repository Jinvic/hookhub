package ntfy

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/Jinvic/hookhub/internal/model"
	"github.com/Jinvic/hookhub/internal/target/httpx"
)

// DriverNtfy is the plugin id used in config `driver:` and Driver().
const DriverNtfy = "ntfy"

type Ntfy struct {
	Config *Config
	Client *http.Client // optional; nil uses http.DefaultClient
}

func New(config *Config) *Ntfy {
	return &Ntfy{Config: config}
}

func (n *Ntfy) Driver() string {
	return DriverNtfy
}

func (n *Ntfy) Send(ctx context.Context, msg *model.Message) error {
	if msg == nil {
		return fmt.Errorf("message is required")
	}

	publishURL, err := n.publishURL()
	if err != nil {
		return err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, publishURL, strings.NewReader(msg.Body))
	if err != nil {
		return fmt.Errorf("new request: %w", err)
	}

	req.Header.Set("Content-Type", "text/plain; charset=utf-8")
	if msg.Title != "" {
		req.Header.Set("Title", msg.Title)
	}
	req.Header.Set("Priority", ParsePriority(msg.Priority).String())
	if msg.Format == "markdown" {
		req.Header.Set("Markdown", "yes")
	}
	setExtraHeaders(req, msg.Extra)

	switch n.Config.AuthType {
	case AuthBasic:
		req.SetBasicAuth(n.Config.Username, n.Config.Password)
	case AuthToken:
		req.Header.Set("Authorization", "Bearer "+n.Config.Token)
	}

	return httpx.Do(n.Client, req, DriverNtfy)
}

func (n *Ntfy) publishURL() (string, error) {
	base := strings.TrimRight(n.Config.URL, "/")
	u, err := url.Parse(base)
	if err != nil {
		return "", fmt.Errorf("parse url: %w", err)
	}
	u = u.JoinPath(n.Config.Topic)
	return u.String(), nil
}
