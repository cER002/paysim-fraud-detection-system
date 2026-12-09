package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"runtime"
	"sync"
	"syscall"

	"github.com/cER002/paysim-fraud-detection-system/backend/internal/database"
	"github.com/cER002/paysim-fraud-detection-system/backend/internal/onnx"
	reg "github.com/cER002/paysim-fraud-detection-system/backend/internal/registry"
)

func main() {
	// err logger and init message
	handler := slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelInfo})
	slog.SetDefault(slog.New(handler))

	if err := run(); err != nil {
		slog.Error("server stopped", "err", err)
		os.Exit(1)
	}
}

func run() (err error) {

	slog.Info(
		"starting PaySim backend",
		"goos", runtime.GOOS,
		"goarch", runtime.GOARCH,
		"go_version", runtime.Version(),
	)

	// Check environment variables
	runtimePath, ok := os.LookupEnv("ONNXRUNTIME_LIB")
	if !ok || runtimePath == "" {
		return fmt.Errorf("ONNXRUNTIME_LIB must be set to the ONNX Runtime shared-library path")
	}

	modelsRoot, ok := os.LookupEnv("MODELS_ROOT")
	if !ok || modelsRoot == "" {
		return fmt.Errorf("MODELS_ROOT must be set to the root folder containing the ONNX models")
	}

	postgresUser, ok := os.LookupEnv("POSTGRES_USER")
	if !ok || postgresUser == "" {
		return fmt.Errorf("POSTGRES_USER must be set to the database username")
	}

	postgresPassword, ok := os.LookupEnv("POSTGRES_PASSWORD")
	if !ok || postgresPassword == "" {
		return fmt.Errorf("POSTGRES_PASSWORD must be set to the database password")
	}

	postgresDB, ok := os.LookupEnv("POSTGRES_DB")
	if !ok || postgresDB == "" {
		return fmt.Errorf("POSTGRES_DB must be set to the database name")
	}

	ctx := context.Background()

	// open a connection pool to the PostgreSQL database
	pool, err := database.Open(ctx, database.Config{
		Host:     os.Getenv("DB_HOST"),
		Port:     os.Getenv("DB_PORT"),
		User:     postgresUser,
		Password: postgresPassword,
		Database: postgresDB,
	})
	if err != nil {
		return fmt.Errorf("open database: %w", err)
	}
	defer pool.Close()

	slog.Info("connected to PostgreSQL")

	// prepare global ONNX runtime environment
	if err = onnx.InitializeRuntime(runtimePath); err != nil {
		return err
	}
	defer func() {
		err = errors.Join(err, onnx.ShutdownRuntime())
	}()

	// discover and load the models
	registry, err := reg.InitializeRegistry(ctx, pool, modelsRoot)
	if err != nil {
		return fmt.Errorf("load model registry: %w", err)
	}
	defer func() {
		err = errors.Join(err, registry.Close())
	}()

	// check the designated port to listen within the container
	port, ok := os.LookupEnv("PORT")
	if !ok || port == "" {
		port = "8080"
	}

	// waiting groups is for the goroutines that handle batch predictions
	wg := new(sync.WaitGroup)

	//
	runUpdates := newRunUpdateHub()

	// construct the server and pass the registry along with the database connection
	server := &http.Server{
		Addr: ":" + port,
		Handler: newRouter(&apiServer{
			pool:       pool,
			models:     registry,
			wg:         wg,
			runUpdates: runUpdates,
		}),
	}

	// custom handle to gracefully handle shutdown requests
	signalCtx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// start listening
	serverErrors := make(chan error, 1)
	go func() {
		slog.Info("starting HTTP server", "address", server.Addr)
		serverErrors <- server.ListenAndServe()
	}()

	// handle server shutdown
	var serverErr error

	// select waits for either a server error or termination signal
	select {
	case serverErr = <-serverErrors:
		// The server stopped due to an error
	case <-signalCtx.Done():
		slog.Info("Shutdown signal received")
	}

	// Server cleanup, awaits all requests to finish
	shutdownErr := server.Shutdown(context.Background())
	// shutdown halts until all accepted prediction jobs finish
	// and deferred cleanup closes their database and model resources
	wg.Wait()

	// Expected error when Shutdown() closes the server
	if errors.Is(serverErr, http.ErrServerClosed) {
		serverErr = nil
	}

	if serverErr != nil {
		serverErr = fmt.Errorf("serve HTTP: %w", serverErr)
	}

	if shutdownErr != nil {
		shutdownErr = fmt.Errorf("shut down HTTP: %w", shutdownErr)
	}

	return errors.Join(serverErr, shutdownErr)
}
