package main

import (
	"context"
	"io"
	"log/slog"
	"net"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestConfiguration(t *testing.T) {
	logger := slog.New(slog.NewJSONHandler(io.Discard, nil))
	t.Setenv("HTTP_ADDR", "")
	require.Equal(t, ":8080", envOrDefault("HTTP_ADDR", ":8080"))
	t.Setenv("HTTP_ADDR", ":9090")
	require.Equal(t, ":9090", envOrDefault("HTTP_ADDR", ":8080"))
	t.Setenv("DATABASE_URL", "")
	require.ErrorContains(t, run(logger), "DATABASE_URL is required")
	t.Setenv("DATABASE_URL", "%")
	require.Error(t, run(logger))
}

func TestShutdownWaitsForRequest(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{}, 1)
	defer close(release)
	server := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		close(started)
		<-release
		w.WriteHeader(http.StatusOK)
	})}
	defer server.Close()
	shutdown := make(chan struct{})
	server.RegisterOnShutdown(func() { close(shutdown) })
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	defer listener.Close()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	stopped := make(chan error, 1)
	logger := slog.New(slog.NewJSONHandler(io.Discard, nil))
	go func() { stopped <- serve(ctx, server, listener, logger) }()
	response := make(chan int, 1)
	client := &http.Client{Timeout: 5 * time.Second}
	go func() {
		res, err := client.Get("http://" + listener.Addr().String())
		if err != nil {
			response <- 0
			return
		}
		defer res.Body.Close()
		response <- res.StatusCode
	}()
	<-started
	cancel()
	<-shutdown
	select {
	case err := <-stopped:
		t.Fatalf("server stopped with active request: %v", err)
	default:
	}
	release <- struct{}{}
	require.Equal(t, http.StatusOK, <-response)
	require.NoError(t, <-stopped)
}

func TestServeError(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	require.NoError(t, listener.Close())
	logger := slog.New(slog.NewJSONHandler(io.Discard, nil))
	require.Error(t, serve(context.Background(), &http.Server{}, listener, logger))
}
