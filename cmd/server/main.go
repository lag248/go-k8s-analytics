package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/redis/go-redis/v9"

	"go-stream-analytics/internal/httpapi"
	"go-stream-analytics/internal/observability"
	"go-stream-analytics/internal/service"
)

func main() {
	address := env("HTTP_ADDR", ":8080")
	redisAddress := env("REDIS_ADDR", "127.0.0.1:6379")
	cacheTTL, err := time.ParseDuration(env("CACHE_TTL", "5s"))
	if err != nil {
		log.Fatalf("invalid CACHE_TTL: %v", err)
	}

	redisClient := redis.NewClient(&redis.Options{
		Addr:         redisAddress,
		Password:     os.Getenv("REDIS_PASSWORD"),
		DB:           0,
		PoolSize:     20,
		MinIdleConns: 2,
		DialTimeout:  500 * time.Millisecond,
		ReadTimeout:  500 * time.Millisecond,
		WriteTimeout: 500 * time.Millisecond,
	})
	defer redisClient.Close()

	pingCtx, pingCancel := context.WithTimeout(context.Background(), time.Second)
	if err := redisClient.Ping(pingCtx).Err(); err != nil {
		log.Printf("WARNING: Redis is unavailable at startup; analysis will continue without cache: %v", err)
	} else {
		log.Printf("Redis connected: %s", redisAddress)
	}
	pingCancel()

	metrics := observability.New()
	processor := service.NewProcessor(4096, metrics)
	api := httpapi.New(processor, redisClient, metrics, cacheTTL)

	server := &http.Server{
		Addr:              address,
		Handler:           api.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      10 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	shutdown := make(chan os.Signal, 1)
	signal.Notify(shutdown, syscall.SIGINT, syscall.SIGTERM)
	go func() {
		<-shutdown
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := server.Shutdown(ctx); err != nil {
			log.Printf("HTTP shutdown error: %v", err)
		}
		processor.Close()
	}()

	log.Printf("Go streaming analytics service listening on %s", address)
	if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatalf("HTTP server failed: %v", err)
	}
	processor.Close()
}

func env(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
