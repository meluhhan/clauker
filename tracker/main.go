// Command claudetrack is the local Claude Code usage tracker. It receives
// OpenTelemetry data from Claude Code, turns it into privacy-safe rows and
// stores them durably as daily JSON-lines files.
//
// Usage:
//
//	claudetrack [-addr 127.0.0.1:4318] [-data-dir data] [-token-file path] [-capture-dir fixtures]
//
// The bearer token comes from $CLAUDETRACK_TOKEN or, if that is unset, from
// -token-file. It is never a flag value, so it does not show up in the
// process list. Likewise, $CLAUDETRACK_ALERT_WEBHOOK, if set, is a chat
// webhook URL that is told about every prompt the key guard blocks.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/meluhhan/clauker/tracker/internal/dashboard"
	"github.com/meluhhan/clauker/tracker/internal/fixture"
	"github.com/meluhhan/clauker/tracker/internal/logfile"
	"github.com/meluhhan/clauker/tracker/internal/notify"
	"github.com/meluhhan/clauker/tracker/internal/pipeline"
	"github.com/meluhhan/clauker/tracker/internal/receiver"
	"github.com/meluhhan/clauker/tracker/internal/store"
)

const (
	tokenEnv        = "CLAUDETRACK_TOKEN"
	webhookEnv      = "CLAUDETRACK_ALERT_WEBHOOK"
	shutdownTimeout = 10 * time.Second
	// dashboardEvery is how often the optional dashboard is rebuilt.
	dashboardEvery = 15 * time.Minute
	// pruneEvery is how often stored files past -keep-days are deleted.
	pruneEvery = 6 * time.Hour
)

func main() {
	if err := run(context.Background(), os.Args[1:], os.Getenv); err != nil {
		fmt.Fprintln(os.Stderr, "claudetrack:", err)
		os.Exit(1)
	}
}

type config struct {
	addr         string
	dataDir      string
	captureDir   string
	maxBodyBytes int64
	minFreeMB    uint64
	// dashboardDir, when set, gets a personal CSV and HTML dashboard.
	dashboardDir string
	// keepDays is how many UTC days of stored rows to keep; 0 keeps all.
	keepDays  int
	verbose   bool
	tokenFile string
	logFile   string
	logMaxMB  int64
	token     string
	webhook   string
}

func parseConfig(args []string, getenv func(string) string) (config, error) {
	var cfg config
	flags := flag.NewFlagSet("claudetrack", flag.ContinueOnError)
	flags.StringVar(&cfg.addr, "addr", "127.0.0.1:4318", "listen address")
	flags.StringVar(&cfg.dataDir, "data-dir", "data", "directory for stored rows")
	flags.StringVar(&cfg.captureDir, "capture-dir", "", "if set, also keep every raw request here as a fixture")
	flags.Int64Var(&cfg.maxBodyBytes, "max-body-bytes", receiver.DefaultMaxBodyBytes, "largest accepted request body, in bytes")
	flags.Uint64Var(&cfg.minFreeMB, "min-free-mb", 512, "refuse writes when free disk space drops below this many MiB")
	flags.BoolVar(&cfg.verbose, "v", false, "log every flattened batch")
	flags.StringVar(&cfg.logFile, "log-file", "", "write logs here instead of stderr, rotated by size")
	flags.Int64Var(&cfg.logMaxMB, "log-max-mb", 10, "rotate -log-file at this size in MiB (one old file is kept)")
	flags.StringVar(&cfg.dashboardDir, "dashboard-dir", "", "if set, write a personal usage CSV and index.html here every 15 minutes (pilot aid)")
	flags.IntVar(&cfg.keepDays, "keep-days", 92, "delete stored rows older than this many days (0 keeps everything); 92 covers the dashboard's 90 IST days")
	flags.StringVar(&cfg.tokenFile, "token-file", "", "file holding the bearer token (mode 0600); used when $"+tokenEnv+" is unset")
	if err := flags.Parse(args); err != nil {
		return config{}, err
	}
	if cfg.keepDays < 0 {
		return config{}, fmt.Errorf("-keep-days must be 0 or more, got %d", cfg.keepDays)
	}
	if cfg.logMaxMB <= 0 {
		return config{}, fmt.Errorf("-log-max-mb must be positive, got %d", cfg.logMaxMB)
	}
	cfg.token = getenv(tokenEnv)
	cfg.webhook = getenv(webhookEnv)
	if cfg.token == "" && cfg.tokenFile != "" {
		token, err := readTokenFile(cfg.tokenFile)
		if err != nil {
			return config{}, err
		}
		cfg.token = token
	}

	// Without a token, anyone who can reach the port could write data.
	// That is only acceptable when nothing but this machine can reach it.
	if cfg.token == "" && !isLoopback(cfg.addr) {
		return config{}, fmt.Errorf("a token ($%s or -token-file) is required when listening on %s (not loopback)", tokenEnv, cfg.addr)
	}
	return cfg, nil
}

