package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/XHR-CONSULTING/galley/internal/activity"
	"github.com/XHR-CONSULTING/galley/internal/config"
	"github.com/XHR-CONSULTING/galley/internal/server"
	"github.com/XHR-CONSULTING/galley/internal/stats"
	"github.com/XHR-CONSULTING/galley/internal/ui"
)

var version = "dev"

func main() {
	configPath := flag.String("config", "", "path to a JSON configuration file (default: read the GALLEY_* environment variables)")
	listen := flag.String("listen", "", "override the listen address")
	showVersion := flag.Bool("version", false, "print the version")
	flag.Parse()

	if *showVersion {
		fmt.Println(version)
		return
	}

	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	if err := run(*configPath, *listen, logger); err != nil {
		logger.Error("fatal", "error", err)
		os.Exit(1)
	}
}

func run(configPath, listen string, logger *slog.Logger) error {
	var cfg *config.Config
	var err error
	if configPath != "" {
		cfg, err = config.Load(configPath)
	} else {
		cfg, err = config.FromEnv(os.LookupEnv)
	}
	if err != nil {
		return err
	}
	if listen != "" {
		cfg.Listen = listen
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	var collector *stats.Collector
	collected := make(chan struct{})
	if cfg.DataDir != "" {
		store, err := stats.NewStore(filepath.Join(cfg.DataDir, "stats"))
		if err != nil {
			return err
		}
		collector = stats.NewCollector(store, cfg.Clusters, cfg.StatsRetentionDays, logger)
		go func() {
			defer close(collected)
			collector.Run(ctx)
		}()
	} else {
		close(collected)
		logger.Info("statistics off: set GALLEY_DATA_DIR to collect them")
	}
	// On the way out, stop the collector and wait for it to write the minute in progress.
	defer func() {
		stop()
		<-collected
	}()

	var act *activity.Store
	if cfg.Enabled("activity") {
		act, err = activity.NewStore(filepath.Join(cfg.DataDir, "activity"), cfg.ActivityRetentionDays, logger)
		if err != nil {
			return err
		}
		go act.Run(ctx)
	}

	srv := &http.Server{
		Addr:              cfg.Listen,
		Handler:           server.New(cfg, ui.FS(), logger, version, collector, act),
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       2 * time.Minute,
	}

	// Shutdown lets requests in flight, such as an import, finish and write
	// their audit line, within Kubernetes' default 30 s grace period.
	drained := make(chan struct{})
	go func() {
		defer close(drained)
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 25*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutdown)
	}()

	logger.Info("listening", "addr", cfg.Listen, "clusters", len(cfg.Clusters), "version", version)
	if err := srv.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	<-drained
	return nil
}
