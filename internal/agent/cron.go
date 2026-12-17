package agent

import (
	"errors"
	"time"
)

var ErrCron = errors.New("cron is not support this expression")

type Cron interface {
	NextTime() time.Duration
	Expression() string
}

type CronFactory func(exp string) (Cron, error)
