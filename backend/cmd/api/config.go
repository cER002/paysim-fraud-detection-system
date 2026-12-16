package main

import (
	"fmt"
	"os"
)

type config struct {
	runtimePath      string
	modelsRoot       string
	postgresUser     string
	postgresPassword string
	postgresDB       string
	DBPort           string
	DBHost           string
	serverPort       string
}

func loadConfig() (cfg config, err error) {
	if cfg.runtimePath, err = requireEnv("ONNXRUNTIME_LIB"); err != nil {
		return config{}, err
	}
	if cfg.modelsRoot, err = requireEnv("MODELS_ROOT"); err != nil {
		return config{}, err
	}
	if cfg.postgresUser, err = requireEnv("POSTGRES_USER"); err != nil {
		return config{}, err
	}
	if cfg.postgresPassword, err = requireEnv("POSTGRES_PASSWORD"); err != nil {
		return config{}, err
	}
	if cfg.postgresDB, err = requireEnv("POSTGRES_DB"); err != nil {
		return config{}, err
	}
	if cfg.DBPort, err = requireEnv("DB_PORT"); err != nil {
		cfg.DBPort = "5432"
	}
	if cfg.DBHost, err = requireEnv("DB_HOST"); err != nil {
		return config{}, err
	}
	if cfg.serverPort = os.Getenv("PORT"); cfg.serverPort == "" {
		cfg.serverPort = "8080"
	}

	return cfg, nil
}

func requireEnv(name string) (string, error) {
	val, ok := os.LookupEnv(name)
	if !ok || val == "" {
		return "", fmt.Errorf("%q is not set", name)
	}

	return val, nil
}
