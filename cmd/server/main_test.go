package main

import (
	"context"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestEnvInt(t *testing.T) {
	t.Setenv("X_PORT", "")
	require.Equal(t, 123, envInt("X_PORT", 123))

	t.Setenv("X_PORT", "456")
	require.Equal(t, 456, envInt("X_PORT", 123))

	t.Setenv("X_PORT", "nope")
	require.Equal(t, 123, envInt("X_PORT", 123))
}

func TestServe_ShutdownOnContextCancel(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	defer ln.Close()

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})

	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelError}))

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	done := make(chan error, 1)
	go func() { done <- serve(ctx, ln, mux, logger) }()

	select {
	case err := <-done:
		require.NoError(t, err)
	case <-time.After(2 * time.Second):
		t.Fatal("serve did not return")
	}
}

func TestRun_ShutdownOnContextCancel(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelError}))
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	err := run(ctx, 0, logger)
	require.NoError(t, err)
}

func TestExecute_Success(t *testing.T) {
	t.Setenv("PORT", "0")
	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelError}))
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	code := execute(ctx, logger)
	require.Equal(t, 0, code)
}

func TestExecute_Failure(t *testing.T) {
	t.Setenv("PORT", "-1")
	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelError}))
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	code := execute(ctx, logger)
	require.Equal(t, 1, code)
}

func TestBuildHandler_WiresRoutes(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelError}))
	h, err := buildHandler(logger)
	require.NoError(t, err)

	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	h.ServeHTTP(rr, req)
	require.Equal(t, http.StatusOK, rr.Code)
	require.Equal(t, "ok", rr.Body.String())

	rr2 := httptest.NewRecorder()
	req2 := httptest.NewRequest(http.MethodGet, "/api/countries/search", nil)
	h.ServeHTTP(rr2, req2)
	require.Equal(t, http.StatusBadRequest, rr2.Code)
}

func TestServe_ReturnsWhenServerErrors(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	require.NoError(t, ln.Close())

	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelError}))
	mux := http.NewServeMux()

	err = serve(context.Background(), ln, mux, logger)
	require.Error(t, err)
}

func TestRealMain_ShutsDownOnSignal(t *testing.T) {
	t.Setenv("PORT", "0")

	done := make(chan int, 1)
	go func() { done <- realMain() }()

	time.Sleep(50 * time.Millisecond)
	p, err := os.FindProcess(os.Getpid())
	require.NoError(t, err)
	require.NoError(t, p.Signal(syscall.SIGTERM))

	select {
	case code := <-done:
		require.Equal(t, 0, code)
	case <-time.After(3 * time.Second):
		t.Fatal("realMain did not return after signal")
	}
}

