// SPDX-License-Identifier: Elastic-2.0

package config_test

import (
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/ostendorf-cloud/mail-manager/internal/config"
)

func env(values map[string]string) config.Getenv {
	return func(key string) (string, bool) {
		value, ok := values[key]
		return value, ok
	}
}

func TestLoad(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		env  map[string]string
		want config.Config
	}{
		{
			name: "defaults",
			want: config.Config{
				ListenAddr:      ":8080",
				MetricsAddr:     ":9090",
				LogLevel:        slog.LevelInfo,
				ShutdownTimeout: 25 * time.Second,
			},
		},
		{
			name: "every setting",
			env: map[string]string{
				"MAIL_MANAGER_LISTEN_ADDR":          "127.0.0.1:8081",
				"MAIL_MANAGER_METRICS_ADDR":         "127.0.0.1:9091",
				"MAIL_MANAGER_LOG_LEVEL":            "DEBUG",
				"MAIL_MANAGER_SHUTDOWN_TIMEOUT":     "3s",
				"MAIL_MANAGER_SHUTDOWN_DRAIN_DELAY": "500ms",
			},
			want: config.Config{
				ListenAddr:         "127.0.0.1:8081",
				MetricsAddr:        "127.0.0.1:9091",
				LogLevel:           slog.LevelDebug,
				ShutdownTimeout:    3 * time.Second,
				ShutdownDrainDelay: 500 * time.Millisecond,
			},
		},
		{
			name: "empty values use the defaults",
			env:  map[string]string{"MAIL_MANAGER_LISTEN_ADDR": "", "MAIL_MANAGER_LOG_LEVEL": ""},
			want: config.Config{
				ListenAddr:      ":8080",
				MetricsAddr:     ":9090",
				LogLevel:        slog.LevelInfo,
				ShutdownTimeout: 25 * time.Second,
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := config.Load(env(tt.env))
			if err != nil {
				t.Fatalf("Load() error = %v", err)
			}
			if diff := cmp.Diff(tt.want, got); diff != "" {
				t.Errorf("Load() mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

func TestLoadRejects(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		env  map[string]string
		want string
	}{
		{"listen address without a port", map[string]string{"MAIL_MANAGER_LISTEN_ADDR": "localhost"}, "MAIL_MANAGER_LISTEN_ADDR"},
		{"metrics address without a port", map[string]string{"MAIL_MANAGER_METRICS_ADDR": "9090"}, "MAIL_MANAGER_METRICS_ADDR"},
		{"same address twice", map[string]string{"MAIL_MANAGER_LISTEN_ADDR": ":7000", "MAIL_MANAGER_METRICS_ADDR": ":7000"}, "must differ"},
		{"unknown level", map[string]string{"MAIL_MANAGER_LOG_LEVEL": "loud"}, "MAIL_MANAGER_LOG_LEVEL"},
		{"timeout that is no duration", map[string]string{"MAIL_MANAGER_SHUTDOWN_TIMEOUT": "soon"}, "MAIL_MANAGER_SHUTDOWN_TIMEOUT"},
		{"timeout of zero", map[string]string{"MAIL_MANAGER_SHUTDOWN_TIMEOUT": "0s"}, "MAIL_MANAGER_SHUTDOWN_TIMEOUT"},
		{"drain delay below zero", map[string]string{"MAIL_MANAGER_SHUTDOWN_DRAIN_DELAY": "-1s"}, "MAIL_MANAGER_SHUTDOWN_DRAIN_DELAY"},
		{"drain delay too long", map[string]string{"MAIL_MANAGER_SHUTDOWN_DRAIN_DELAY": "2h"}, "MAIL_MANAGER_SHUTDOWN_DRAIN_DELAY"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			_, err := config.Load(env(tt.env))
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("Load() error = %v, want it to mention %q", err, tt.want)
			}
		})
	}
}

func TestLoadReportsEveryProblem(t *testing.T) {
	t.Parallel()
	_, err := config.Load(env(map[string]string{"MAIL_MANAGER_LOG_LEVEL": "loud", "MAIL_MANAGER_SHUTDOWN_TIMEOUT": "soon"}))
	if err == nil || !strings.Contains(err.Error(), "MAIL_MANAGER_LOG_LEVEL") || !strings.Contains(err.Error(), "MAIL_MANAGER_SHUTDOWN_TIMEOUT") {
		t.Errorf("Load() error = %v, want both settings named", err)
	}
}
