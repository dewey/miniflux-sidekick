package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"html/template"
	"io"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"sync/atomic"
	"time"

	"github.com/dewey/miniflux-sidekick/internal/digest"
	"github.com/dewey/miniflux-sidekick/internal/killfile"
	"github.com/dewey/miniflux-sidekick/internal/sweep"
	"github.com/dewey/miniflux-sidekick/internal/webhook"
	miniflux "miniflux.app/v2/client"
)

var page = template.Must(template.New("rules").Parse(`<!doctype html>
<title>miniflux-sidekick</title>
<body style="font-family: monospace">
<h1>Active rules</h1>
<ul>{{range .}}<li>{{.}}</li>{{end}}</ul>
`))

func main() {
	if err := run(); err != nil {
		slog.Error("exit", "err", err)
		os.Exit(1)
	}
}

func env(key, def string) string {
	if v, ok := os.LookupEnv("MF_" + key); ok {
		return v
	}
	return def
}

func envDuration(key string, def time.Duration) time.Duration {
	v, ok := os.LookupEnv("MF_" + key)
	if !ok {
		return def
	}
	d, err := time.ParseDuration(v)
	if err != nil {
		slog.Error("invalid duration", "key", "MF_"+key, "err", err)
		os.Exit(1)
	}
	return d
}

func run() error {
	var (
		endpoint = flag.String("api-endpoint", env("API_ENDPOINT", ""), "miniflux base url (MF_API_ENDPOINT)")
		apiKey   = flag.String("api-key", env("API_KEY", ""), "miniflux api key (MF_API_KEY)")
		source   = flag.String("killfile", env("KILLFILE", ""), "killfile path or http(s) url (MF_KILLFILE)")
		interval = flag.Duration("interval", envDuration("INTERVAL", 5*time.Minute), "time between sweeps (MF_INTERVAL)")
		addr     = flag.String("addr", env("ADDR", ":8080"), "listen address for the rules page (MF_ADDR)")
		state    = flag.String("state", env("STATE", ""), "file that records filtered entries (MF_STATE)")
		pubURL   = flag.String("public-url", env("PUBLIC_URL", ""), "url miniflux uses to reach this service, no trailing slash (MF_PUBLIC_URL)")
		secret   = flag.String("webhook-secret", env("WEBHOOK_SECRET", ""), "enables POST /webhook, set to the secret shown in miniflux (MF_WEBHOOK_SECRET)")
		dryRun   = flag.Bool("dry-run", env("DRY_RUN", "") != "", "only log matches (MF_DRY_RUN)")
	)
	flag.Parse()
	if *endpoint == "" || *apiKey == "" || *source == "" || *state == "" || *pubURL == "" {
		return errors.New("api-endpoint, api-key, killfile, state and public-url are required")
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	client := miniflux.NewClient(*endpoint, *apiKey)
	me, err := client.MeContext(ctx)
	if err != nil {
		return err
	}
	slog.Info("logged in", "username", me.Username, "dry_run", *dryRun)

	log := digest.NewLog(*state)
	opts := sweep.Options{DryRun: *dryRun, SkipFeed: *pubURL + "/feed.json", Log: log}

	var rules atomic.Pointer[[]killfile.Rule]
	load := func() error {
		r, err := fetch(ctx, *source)
		if err != nil {
			return err
		}
		rules.Store(&r)
		slog.Info("rules loaded", "count", len(r))
		return nil
	}
	if err = load(); err != nil {
		return err
	}

	trigger := make(chan struct{}, 1)
	go func() {
		t := time.NewTicker(*interval)
		defer t.Stop()
		for {
			if err := load(); err != nil {
				slog.Error("reload rules, keeping old rules", "err", err)
			}
			if err := sweep.Run(ctx, client, *rules.Load(), opts); err != nil {
				slog.Error("sweep", "err", err)
			}
			select {
			case <-ctx.Done():
				return
			case <-t.C:
			case <-trigger:
			}
		}
	}()

	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, _ *http.Request) {
		if err := page.Execute(w, *rules.Load()); err != nil {
			slog.Error("render", "err", err)
		}
	})
	if *secret != "" {
		mux.Handle("POST /webhook", webhook.Handler(*secret, func() {
			select {
			case trigger <- struct{}{}:
			default:
			}
		}))
	}
	mux.HandleFunc("GET /feed.json", func(w http.ResponseWriter, _ *http.Request) {
		hits, err := log.Load()
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/feed+json")
		if err = digest.WriteFeed(w, hits, *pubURL, time.Now()); err != nil {
			slog.Error("render feed", "err", err)
		}
	})
	srv := &http.Server{Addr: *addr, Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	go func() {
		<-ctx.Done()
		srv.Shutdown(context.Background())
	}()
	if err = srv.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

func fetch(ctx context.Context, source string) ([]killfile.Rule, error) {
	var r io.ReadCloser
	if strings.HasPrefix(source, "http://") || strings.HasPrefix(source, "https://") {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, source, nil)
		if err != nil {
			return nil, err
		}
		resp, err := (&http.Client{Timeout: 10 * time.Second}).Do(req)
		if err != nil {
			return nil, err
		}
		if resp.StatusCode != http.StatusOK {
			resp.Body.Close()
			return nil, fmt.Errorf("fetch killfile: %s", resp.Status)
		}
		r = resp.Body
	} else {
		f, err := os.Open(source)
		if err != nil {
			return nil, err
		}
		r = f
	}
	defer r.Close()
	return killfile.Parse(r)
}
