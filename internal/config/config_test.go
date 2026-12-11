package config_test

import (
	"errors"
	"fmt"
	"log/slog"
	"os"
	"testing"
	"time"

	"ard/internal/config"
)

func NewDefaultConfig() *config.Config {
	cfg, _ := config.NewConfig([]string{"ARD_DATAPATH=/var/lib/ard"}) // this checks by separated test
	return cfg
}

func TestMustResolveTypedElements(t *testing.T) {
	cfg := NewDefaultConfig()

	err := func() (err error) {
		defer func() {
			if p := recover(); p != nil {
				err = fmt.Errorf("%s", p)
			}
		}()
		_ = config.MustResolveTypedElements[config.AttrBearer](cfg)
		_ = config.MustResolveTypedElements[config.LoadableEnv](cfg)
		return nil
	}()

	if err != nil {
		t.Fatalf("config has elements that not implement required stuff, %s", err)
	}
}

func TestMustResolveTypedElementsPanicsOnUnimplemented(t *testing.T) {
	type NeverImplemented interface {
		DoNotImplement()
	}

	panicOnUnImplement := errors.New("must panic on umeplemented shit")

	err := func() (err error) {
		defer func() {
			if p := recover(); p != nil {
				err = panicOnUnImplement
			}
		}()
		_ = config.MustResolveTypedElements[NeverImplemented]("any object")
		return nil
	}()

	if !errors.Is(err, panicOnUnImplement) {
		t.Fatalf("MustResolveTypedElements must panic on unimplemented shit, but it pass")
	}

}

func TestConfigLog(t *testing.T) {
	envs := []string{
		"ARD_DATAPATH=/var/lib/ard",
	}

	cfg, err := config.NewConfig(envs)
	if err != nil {
		t.Fatalf("NewConfig: %v", err)
	}

	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{}))
	logger.Warn("run with config", "config", cfg)

}

func TestNewConfigDefaults(t *testing.T) {
	envs := []string{
		"ARD_DATAPATH=/var/lib/ard",
	}

	cfg, err := config.NewConfig(envs)
	if err != nil {
		t.Fatalf("NewConfig: %v", err)
	}

	if cfg.Datapath.Value != "/var/lib/ard" {
		t.Errorf("Datapath = %q, want %q", cfg.Datapath.Value, "/var/lib/ard")
	}
	if cfg.LogIndented.Value != false {
		t.Errorf("LogIndented = %v, want false", cfg.LogIndented.Value)
	}
	if cfg.LogSource.Value != false {
		t.Errorf("LogSource = %v, want false", cfg.LogSource.Value)
	}
	if cfg.LogLevel.Value != slog.LevelError {
		t.Errorf("LogLevel = %v, want %v", cfg.LogLevel.Value, slog.LevelError)
	}
	if cfg.LogJSON.Value != false {
		t.Errorf("LogJSON = %v, want false", cfg.LogJSON.Value)
	}
	if cfg.Port.Value != config.DefaultPort {
		t.Errorf("Port = %d, want %d", cfg.Port.Value, config.DefaultPort)
	}
	if cfg.CleanupInterval.Value != (config.DefaultCleanUpInterval * time.Hour) {
		t.Errorf("CleanupInterval = %v, want %v", cfg.CleanupInterval.Value, config.DefaultCleanUpInterval*time.Hour)
	}
	if cfg.SessRetention.Value != (config.DefaultSessionRetention * time.Hour) {
		t.Errorf("SessRetention = %v, want %v", cfg.SessRetention.Value, config.DefaultSessionRetention*time.Hour)
	}
	if cfg.MaxLogLines.Value != config.DefaultMaxLogLines {
		t.Errorf("MaxLogLines = %d, want 1000", cfg.MaxLogLines.Value)
	}
	if cfg.AgentShell.Value != "" {
		t.Errorf("AgentShell = %q, want empty", cfg.AgentShell.Value)
	}
	if len(cfg.AgentShellAttributes.Value) != 0 {
		t.Errorf("AgentShellAttributes = %v, want empty", cfg.AgentShellAttributes.Value)
	}
}

func TestNewConfigOverrides(t *testing.T) {
	envs := []string{
		"ARD_DATAPATH=/var/lib/ard",
		"ARD_LOG_INDENTED=true",
		"ARD_LOG_SOURCE=true",
		"ARD_LOG_LEVEL=debug",
		"ARD_LOG_JSON=true",
		"ARD_PORT=9090",
		"ARD_CLEAN_UP_INTERVAL=4",
		"ARD_SESSION_RETENTION=720",
		"ARD_MAX_LOGLINES=2000",
		"ARD_SHELL=/bin/bash",
		"ARD_SHELL_ATTRIBUTES=-e -c",
	}

	cfg, err := config.NewConfig(envs)
	if err != nil {
		t.Fatalf("NewConfig: %v", err)
	}

	if !cfg.LogIndented.Value {
		t.Errorf("LogIndented = false, want true")
	}
	if !cfg.LogSource.Value {
		t.Errorf("LogSource = false, want true")
	}
	if cfg.LogLevel.Value != slog.LevelDebug {
		t.Errorf("LogLevel = %v, want %v", cfg.LogLevel.Value, slog.LevelDebug)
	}
	if !cfg.LogJSON.Value {
		t.Errorf("LogJSON = false, want true")
	}
	if cfg.Port.Value != 9090 {
		t.Errorf("Port = %d, want 9090", cfg.Port.Value)
	}
	if cfg.CleanupInterval.Value != 4*time.Hour {
		t.Errorf("CleanupInterval = %v, want %v", cfg.CleanupInterval.Value, 4*time.Hour)
	}
	if cfg.SessRetention.Value != 720*time.Hour {
		t.Errorf("SessRetention = %v, want %v", cfg.SessRetention.Value, 720*time.Hour)
	}
	if cfg.MaxLogLines.Value != 2000 {
		t.Errorf("MaxLogLines = %d, want 2000", cfg.MaxLogLines.Value)
	}
	if cfg.AgentShell.Value != "/bin/bash" {
		t.Errorf("AgentShell = %q, want %q", cfg.AgentShell.Value, "/bin/bash")
	}

	attrs := cfg.AgentShellAttributes.Value
	if len(attrs) != 2 || attrs[0] != "-e" || attrs[1] != "-c" {
		t.Errorf("AgentShellAttributes = %v, want [-e -c]", attrs)
	}
}
