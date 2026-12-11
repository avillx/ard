package config

import (
	"fmt"
	"log/slog"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

type LoadableEnv interface {
	load(map[string]string) error
}

// Int64
var _ LoadableEnv = (*Int64Value)(nil)

type Int64Value struct {
	ConfigValue[int64]
}

func (v *Int64Value) load(envs map[string]string) error {

	parseInt64 := func(line string) (int64, error) {
		return strconv.ParseInt(line, 10, 64)
	}

	return v.loadFrom(envs, parseInt64)
}

// LogLevel
var _ LoadableEnv = (*LogLevelValue)(nil)

type LogLevelValue struct {
	ConfigValue[slog.Level]
}

func (v *LogLevelValue) load(envs map[string]string) error {

	parseLogLevel := func(level string) (slog.Level, error) {
		switch strings.ToLower(level) {
		case "debug":
			return slog.LevelDebug, nil
		case "info":
			return slog.LevelInfo, nil
		case "warn":
			return slog.LevelWarn, nil
		case "error":
			return slog.LevelError, nil
		default:
			return 0, fmt.Errorf("unknown log level: %s", level)
		}
	}

	return v.loadFrom(envs, parseLogLevel)
}

// String
var _ LoadableEnv = (*StringValue)(nil)

type StringValue struct {
	ConfigValue[string]
}

func (v *StringValue) load(envs map[string]string) error {

	parseString := func(line string) (string, error) {
		return line, nil
	}
	return v.loadFrom(envs, parseString)
}

// StringSlice
var _ LoadableEnv = (*StringSliceValue)(nil)

type StringSliceValue struct {
	ConfigValue[[]string]
	separator string
}

func (v *StringSliceValue) load(envs map[string]string) error {

	parseStringSlice := func(line string) ([]string, error) {
		return strings.Split(line, v.separator), nil
	}

	return v.loadFrom(envs, parseStringSlice)
}

// Bool
var _ LoadableEnv = (*BoolValue)(nil)

type BoolValue struct {
	ConfigValue[bool]
}

func (v *BoolValue) load(envs map[string]string) error {
	return v.loadFrom(envs, strconv.ParseBool)
}

// Duration
var _ LoadableEnv = (*DurationValue)(nil)

type DurationValue struct {
	ConfigValue[time.Duration]

	// time.Second, time.Minute, time.Hour, etc...
	multiplier time.Duration
}

func (v *DurationValue) load(envs map[string]string) error {
	if v.multiplier == 0 {
		return fmt.Errorf("multiplier is required, got %d", v.multiplier)
	}

	parseDuration := func(line string) (time.Duration, error) {
		raw_int, err := strconv.ParseInt(line, 10, 64)
		if err != nil {
			return 0, err
		}
		return time.Duration(raw_int), nil
	}

	if err := v.loadFrom(envs, parseDuration); err != nil {
		return err
	}
	v.Value *= v.multiplier
	return nil
}

type ConfigValue[T any] struct {
	Value T

	envKey       string
	required     bool
	defaultValue T
	validator    func(T) error
}

func (v *ConfigValue[T]) loadFrom(envs map[string]string, castToType func(string) (T, error)) error {

	if v.envKey == "" {
		return fmt.Errorf("unset env key")
	}

	raw_val, ok := envs[v.envKey]
	if !ok {
		if v.required {
			return fmt.Errorf("%s is required value", v.envKey)
		}

		v.Value = v.defaultValue
		return nil
	}

	casted_val, err := castToType(raw_val)
	if err != nil {
		return fmt.Errorf("%s has wrong type, %w", v.envKey, err)
	}

	if v.validator != nil {
		if err := v.validator(casted_val); err != nil {
			return fmt.Errorf("%s is invalid value: %w", v.envKey, err)
		}
	}

	v.Value = casted_val

	return nil
}

func parseEnvMap(envs []string) (map[string]string, error) {
	vals := map[string]string{}
	for _, line := range envs {
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			return nil, fmt.Errorf(
				"invalid format on line '%s' expected 'key=value'",
				line,
			)
		}

		key = strings.TrimSpace(key)
		value = strings.TrimSpace(value)

		vals[key] = value
	}
	return vals, nil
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