// readTokenFile returns the token stored in path. It refuses a file that
// other users can read, since the token would then not be a secret.
func readTokenFile(path string) (string, error) {
	info, err := os.Stat(path)
	if err != nil {
		return "", fmt.Errorf("token file: %w", err)
	}
	if !info.Mode().IsRegular() {
		return "", fmt.Errorf("token file %s is not a regular file", path)
	}
	if perm := info.Mode().Perm(); perm&0o077 != 0 {
		return "", fmt.Errorf("token file %s has mode %04o; run: chmod 600 %q", path, perm, path)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("token file: %w", err)
	}
	token := strings.TrimSpace(string(raw))
	if token == "" {
		return "", fmt.Errorf("token file %s is empty", path)
	}
	return token, nil
}

// pruneLoop deletes stored files older than keepDays at start and then
// every pruneEvery, until ctx ends. A failure is logged and retried later.
func pruneLoop(ctx context.Context, logger *slog.Logger, s *store.Store, keepDays int) {
	if keepDays <= 0 {
		return
	}
	prune := func() {
		n, err := s.Prune(time.Now(), keepDays)
		if err != nil {
			logger.Warn("old rows not fully deleted", "err", err)
		}
		if n > 0 {
			logger.Info("deleted old row files", "files", n, "keep_days", keepDays)
		}
	}
	prune()
	t := time.NewTicker(pruneEvery)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			prune()
		}
	}
}

// isLoopback reports whether addr only accepts connections from this machine.
func isLoopback(addr string) bool {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return false
	}
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func run(ctx context.Context, args []string, getenv func(string) string) error {
	cfg, err := parseConfig(args, getenv)
	if err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}

	level := slog.LevelInfo
	if cfg.verbose {
		level = slog.LevelDebug
	}
	var logOut io.Writer = os.Stderr
	if cfg.logFile != "" {
		lf, err := logfile.Open(cfg.logFile, cfg.logMaxMB<<20)
		if err != nil {
			return err
		}
		defer lf.Close()
		logOut = lf
	}
	logger := slog.New(slog.NewTextHandler(logOut, &slog.HandlerOptions{Level: level}))
	if cfg.token == "" {
		logger.Warn("authentication disabled; acceptable only on loopback", "env", tokenEnv)
	}

	rowStore, err := store.Open(cfg.dataDir, cfg.minFreeMB<<20)
	if err != nil {
		return err
	}
	var capture *fixture.Store
	if cfg.captureDir != "" {
		if capture, err = fixture.NewStore(cfg.captureDir); err != nil {
			return err
		}
	}

	tracker := pipeline.NewTracker(rowStore, capture, logger)
	defer tracker.Wait() // let pending alert notifications finish
	if cfg.webhook != "" {
		webhook, err := notify.NewWebhook(cfg.webhook)
		if err != nil {
			return err
		}
		tracker.Notifier = webhook
	}

	srv := &http.Server{
		Addr: cfg.addr,
		Handler: receiver.NewHandler(tracker, receiver.Config{
			Token:        cfg.token,
			MaxBodyBytes: cfg.maxBodyBytes,
			Logger:       logger,
		}),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       2 * time.Minute,
		MaxHeaderBytes:    16 << 10,
	}

	ctx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer stop()

	serveErr := make(chan error, 1)
	go func() { serveErr <- srv.ListenAndServe() }()
	logger.Info("listening", "addr", cfg.addr, "data_dir", cfg.dataDir, "capture_dir", cfg.captureDir,
		"alert_webhook", cfg.webhook != "", "dashboard_dir", cfg.dashboardDir)
	go pruneLoop(ctx, logger, rowStore, cfg.keepDays)
	if cfg.dashboardDir != "" {
		go dashboard.Run(ctx, logger, cfg.dataDir, cfg.dashboardDir, dashboardEvery)
	}

	select {
	case err := <-serveErr:
		return fmt.Errorf("serve: %w", err)
	case <-ctx.Done():
	}

	// Let in-flight requests finish storing before exiting, so nothing the
	// exporter was told is stored gets lost.
	shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("shutdown: %w", err)
	}
	logger.Info("stopped")
	return nil
}
