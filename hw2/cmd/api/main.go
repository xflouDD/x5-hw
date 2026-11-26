package main

import (
	"log/slog"
	"net/http"
	"os"

	_ "github.com/xflouDD/x5-hw/hw2/docs"
	"github.com/xflouDD/x5-hw/hw2/internal/handler"
	"github.com/xflouDD/x5-hw/hw2/internal/repository/memory"
	"github.com/xflouDD/x5-hw/hw2/internal/service"
)

// @title Order Service API
// @version 1.0
// @description Backend-сервис для создания заказов и управления их статусами.
// @BasePath /

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	repository := memory.NewOrderRepository()
	orderService := service.NewOrderService(repository)
	router := handler.NewRouter(orderService, logger)
	address := envOrDefault("HTTP_ADDR", ":8080")
	logger.Info("starting HTTP server", slog.String("address", address))
	server := &http.Server{
		Addr:    address,
		Handler: router,
	}

	if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		logger.Error("HTTP server stopped", slog.String("error", err.Error()))
		os.Exit(1)
	}
}

func envOrDefault(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
