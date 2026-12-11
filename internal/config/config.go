package config

import (
	"errors"
	"fmt"
	"iter"
	"log/slog"
	"path/filepath"
	"reflect"
	"slices"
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

var _ slog.LogValuer = (*Config)(nil)

type AttrBearer interface {
	attr() slog.Attr
}

func (c *Config) LogValue() slog.Value {

	attrs := []slog.Attr{}
	for e := range MustResolveTypedElements[AttrBearer](c) {
		attrs = append(attrs, e.attr())
	}

	return slog.GroupValue(attrs...)
}

func initValues(valueBearer any, env map[string]string) error {
	errs := []error{}

	for e := range MustResolveTypedElements[LoadableEnv](valueBearer) {
		if err := e.load(env); err != nil {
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

func MustResolveTypedElements[T any](obj any) iter.Seq[T] {
	v := reflect.ValueOf(obj)
	typedElements := []T{}
	for _, field := range v.Elem().Fields() {
		typed, ok := reflect.TypeAssert[T](field)
		if !ok {
			msg := fmt.Sprintf(
				"Struct config is broken, and contain wrong types, Type %s must be %T",
				field.Type().String(), typed,
			)
			panic(msg)
		}
		typedElements = append(typedElements, typed)
	}

	return slices.Values(typedElements)
}
