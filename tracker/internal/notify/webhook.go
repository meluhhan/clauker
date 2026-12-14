// Package notify sends short alert messages to a chat webhook, such as a
// Google Chat or Slack incoming webhook. Both accept {"text": "..."}.
package notify

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"
)

// Timeout bounds one delivery attempt.
const Timeout = 5 * time.Second

// Webhook posts messages to one URL. The URL usually embeds a secret key,
// so it is never logged or included in errors.
type Webhook struct {
	url    string
	client *http.Client
}

// NewWebhook returns a Webhook for rawURL, which must be https (plain http
// is allowed only for localhost, for tests).
func NewWebhook(rawURL string) (*Webhook, error) {
	u, err := url.Parse(rawURL)
	if err != nil || u.Host == "" {
		return nil, errors.New("alert webhook: not a valid URL")
	}
	if u.Scheme != "https" && !(u.Scheme == "http" && (u.Hostname() == "127.0.0.1" || u.Hostname() == "localhost")) {
		return nil, errors.New("alert webhook: must be an https URL")
	}
	return &Webhook{url: rawURL, client: &http.Client{Timeout: Timeout}}, nil
}

// Notify posts text as {"text": text}.
func (w *Webhook) Notify(ctx context.Context, text string) error {
	body, err := json.Marshal(map[string]string{"text": text})
	if err != nil {
		return fmt.Errorf("alert webhook: encode: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, w.url, bytes.NewReader(body))
	if err != nil {
		return errors.New("alert webhook: build request")
	}
	req.Header.Set("Content-Type", "application/json; charset=UTF-8")
	resp, err := w.client.Do(req)
	if err != nil {
		// The error text would contain the URL; report only the cause.
		if urlErr, ok := errors.AsType[*url.Error](err); ok {
			return fmt.Errorf("alert webhook: send: %w", urlErr.Err)
		}
		return errors.New("alert webhook: send failed")
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 64<<10))
	if resp.StatusCode/100 != 2 {
		return fmt.Errorf("alert webhook: status %d", resp.StatusCode)
	}
	return nil
}
