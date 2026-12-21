package activity

import (
	"context"
	"fmt"
	"time"
)

const TimeFormat = "15:04"

type Log struct {
	// at first is a date. current time is not provided
	Date    time.Time
	Content string
}

type LogSink interface {
	Log(Record) error
}

type Repo interface {
	GetActivity(time.Time) (string, error)
	GetRange(time.Time, time.Time) ([]Log, error)
}

type Record struct {
	Stamp   time.Time
	Content string
}

func NewRecord(content string) Record {
	return Record{
		Stamp:   time.Now(),
		Content: content,
	}
}

func (r Record) String() string {
	timeHeader := time.Now().Format(TimeFormat)
	return fmt.Sprintf("## %s\n%s\n\n", timeHeader, r.Content)
}

type Config struct {
	Enabled bool `toml:"enabled" json:"enabled"`
	// Interval is in seconds
	Interval  int64  `toml:"interval" json:"interval"`
	ModelName string `toml:"model"    json:"model"`
}

func (c Config) Validate(_ context.Context) error {
	if c.Interval <= 0 {
		return fmt.Errorf("interval must be greather than zero")
	}
	return nil
}

func (c Config) IsZero() bool {
	return !c.Enabled &&
		c.Interval == 0 &&
		c.ModelName == ""
}

type ConfigRepo interface {
	Save(Config) error
	Load() (Config, error)
}
