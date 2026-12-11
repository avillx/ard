package config

import (
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"time"
)

type LoadableEnv interface {
	load(map[string]string) error
}

// Int64.
var _ LoadableEnv = (*Int64Value)(nil)

type Int64Value struct {
	envValue[int64]
}

func (v *Int64Value) load(envs map[string]string) error {
	parseInt64 := func(line string) (int64, error) {
		return strconv.ParseInt(line, 10, 64)
	}

	return v.loadValidFrom(envs, parseInt64)
}

// LogLevel.
var _ LoadableEnv = (*LogLevelValue)(nil)

type LogLevelValue struct {
	envValue[slog.Level]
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

	return v.loadValidFrom(envs, parseLogLevel)
}

// String.
var _ LoadableEnv = (*StringValue)(nil)

type StringValue struct {
	envValue[string]
}

func (v *StringValue) load(envs map[string]string) error {
	parseString := func(line string) (string, error) {
		return line, nil
	}
	return v.loadValidFrom(envs, parseString)
}

// StringSlice.
var _ LoadableEnv = (*StringSliceValue)(nil)

type StringSliceValue struct {
	envValue[[]string]

	separator string
}

func (v *StringSliceValue) load(envs map[string]string) error {
	parseStringSlice := func(line string) ([]string, error) {
		return strings.Split(line, v.separator), nil
	}

	return v.loadValidFrom(envs, parseStringSlice)
}

// Bool.
var _ LoadableEnv = (*BoolValue)(nil)

type BoolValue struct {
	envValue[bool]
}

func (v *BoolValue) load(envs map[string]string) error {
	return v.loadValidFrom(envs, strconv.ParseBool)
}

// Duration.
var _ LoadableEnv = (*DurationValue)(nil)

type DurationValue struct {
	envValue[time.Duration]

	// time.Second, time.Minute, time.Hour, etc...
	multiplier time.Duration
}

func (v *DurationValue) load(envs map[string]string) error {
	if v.multiplier == 0 {
		return fmt.Errorf("multiplier is required, got %d", v.multiplier)
	}

	parseDuration := func(line string) (time.Duration, error) {
		rawInt, err := strconv.ParseInt(line, 10, 64)
		if err != nil {
			return 0, err
		}
		return time.Duration(rawInt), nil
	}

	if err := v.loadValidFrom(envs, parseDuration); err != nil {
		return err
	}

	v.Value *= v.multiplier //nolint: durationcheck // in this case it already int64 wrapped to duration not a real duration

	return nil
}

type envValue[T any] struct {
	Value T

	envKey       string
	required     bool
	defaultValue T
	validator    func(T) error
}

func (v *envValue[T]) loadValidFrom(envs map[string]string, castToType func(string) (T, error)) error {
	if v.envKey == "" {
		return fmt.Errorf("unset env key")
	}

	val, err := v.resolveValue(envs, castToType)
	if err != nil {
		return err
	}

	if v.validator != nil {
		if err := v.validator(val); err != nil {
			return fmt.Errorf("%s is invalid value: %w", v.envKey, err)
		}
	}

	v.Value = val
	return nil
}

func (v *envValue[T]) resolveValue(envs map[string]string, castToType func(string) (T, error)) (T, error) {
	var zero T

	rawVal, ok := envs[v.envKey]
	if !ok {
		if v.required {
			return zero, fmt.Errorf("%s is required value", v.envKey)
		}

		return v.defaultValue, nil
	}

	castedVal, err := castToType(rawVal)
	if err != nil {
		return zero, fmt.Errorf("%s has wrong type, %w", v.envKey, err)
	}

	return castedVal, nil
}

func (v *envValue[T]) attr() slog.Attr {
	return slog.Any(v.envKey, v.Value)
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
