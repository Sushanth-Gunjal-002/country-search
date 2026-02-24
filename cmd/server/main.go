package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"adsremedy-country-search/internal/api"
	"adsremedy-country-search/internal/cache"
	"adsremedy-country-search/internal/restcountries"
	"adsremedy-country-search/internal/service"
)

func main() {
	os.Exit(realMain())
}

func realMain() int {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	slog.SetDefault(logger)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	return execute(ctx, logger)
}

func execute(ctx context.Context, logger *slog.Logger) int {
	port := envInt("PORT", 8000)
	if err := run(ctx, port, logger); err != nil {
		logger.Error("server exited with error", "err", err)
		return 1
	}
	return 0
}

func run(ctx context.Context, port int, logger *slog.Logger) error {
	ln, err := net.Listen("tcp", fmt.Sprintf(":%d", port))
	if err != nil {
		return err
	}
	defer ln.Close()

	handler, err := buildHandler(logger)
	if err != nil {
		return err
	}

	return serve(ctx, ln, handler, logger)
}

func buildHandler(logger *slog.Logger) (http.Handler, error) {
	rc, err := restcountries.New(restcountries.WithLogger(logger))
	if err != nil {
		return nil, err
	}

	svc, err := service.New(cache.NewMemoryCache(), rc)
	if err != nil {
		return nil, err
	}

	apiHandler := api.NewHandler(svc, api.WithLogger(logger), api.WithTimeout(3*time.Second))

	mux := http.NewServeMux()
	mux.Handle("/", apiHandler.Routes())
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})

	return mux, nil
}

func serve(ctx context.Context, ln net.Listener, handler http.Handler, logger *slog.Logger) error {
	srv := &http.Server{
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		logger.Info("server started", "addr", ln.Addr().String())
		if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
			return
		}
		errCh <- nil
	}()

	select {
	case <-ctx.Done():
		logger.Info("shutdown started")
	case err := <-errCh:
		return err
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		return err
	}
	logger.Info("shutdown complete")
	return <-errCh
}

func envInt(key string, def int) int {
	v := os.Getenv(key)
	if v == "" {
		return def
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return def
	}
	return n
}

