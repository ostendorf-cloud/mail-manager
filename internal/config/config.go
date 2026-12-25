// SPDX-License-Identifier: Elastic-2.0

// Package config reads the settings of the server from the environment.
package config

import (
	"errors"
	"fmt"
	"log/slog"
	"net"
	"strings"
	"time"
)

// Prefix starts the name of every setting.
const Prefix = "MAIL_MANAGER_"

// The defaults. The listen address is above 1024, so the process needs no privilege.
const (
	DefaultListenAddr      = ":8080"
	DefaultMetricsAddr     = ":9090"
	DefaultLogLevel        = "info"
	DefaultShutdownTimeout = 25 * time.Second
	maxShutdownTimeout     = 10 * time.Minute
	maxDrainDelay          = time.Minute
)

// Config holds the validated settings.
type Config struct {
	// ListenAddr is where the API listens, for example ":8080".
	ListenAddr string
	// MetricsAddr is where /metrics listens, on its own port.
	MetricsAddr string
	// LogLevel is the lowest level that is logged.
	LogLevel slog.Level
	// ShutdownTimeout is how long running requests get to finish after a stop signal.
	ShutdownTimeout time.Duration
	// ShutdownDrainDelay is the pause between failing /readyz and closing the listener, so a
	// load balancer notices. Zero means no pause.
	ShutdownDrainDelay time.Duration
}

// Getenv looks a variable up, like os.LookupEnv.
type Getenv func(key string) (string, bool)

// Load reads every setting once and validates it. The error lists every problem.
func Load(getenv Getenv) (Config, error) {
	var errs []error
	read := func(name, fallback string) string {
		if value, ok := getenv(Prefix + name); ok && value != "" {
			return value
		}
		return fallback
	}

	cfg := Config{
		ListenAddr:      read("LISTEN_ADDR", DefaultListenAddr),
		MetricsAddr:     read("METRICS_ADDR", DefaultMetricsAddr),
		ShutdownTimeout: DefaultShutdownTimeout,
	}
	for name, addr := range map[string]string{"LISTEN_ADDR": cfg.ListenAddr, "METRICS_ADDR": cfg.MetricsAddr} {
		if _, _, err := net.SplitHostPort(addr); err != nil {
			errs = append(errs, fmt.Errorf("%s%s: want host:port, got %q", Prefix, name, addr))
		}
	}
	if cfg.ListenAddr == cfg.MetricsAddr {
		errs = append(errs, fmt.Errorf("%sLISTEN_ADDR and %sMETRICS_ADDR must differ", Prefix, Prefix))
	}

	level := strings.ToLower(read("LOG_LEVEL", DefaultLogLevel))
	if err := cfg.LogLevel.UnmarshalText([]byte(level)); err != nil || level == "" {
		errs = append(errs, fmt.Errorf("%sLOG_LEVEL: want debug, info, warn or error, got %q", Prefix, level))
	}

	if value := read("SHUTDOWN_TIMEOUT", ""); value != "" {
		d, err := time.ParseDuration(value)
		if err != nil || d <= 0 || d > maxShutdownTimeout {
			errs = append(errs, fmt.Errorf("%sSHUTDOWN_TIMEOUT: want a duration above 0 and up to %s, got %q", Prefix, maxShutdownTimeout, value))
		} else {
			cfg.ShutdownTimeout = d
		}
	}
	if value := read("SHUTDOWN_DRAIN_DELAY", ""); value != "" {
		d, err := time.ParseDuration(value)
		if err != nil || d < 0 || d > maxDrainDelay {
			errs = append(errs, fmt.Errorf("%sSHUTDOWN_DRAIN_DELAY: want a duration from 0 to %s, got %q", Prefix, maxDrainDelay, value))
		} else {
			cfg.ShutdownDrainDelay = d
		}
	}

	if err := errors.Join(errs...); err != nil {
		return Config{}, err
	}
	return cfg, nil
}
