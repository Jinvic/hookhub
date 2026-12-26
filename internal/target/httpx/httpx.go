package httpx

import (
	"fmt"
	"io"
	"net/http"
	"strings"
)

const maxRespBody = 1 << 20

// Do sends req and treats non-2xx as error. driver prefixes the status error.
func Do(client *http.Client, req *http.Request, driver string) error {
	if client == nil {
		client = http.DefaultClient
	}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("send request: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxRespBody))
	if err != nil {
		return fmt.Errorf("read response: %w", err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("%s %s: %s", driver, resp.Status, strings.TrimSpace(string(body)))
	}
	return nil
}
