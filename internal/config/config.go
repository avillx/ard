package config

import (
	"errors"
	"fmt"
	"log/slog"
	"path/filepath"
	"reflect"
	"time"
)

const (
	DefaultPort             = 8080
	DefaultCleanUpInterval  = 12
	DefaultSessionRetention = 240
	DefaultMaxLogLines      = 1000
)

type Config struct {
	LogIndented          *BoolValue
	LogSource            *BoolValue
	LogLevel             *LogLevelValue
	LogJSON              *BoolValue
	Port                 *Int64Value
	Datapath             *StringValue
	CleanupInterval      *DurationValue
	SessRetention        *DurationValue
	MaxLogLines          *Int64Value
	AgentShell           *StringValue
	AgentShellAttributes *StringSliceValue
}

func NewConfig(env []string) (*Config, error) {
	cfg := initConfigValues()

	envMap, err := parseEnvMap(env)
	if err != nil {
		return nil, err
	}

	if err := initValues(cfg, envMap); err != nil {
		return nil, err
	}

	return cfg, nil
}

func initConfigValues() *Config {
	return &Config{
		LogIndented: &BoolValue{
			envKey:       "ARD_LOG_INDENTED",
			defaultValue: false,
		},
		LogSource: &BoolValue{
			envKey:       "ARD_LOG_SOURCE",
			defaultValue: false,
		},
		LogLevel: &LogLevelValue{
			envKey:       "ARD_LOG_LEVEL",
			defaultValue: slog.LevelError,
		},
		LogJSON: &BoolValue{
			envKey:       "ARD_LOG_JSON",
			defaultValue: false,
		},
		Port: &Int64Value{
			envKey:       "ARD_PORT",
			defaultValue: DefaultPort,
		},
		Datapath: &StringValue{
			envKey:    "ARD_DATAPATH",
			required:  true,
			validator: validateAbsPath,
		},
		CleanupInterval: &DurationValue{
			envKey:       "ARD_CLEAN_UP_INTERVAL",
			defaultValue: DefaultCleanUpInterval,
			multiplier:   time.Hour,
		},
		SessRetention: &DurationValue{
			envKey:       "ARD_SESSION_RETENTION",
			defaultValue: DefaultSessionRetention,
			multiplier:   time.Hour,
		},
		MaxLogLines: &Int64Value{
			envKey:       "ARD_MAX_LOGLINES",
			defaultValue: DefaultMaxLogLines,
		},
		AgentShell: &StringValue{
			envKey:       "ARD_SHELL",
			defaultValue: "",
		},
		AgentShellAttributes: &StringSliceValue{
			envKey:       "ARD_SHELL_ATTRIBUTES",
			defaultValue: []string{},
			separator:    " ",
		},
	}
}

func initValues(valueBearer any, env map[string]string) error {
	v := reflect.ValueOf(valueBearer)
	errs := []error{}
	for _, field := range v.Elem().Fields() {
		loadable, ok := reflect.TypeAssert[LoadableEnv](field)
		if !ok {
			return fmt.Errorf(
				"config contain field with unknown type: %s",
				field.Type().String(),
			)
		}
		if err := loadable.load(env); err != nil {
			errs = append(errs, err)
		}
	}

	if len(errs) > 0 {
		return errors.Join(errs...)
	}

	return nil
}

func validateAbsPath(p string) error {
	if cleaned := filepath.Clean(p); cleaned != p {
		return fmt.Errorf("bad path: %s. Maybe you mean: %s", p, cleaned)
	}

	if !filepath.IsAbs(p) {
		return fmt.Errorf("path must be absolute: %s", p)
	}

	return nil
}
