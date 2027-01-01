// Command goaltracker serves the Goaltracker web app and its encrypted storage.
//
//	goaltracker                    start the server (same as "serve")
//	goaltracker health             check /api/health on the local port, for the Docker healthcheck
//	goaltracker token new [name] [note]
//	                               create a token, print it with its link and the line for tokens.txt
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"regexp"
	"syscall"
	"time"

	"github.com/timjen/goaltracker/internal/api"
	"github.com/timjen/goaltracker/internal/config"
	"github.com/timjen/goaltracker/internal/server"
	"github.com/timjen/goaltracker/internal/store"
	"github.com/timjen/goaltracker/internal/tokens"
	"github.com/timjen/goaltracker/web"
)

func main() {
	log := slog.New(slog.NewTextHandler(os.Stdout, nil))
	cfg, err := config.Load(os.Getenv)
	if err != nil {
		log.Error("invalid configuration", "error", err)
		os.Exit(2)
	}
	args := os.Args[1:]
	if len(args) == 0 {
		args = []string{"serve"}
	}
	switch args[0] {
	case "serve":
		err = serve(cfg, log)
	case "health":
		err = health(cfg)
	case "token":
		err = tokenCmd(cfg, args[1:], os.Stdout)
	default:
		err = fmt.Errorf("unknown command %q, use serve, health or token new", args[0])
	}
	if err != nil {
		log.Error(args[0]+" failed", "error", err)
		os.Exit(1)
	}
}

var (
	nameRe = regexp.MustCompile(`^[^\x00-\x1f\x7f#]{0,60}$`)
	noteRe = regexp.MustCompile(`^[^\x00-\x1f\x7f]{0,200}$`)
)

func tokenCmd(cfg config.Config, args []string, out io.Writer) error {
	if len(args) == 0 || args[0] != "new" || len(args) > 3 {
		return errors.New(`usage: goaltracker token new ["Name"] ["Notiz"]`)
	}
	var name, note string
	if len(args) > 1 {
		name = args[1]
	}
	if len(args) > 2 {
		note = args[2]
	}
	if !nameRe.MatchString(name) {
		return errors.New("name: at most 60 characters, no line breaks, no #")
	}
	if !noteRe.MatchString(note) {
		return errors.New("note: at most 200 characters, no line breaks")
	}
	label := name
	if note != "" {
		label += "  # " + note
	}
	tok := tokens.New()
	hash, err := tokens.HashOfToken(tok)
	if err != nil {
		return err
	}
	base := "http://127.0.0.1:8080"
	if cfg.Host != "" {
		base = "https://" + cfg.Host
	}
	fmt.Fprintf(out, "Token (nur an die Person geben, nirgends speichern):\n  %s\n\n", tok)
	fmt.Fprintf(out, "Link zum Einrichten:\n  %s/#sync=%s\n\n", base, tok)
	fmt.Fprintf(out, "Zeile für tokens.txt:\n%s\n", tokens.Line(hash, label))
	return nil
}

func serve(cfg config.Config, log *slog.Logger) error {
	forbid := ""
	if cfg.Host != "" {
		testHash, _ := tokens.HashOfToken(tokens.TestToken)
		if found, _ := tokens.ContainsHash(cfg.TokensFile, testHash); found {
			return errors.New("the laptop test token is in the token file while GOALTRACKER_HOST is set; remove it")
		}
		forbid = testHash
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	st, err := store.Open(ctx, cfg.DBPath)
	if err != nil {
		return fmt.Errorf("database: %w", err)
	}
	defer st.Close()
	schema, _ := st.SchemaVersion(ctx)

	list := tokens.NewList(cfg.TokensFile, forbid, log)
	go list.Watch(10*time.Second, ctx.Done())

	a := api.New(st, list, cfg.Origin(), cfg.MaxBlob, log)
	go a.Sweep(ctx)
	go purgeLoop(ctx, st, list, time.Duration(cfg.PurgeDays)*24*time.Hour, log)

	s, err := server.New(cfg, web.Files, time.Now())
	if err != nil {
		return err
	}
	srv := &http.Server{
		Addr:              cfg.Addr(),
		Handler:           s.Handler(a.Register),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       120 * time.Second,
		MaxHeaderBytes:    16 << 10,
	}
	errc := make(chan error, 1)
	go func() { errc <- srv.ListenAndServe() }()
	mode := "local"
	if cfg.Host != "" {
		mode = "server"
	}
	log.Info("goaltracker started", "version", cfg.Version, "addr", cfg.Addr(), "mode", mode, "schema", schema)
	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
	}
	log.Info("shutting down")
	sctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(sctx); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

// purgeLoop runs the cleanup at start and then daily. It skips a run when the token
// file could not be read, so a missing mount never starts the countdown for everyone.
func purgeLoop(ctx context.Context, st *store.Store, list *tokens.List, grace time.Duration, log *slog.Logger) {
	run := func() {
		valid, ok := list.Snapshot()
		if !ok {
			log.Warn("cleanup skipped, token file not readable")
			return
		}
		r, err := st.Purge(ctx, valid, grace)
		if err != nil {
			log.Error("cleanup failed", "error", err.Error())
			return
		}
		if r.Marked+r.Restored+r.Deleted > 0 {
			log.Info("cleanup", "marked", r.Marked, "restored", r.Restored, "deleted", r.Deleted)
		}
	}
	run()
	t := time.NewTicker(24 * time.Hour)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			run()
		}
	}
}

func health(cfg config.Config) error {
	c := http.Client{Timeout: 3 * time.Second}
	res, err := c.Get(fmt.Sprintf("http://127.0.0.1:%d/api/health", cfg.Port))
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("status %d", res.StatusCode)
	}
	return nil
}
