package config

import (
	"errors"
	"fmt"
	"log/slog"
	"reflect"
	"time"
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

	if err := cfg.loadValues(envMap); err != nil {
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
			defaultValue: 8080,
		},
		Datapath: &StringValue{
			envKey:    "ARD_DATAPATH",
			required:  true,
			validator: validateAbsPath,
		},
		CleanupInterval: &DurationValue{
			envKey:       "ARD_CLEAN_UP_INTERVAL",
			defaultValue: 12,
			multiplier:   time.Hour,
		},
		SessRetention: &DurationValue{
			envKey:       "ARD_SESSION_RETENTION",
			defaultValue: 240,
			multiplier:   time.Hour,
		},
		MaxLogLines: &Int64Value{
			envKey:       "ARD_MAX_LOGLINES",
			defaultValue: 1000,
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

func (c *Config) loadValues(env map[string]string) error {

	v := reflect.ValueOf(c)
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
