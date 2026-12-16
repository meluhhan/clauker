// Package workpush sends a person's own git activity from their laptop to
// the shared tracker, so Wohlig One can show their commits and pull
// requests. Run hourly by the laptop's LaunchAgent (claudetrack -push-work).
//
// Only dates and counts leave the laptop: commits, lines, pull requests,
// how many repos were scanned, and fixed notes. Never commit messages,
// code, repo names or paths.
package workpush

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/meluhhan/clauker/tracker/internal/dashboard"
	"github.com/meluhhan/clauker/tracker/internal/receiver"
)

// sendTimeout bounds the upload; the scan has its own limits.
const sendTimeout = 30 * time.Second

// Report is what one push sends.
type Report struct {
	Person string         `json:"person"`
	Work   dashboard.Work `json:"work"`
}

// AccountEmail is the email of the Claude account signed in on this Mac
// (~/.claude.json), the same one Claude Code's telemetry carries, so the
// commits land on the right person.
func AccountEmail(home string) (string, error) {
	f, err := os.Open(filepath.Join(home, ".claude.json"))
	if err != nil {
		return "", fmt.Errorf("claude account: %w", err)
	}
	defer f.Close()
	var cfg struct {
		OAuthAccount struct {
			EmailAddress string `json:"emailAddress"`
		} `json:"oauthAccount"`
	}
	if err := json.NewDecoder(f).Decode(&cfg); err != nil {
		return "", fmt.Errorf("claude account: %w", err)
	}
	email := strings.ToLower(strings.TrimSpace(cfg.OAuthAccount.EmailAddress))
	if !strings.Contains(email, "@") {
		return "", errors.New("claude account: no one is signed in to Claude Code on this Mac")
	}
	return email, nil
}

// Clean keeps only fixed wording in the notes: an error from gh could name
// an account or a host.
func Clean(w dashboard.Work) dashboard.Work {
	if strings.HasPrefix(w.PRNote, "could not read PRs") {
		w.PRNote = "could not read PRs from GitHub; run `gh auth status`"
	}
	return w
}

// CheckURL accepts the shared tracker's address: https, or http on this
// machine for testing. The token must never travel in clear text.
func CheckURL(raw string) (*url.URL, error) {
	u, err := url.Parse(strings.TrimRight(raw, "/"))
	if err != nil || u.Host == "" {
		return nil, fmt.Errorf("push-work: not an address: %q", raw)
	}
	if u.Scheme != "https" {
		ip := net.ParseIP(u.Hostname())
		if u.Scheme != "http" || (u.Hostname() != "localhost" && (ip == nil || !ip.IsLoopback())) {
			return nil, fmt.Errorf("push-work: %s must use https", u.Host)
		}
	}
	return u, nil
}

// Push sends r to the tracker at base with the ingest token.
func Push(ctx context.Context, base *url.URL, token string, r Report) error {
	body, err := json.Marshal(r)
	if err != nil {
		return err
	}
	if len(body) > receiver.MaxWorkBytes {
		return fmt.Errorf("push-work: report too large (%d bytes)", len(body))
	}
	ctx, cancel := context.WithTimeout(ctx, sendTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base.String()+receiver.WorkPath, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return fmt.Errorf("push-work: %w", err)
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4<<10))
	if resp.StatusCode/100 != 2 {
		return fmt.Errorf("push-work: tracker answered %d", resp.StatusCode)
	}
	return nil
}
